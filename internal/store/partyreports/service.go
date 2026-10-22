// Package partyreports — گزارش‌های طرف حساب (فقط خواندنی).
//
// مالی (بدهکار، بستانکار، بی‌حساب، گردش، صورت‌حساب، آخرین معامله): از دفتر حسابداری و تفصیلی هر شخص
// (accounting_detail_id) — Store هیچ مانده‌ای حساب یا نگهداری نمی‌کند. قاعده‌ی سندهای زنده همان مانده‌ی فرم‌هاست
// (detailactivity.LiveEntries) و مانده = بدهکار − بستانکار، طبق Convention حسابداری.
// تحلیل مشتری (عملکرد و رده‌بندی): از فاکتور و برگشت فروش، با همان تعریف مبلغ گزارش‌های فروشگاه (بدون مالیات).
package partyreports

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
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

type Service struct {
	db     *pgxpool.Pool
	ledger *detailactivity.Reader
}

type AgingRow struct {
	InvoiceID   uuid.UUID       `json:"invoice_id"`
	Number      int64           `json:"invoice_number"`
	InvoiceDate time.Time       `json:"invoice_date"`
	DueDate     *time.Time      `json:"due_date"`
	PartyID     uuid.UUID       `json:"party_id"`
	PartyCode   string          `json:"party_code"`
	PartyName   string          `json:"party_name"`
	Final       decimal.Decimal `json:"final_amount"`
	Returned    decimal.Decimal `json:"returned_amount"`
	Allocated   decimal.Decimal `json:"allocated_amount"`
	Outstanding decimal.Decimal `json:"outstanding_amount"`
	DaysOverdue *int            `json:"days_overdue"`
	Bucket      string          `json:"bucket"`
}

type AgingTotals struct {
	Count         int             `json:"count"`
	Outstanding   decimal.Decimal `json:"outstanding_amount"`
	NoDue         decimal.Decimal `json:"no_due"`
	Future        decimal.Decimal `json:"future"`
	DueToday      decimal.Decimal `json:"due_today"`
	Overdue1To30  decimal.Decimal `json:"overdue_1_30"`
	Overdue31To60 decimal.Decimal `json:"overdue_31_60"`
	Overdue61To90 decimal.Decimal `json:"overdue_61_90"`
	OverdueOver90 decimal.Decimal `json:"overdue_over_90"`
}

