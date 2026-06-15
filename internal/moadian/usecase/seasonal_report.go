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
	Name        string          `json:"name"`
	NationalID  string          `json:"national_id"`  // شماره ملی (حقیقی)
	TaxID       string          `json:"tax_id"`       // شناسه ملی (حقوقی)
	EconomicCode string         `json:"economic_code"`
	IsLegal     bool            `json:"is_legal"`
	InvoiceCount int            `json:"invoice_count"`
	TotalAmount decimal.Decimal `json:"total_amount"` // مبلغ کل قبل از مالیات
	TaxAmount   decimal.Decimal `json:"tax_amount"`
	GrandTotal  decimal.Decimal `json:"grand_total"`
}

// SeasonalReport — گزارش کامل یک فصل
type SeasonalReport struct {
	TenantID    uuid.UUID         `json:"tenant_id"`
	Year        int               `json:"year"`         // سال شمسی
	Quarter     int               `json:"quarter"`      // فصل ۱..۴
	FromDate    string            `json:"from_date"`    // میلادی ISO (مرز کوئری)
	ToDate      string            `json:"to_date"`
	Sales       []CounterpartyRow `json:"sales"`
	Purchases   []CounterpartyRow `json:"purchases"`
	SalesTotal  ReportTotals      `json:"sales_total"`
	PurchTotal  ReportTotals      `json:"purchases_total"`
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
		springStart,                          // بهار
		springStart.AddDate(0, 0, 93),        // تابستان (بعد از ۹۳ روز بهار)
		springStart.AddDate(0, 0, 93+93),     // پاییز
		springStart.AddDate(0, 0, 93+93+91),  // زمستان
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

// aggregate — تجمیع اسناد فروش یا خرید بر اساس طرف معامله.
func (uc *SeasonalReportUseCase) aggregate(
	ctx context.Context, tenantID uuid.UUID, from, to time.Time, kind string,
) ([]CounterpartyRow, ReportTotals, error) {
	var query string
	if kind == "sales" {
		query = `
			SELECT c.name, COALESCE(c.national_id,''), COALESCE(c.tax_id,''),
			       COALESCE(c.economic_code,''), (c.customer_type = 'company') AS is_legal,
			       COUNT(*) AS cnt,
			       COALESCE(SUM(d.subtotal),0), COALESCE(SUM(d.tax_amount),0), COALESCE(SUM(d.total_amount),0)
			FROM sales_documents d
			JOIN customers c ON c.id = d.customer_id
			WHERE d.tenant_id = $1
			  AND d.document_type = 'invoice'
			  AND d.status = 'confirmed'
			  AND d.document_date >= $2 AND d.document_date < $3
			GROUP BY c.name, c.national_id, c.tax_id, c.economic_code, c.customer_type
			ORDER BY SUM(d.total_amount) DESC`
	} else {
		query = `
			SELECT s.name, COALESCE(s.national_id,''), COALESCE(s.tax_id,''),
			       COALESCE(s.economic_code,''), (s.supplier_type = 'company') AS is_legal,
			       COUNT(*) AS cnt,
			       COALESCE(SUM(d.subtotal),0), COALESCE(SUM(d.tax_amount),0), COALESCE(SUM(d.total_amount),0)
			FROM purchase_documents d
			JOIN suppliers s ON s.id = d.supplier_id
			WHERE d.tenant_id = $1
			  AND d.status = 'confirmed'
			  AND d.document_date >= $2 AND d.document_date < $3
			GROUP BY s.name, s.national_id, s.tax_id, s.economic_code, s.supplier_type
			ORDER BY SUM(d.total_amount) DESC`
	}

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
