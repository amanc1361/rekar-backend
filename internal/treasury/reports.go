package treasury

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/shared/excelimport"
	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

// گزارش‌های خزانه — فقط خواندنی (هیچ سند، مانده یا وضعیتی تغییر نمی‌کند). منبع هر گزارش:
// عملیات خزانه (قبض، ردیف قبض، چک و تاریخچه‌اش) از جدول‌های خزانه؛ مانده و گردش حساب‌های نقدی و
// گردش حساب شخص از دفتر حسابداری (detailactivity، همان قاعده‌ی مانده‌ی فرم‌ها).

// colType — نوع ستون گزارش (برای SELECT، JSON و Excel)
type colType int

const (
	tText colType = iota
	tNum
	tDate
	tInt
	tID     // فقط JSON (پیوند به مدرک)، در Excel نیست
	tStatus // کد وضعیت؛ برچسب فارسی در Excel
	tMethods
)

type rcol struct {
	Key, Header, SQL string
	Type             colType
}

type rtotal struct {
	Key, SQL string // SQL عددی (جمع یا شمار) روی همه‌ی ردیف‌های منطبق با فیلتر
}

// tabular — تعریف یک گزارش جدولی روی listquery
type tabular struct {
	Title  string
	Spec   listquery.Spec
	From   string // FROM … JOIN …
	Base   string // شرط ثابت ($1 = شرکت)
	Cols   []rcol
	Totals []rtotal
	Extra  func(v url.Values, add func(cond string, val any)) error // فیلترهای غیرستونی (شناسه‌ها، روش، پیش‌تنظیم سررسید)
}

// Tabular — نتیجه‌ی گزارش جدولی
type Tabular struct {
	Rows   []map[string]any       `json:"rows"`
	Totals map[string]string      `json:"totals"`
	Total  int64                  `json:"total"`
	Query  *listquery.Query       `json:"-"`
	Def    *tabular               `json:"-"`
	Info   map[string]interface{} `json:"info,omitempty"`
}

func selectExpr(c rcol) string {
	switch c.Type {
	case tNum:
		return "COALESCE((" + c.SQL + "), 0)::text"
	case tDate:
		return "(" + c.SQL + ")::date"
	case tInt:
		return "COALESCE((" + c.SQL + "), 0)::bigint"
	default:
		return "COALESCE((" + c.SQL + ")::text, '')"
	}
}

// Reports — گزارش‌های خزانه
type Reports struct {
	db     *pgxpool.Pool
	ledger *detailactivity.Reader
}

func NewReports(db *pgxpool.Pool, ledger *detailactivity.Reader) *Reports {
	return &Reports{db: db, ledger: ledger}
}

func (s *Reports) run(ctx context.Context, tenantID uuid.UUID, def *tabular, v url.Values) (*Tabular, error) {
	q, err := listquery.Parse(v, def.Spec)
	if err != nil {
		return nil, err
	}
	conds, args := q.Where(2)
	args = append([]any{tenantID}, args...)
	where := " WHERE " + def.Base
	for _, c := range conds {
		where += " AND " + c
	}
	add := func(cond string, val any) {
		args = append(args, val)
		where += " AND " + strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args)))
	}
	if def.Extra != nil {
		if err := def.Extra(v, add); err != nil {
			return nil, err
		}
	}
	out := &Tabular{Rows: []map[string]any{}, Totals: map[string]string{}, Query: q, Def: def}
	// جمع‌ها و شمار روی کل نتیجه (نه صفحه‌ی جاری)
	tsel := []string{"count(*)"}
	for _, t := range def.Totals {
		tsel = append(tsel, "COALESCE(("+t.SQL+"), 0)::text")
	}
	dest := make([]any, len(tsel))
	dest[0] = &out.Total
	tvals := make([]string, len(def.Totals))
	for i := range def.Totals {
		dest[i+1] = &tvals[i]
	}
	if err := s.db.QueryRow(ctx, "SELECT "+strings.Join(tsel, ", ")+" FROM "+def.From+where, args...).Scan(dest...); err != nil {
		return nil, wrap(err)
	}
	for i, t := range def.Totals {
		out.Totals[t.Key] = normNum(tvals[i])
	}
	sel := make([]string, len(def.Cols))
	for i, c := range def.Cols {
		sel[i] = selectExpr(c)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := s.db.Query(ctx, "SELECT "+strings.Join(sel, ", ")+" FROM "+def.From+where+q.OrderBy()+" "+limit, append(args, largs...)...)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		d := make([]any, len(def.Cols))
		for i, c := range def.Cols {
			switch c.Type {
			case tDate:
				d[i] = new(*time.Time)
			case tInt:
				d[i] = new(int64)
			default:
				d[i] = new(string)
			}
		}
		if err := rows.Scan(d...); err != nil {
			return nil, wrap(err)
		}
		m := make(map[string]any, len(def.Cols))
		for i, c := range def.Cols {
			switch x := d[i].(type) {
			case **time.Time:
				m[c.Key] = *x
			case *int64:
				m[c.Key] = *x
			case *string:
				if c.Type == tNum {
					m[c.Key] = normNum(*x)
				} else {
					m[c.Key] = *x
				}
			}
		}
		out.Rows = append(out.Rows, m)
	}
	return out, wrap(rows.Err())
}