// Aging uses the invoice due date and the same return/allocation rules as invoice settlement.
// Invoices without a due date are kept in a separate bucket instead of receiving an invented date.
func (s *Service) Aging(ctx context.Context, tenantID uuid.UUID, direction string) ([]AgingRow, AgingTotals, error) {
	invoice, returns, allocation := "sale_invoices", "sale_returns", "sale_invoice_id"
	if direction == "payable" {
		invoice, returns, allocation = "purchase_invoices", "purchase_returns", "purchase_invoice_id"
	} else if direction != "receivable" {
		return nil, AgingTotals{}, bad("REPORT_INVALID", "نوع گزارش سررسید نامعتبر است")
	}
	query := `SELECT i.id, i.invoice_number, i.invoice_date, i.due_date, p.id, p.code, p.name, i.final_amount,
		COALESCE((SELECT SUM(r.final_amount) FROM ` + returns + ` r WHERE r.tenant_id=i.tenant_id AND r.original_invoice_id=i.id),0),
		COALESCE((SELECT SUM(a.amount) FROM treasury_invoice_allocations a JOIN treasury_vouchers v ON v.id=a.voucher_id
		 WHERE a.tenant_id=i.tenant_id AND a.` + allocation + `=i.id AND v.status='posted'),0)
	 FROM ` + invoice + ` i JOIN parties p ON p.id=i.party_id WHERE i.tenant_id=$1 ORDER BY i.due_date NULLS LAST, i.invoice_date, i.invoice_number`
	rows, err := s.db.Query(ctx, query, tenantID)
	if err != nil {
		return nil, AgingTotals{}, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	today := today()
	out := []AgingRow{}
	totals := AgingTotals{}
	for rows.Next() {
		var r AgingRow
		if err := rows.Scan(&r.InvoiceID, &r.Number, &r.InvoiceDate, &r.DueDate, &r.PartyID, &r.PartyCode, &r.PartyName, &r.Final, &r.Returned, &r.Allocated); err != nil {
			return nil, totals, apperror.ErrInternal.Wrap(err)
		}
		r.Outstanding = r.Final.Sub(r.Returned).Sub(r.Allocated)
		if !r.Outstanding.IsPositive() {
			continue
		}
		totals.Count++
		totals.Outstanding = totals.Outstanding.Add(r.Outstanding)
		if r.DueDate == nil {
			r.Bucket = "no_due"
			totals.NoDue = totals.NoDue.Add(r.Outstanding)
		} else {
			days := int(today.Sub(*r.DueDate).Hours() / 24)
			r.DaysOverdue = &days
			switch {
			case days < 0:
				r.Bucket = "future"
				totals.Future = totals.Future.Add(r.Outstanding)
			case days == 0:
				r.Bucket = "due_today"
				totals.DueToday = totals.DueToday.Add(r.Outstanding)
			case days <= 30:
				r.Bucket = "overdue_1_30"
				totals.Overdue1To30 = totals.Overdue1To30.Add(r.Outstanding)
			case days <= 60:
				r.Bucket = "overdue_31_60"
				totals.Overdue31To60 = totals.Overdue31To60.Add(r.Outstanding)
			case days <= 90:
				r.Bucket = "overdue_61_90"
				totals.Overdue61To90 = totals.Overdue61To90.Add(r.Outstanding)
			default:
				r.Bucket = "overdue_over_90"
				totals.OverdueOver90 = totals.OverdueOver90.Add(r.Outstanding)
			}
		}
		out = append(out, r)
	}
	return out, totals, rows.Err()
}

func New(db *pgxpool.Pool, ledger *detailactivity.Reader) *Service {
	return &Service{db: db, ledger: ledger}
}

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

// PartyTypeLabel — نوع طرف حساب
var PartyTypeLabel = map[string]string{"buyer_seller": "خریدار / فروشنده", "marketer": "بازاریاب", "employee": "کارکن"}

func dateParam(v url.Values, key string) (*time.Time, error) {
	s := strings.TrimSpace(v.Get(key))
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil, bad("REPORT_DATE_INVALID", "تاریخ نامعتبر است")
	}
	return &t, nil
}

func uuidParam(v url.Values, key string) (*uuid.UUID, error) {
	s := strings.TrimSpace(v.Get(key))
	if s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, bad("REPORT_PARAM_INVALID", "پارامتر نامعتبر است")
	}
	return &id, nil
}

// today — امروز به وقت تهران
func today() time.Time {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		loc = time.FixedZone("IRST", 3*3600+1800)
	}
	n := time.Now().In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// ═══ مانده‌ی اشخاص: بدهکار / بستانکار / بی‌حساب ═══

type BalanceRow struct {
	PartyID uuid.UUID       `json:"party_id"`
	Code    string          `json:"code"`
	Name    string          `json:"name"`
	Type    string          `json:"party_type"`
	Active  bool            `json:"is_active"`
	Debit   decimal.Decimal `json:"debit"`
	Credit  decimal.Decimal `json:"credit"`
	Balance decimal.Decimal `json:"balance"` // بدهکار مثبت، بستانکار منفی
}

type BalanceTotals struct {
	Count   int64           `json:"count"`
	Debit   decimal.Decimal `json:"debit"`
	Credit  decimal.Decimal `json:"credit"`
	Balance decimal.Decimal `json:"balance"`
}

var BalanceSpec = listquery.Spec{Columns: map[string]listquery.Column{
	"code": {SQL: "x.code", Kind: listquery.Text}, "name": {SQL: "x.name", Kind: listquery.Text},
	"party_type": {SQL: "x.party_type", Kind: listquery.Enum},
	"debit":      {SQL: "x.debit", Kind: listquery.Number}, "credit": {SQL: "x.credit", Kind: listquery.Number},
	"balance": {SQL: "x.balance", Kind: listquery.Number}, "abs_balance": {SQL: "abs(x.balance)", Kind: listquery.Number},
}, DefaultSort: "abs_balance", TieBreaker: "x.party_id"}

