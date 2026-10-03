package detailactivity

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// TurnoverFilter — گردش یک حساب تفصیلی (شخص، حساب بانکی، صندوق، تنخواه) در بازه [From، To]
type TurnoverFilter struct {
	From, To         time.Time
	DocumentTypeCode string // نوع سند خودکار (مثل TREASURY_RECEIPT)؛ «MANUAL» = سند دستی
	SourceModule     string // ماژول مبدأ (STORE، TREASURY، …)
	DocumentNumber   *int   // شماره‌ی سند حسابداری
	Reference        string // شماره‌ی مرجع (شماره‌ی مدرک مبدأ)
	Side             string // debit | credit
	MinAmount        *decimal.Decimal
	MaxAmount        *decimal.Decimal
	Page, PageSize   int // PageSize ۰ = همه (خروجی، با سقف MaxExportRows)
}

// MaxExportRows — سقف ردیف‌های خروجی کامل (Excel/چاپ)
const MaxExportRows = 100000

type TurnoverRow struct {
	EntryID        uuid.UUID       `json:"entry_id"`
	DocumentNumber int             `json:"document_number"`
	EntryDate      time.Time       `json:"entry_date"`
	Status         string          `json:"status"`
	DocTypeCode    string          `json:"document_type_code"`
	DocTypeTitle   string          `json:"document_type_title"`
	Source         string          `json:"source"` // manual | auto | opening | closing | reversal | …
	SourceModule   string          `json:"source_module"`
	SourceDocType  string          `json:"source_document_type"`
	SourceDocID    string          `json:"source_document_id"`
	Reference      string          `json:"reference"`
	AccountCode    string          `json:"account_code"`
	AccountName    string          `json:"account_name"`
	Description    string          `json:"description"`
	Debit          decimal.Decimal `json:"debit"`
	Credit         decimal.Decimal `json:"credit"`
	Balance        decimal.Decimal `json:"balance"` // مانده‌ی جاری پس از این ردیف (بدهکار − بستانکار)
}

type Turnover struct {
	Opening      decimal.Decimal `json:"opening_balance"` // مانده‌ی پیش از From
	TotalDebit   decimal.Decimal `json:"total_debit"`     // جمع ردیف‌های منطبق با فیلتر (همه‌ی صفحه‌ها)
	TotalCredit  decimal.Decimal `json:"total_credit"`
	PeriodDebit  decimal.Decimal `json:"period_debit"` // گردش کامل دوره (بی‌فیلتر)
	PeriodCredit decimal.Decimal `json:"period_credit"`
	Closing      decimal.Decimal `json:"closing_balance"` // مانده‌ی پایان دوره = اول دوره + گردش کامل دوره
	Total        int64           `json:"total"`           // شمار ردیف‌های منطبق
	Rows         []TurnoverRow   `json:"rows"`
}