// ── برچسب‌ها ──

var StatusLabel = map[string]string{
	ChqOnHand: "نزد صندوق", ChqDeposited: "واگذارشده به بانک", ChqCollected: "وصول‌شده", ChqBounced: "برگشتی", ChqSpent: "خرج‌شده",
	ChqCancelled: "ابطال‌شده", ChqIssued: "صادرشده (تحویل‌شده)", ChqCleared: "وصول‌شده", "posted": "ثبت‌شده",
}

var MethodLabel = map[string]string{
	string(MCash): "نقدی", string(MPOS): "کارت‌خوان", string(MTransfer): "حواله‌ی بانکی", string(MBank): "بانکی", string(MPetty): "تنخواه",
	string(MChequeIn): "چک", string(MChequeOut): "صدور چک", string(MChequeSpend): "خرج چک",
}

// ── شناسه‌ها و تاریخ‌ها از پارامترها ──

func uuidParam(v url.Values, key string) (*uuid.UUID, error) {
	s := strings.TrimSpace(v.Get(key))
	if s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, ruleErr("REPORT_PARAM_INVALID", "پارامتر «"+key+"» نامعتبر است")
	}
	return &id, nil
}

func dateParam(v url.Values, key string) (*time.Time, error) {
	s := strings.TrimSpace(v.Get(key))
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil, ruleErr("REPORT_DATE_INVALID", "تاریخ «"+key+"» نامعتبر است")
	}
	return &t, nil
}

// tehranToday — امروز به وقت تهران (مرز روز سررسید)
func tehranToday() time.Time {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		loc = time.FixedZone("IRST", 3*3600+1800)
	}
	n := time.Now().In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// jalaliMonthBounds — آغاز و پایان ماه شمسی روز داده‌شده
