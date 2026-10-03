package usecase

// گزارش فصلی خرید و فروش (موضوع ماده ۱۶۹ مکرر قانون مالیات‌های مستقیم).
//
// هر مؤدی موظف است هر فصل، خلاصه‌ی معاملات خرید و فروش خود را به تفکیک طرف
// معامله (با شناسه‌ی ملی/اقتصادی) به سازمان امور مالیاتی گزارش کند.
//
// این use case داده‌ها را از اسناد فروش و خرید تأییدشده در بازه‌ی فصل استخراج،
// بر اساس طرف معامله تجمیع، و در ساختار قابل‌ارائه (و قابل‌خروجی به فرمت TTMS)
// برمی‌گرداند.

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// SeasonalReportUseCase — تولید گزارش فصلی
type SeasonalReportUseCase struct {
	db *pgxpool.Pool
}

func NewSeasonalReportUseCase(db *pgxpool.Pool) *SeasonalReportUseCase {
	return &SeasonalReportUseCase{db: db}
}

// CounterpartyRow — یک ردیف تجمیع‌شده بر اساس طرف معامله
type CounterpartyRow struct {
	Name         string          `json:"name"`
	NationalID   string          `json:"national_id"` // شماره ملی (حقیقی)
	TaxID        string          `json:"tax_id"`      // شناسه ملی (حقوقی)
	EconomicCode string          `json:"economic_code"`
	IsLegal      bool            `json:"is_legal"`
	InvoiceCount int             `json:"invoice_count"`
	TotalAmount  decimal.Decimal `json:"total_amount"` // مبلغ کل قبل از مالیات
	TaxAmount    decimal.Decimal `json:"tax_amount"`
	GrandTotal   decimal.Decimal `json:"grand_total"`
}

// SeasonalReport — گزارش کامل یک فصل
type SeasonalReport struct {
	TenantID   uuid.UUID         `json:"tenant_id"`
	Year       int               `json:"year"`      // سال شمسی
	Quarter    int               `json:"quarter"`   // فصل ۱..۴
	FromDate   string            `json:"from_date"` // میلادی ISO (مرز کوئری)
	ToDate     string            `json:"to_date"`
	Sales      []CounterpartyRow `json:"sales"`
	Purchases  []CounterpartyRow `json:"purchases"`
	SalesTotal ReportTotals      `json:"sales_total"`
	PurchTotal ReportTotals      `json:"purchases_total"`
}

type ReportTotals struct {
	InvoiceCount int             `json:"invoice_count"`
	TotalAmount  decimal.Decimal `json:"total_amount"`
	TaxAmount    decimal.Decimal `json:"tax_amount"`
	GrandTotal   decimal.Decimal `json:"grand_total"`
}

// shamsiQuarterBounds — مرزهای میلادی یک فصل شمسی را برمی‌گرداند.
// فصل‌های شمسی: بهار (۱/۱-۳/۳۱)، تابستان (۴/۱-۶/۳۱)، پاییز (۷/۱-۹/۳۰)، زمستان (۱۰/۱-۱۲/۲۹/۳۰).
// برای سادگی و دقت، از تبدیل تقریبی استفاده می‌کنیم: ابتدای هر فصل شمسی نقطه‌ی
// ثابتی در تقویم میلادی دارد. این پیاده‌سازی مرزها را بر مبنای جدول تبدیل می‌سازد.
func shamsiQuarterBounds(year, quarter int) (time.Time, time.Time, error) {
	if quarter < 1 || quarter > 4 {
		return time.Time{}, time.Time{}, fmt.Errorf("فصل باید بین ۱ تا ۴ باشد")
	}
	// تبدیل ابتدای سال شمسی به میلادی: ۱ فروردین ≈ ۲۱ مارس سال (year+621)
	gYear := year + 621
	springStart := time.Date(gYear, 3, 21, 0, 0, 0, 0, time.UTC)

	// طول فصل‌های شمسی: بهار و تابستان ۳۱+۳۱+۳۱=۹۳ روز، پاییز ۹۱، زمستان ۹۰/۸۹
	starts := []time.Time{
		springStart,                         // بهار
		springStart.AddDate(0, 0, 93),       // تابستان (بعد از ۹۳ روز بهار)
		springStart.AddDate(0, 0, 93+93),    // پاییز
		springStart.AddDate(0, 0, 93+93+91), // زمستان
	}
	nextYearSpring := time.Date(gYear+1, 3, 21, 0, 0, 0, 0, time.UTC)

	from := starts[quarter-1]
	var to time.Time
	if quarter < 4 {
		to = starts[quarter]
	} else {
		to = nextYearSpring
	}
	return from, to, nil
}

// Generate — گزارش فصلی را برای سال و فصل شمسی مشخص تولید می‌کند.
// GenerateRange — گزارش بازه‌ی دلخواه [from، to] (هر دو روز شامل)
func (uc *SeasonalReportUseCase) GenerateRange(ctx context.Context, tenantID uuid.UUID, from, to time.Time) (*SeasonalReport, error) {
	end := to.AddDate(0, 0, 1) // کوئری مرز بالا را شامل نمی‌کند
	sales, salesTot, err := uc.aggregate(ctx, tenantID, from, end, "sales")
	if err != nil {
		return nil, err
	}
	purch, purchTot, err := uc.aggregate(ctx, tenantID, from, end, "purchases")
	if err != nil {
		return nil, err
	}
	return &SeasonalReport{TenantID: tenantID, FromDate: from.Format("2006-01-02"), ToDate: to.Format("2006-01-02"),
		Sales: sales, Purchases: purch, SalesTotal: salesTot, PurchTotal: purchTot}, nil
}