// Turnover — گردش حساب تفصیلی از دفتر حسابداری (منبع حقیقت)، فارغ از ماژول ایجادکننده؛ همان قاعده‌ی
// مانده‌ی فرم‌ها: سندهای موقت و قطعی، بدون باطل و حذف‌شده. مانده‌ی جاری روی کل دفتر و به ترتیب
// ثبت (تاریخ، شماره‌ی سند، ردیف) حساب می‌شود و فیلترها فقط ردیف‌های نمایش را محدود می‌کنند.
func (r *Reader) Turnover(ctx context.Context, tenantID, detailID uuid.UUID, f TurnoverFilter) (*Turnover, error) {
	out := &Turnover{Rows: []TurnoverRow{}}
	if f.To.Before(f.From) {
		return nil, apperror.New("REPORT_RANGE_INVALID", "تاریخ پایان نمی‌تواند پیش از تاریخ شروع باشد", 400)
	}
	if err := r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(l.debit - l.credit) FILTER (WHERE j.entry_date < $3), 0),
		       COALESCE(SUM(l.debit) FILTER (WHERE j.entry_date BETWEEN $3 AND $4), 0),
		       COALESCE(SUM(l.credit) FILTER (WHERE j.entry_date BETWEEN $3 AND $4), 0)
		  FROM journal_line_tafsilis t JOIN journal_lines l ON l.id = t.line_id JOIN journal_entries j ON j.id = l.entry_id
		 WHERE j.tenant_id = $1 AND t.tafsili_id = $2 AND `+live+` AND j.entry_date <= $4`,
		tenantID, detailID, f.From, f.To).Scan(&out.Opening, &out.PeriodDebit, &out.PeriodCredit); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	out.Closing = out.Opening.Add(out.PeriodDebit).Sub(out.PeriodCredit)

	// ردیف‌های دوره با مانده‌ی جاری روی کل دفتر دوره (پنجره)؛ فیلترها پس از محاسبه‌ی مانده
	const base = `
		WITH l AS (
		  SELECT j.id AS entry_id, j.document_number, j.entry_date, j.status::text AS status,
		         d.code AS doc_code, COALESCE(d.title, '') AS doc_title, j.source::text AS source,
		         COALESCE(j.source_module, '') AS source_module, COALESCE(j.source_document_type, '') AS source_doc_type,
		         COALESCE(j.source_document_id, '') AS source_doc_id, COALESCE(j.source_document_number, '') AS reference,
		         a.code AS account_code, a.name AS account_name, COALESCE(NULLIF(jl.description, ''), j.description, '') AS description,
		         jl.debit, jl.credit,
		         $5::numeric + SUM(jl.debit - jl.credit) OVER (ORDER BY j.entry_date, j.document_number, jl.line_no, jl.id) AS balance,
		         ROW_NUMBER() OVER (ORDER BY j.entry_date, j.document_number, jl.line_no, jl.id) AS seq
		    FROM journal_line_tafsilis t JOIN journal_lines jl ON jl.id = t.line_id JOIN journal_entries j ON j.id = jl.entry_id
		    JOIN ledger_accounts a ON a.id = jl.account_id LEFT JOIN posting_document_types d ON d.id = j.posting_document_type_id
		   WHERE j.tenant_id = $1 AND t.tafsili_id = $2 AND ` + live + ` AND j.entry_date BETWEEN $3 AND $4)
		SELECT `
	args := []any{tenantID, detailID, f.From, f.To, out.Opening}
	where := " FROM l WHERE TRUE"
	add := func(cond string, v any) {
		args = append(args, v)
		where += " AND " + strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args)))
	}
	switch {
	case f.DocumentTypeCode == "MANUAL":
		where += " AND source = 'manual' AND source_module = ''"
	case f.DocumentTypeCode != "":
		add("doc_code = ?", f.DocumentTypeCode)
	}
	if f.SourceModule != "" {
		add("source_module = ?", f.SourceModule)
	}
	if f.DocumentNumber != nil {
		add("document_number = ?", *f.DocumentNumber)
	}
	if s := strings.TrimSpace(f.Reference); s != "" {
		add("reference ILIKE ?", "%"+s+"%")
	}
	switch f.Side {
	case "debit":
		where += " AND debit > 0"
	case "credit":
		where += " AND credit > 0"
	}
	if f.MinAmount != nil {
		add("GREATEST(debit, credit) >= ?", *f.MinAmount)
	}
	if f.MaxAmount != nil {
		add("GREATEST(debit, credit) <= ?", *f.MaxAmount)
	}
	if err := r.db.QueryRow(ctx, base+"count(*), COALESCE(SUM(debit), 0), COALESCE(SUM(credit), 0)"+where, args...).
		Scan(&out.Total, &out.TotalDebit, &out.TotalCredit); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	limit, offset := f.PageSize, 0
	if limit <= 0 || limit > MaxExportRows {
		limit = MaxExportRows
	} else if f.Page > 1 {
		offset = (f.Page - 1) * limit
	}
	args = append(args, limit, offset)
	rows, err := r.db.Query(ctx, base+`entry_id, document_number, entry_date, status, COALESCE(doc_code, ''), doc_title, source, source_module,
		source_doc_type, source_doc_id, reference, account_code, account_name, description, debit, credit, balance`+where+
		fmt.Sprintf(" ORDER BY seq LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var x TurnoverRow
		if err := rows.Scan(&x.EntryID, &x.DocumentNumber, &x.EntryDate, &x.Status, &x.DocTypeCode, &x.DocTypeTitle, &x.Source, &x.SourceModule,
			&x.SourceDocType, &x.SourceDocID, &x.Reference, &x.AccountCode, &x.AccountName, &x.Description, &x.Debit, &x.Credit, &x.Balance); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out.Rows = append(out.Rows, x)
	}
	return out, wrapRows(rows.Err())
}

func wrapRows(err error) error {
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