func jalaliMonthBounds(t time.Time) (time.Time, time.Time) {
	y, m, _ := jalali.FromGregorian(t)
	fy, fm, fd := excelimport.JalaliToGregorian(y, m, 1)
	ny, nm := y, m+1
	if nm > 12 {
		ny, nm = y+1, 1
	}
	ty, tm, td := excelimport.JalaliToGregorian(ny, nm, 1)
	from := time.Date(fy, time.Month(fm), fd, 0, 0, 0, 0, time.UTC)
	return from, time.Date(ty, time.Month(tm), td, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
}

// ── تعریف گزارش‌ها ──

const chequeJoins = `treasury_cheques c JOIN parties p ON p.id = c.party_id LEFT JOIN treasury_vouchers v ON v.id = c.origin_voucher_id
	LEFT JOIN cash_accounts a ON a.id = c.cash_account_id LEFT JOIN parties h ON h.id = c.holder_party_id`

// محل / وضعیت جاری چک (از وضعیت و دارنده/حساب فعلی خود چک؛ وضعیت موازی ساخته نمی‌شود)
const chequeLocation = `CASE c.status WHEN 'on_hand' THEN 'نزد صندوق' WHEN 'deposited' THEN 'واگذار به ' || COALESCE(a.title, 'بانک')
	WHEN 'collected' THEN 'وصول در ' || COALESCE(a.title, '') WHEN 'spent' THEN 'نزد ' || COALESCE(h.name, '')
	WHEN 'bounced' THEN 'برگشتی' WHEN 'cancelled' THEN 'ابطال‌شده' WHEN 'issued' THEN 'نزد گیرنده' WHEN 'cleared' THEN 'وصول‌شده از حساب' END`

func chequeAmountTotals() []rtotal {
	return []rtotal{{Key: "amount", SQL: "SUM(c.amount) FILTER (WHERE c.status <> 'cancelled')"}}
}

func partyExtra(extra ...func(v url.Values, add func(string, any)) error) func(v url.Values, add func(string, any)) error {
	return func(v url.Values, add func(string, any)) error {
		id, err := uuidParam(v, "party_id")
		if err != nil {
			return err
		}
		if id != nil {
			add("p.id = ?", *id)
		}
		for _, e := range extra {
			if err := e(v, add); err != nil {
				return err
			}
		}
		return nil
	}
}

func accountExtra(col string) func(v url.Values, add func(string, any)) error {
	return func(v url.Values, add func(string, any)) error {
		id, err := uuidParam(v, "account_id")
		if err != nil {
			return err
		}
		if id != nil {
			add(col+" = ?", *id)
		}
		return nil
	}
}

func receivedChequesDef() *tabular {
	return &tabular{
		Title: "صورت چک‌های وارده طی دوره",
		From:  chequeJoins,
		Base:  "c.tenant_id = $1 AND c.direction = 'received'",
		Spec: listquery.Spec{Columns: map[string]listquery.Column{
			"received_date": {SQL: "v.voucher_date", Kind: listquery.Date}, "due_date": {SQL: "c.due_date", Kind: listquery.Date},
			"party_name": {SQL: "p.name", Kind: listquery.Text}, "drawer_name": {SQL: "c.drawer_name", Kind: listquery.Text},
			"bank_name": {SQL: "c.bank_name", Kind: listquery.Text}, "status": {SQL: "c.status", Kind: listquery.Enum},
			"cheque_number": {SQL: "c.cheque_number", Kind: listquery.Text}, "sayad_id": {SQL: "c.sayad_id", Kind: listquery.Text},
			"amount": {SQL: "c.amount", Kind: listquery.Number}},
			DefaultSort: "received_date", TieBreaker: "c.id"},
		Cols: []rcol{
			{"received_date", "تاریخ دریافت", "v.voucher_date", tDate}, {"cheque_number", "شماره چک", "c.cheque_number", tText},
			{"sayad_id", "شناسه‌ی صیادی", "c.sayad_id", tText}, {"drawer_name", "صادرکننده", "c.drawer_name", tText},
			{"party_name", "دریافت از", "p.name", tText}, {"bank_name", "بانک", "c.bank_name", tText}, {"branch_name", "شعبه", "c.branch_name", tText},
			{"amount", "مبلغ", "c.amount", tNum}, {"due_date", "سررسید", "c.due_date", tDate}, {"status", "وضعیت", "c.status", tStatus},
			{"location", "محل فعلی", chequeLocation, tText}, {"description", "توضیحات", "c.description", tText},
			{"id", "", "c.id", tID}, {"voucher_id", "", "c.origin_voucher_id", tID}, {"party_id", "", "c.party_id", tID}},
		Totals: chequeAmountTotals(),
		Extra:  partyExtra(),
	}
}

func issuedChequesDef() *tabular {
	issue := "COALESCE(c.issue_date, v.voucher_date)"
	return &tabular{
		Title: "صورت چک‌های صادره طی دوره",
		From:  chequeJoins,
		Base:  "c.tenant_id = $1 AND c.direction = 'issued'",
		Spec: listquery.Spec{Columns: map[string]listquery.Column{
			"issue_date": {SQL: issue, Kind: listquery.Date}, "due_date": {SQL: "c.due_date", Kind: listquery.Date},
			"party_name": {SQL: "p.name", Kind: listquery.Text}, "bank_name": {SQL: "a.bank_name", Kind: listquery.Text},
			"status": {SQL: "c.status", Kind: listquery.Enum}, "cheque_number": {SQL: "c.cheque_number", Kind: listquery.Text},
			"amount": {SQL: "c.amount", Kind: listquery.Number}},
			DefaultSort: "issue_date", TieBreaker: "c.id"},
		Cols: []rcol{
			{"issue_date", "تاریخ صدور", issue, tDate}, {"cheque_number", "شماره چک", "c.cheque_number", tText},
			{"party_name", "گیرنده", "p.name", tText}, {"bank_name", "بانک", "a.bank_name", tText}, {"account_title", "حساب بانکی", "a.title", tText},
			{"amount", "مبلغ", "c.amount", tNum}, {"due_date", "سررسید", "c.due_date", tDate}, {"status", "وضعیت", "c.status", tStatus},
			{"cleared_date", "تاریخ وصول", "(SELECT MAX(e.event_date) FROM treasury_cheque_events e WHERE e.cheque_id = c.id AND e.to_status = 'cleared')", tDate},
			{"description", "توضیحات", "c.description", tText},
			{"id", "", "c.id", tID}, {"voucher_id", "", "c.origin_voucher_id", tID}, {"party_id", "", "c.party_id", tID}},
		Totals: chequeAmountTotals(),
		Extra:  partyExtra(accountExtra("c.cash_account_id")),
	}
}

func transfersInDef() *tabular {
	date := "COALESCE(l.line_date, v.voucher_date)"
	return &tabular{
		Title: "صورت حواله‌های بانکی وارده",
		From: `treasury_voucher_lines l JOIN treasury_vouchers v ON v.id = l.voucher_id JOIN parties p ON p.id = v.party_id
			JOIN cash_accounts a ON a.id = l.cash_account_id LEFT JOIN users u ON u.id = v.created_by`,
		Base: "v.tenant_id = $1 AND v.kind = 'receipt' AND l.method = 'transfer'",
		Spec: listquery.Spec{Columns: map[string]listquery.Column{
			"date": {SQL: date, Kind: listquery.Date}, "voucher_number": {SQL: "v.voucher_number", Kind: listquery.Number},
			"party_name": {SQL: "p.name", Kind: listquery.Text}, "bank_name": {SQL: "a.bank_name", Kind: listquery.Text},
			"account_title": {SQL: "a.title", Kind: listquery.Text}, "reference": {SQL: "l.reference", Kind: listquery.Text},
			"amount": {SQL: "l.amount", Kind: listquery.Number}, "user_name": {SQL: "u.full_name", Kind: listquery.Text},
			"status": {SQL: "v.status", Kind: listquery.Enum}},
			DefaultSort: "date", TieBreaker: "l.id"},
		Cols: []rcol{
			{"date", "تاریخ", date, tDate}, {"voucher_number", "شماره قبض دریافت", "v.voucher_number", tInt}, {"party_name", "طرف حساب", "p.name", tText},
			{"account_title", "حساب بانکی مقصد", "a.title", tText}, {"bank_name", "بانک", "a.bank_name", tText}, {"amount", "مبلغ", "l.amount", tNum},
			{"reference", "شماره پیگیری", "l.reference", tText}, {"description", "توضیحات", "COALESCE(l.description, v.description)", tText},
			{"user_name", "کاربر ثبت‌کننده", "u.full_name", tText}, {"status", "وضعیت قبض", "v.status", tStatus},
			{"voucher_id", "", "v.id", tID}, {"party_id", "", "v.party_id", tID}},
		Totals: []rtotal{{Key: "amount", SQL: "SUM(l.amount) FILTER (WHERE v.status = 'posted')"}},
		Extra:  partyExtra(accountExtra("l.cash_account_id")),
	}
}

func vouchersDef(kind VoucherKind) *tabular {
	title := "صورت قبض‌های دریافت طی دوره"
	if kind == Payment {
		title = "صورت قبض‌های پرداخت طی دوره"
	}
	return &tabular{
		Title: title,
		From:  `treasury_vouchers v JOIN parties p ON p.id = v.party_id LEFT JOIN users u ON u.id = v.created_by`,
		Base:  "v.tenant_id = $1 AND v.kind = '" + string(kind) + "'",
		Spec: listquery.Spec{Columns: map[string]listquery.Column{
			"voucher_date": {SQL: "v.voucher_date", Kind: listquery.Date}, "voucher_number": {SQL: "v.voucher_number", Kind: listquery.Number},
			"party_name": {SQL: "p.name", Kind: listquery.Text}, "total_amount": {SQL: "v.total_amount", Kind: listquery.Number},
			"status": {SQL: "v.status", Kind: listquery.Enum}, "user_name": {SQL: "u.full_name", Kind: listquery.Text}},
			DefaultSort: "voucher_date", TieBreaker: "v.id"},
		Cols: []rcol{
			{"voucher_date", "تاریخ", "v.voucher_date", tDate}, {"voucher_number", "شماره قبض", "v.voucher_number", tInt},
			{"party_code", "کد طرف حساب", "p.code", tText}, {"party_name", "طرف حساب", "p.name", tText}, {"total_amount", "مبلغ کل", "v.total_amount", tNum},
			{"methods", "روش‌ها", "(SELECT string_agg(DISTINCT l.method, ',') FROM treasury_voucher_lines l WHERE l.voucher_id = v.id)", tMethods},
			{"accounts", "حساب‌های نقدی", `(SELECT string_agg(DISTINCT a.title, '، ') FROM treasury_voucher_lines l JOIN cash_accounts a
				ON a.id = COALESCE(l.cash_account_id, (SELECT cash_account_id FROM treasury_cheques WHERE id = l.cheque_id)) WHERE l.voucher_id = v.id)`, tText},
			{"cheque_count", "تعداد چک", "(SELECT count(*) FROM treasury_voucher_lines l WHERE l.voucher_id = v.id AND l.cheque_id IS NOT NULL)", tInt},
			{"cheque_amount", "مبلغ چک", "(SELECT SUM(l.amount) FROM treasury_voucher_lines l WHERE l.voucher_id = v.id AND l.cheque_id IS NOT NULL)", tNum},
			{"description", "توضیحات", "v.description", tText}, {"user_name", "کاربر", "u.full_name", tText}, {"status", "وضعیت", "v.status", tStatus},
			{"id", "", "v.id", tID}, {"party_id", "", "v.party_id", tID}},
		Totals: []rtotal{{Key: "posted_count", SQL: "count(*) FILTER (WHERE v.status = 'posted')"},
			{Key: "amount", SQL: "SUM(v.total_amount) FILTER (WHERE v.status = 'posted')"}},
		Extra: partyExtra(func(v url.Values, add func(string, any)) error {
			if m := strings.TrimSpace(v.Get("method")); m != "" {
				if _, ok := methods[kind][Method(m)]; !ok {
					return ruleErr("REPORT_PARAM_INVALID", "روش نامعتبر است")
				}
				add("EXISTS (SELECT 1 FROM treasury_voucher_lines l WHERE l.voucher_id = v.id AND l.method = ?)", m)
			}
			id, err := uuidParam(v, "account_id")
			if err != nil {
				return err
			}
			if id != nil {
				add(`EXISTS (SELECT 1 FROM treasury_voucher_lines l LEFT JOIN treasury_cheques c ON c.id = l.cheque_id
				     WHERE l.voucher_id = v.id AND COALESCE(l.cash_account_id, c.cash_account_id) = ?)`, *id)
			}
			if b := strings.TrimSpace(v.Get("bank")); b != "" {
				add(`EXISTS (SELECT 1 FROM treasury_voucher_lines l JOIN cash_accounts a ON a.id = l.cash_account_id
				     WHERE l.voucher_id = v.id AND a.bank_name ILIKE ?)`, "%"+b+"%")
			}
			return nil
		}),
	}
}

// openCheques — چک‌های در جریان (دریافتی نزد صندوق/واگذارشده؛ صادره‌ی وصول‌نشده): مبنای سررسید
const openCheques = "((c.direction = 'received' AND c.status IN ('on_hand', 'deposited')) OR (c.direction = 'issued' AND c.status = 'issued'))"

func chequeListCols(today time.Time) []rcol {
	return []rcol{
		{"direction", "نوع چک", "c.direction", tText}, {"cheque_number", "شماره چک", "c.cheque_number", tText},
		{"sayad_id", "شناسه‌ی صیادی", "c.sayad_id", tText}, {"party_name", "طرف حساب", "p.name", tText},
		{"counterparty", "صادرکننده / گیرنده", "CASE WHEN c.direction = 'received' THEN c.drawer_name ELSE p.name END", tText},
		{"bank_name", "بانک", "COALESCE(c.bank_name, a.bank_name)", tText}, {"amount", "مبلغ", "c.amount", tNum},
		{"due_date", "سررسید", "c.due_date", tDate},
		{"days", "روز تا سررسید (منفی: گذشته)", "(c.due_date - DATE '" + today.Format("2006-01-02") + "')", tInt},
		{"status", "وضعیت", "c.status", tStatus}, {"location", "محل فعلی", chequeLocation, tText}, {"phone", "تلفن", "c.phone", tText},
		{"id", "", "c.id", tID}, {"party_id", "", "c.party_id", tID}, {"voucher_id", "", "c.origin_voucher_id", tID}}
}

var chequeSpec = listquery.Spec{Columns: map[string]listquery.Column{
	"due_date": {SQL: "c.due_date", Kind: listquery.Date}, "party_name": {SQL: "p.name", Kind: listquery.Text},
	"bank_name": {SQL: "COALESCE(c.bank_name, a.bank_name)", Kind: listquery.Text}, "amount": {SQL: "c.amount", Kind: listquery.Number},
	"status": {SQL: "c.status", Kind: listquery.Enum}, "cheque_number": {SQL: "c.cheque_number", Kind: listquery.Text},
	"direction": {SQL: "c.direction", Kind: listquery.Enum}},
	DefaultSort: "due_date", TieBreaker: "c.id"}

func directionExtra(v url.Values, add func(string, any)) error {
	switch d := v.Get("direction"); d {
	case "":
	case "received", "issued":
		add("c.direction = ?", d)
	default:
		return ruleErr("REPORT_PARAM_INVALID", "نوع چک نامعتبر است")
	}
	return nil
}

// dueChequesDef — سررسید: today | overdue | week | month | future | range (بازه با فیلتر due_date)
func dueChequesDef(today time.Time) *tabular {
	return &tabular{
		Title: "گزارش چک‌های سررسید", From: chequeJoins, Base: "c.tenant_id = $1 AND " + openCheques, Spec: chequeSpec, Cols: chequeListCols(today),
		Totals: []rtotal{{Key: "amount", SQL: "SUM(c.amount)"},
			{Key: "received_amount", SQL: "SUM(c.amount) FILTER (WHERE c.direction = 'received')"},
			{Key: "issued_amount", SQL: "SUM(c.amount) FILTER (WHERE c.direction = 'issued')"}},
		Extra: partyExtra(directionExtra, func(v url.Values, add func(string, any)) error {
			switch v.Get("preset") {
			case "", "range":
			case "today":
				add("c.due_date = ?", today)
			case "overdue":
				add("c.due_date < ?", today)
			case "week":
				add("c.due_date BETWEEN ? AND ?::date + 6", today)
			case "month":
				from, to := jalaliMonthBounds(today)
				add("c.due_date >= ?", from)
				add("c.due_date <= ?", to)
			case "future":
				add("c.due_date > ?", today)
			default:
				return ruleErr("REPORT_PARAM_INVALID", "بازه‌ی سررسید نامعتبر است")
			}
			return nil
		}),
	}
}

// chequeStatusDef — وضعیت جاری همه‌ی چک‌ها (همان وضعیت ماشین حالت چک؛ وضعیت موازی ساخته نمی‌شود)
func chequeStatusDef(today time.Time) *tabular {
	return &tabular{Title: "گزارش وضعیت چک‌ها", From: chequeJoins, Base: "c.tenant_id = $1", Spec: chequeSpec, Cols: chequeListCols(today),
		Totals: []rtotal{{Key: "amount", SQL: "SUM(c.amount)"}}, Extra: partyExtra(directionExtra)}
}

// ChequeStatusSummary — شمار و جمع چک‌ها به تفکیک جهت و وضعیت
type ChequeStatusSummary struct {
	Direction string          `json:"direction"`
	Status    string          `json:"status"`
	Count     int64           `json:"count"`
	Amount    decimal.Decimal `json:"amount"`
}

func (s *Reports) ChequeStatusSummary(ctx context.Context, tenantID uuid.UUID) ([]ChequeStatusSummary, error) {
	rows, err := s.db.Query(ctx, `SELECT direction, status, count(*), COALESCE(SUM(amount), 0) FROM treasury_cheques WHERE tenant_id = $1
	                              GROUP BY direction, status ORDER BY direction, status`, tenantID)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []ChequeStatusSummary{}
	for rows.Next() {
		var x ChequeStatusSummary
		if err := rows.Scan(&x.Direction, &x.Status, &x.Count, &x.Amount); err != nil {
			return nil, wrap(err)
		}
		out = append(out, x)
	}
	return out, wrap(rows.Err())
}

// tabularDefs — نام گزارش ← تعریف (امروز برای سررسید به وقت تهران)
func tabularDef(name string, today time.Time) *tabular {
	switch name {
	case "cheques-received":
		return receivedChequesDef()
	case "cheques-issued":
		return issuedChequesDef()
	case "transfers-in":
		return transfersInDef()
	case "receipts":
		return vouchersDef(Receipt)
	case "payments":
		return vouchersDef(Payment)
	case "cheques-due":
		return dueChequesDef(today)
	case "cheques-status":
		return chequeStatusDef(today)
	case "transfers":
		return transfersDef()
	case "cheques-bounced":
		return bouncedChequesDef()
	}
	return nil
}

// Tabular — اجرای گزارش جدولی به نام
func (s *Reports) Tabular(ctx context.Context, tenantID uuid.UUID, name string, v url.Values) (*Tabular, error) {
	def := tabularDef(name, tehranToday())
	if def == nil {
		return nil, notFound("گزارش یافت نشد")
	}
	return s.run(ctx, tenantID, def, v)
}

// ── گزارش‌های دفتر حسابداری ──

// Liquidity — وضعیت نقدینگی: مانده‌ی هر حساب نقدی تا پایان روز asOf از دفتر حسابداری
type LiquidityRow struct {
	ID        uuid.UUID       `json:"id"`
	Kind      AccountKind     `json:"kind"`
	Code      string          `json:"code"`
	Title     string          `json:"title"`
	BankName  string          `json:"bank_name"`
	Custodian string          `json:"custodian_name"`
	IsActive  bool            `json:"is_active"`
	Balance   decimal.Decimal `json:"balance"`
}

type Liquidity struct {
	AsOf   time.Time                       `json:"as_of"`
	Rows   []LiquidityRow                  `json:"rows"`
	Totals map[AccountKind]decimal.Decimal `json:"totals"`
	Total  decimal.Decimal                 `json:"total"`
}

func (s *Reports) Liquidity(ctx context.Context, tenantID uuid.UUID, asOf time.Time) (*Liquidity, error) {
	rows, err := s.db.Query(ctx, `SELECT c.id, c.kind, c.code, c.title, COALESCE(c.bank_name, ''), COALESCE(p.name, ''), c.is_active, c.accounting_detail_id
	                              FROM cash_accounts c LEFT JOIN parties p ON p.id = c.custodian_party_id WHERE c.tenant_id = $1 ORDER BY c.kind, c.code`, tenantID)
	if err != nil {
		return nil, wrap(err)
	}
	out := &Liquidity{AsOf: asOf, Rows: []LiquidityRow{}, Totals: map[AccountKind]decimal.Decimal{KindBank: {}, KindCash: {}, KindPetty: {}}}
	var details []uuid.UUID
	for rows.Next() {
		var r LiquidityRow
		var det uuid.UUID
		if err := rows.Scan(&r.ID, &r.Kind, &r.Code, &r.Title, &r.BankName, &r.Custodian, &r.IsActive, &det); err != nil {
			rows.Close()
			return nil, wrap(err)
		}
		out.Rows = append(out.Rows, r)
		details = append(details, det)
	}
	rows.Close()
	bal, err := s.ledger.BalancesAsOf(ctx, tenantID, details, &asOf)
	if err != nil {
		return nil, wrap(err)
	}
	for i := range out.Rows {
		b := bal[details[i]]
		out.Rows[i].Balance = b
		out.Totals[out.Rows[i].Kind] = out.Totals[out.Rows[i].Kind].Add(b)
		out.Total = out.Total.Add(b)
	}
	return out, nil
}

// TurnoverRow — ردیف گردش با «نوع عملیات» برای نمایش (از نوع سند خودکار یا منشأ سند)
type TurnoverReport struct {
	*detailactivity.Turnover
	Subject map[string]string `json:"subject"`
	From    time.Time         `json:"from"`
	To      time.Time         `json:"to"`
}

// OperationLabel — نوع عملیات ردیف گردش: عنوان سند خودکار (و «ابطال …» برای سند معکوس)، یا منشأ سند
func OperationLabel(r *detailactivity.TurnoverRow) string {
	switch {
	case r.Source == "reversal" && r.DocTypeTitle != "":
		return "ابطال " + r.DocTypeTitle
	case r.DocTypeTitle != "":
		return r.DocTypeTitle
	case r.Source == "opening":
		return "سند افتتاحیه"
	case r.Source == "closing":
		return "سند اختتامیه"
	case r.Source == "reversal":
		return "سند معکوس"
	case r.Source != "manual":
		// سند خودکار بی‌نوع سند (مثلاً از ماژول‌های قدیمی): «دستی» نیست
		if m := sourceModuleLabel[r.SourceModule]; m != "" {
			return "سند خودکار " + m
		}
		return "سند خودکار"
	}
	return "سند دستی"
}

var sourceModuleLabel = map[string]string{"STORE": "فروشگاه", "TREASURY": "خزانه‌داری", "INVENTORY": "انبار", "SALES": "فروش", "PAYROLL": "حقوق", "FA": "دارایی ثابت", "PRD": "تولید"}

func turnoverFilter(v url.Values) (detailactivity.TurnoverFilter, error) {
	var f detailactivity.TurnoverFilter
	from, err := dateParam(v, "from")
	if err != nil {
		return f, err
	}
	to, err := dateParam(v, "to")
	if err != nil {
		return f, err
	}
	if from == nil || to == nil {
		return f, ruleErr("REPORT_RANGE_REQUIRED", "بازه‌ی تاریخ گزارش را وارد کنید")
	}
	f.From, f.To = *from, *to
	f.DocumentTypeCode, f.SourceModule, f.Reference, f.Side = v.Get("document_type"), v.Get("source_module"), v.Get("reference"), v.Get("side")
	if n := strings.TrimSpace(v.Get("document_number")); n != "" {
		x, err := strconv.Atoi(n)
		if err != nil {
			return f, ruleErr("REPORT_PARAM_INVALID", "شماره‌ی سند نامعتبر است")
		}
		f.DocumentNumber = &x
	}
	for key, dst := range map[string]**decimal.Decimal{"min_amount": &f.MinAmount, "max_amount": &f.MaxAmount} {
		if s := strings.TrimSpace(v.Get(key)); s != "" {
			x, err := decimal.NewFromString(s)
			if err != nil {
				return f, ruleErr("REPORT_PARAM_INVALID", "مبلغ نامعتبر است")
			}
			*dst = &x
		}
	}
	if v.Get("export") != "1" {
		f.Page, _ = strconv.Atoi(v.Get("page"))
		f.PageSize, _ = strconv.Atoi(v.Get("page_size"))
		if f.PageSize <= 0 || f.PageSize > 500 {
			f.PageSize = 50
		}
	}
	return f, nil
}

// CashAccountTurnover — گردش یک حساب نقدی (مانده‌ی اول دوره، گردش، مانده‌ی جاری، مانده‌ی پایان) از دفتر
func (s *Reports) CashAccountTurnover(ctx context.Context, tenantID, accountID uuid.UUID, v url.Values) (*TurnoverReport, error) {
	var det uuid.UUID
	var kind AccountKind
	var code, title string
	err := s.db.QueryRow(ctx, `SELECT accounting_detail_id, kind, code, title FROM cash_accounts WHERE id = $1 AND tenant_id = $2`, accountID, tenantID).
		Scan(&det, &kind, &code, &title)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("حساب نقدی یافت نشد")
	}
	if err != nil {
		return nil, wrap(err)
	}
	f, err := turnoverFilter(v)
	if err != nil {
		return nil, err
	}
	t, err := s.ledger.Turnover(ctx, tenantID, det, f)
	if err != nil {
		return nil, err
	}
	return &TurnoverReport{Turnover: t, From: f.From, To: f.To,
		Subject: map[string]string{"code": code, "title": title, "kind": string(kind), "kind_label": kindLabel[kind]}}, nil
}

