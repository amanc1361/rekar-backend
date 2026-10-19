// Package books — گزارش دفاتر تجاری (ماژول سامانه مالیاتی): ردیف‌های اسناد حسابداری در بازه‌ی تاریخ
// (همان دفتر روزنامه) با خروجی Excel دقیقاً بر قالب اداره‌ی مالیات (template.xlsx: همان فایل قالب، فقط سطرهای داده پر می‌شوند).
package books

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	"github.com/saas-accounting/backend/internal/shared/jalali"
)

// template.xlsx — قالب اداره‌ی مالیات (بدون تغییر)؛ Sheet1، سربرگ در ردیف ۱
//
//go:embed template.xlsx
var templateXLSX []byte

const sheet = "Sheet1"

// سبک‌های سطرهای داده در همان قالب (اندیس cellXfs): ستون‌ها مثل قالب
const (
	styleText   = 1 // B Nazanin ۱۴، راست‌چین
	styleNumber = 2 // همان + قالب عددی «0» (ستون‌های مبلغ)
	styleKolCol = 3 // همان + وسط‌چین عمودی (ستون کد حساب کل)
)

type Filter struct {
	From, To    time.Time
	IncludeTemp bool // پیش‌فرض فقط اسناد دائم (قطعی)
}

type Row struct {
	Date           time.Time       `json:"date"`
	DocumentNumber int64           `json:"document_number"`
	LineNo         int             `json:"line_no"`
	KolCode        string          `json:"kol_code"`
	KolName        string          `json:"kol_name"`
	MoenCode       string          `json:"moen_code"`
	MoenName       string          `json:"moen_name"`
	Description    string          `json:"description"`
	Debit          decimal.Decimal `json:"debit"`
	Credit         decimal.Decimal `json:"credit"`
}

type Page struct {
	Rows        []Row           `json:"rows"`
	Total       int64           `json:"total"`
	Documents   int64           `json:"documents"`
	TotalDebit  decimal.Decimal `json:"total_debit"`
	TotalCredit decimal.Decimal `json:"total_credit"`
}

type Service struct{ db *pgxpool.Pool }

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

func where(f Filter) string {
	status := "je.status = 'final'"
	if f.IncludeTemp {
		status = "je.status IN ('temp', 'final')"
	}
	return `FROM journal_lines jl
	  JOIN journal_entries je ON je.id = jl.entry_id
	  JOIN ledger_accounts a ON a.id = jl.account_id
	  LEFT JOIN ledger_accounts k ON k.id = a.parent_id
	 WHERE je.tenant_id = $1 AND je.entry_date BETWEEN $2 AND $3 AND je.deleted_at IS NULL AND ` + status
}

// ستون‌های ردیف: حساب کل = والد معین (کدینگ: معین قابل ثبت زیر حساب کل)
const cols = `je.entry_date, je.document_number, jl.line_no,
	COALESCE(k.code, a.code), COALESCE(k.name, a.name), a.code, a.name,
	COALESCE(NULLIF(jl.description, ''), je.description, ''), jl.debit, jl.credit`

const order = ` ORDER BY je.entry_date, je.document_number, jl.line_no`

func (s *Service) List(ctx context.Context, tenantID uuid.UUID, f Filter, limit, offset int) (*Page, error) {
	p := &Page{Rows: []Row{}}
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*), COUNT(DISTINCT je.id), COALESCE(SUM(jl.debit), 0), COALESCE(SUM(jl.credit), 0) `+where(f),
		tenantID, f.From, f.To).Scan(&p.Total, &p.Documents, &p.TotalDebit, &p.TotalCredit); err != nil {
		return nil, err
	}
	rows, err := s.query(ctx, tenantID, f, fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset))
	if err != nil {
		return nil, err
	}
	p.Rows = rows
	return p, nil
}

func (s *Service) query(ctx context.Context, tenantID uuid.UUID, f Filter, page string) ([]Row, error) {
	rs, err := s.db.Query(ctx, `SELECT `+cols+` `+where(f)+order+page, tenantID, f.From, f.To)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []Row{}
	for rs.Next() {
		var r Row
		if err := rs.Scan(&r.Date, &r.DocumentNumber, &r.LineNo, &r.KolCode, &r.KolName, &r.MoenCode, &r.MoenName, &r.Description, &r.Debit, &r.Credit); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// code — کد حساب عددی (مثل قالب: سلول عددی)؛ کد غیرعددی به‌صورت متن
func code(c string) any {
	if n, err := strconv.ParseInt(c, 10, 64); err == nil {
		return n
	}
	return c
}

// rial — مبلغ ریالی صحیح (قالب «0»)
func rial(d decimal.Decimal) int64 { return d.Round(0).IntPart() }

// Excel — همه‌ی ردیف‌های بازه در همان فایل قالب اداره‌ی مالیات (سربرگ، عرض ستون‌ها، قلم، جهت راست‌به‌چپ دست‌نخورده)
func (s *Service) Excel(ctx context.Context, tenantID uuid.UUID, f Filter) ([]byte, int, error) {
	rows, err := s.query(ctx, tenantID, f, "")
	if err != nil {
		return nil, 0, err
	}
	x, err := excelize.OpenReader(bytes.NewReader(templateXLSX))
	if err != nil {
		return nil, 0, fmt.Errorf("قالب دفاتر تجاری: %w", err)
	}
	defer x.Close()
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		// ستون «ردیف» قالب اداره‌ی مالیات = شماره‌ی سند (نه شمارنده‌ی ردیف)
		if err := x.SetSheetRow(sheet, cell, &[]any{r.DocumentNumber, jalali.Format(r.Date), code(r.KolCode), r.KolName, code(r.MoenCode), r.MoenName,
			r.Description, rial(r.Debit), rial(r.Credit)}); err != nil {
			return nil, 0, err
		}
	}
	if n := len(rows); n > 0 {
		last := n + 1
		for _, rg := range []struct {
			from, to string
			style    int
		}{{"A", "B", styleText}, {"C", "C", styleKolCol}, {"D", "G", styleText}, {"H", "I", styleNumber}} {
			if err := x.SetCellStyle(sheet, fmt.Sprintf("%s2", rg.from), fmt.Sprintf("%s%d", rg.to, last), rg.style); err != nil {
				return nil, 0, err
			}
		}
	}
	buf, err := x.WriteToBuffer()
	if err != nil {
		return nil, 0, err
	}
	return buf.Bytes(), len(rows), nil
}