func (uc *SeasonalReportUseCase) Generate(
	ctx context.Context, tenantID uuid.UUID, year, quarter int,
) (*SeasonalReport, error) {
	from, to, err := shamsiQuarterBounds(year, quarter)
	if err != nil {
		return nil, err
	}

	sales, salesTot, err := uc.aggregate(ctx, tenantID, from, to, "sales")
	if err != nil {
		return nil, err
	}
	purch, purchTot, err := uc.aggregate(ctx, tenantID, from, to, "purchases")
	if err != nil {
		return nil, err
	}

	return &SeasonalReport{
		TenantID:   tenantID,
		Year:       year,
		Quarter:    quarter,
		FromDate:   from.Format("2006-01-02"),
		ToDate:     to.Format("2006-01-02"),
		Sales:      sales,
		Purchases:  purch,
		SalesTotal: salesTot,
		PurchTotal: purchTot,
	}, nil
}

// docsSQL — اسناد یک طرف در بازه‌ی [$2, $3) با اثر علامت‌دار: party_id، مأخذ قبل از مالیات، مالیات، مبلغ کل، شمار فاکتور.
// فروش: فروش صندوق/فروشگاه آنلاین (اسناد فروش) + فاکتورهای فروش − برگشت از فروش؛
// خرید: فاکتورهای خرید − برگشت از خرید. (مشترک گزارش فصلی و اظهارنامه)
func docsSQL(kind string) string {
	if kind == "sales" {
		return `
			SELECT d.customer_id AS party_id, d.subtotal AS base, d.tax_amount AS tax, d.total_amount AS total, 1 AS cnt
			  FROM sales_documents d
			 WHERE d.tenant_id = $1 AND d.document_type = 'invoice' AND d.status = 'confirmed' AND d.document_date >= $2 AND d.document_date < $3
			UNION ALL
			SELECT i.party_id, i.final_amount - i.vat_total, i.vat_total, i.final_amount, 1
			  FROM sale_invoices i WHERE i.tenant_id = $1 AND i.invoice_date >= $2 AND i.invoice_date < $3
			UNION ALL
			SELECT r.party_id, -(r.final_amount - r.vat_total), -r.vat_total, -r.final_amount, 0
			  FROM sale_returns r WHERE r.tenant_id = $1 AND r.return_date >= $2 AND r.return_date < $3`
	}
	return `
			SELECT i.party_id, i.final_amount - i.vat_total AS base, i.vat_total AS tax, i.final_amount AS total, 1 AS cnt
			  FROM purchase_invoices i WHERE i.tenant_id = $1 AND i.invoice_date >= $2 AND i.invoice_date < $3
			UNION ALL
			SELECT r.party_id, -(r.final_amount - r.vat_total), -r.vat_total, -r.final_amount, 0
			  FROM purchase_returns r WHERE r.tenant_id = $1 AND r.return_date >= $2 AND r.return_date < $3`
}

// aggregate — تجمیع اسناد فروش یا خرید بر اساس طرف معامله (مشخصات هویتی از طرف حساب)
func (uc *SeasonalReportUseCase) aggregate(
	ctx context.Context, tenantID uuid.UUID, from, to time.Time, kind string,
) ([]CounterpartyRow, ReportTotals, error) {
	query := `
		WITH docs AS (` + docsSQL(kind) + `)
		SELECT p.name,
		       CASE WHEN p.legal_kind = 'legal' THEN '' ELSE COALESCE(p.national_id, '') END,
		       CASE WHEN p.legal_kind = 'legal' THEN COALESCE(p.national_id, '') ELSE '' END,
		       COALESCE(p.economic_code, ''), p.legal_kind = 'legal',
		       SUM(d.cnt), COALESCE(SUM(d.base), 0), COALESCE(SUM(d.tax), 0), COALESCE(SUM(d.total), 0)
		  FROM docs d JOIN parties p ON p.id = d.party_id
		 GROUP BY p.id, p.name, p.national_id, p.economic_code, p.legal_kind
		 ORDER BY SUM(d.total) DESC`

	rows, err := uc.db.Query(ctx, query, tenantID, from, to)
	if err != nil {
		return nil, ReportTotals{}, err
	}
	defer rows.Close()

	var out []CounterpartyRow
	var tot ReportTotals
	for rows.Next() {
		var r CounterpartyRow
		if err := rows.Scan(
			&r.Name, &r.NationalID, &r.TaxID, &r.EconomicCode, &r.IsLegal,
			&r.InvoiceCount, &r.TotalAmount, &r.TaxAmount, &r.GrandTotal,
		); err != nil {
			return nil, ReportTotals{}, err
		}
		out = append(out, r)
		tot.InvoiceCount += r.InvoiceCount
		tot.TotalAmount = tot.TotalAmount.Add(r.TotalAmount)
		tot.TaxAmount = tot.TaxAmount.Add(r.TaxAmount)
		tot.GrandTotal = tot.GrandTotal.Add(r.GrandTotal)
	}
	return out, tot, rows.Err()
}