// PartyTurnover — «گزارش گردش حساب شخص»: گردش تفصیلی طرف حساب در دفتر حسابداری، فارغ از ماژول ایجادکننده
func (s *Reports) PartyTurnover(ctx context.Context, tenantID, partyID uuid.UUID, v url.Values) (*TurnoverReport, error) {
	var det uuid.UUID
	var code, name, ptype string
	err := s.db.QueryRow(ctx, `SELECT accounting_detail_id, code, name, party_type FROM parties WHERE id = $1 AND tenant_id = $2`, partyID, tenantID).
		Scan(&det, &code, &name, &ptype)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("طرف حساب یافت نشد")
	}
	if err != nil {
		return nil, wrap(err)
	}
	f, err := turnoverFilter(v)
	if err != nil {
		return nil, err
	}
	t, err := s.ledger.Turnover(ctx, tenantID, det, f)
	if err != nil {
		return nil, err
	}
	return &TurnoverReport{Turnover: t, From: f.From, To: f.To,
		Subject: map[string]string{"code": code, "name": name, "party_type": ptype, "party_type_label": partyTypeLabel[ptype]}}, nil
}

var partyTypeLabel = map[string]string{"buyer_seller": "خریدار / فروشنده", "marketer": "بازاریاب", "employee": "کارکن"}

