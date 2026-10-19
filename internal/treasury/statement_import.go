package treasury

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	x "github.com/saas-accounting/backend/internal/shared/excelimport"
	"github.com/shopspring/decimal"
)

// ParsedLine — یک تراکنش صورتحساب خوانده‌شده از فایل
type ParsedLine struct {
	Date        time.Time
	Direction   string // in | out
	Amount      decimal.Decimal
	Description string
	Reference   string
	BankTxnID   string
	Balance     *decimal.Decimal
}

// StatementAdapter — خواندن فایل صورتحساب یک قالب. قالب هر بانک خاص آداپتور جدا می‌گیرد و در هسته hard-code نمی‌شود.
type StatementAdapter interface {
	Key() string
	Title() string
	Parse(filename string, r io.Reader) ([]ParsedLine, error)
}

var adapters = map[string]StatementAdapter{}

// RegisterAdapter — افزودن آداپتور تازه (مثلاً قالب یک بانک)
func RegisterAdapter(a StatementAdapter) { adapters[a.Key()] = a }

// Adapters — فهرست آداپتورها برای انتخاب در رابط
func Adapters() []map[string]string {
	out := []map[string]string{}
	for _, a := range adapters {
		out = append(out, map[string]string{"key": a.Key(), "title": a.Title()})
	}
	return out
}

func init() { RegisterAdapter(genericAdapter{}) }

// genericAdapter — Excel (xlsx) یا CSV با سرستون‌های رایج صورتحساب بانک‌های ایرانی (نگاشت خودکار با مترادف‌ها)
type genericAdapter struct{}

func (genericAdapter) Key() string   { return "generic" }
func (genericAdapter) Title() string { return "عمومی (Excel یا CSV)" }

var statementSpec = x.Spec{Key: "bank_statement", Title: "صورتحساب بانک", Fields: []x.Field{
	{Key: "date", Title: "تاریخ", Required: true, Aliases: []string{"تاریخ تراکنش", "تاریخ عملیات", "date"}},
	{Key: "description", Title: "شرح", Aliases: []string{"شرح عملیات", "شرح تراکنش", "توضیحات", "description"}},
	{Key: "in", Title: "واریز", Aliases: []string{"بستانکار", "مبلغ واریز", "واریزی", "credit", "deposit"}},
	{Key: "out", Title: "برداشت", Aliases: []string{"بدهکار", "مبلغ برداشت", "برداشتی", "debit", "withdrawal"}},
	{Key: "amount", Title: "مبلغ", Aliases: []string{"amount"}, Help: "مثبت = واریز، منفی = برداشت (اگر ستون واریز/برداشت جدا نیست)"},
	{Key: "balance", Title: "مانده", Aliases: []string{"مانده حساب", "balance"}},
	{Key: "reference", Title: "شماره پیگیری", Aliases: []string{"پیگیری", "شماره مرجع", "شماره سند", "reference"}},
	{Key: "txn_id", Title: "شناسه تراکنش", Aliases: []string{"کد تراکنش", "شماره تراکنش", "transaction id"}},
}}

// readCSV — CSV به همان ساختار برگه‌ی excelimport (ردیف اول سرستون)
func readCSV(r io.Reader) ([]x.Sheet, error) {
	raw, err := io.ReadAll(io.LimitReader(r, 20<<20))
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	cr := csv.NewReader(bytes.NewReader(raw))
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("فایل CSV خوانده نشد: %w", err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("فایل خالی است")
	}
	sh := x.Sheet{Name: "CSV", Headers: rows[0]}
	for _, row := range rows[1:] {
		if strings.TrimSpace(strings.Join(row, "")) != "" {
			sh.Rows = append(sh.Rows, row)
		}
	}
	sh.Total = len(sh.Rows)
	return []x.Sheet{sh}, nil
}

func (genericAdapter) Parse(filename string, r io.Reader) ([]ParsedLine, error) {
	var sheets []x.Sheet
	var err error
	if strings.HasSuffix(strings.ToLower(filename), ".csv") {
		sheets, err = readCSV(r)
	} else {
		sheets, err = x.Read(r)
	}
	if err != nil {
		return nil, ruleErr("STATEMENT_FILE_INVALID", err.Error())
	}
	if len(sheets) == 0 {
		return nil, ruleErr("STATEMENT_FILE_EMPTY", "فایل برگه‌ای ندارد")
	}
	sh := &sheets[0]
	m := x.AutoMap(statementSpec, sh.Headers)
	if err := x.CheckMapping(statementSpec, m, sh.Headers); err != nil {
		return nil, ruleErr("STATEMENT_COLUMNS_INVALID", err.Error())
	}
	_, hasIn := m["in"]
	_, hasOut := m["out"]
	_, hasAmount := m["amount"]
	if !hasIn && !hasOut && !hasAmount {
		return nil, ruleErr("STATEMENT_COLUMNS_INVALID", "ستون مبلغ (یا واریز/برداشت) پیدا نشد")
	}
	var out []ParsedLine
	for _, row := range x.Rows(sh, m) {
		pre := fmt.Sprintf("ردیف %d: ", row.No)
		d, err := row.Date("date")
		if err != nil || d == nil {
			return nil, ruleErr("STATEMENT_ROW_INVALID", pre+"تاریخ نامعتبر است")
		}
		in, _, err1 := row.Decimal("in")
		outAmt, _, err2 := row.Decimal("out")
		amt, _, err3 := row.Decimal("amount")
		if err1 != nil || err2 != nil || err3 != nil {
			return nil, ruleErr("STATEMENT_ROW_INVALID", pre+"مبلغ نامعتبر است")
		}
		p := ParsedLine{Date: *d, Description: strings.TrimSpace(row.Str("description")), Reference: strings.TrimSpace(row.Str("reference")),
			BankTxnID: strings.TrimSpace(row.Str("txn_id"))}
		switch {
		case in.IsPositive():
			p.Direction, p.Amount = "in", in
		case outAmt.IsPositive():
			p.Direction, p.Amount = "out", outAmt
		case amt.IsPositive():
			p.Direction, p.Amount = "in", amt
		case amt.IsNegative():
			p.Direction, p.Amount = "out", amt.Neg()
		default:
			continue // ردیف بی‌مبلغ (مثل سطر مانده‌ی اول)
		}
		if b, ok, err := row.Decimal("balance"); err == nil && ok {
			p.Balance = &b
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, ruleErr("STATEMENT_FILE_EMPTY", "تراکنشی در فایل پیدا نشد")
	}
	return out, nil
}