// Balances — نوع: debtors | creditors | zero. مانده تا پایان روز as_of (پیش‌فرض امروز) از دفتر؛ «بی‌حساب» یعنی مانده‌ی
// دقیقاً صفر (مقایسه‌ی numeric پایگاه داده، نه اعشار شناور) — شخص بی‌گردش فقط با include_idle=1.
func (s *Service) Balances(ctx context.Context, tenantID uuid.UUID, nature string, v url.Values) ([]BalanceRow, *BalanceTotals, *listquery.Query, error) {
	cond := map[string]string{"debtors": "x.balance > 0", "creditors": "x.balance < 0", "zero": "x.balance = 0"}[nature]
	if cond == "" {
		return nil, nil, nil, bad("REPORT_INVALID", "گزارش نامعتبر است")
	}
	if nature == "zero" && v.Get("include_idle") != "1" {
		cond += " AND x.has_tx"
	}
	q, err := listquery.Parse(v, BalanceSpec)
	if err != nil {
		return nil, nil, nil, err
	}
	asOf := today()
	if d, err := dateParam(v, "as_of"); err != nil {
		return nil, nil, nil, err
	} else if d != nil {
		asOf = *d
	}
	conds, args := q.Where(3)
	args = append([]any{tenantID, asOf}, args...)
	where := " WHERE " + cond
	for _, c := range conds {
		where += " AND " + c
	}
	if id, err := uuidParam(v, "party_id"); err != nil {
		return nil, nil, nil, err
	} else if id != nil {
		args = append(args, *id)
		where += fmt.Sprintf(" AND x.party_id = $%d", len(args))
	}
	base := `
		WITH agg AS (
		  SELECT t.tafsili_id, SUM(l.debit) AS d, SUM(l.credit) AS c
		    FROM journal_line_tafsilis t JOIN journal_lines l ON l.id = t.line_id JOIN journal_entries j ON j.id = l.entry_id
		    JOIN parties pp ON pp.accounting_detail_id = t.tafsili_id AND pp.tenant_id = $1
		   WHERE j.tenant_id = $1 AND ` + detailactivity.LiveEntries + ` AND j.entry_date <= $2
		   GROUP BY t.tafsili_id)
		SELECT %s FROM (
		  SELECT p.id AS party_id, p.code, p.name, p.party_type, p.is_active, COALESCE(a.d, 0) AS debit, COALESCE(a.c, 0) AS credit,
		         COALESCE(a.d, 0) - COALESCE(a.c, 0) AS balance, a.tafsili_id IS NOT NULL AS has_tx
		    FROM parties p LEFT JOIN agg a ON a.tafsili_id = p.accounting_detail_id WHERE p.tenant_id = $1) x`
	tot := &BalanceTotals{}
	if err := s.db.QueryRow(ctx, fmt.Sprintf(base, "count(*), COALESCE(SUM(x.debit), 0), COALESCE(SUM(x.credit), 0), COALESCE(SUM(x.balance), 0)")+where, args...).
		Scan(&tot.Count, &tot.Debit, &tot.Credit, &tot.Balance); err != nil {
		return nil, nil, nil, apperror.ErrInternal.Wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := s.db.Query(ctx, fmt.Sprintf(base, "x.party_id, x.code, x.name, x.party_type, x.is_active, x.debit, x.credit, x.balance")+where+q.OrderBy()+limit, append(args, largs...)...)
	if err != nil {
		return nil, nil, nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []BalanceRow{}
	for rows.Next() {
		var r BalanceRow
		if err := rows.Scan(&r.PartyID, &r.Code, &r.Name, &r.Type, &r.Active, &r.Debit, &r.Credit, &r.Balance); err != nil {
			return nil, nil, nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, r)
	}
	return out, tot, q, rows.Err()
}

// ═══ گردش حساب شخص و صورت‌حساب (داده‌ی مشترک؛ نمایش جدا) ═══

type PartyInfo struct {
	ID       uuid.UUID `json:"id"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Type     string    `json:"party_type"`
	Mobile   string    `json:"mobile"`
	Address  string    `json:"address"`
	detailID uuid.UUID
}

func (s *Service) party(ctx context.Context, tenantID, id uuid.UUID) (*PartyInfo, error) {
	p := &PartyInfo{ID: id}
	err := s.db.QueryRow(ctx, `SELECT code, name, party_type, COALESCE(mobile, ''), COALESCE(address, ''), accounting_detail_id FROM parties WHERE id = $1 AND tenant_id = $2`, id, tenantID).
		Scan(&p.Code, &p.Name, &p.Type, &p.Mobile, &p.Address, &p.detailID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("PARTY_NOT_FOUND", "طرف حساب یافت نشد", 404)
	}
	return p, err
}

// LedgerFilter — پارامترهای گردش از درخواست (بازه الزامی؛ export=1 ← همه‌ی ردیف‌ها)
func LedgerFilter(v url.Values) (detailactivity.TurnoverFilter, error) {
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
		return f, bad("REPORT_RANGE_REQUIRED", "بازه‌ی تاریخ گزارش را وارد کنید")
	}
	f.From, f.To = *from, *to
	f.SourceModule, f.DocumentTypeCode, f.Reference, f.Side = v.Get("source_module"), v.Get("document_type"), v.Get("reference"), v.Get("side")
	if n := strings.TrimSpace(v.Get("document_number")); n != "" {
		x, err := strconv.Atoi(n)
		if err != nil {
			return f, bad("REPORT_PARAM_INVALID", "شماره‌ی سند نامعتبر است")
		}
		f.DocumentNumber = &x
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

type Ledger struct {
	Party *PartyInfo `json:"party"`
	From  time.Time  `json:"from"`
	To    time.Time  `json:"to"`
	*detailactivity.Turnover
}

// PartyLedger — گردش تفصیلی شخص در دفتر حسابداری (همه‌ی ماژول‌ها و اسناد دستی)؛ صورت‌حساب همین داده است
func (s *Service) PartyLedger(ctx context.Context, tenantID, partyID uuid.UUID, f detailactivity.TurnoverFilter) (*Ledger, error) {
	p, err := s.party(ctx, tenantID, partyID)
	if err != nil {
		return nil, err
	}
	t, err := s.ledger.Turnover(ctx, tenantID, p.detailID, f)
	if err != nil {
		return nil, err
	}
	return &Ledger{Party: p, From: f.From, To: f.To, Turnover: t}, nil
}

// ═══ تحلیل مشتری: عملکرد و رده‌بندی (یک Query مشترک) ═══

type CustomerRow struct {
	Rank         int64            `json:"rank"`
	PartyID      uuid.UUID        `json:"party_id"`
	Code         string           `json:"code"`
	Name         string           `json:"name"`
	InvoiceCount int64            `json:"invoice_count"`
	PurchaseDays int64            `json:"purchase_days"` // تعداد روزهای خرید
	Sales        decimal.Decimal  `json:"sales"`         // فروش (بدون مالیات) پیش از برگشت
	ReturnCount  int64            `json:"return_count"`
	Returns      decimal.Decimal  `json:"returns"`
	NetSales     decimal.Decimal  `json:"net_sales"`
	AvgInvoice   *decimal.Decimal `json:"avg_invoice"` // فروش خالص ÷ تعداد فاکتور
	GrossProfit  decimal.Decimal  `json:"gross_profit"`
	Margin       *decimal.Decimal `json:"margin"` // درصد سود ناخالص از فروش خالص
	LastPurchase *time.Time       `json:"last_purchase"`
}

type CustomerTotals struct {
	Count        int64           `json:"count"`
	InvoiceCount int64           `json:"invoice_count"`
	Sales        decimal.Decimal `json:"sales"`
	Returns      decimal.Decimal `json:"returns"`
	NetSales     decimal.Decimal `json:"net_sales"`
	GrossProfit  decimal.Decimal `json:"gross_profit"`
}

var CustomerSpec = listquery.Spec{Columns: map[string]listquery.Column{
	"code": {SQL: "x.code", Kind: listquery.Text}, "name": {SQL: "x.name", Kind: listquery.Text},
	"invoice_count": {SQL: "x.invoice_count", Kind: listquery.Number}, "purchase_days": {SQL: "x.purchase_days", Kind: listquery.Number},
	"sales": {SQL: "x.sales", Kind: listquery.Number}, "returns": {SQL: "x.returns", Kind: listquery.Number},
	"net_sales": {SQL: "x.net_sales", Kind: listquery.Number}, "avg_invoice": {SQL: "x.avg_invoice", Kind: listquery.Number},
	"gross_profit": {SQL: "x.gross_profit", Kind: listquery.Number}, "margin": {SQL: "x.margin", Kind: listquery.Number},
	"last_purchase": {SQL: "x.last_purchase", Kind: listquery.Date},
}, DefaultSort: "net_sales", TieBreaker: "x.party_id"}

// Customers — عملکرد مشتریان (خریدار/فروشنده‌های دارای فروش یا برگشت در بازه). رتبه همیشه بر اساس همان مرتب‌سازی
// انتخابی و روی کل نتیجه‌ی فیلترشده (پیش از صفحه‌بندی) است؛ رده‌بندی همین داده با ستون رتبه است.
// فاکتور و برگشت حذف‌شده ردیفی ندارند (حذف واقعی همراه سند)، پس همه‌ی ردیف‌ها معتبرند.
func (s *Service) Customers(ctx context.Context, tenantID uuid.UUID, v url.Values) ([]CustomerRow, *CustomerTotals, *listquery.Query, error) {
	from, err := dateParam(v, "from")
	if err != nil {
		return nil, nil, nil, err
	}
	to, err := dateParam(v, "to")
	if err != nil {
		return nil, nil, nil, err
	}
	if from == nil || to == nil {
		return nil, nil, nil, bad("REPORT_RANGE_REQUIRED", "بازه‌ی تاریخ گزارش را وارد کنید")
	}
	q, err := listquery.Parse(v, CustomerSpec)
	if err != nil {
		return nil, nil, nil, err
	}
	conds, args := q.Where(4)
	args = append([]any{tenantID, *from, *to}, args...)
	where := " WHERE TRUE"
	for _, c := range conds {
		where += " AND " + c
	}
	if id, err := uuidParam(v, "party_id"); err != nil {
		return nil, nil, nil, err
	} else if id != nil {
		args = append(args, *id)
		where += fmt.Sprintf(" AND x.party_id = $%d", len(args))
	}
	base := `
		WITH s AS (SELECT party_id, count(*) AS n, count(DISTINCT invoice_date) AS days, SUM(final_amount - vat_total) AS amt, SUM(cost_total) AS cost, MAX(invoice_date) AS last
		             FROM sale_invoices WHERE tenant_id = $1 AND invoice_date BETWEEN $2 AND $3 GROUP BY party_id),
		     r AS (SELECT party_id, count(*) AS n, SUM(final_amount - vat_total) AS amt, SUM(cost_total) AS cost
		             FROM sale_returns WHERE tenant_id = $1 AND return_date BETWEEN $2 AND $3 GROUP BY party_id)
		SELECT %s FROM (
		  SELECT p.id AS party_id, p.code, p.name, COALESCE(s.n, 0) AS invoice_count, COALESCE(s.days, 0) AS purchase_days,
		         COALESCE(s.amt, 0) AS sales, COALESCE(r.n, 0) AS return_count, COALESCE(r.amt, 0) AS returns,
		         COALESCE(s.amt, 0) - COALESCE(r.amt, 0) AS net_sales,
		         CASE WHEN COALESCE(s.n, 0) > 0 THEN round((COALESCE(s.amt, 0) - COALESCE(r.amt, 0)) / s.n, 0) END AS avg_invoice,
		         (COALESCE(s.amt, 0) - COALESCE(r.amt, 0)) - (COALESCE(s.cost, 0) - COALESCE(r.cost, 0)) AS gross_profit,
		         CASE WHEN COALESCE(s.amt, 0) - COALESCE(r.amt, 0) <> 0 THEN round(100 * ((COALESCE(s.amt, 0) - COALESCE(r.amt, 0)) - (COALESCE(s.cost, 0) - COALESCE(r.cost, 0)))
		                                                                        / (COALESCE(s.amt, 0) - COALESCE(r.amt, 0)), 2) END AS margin,
		         s.last AS last_purchase
		    FROM parties p LEFT JOIN s ON s.party_id = p.id LEFT JOIN r ON r.party_id = p.id
		   WHERE p.tenant_id = $1 AND p.party_type = 'buyer_seller' AND (s.party_id IS NOT NULL OR r.party_id IS NOT NULL)) x`
	tot := &CustomerTotals{}
	if err := s.db.QueryRow(ctx, fmt.Sprintf(base, "count(*), COALESCE(SUM(x.invoice_count), 0), COALESCE(SUM(x.sales), 0), COALESCE(SUM(x.returns), 0), COALESCE(SUM(x.net_sales), 0), COALESCE(SUM(x.gross_profit), 0)")+where, args...).
		Scan(&tot.Count, &tot.InvoiceCount, &tot.Sales, &tot.Returns, &tot.NetSales, &tot.GrossProfit); err != nil {
		return nil, nil, nil, apperror.ErrInternal.Wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	order := q.OrderBy()
	sel := "ROW_NUMBER() OVER (" + order + "), x.party_id, x.code, x.name, x.invoice_count, x.purchase_days, x.sales, x.return_count, x.returns, x.net_sales, x.avg_invoice, x.gross_profit, x.margin, x.last_purchase"
	rows, err := s.db.Query(ctx, fmt.Sprintf(base, sel)+where+order+limit, append(args, largs...)...)
	if err != nil {
		return nil, nil, nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []CustomerRow{}
	for rows.Next() {
		var r CustomerRow
		if err := rows.Scan(&r.Rank, &r.PartyID, &r.Code, &r.Name, &r.InvoiceCount, &r.PurchaseDays, &r.Sales, &r.ReturnCount, &r.Returns, &r.NetSales,
			&r.AvgInvoice, &r.GrossProfit, &r.Margin, &r.LastPurchase); err != nil {
			return nil, nil, nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, r)
	}
	return out, tot, q, rows.Err()
}

// ═══ آخرین معامله ═══

type LastRow struct {
	PartyID uuid.UUID        `json:"party_id"`
	Code    string           `json:"code"`
	Name    string           `json:"name"`
	Type    string           `json:"party_type"`
	Date    *time.Time       `json:"last_date"`
	Kind    string           `json:"last_kind"` // عنوان نوع سند
	Module  string           `json:"source_module"`
	DocType string           `json:"source_document_type"`
	DocID   string           `json:"source_document_id"`
	Number  string           `json:"document_number"`
	EntryID *uuid.UUID       `json:"entry_id"`
	Amount  *decimal.Decimal `json:"amount"`
}

var LastSpec = listquery.Spec{Columns: map[string]listquery.Column{
	"code": {SQL: "x.code", Kind: listquery.Text}, "name": {SQL: "x.name", Kind: listquery.Text},
	"party_type": {SQL: "x.party_type", Kind: listquery.Enum}, "last_date": {SQL: "x.last_date", Kind: listquery.Date},
	"amount": {SQL: "x.amount", Kind: listquery.Number},
}, DefaultSort: "last_date", TieBreaker: "x.party_id"}

// معاملات معتبر: فقط اسناد تجاری با شخص (فروش، خرید، برگشت‌ها، دریافت، پرداخت) از ارجاع منبع سند حسابداری.
// سند افتتاحیه، اختتامیه، دستی و سند ابطال‌شده (باطل یا دارای سند معکوس) آخرین معامله حساب نمی‌شوند.
const tradeDocs = `((j.source_module = 'STORE' AND j.source_document_type IN ('SALE_INVOICE', 'PURCHASE_INVOICE', 'SALE_RETURN', 'PURCHASE_RETURN'))
	OR (j.source_module = 'TREASURY' AND j.source_document_type IN ('RECEIPT', 'PAYMENT')))
	AND NOT EXISTS (SELECT 1 FROM journal_entries rv WHERE rv.source_ref = j.id AND rv.source = 'reversal' AND rv.deleted_at IS NULL AND rv.status <> 'voided')`

// LastTransactions — آخرین معامله‌ی معتبر هر شخص؛ last_date فیلتر «پیش از / پس از»؛ include_none=1 ← اشخاص بی‌معامله هم
func (s *Service) LastTransactions(ctx context.Context, tenantID uuid.UUID, v url.Values) ([]LastRow, int64, *listquery.Query, error) {
	q, err := listquery.Parse(v, LastSpec)
	if err != nil {
		return nil, 0, nil, err
	}
	conds, args := q.Where(2)
	args = append([]any{tenantID}, args...)
	where := " WHERE TRUE"
	if v.Get("include_none") != "1" {
		where += " AND x.last_date IS NOT NULL"
	}
	for _, c := range conds {
		where += " AND " + c
	}
	base := `
		WITH per AS (
		  SELECT t.tafsili_id, j.id AS entry_id, j.entry_date, j.created_at, j.source_module, j.source_document_type, COALESCE(j.source_document_id, '') AS doc_id,
		         COALESCE(j.source_document_number, '') AS doc_no, COALESCE(d.title, '') AS title, GREATEST(SUM(l.debit), SUM(l.credit)) AS amount
		    FROM journal_line_tafsilis t JOIN journal_lines l ON l.id = t.line_id JOIN journal_entries j ON j.id = l.entry_id
		    JOIN parties pp ON pp.accounting_detail_id = t.tafsili_id AND pp.tenant_id = $1
		    LEFT JOIN posting_document_types d ON d.id = j.posting_document_type_id
		   WHERE j.tenant_id = $1 AND ` + detailactivity.LiveEntries + ` AND ` + tradeDocs + `
		   GROUP BY t.tafsili_id, j.id, d.title),
		     last AS (SELECT DISTINCT ON (tafsili_id) * FROM per ORDER BY tafsili_id, entry_date DESC, created_at DESC)
		SELECT %s FROM (
		  SELECT p.id AS party_id, p.code, p.name, p.party_type, l.entry_date AS last_date, l.title, l.source_module, l.source_document_type,
		         l.doc_id, l.doc_no, l.entry_id, l.amount
		    FROM parties p LEFT JOIN last l ON l.tafsili_id = p.accounting_detail_id WHERE p.tenant_id = $1) x`
	var total int64
	if err := s.db.QueryRow(ctx, fmt.Sprintf(base, "count(*)")+where, args...).Scan(&total); err != nil {
		return nil, 0, nil, apperror.ErrInternal.Wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := s.db.Query(ctx, fmt.Sprintf(base, `x.party_id, x.code, x.name, x.party_type, x.last_date, COALESCE(x.title, ''), COALESCE(x.source_module, ''),
		COALESCE(x.source_document_type, ''), COALESCE(x.doc_id, ''), COALESCE(x.doc_no, ''), x.entry_id, x.amount`)+where+q.OrderBy()+limit, append(args, largs...)...)
	if err != nil {
		return nil, 0, nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []LastRow{}
	for rows.Next() {
		var r LastRow
		if err := rows.Scan(&r.PartyID, &r.Code, &r.Name, &r.Type, &r.Date, &r.Kind, &r.Module, &r.DocType, &r.DocID, &r.Number, &r.EntryID, &r.Amount); err != nil {
			return nil, 0, nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, r)
	}
	return out, total, q, rows.Err()
}