// normNum — نمایش یکسان عدد (بدون صفرهای اعشار اضافه)
func normNum(s string) string {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return s
	}
	return d.String()
}

func transfersDef() *tabular {
	kind := func(alias string) string {
		return "CASE " + alias + ".kind WHEN 'bank' THEN 'حساب بانکی' WHEN 'cash' THEN 'صندوق' ELSE 'تنخواه' END"
	}
	return &tabular{
		Title: "صورت انتقال وجه داخلی",
		From: `treasury_transfers t JOIN cash_accounts s ON s.id = t.source_account_id JOIN cash_accounts d ON d.id = t.dest_account_id
			LEFT JOIN users u ON u.id = t.created_by`,
		Base: "t.tenant_id = $1",
		Spec: listquery.Spec{Columns: map[string]listquery.Column{
			"transfer_date": {SQL: "t.transfer_date", Kind: listquery.Date}, "transfer_number": {SQL: "t.transfer_number", Kind: listquery.Number},
			"source_kind": {SQL: "s.kind", Kind: listquery.Enum}, "dest_kind": {SQL: "d.kind", Kind: listquery.Enum},
			"amount": {SQL: "t.amount", Kind: listquery.Number}, "reference": {SQL: "t.reference", Kind: listquery.Text},
			"user_name": {SQL: "u.full_name", Kind: listquery.Text}, "status": {SQL: "t.status", Kind: listquery.Enum}},
			DefaultSort: "transfer_date", TieBreaker: "t.id"},
		Cols: []rcol{
			{"transfer_date", "تاریخ", "t.transfer_date", tDate}, {"transfer_number", "شماره انتقال", "t.transfer_number", tInt},
			{"source_kind", "نوع حساب مبدأ", kind("s"), tText}, {"source_title", "حساب مبدأ", "s.title", tText},
			{"dest_kind", "نوع حساب مقصد", kind("d"), tText}, {"dest_title", "حساب مقصد", "d.title", tText},
			{"amount", "مبلغ", "t.amount", tNum}, {"fee", "کارمزد", "t.fee", tNum}, {"reference", "شماره پیگیری", "t.reference", tText},
			{"description", "توضیحات", "t.description", tText}, {"user_name", "کاربر ثبت‌کننده", "u.full_name", tText},
			{"status", "وضعیت", "t.status", tStatus}, {"id", "", "t.id", tID}},
		Totals: []rtotal{{Key: "amount", SQL: "SUM(t.amount) FILTER (WHERE t.status = 'posted')"}, {Key: "fee", SQL: "SUM(t.fee) FILTER (WHERE t.status = 'posted')"}},
		Extra: func(v url.Values, add func(string, any)) error {
			for key, col := range map[string]string{"source_account_id": "t.source_account_id", "dest_account_id": "t.dest_account_id"} {
				id, err := uuidParam(v, key)
				if err != nil {
					return err
				}
				if id != nil {
					add(col+" = ?", *id)
				}
			}
			return nil
		},
	}
}

// bouncedChequesDef — چک‌هایی که برگشت خورده‌اند (آخرین برگشتِ برگشت‌نخورده از تاریخچه)، دریافتی و صادره
func bouncedChequesDef() *tabular {
	return &tabular{
		Title: "گزارش چک‌های برگشتی",
		From: chequeJoins + ` JOIN LATERAL (SELECT e.event_date, e.reason, e.description FROM treasury_cheque_events e
			WHERE e.cheque_id = c.id AND e.to_status = 'bounced'
			  AND NOT EXISTS (SELECT 1 FROM treasury_cheque_events r WHERE r.cheque_id = c.id AND r.event = 'reverted' AND r.from_status = 'bounced' AND r.created_at > e.created_at)
			ORDER BY e.created_at DESC LIMIT 1) b ON TRUE`,
		Base: "c.tenant_id = $1",
		Spec: listquery.Spec{Columns: map[string]listquery.Column{
			"bounce_date": {SQL: "b.event_date", Kind: listquery.Date}, "direction": {SQL: "c.direction", Kind: listquery.Enum},
			"party_name": {SQL: "p.name", Kind: listquery.Text}, "bank_name": {SQL: "COALESCE(c.bank_name, a.bank_name)", Kind: listquery.Text},
			"amount": {SQL: "c.amount", Kind: listquery.Number}, "due_date": {SQL: "c.due_date", Kind: listquery.Date}},
			DefaultSort: "bounce_date", TieBreaker: "c.id"},
		Cols: []rcol{
			{"direction", "نوع چک", "c.direction", tText}, {"cheque_number", "شماره", "c.cheque_number", tText}, {"party_name", "طرف حساب", "p.name", tText},
			{"bank_name", "بانک", "COALESCE(c.bank_name, a.bank_name)", tText}, {"amount", "مبلغ", "c.amount", tNum}, {"due_date", "سررسید", "c.due_date", tDate},
			{"bounce_date", "تاریخ برگشت", "b.event_date", tDate}, {"reason", "علت برگشت", "b.reason", tText}, {"status", "وضعیت فعلی", "c.status", tStatus},
			{"description", "توضیحات", "COALESCE(b.description, c.description)", tText}, {"id", "", "c.id", tID}, {"party_id", "", "c.party_id", tID}},
		Totals: []rtotal{{Key: "amount", SQL: "SUM(c.amount)"}},
		Extra:  partyExtra(directionExtra),
	}
}
