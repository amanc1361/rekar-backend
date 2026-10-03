package usecase

// اظهارنامه‌ی فصلی مالیات بر ارزش افزوده.
//
// هر مؤدی موظف است هر فصل، اظهارنامه‌ی ارزش افزوده تسلیم کند:
//   مالیات و عوارض فروش (مالیات خروجی) − مالیات و عوارض خرید (مالیات ورودی)
//   = مالیات قابل پرداخت (یا قابل استرداد در صورت منفی شدن)
//
// مأخذ مشمول، مأخذ معاف، و تفکیک مالیات/عوارض از اسناد فروش و خرید تأییدشده
// در بازه‌ی فصل استخراج می‌شود.

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// VATReturnUseCase — تولید اظهارنامه ارزش افزوده
type VATReturnUseCase struct {
	db *pgxpool.Pool
}

func NewVATReturnUseCase(db *pgxpool.Pool) *VATReturnUseCase {
	return &VATReturnUseCase{db: db}
}

// VATSide — یک طرف اظهارنامه (فروش یا خرید)
type VATSide struct {
	InvoiceCount int             `json:"invoice_count"`
	TaxableBase  decimal.Decimal `json:"taxable_base"` // مأخذ مشمول (subtotal اسنادی که مالیات دارند)
	ExemptBase   decimal.Decimal `json:"exempt_base"`  // مأخذ معاف (subtotal اسناد بدون مالیات)
	TotalBase    decimal.Decimal `json:"total_base"`   // جمع کل مأخذ
	VATAmount    decimal.Decimal `json:"vat_amount"`   // مالیات و عوارض
}

// VATReturn — اظهارنامه‌ی کامل یک فصل
type VATReturn struct {
	TenantID uuid.UUID `json:"tenant_id"`
	Year     int       `json:"year"`
	Quarter  int       `json:"quarter"`
	FromDate string    `json:"from_date"`
	ToDate   string    `json:"to_date"`

	Sales     VATSide `json:"sales"`     // فروش — مالیات خروجی
	Purchases VATSide `json:"purchases"` // خرید — مالیات ورودی

	// نتیجه: مالیات خروجی − مالیات ورودی
	OutputVAT decimal.Decimal `json:"output_vat"` // مالیات فروش
	InputVAT  decimal.Decimal `json:"input_vat"`  // مالیات خرید (اعتبار مالیاتی)
	Payable   decimal.Decimal `json:"payable"`    // قابل پرداخت (مثبت) یا قابل استرداد (منفی)
	IsRefund  bool            `json:"is_refund"`  // اگر منفی شد: قابل استرداد
}

// Generate — اظهارنامه‌ی ارزش افزوده‌ی فصل مشخص را تولید می‌کند.
// GenerateRange — اظهارنامه‌ی بازه‌ی دلخواه [from، to] (هر دو روز شامل)
func (uc *VATReturnUseCase) GenerateRange(ctx context.Context, tenantID uuid.UUID, from, to time.Time) (*VATReturn, error) {
	r, err := uc.compute(ctx, tenantID, from, to.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	r.FromDate, r.ToDate = from.Format("2006-01-02"), to.Format("2006-01-02")
	return r, nil
}

func (uc *VATReturnUseCase) Generate(
	ctx context.Context, tenantID uuid.UUID, year, quarter int,
) (*VATReturn, error) {
	from, to, err := shamsiQuarterBounds(year, quarter)
	if err != nil {
		return nil, err
	}
	r, err := uc.compute(ctx, tenantID, from, to)
	if err != nil {
		return nil, err
	}
	r.Year, r.Quarter = year, quarter
	return r, nil
}

// compute — اظهارنامه‌ی بازه‌ی [from، to)
func (uc *VATReturnUseCase) compute(ctx context.Context, tenantID uuid.UUID, from, to time.Time) (*VATReturn, error) {
	sales, err := uc.sideTotals(ctx, tenantID, from, to, "sales")
	if err != nil {
		return nil, err
	}
	purch, err := uc.sideTotals(ctx, tenantID, from, to, "purchases")
	if err != nil {
		return nil, err
	}

	payable := sales.VATAmount.Sub(purch.VATAmount)
	return &VATReturn{
		TenantID:  tenantID,
		FromDate:  from.Format("2006-01-02"),
		ToDate:    to.Format("2006-01-02"),
		Sales:     sales,
		Purchases: purch,
		OutputVAT: sales.VATAmount,
		InputVAT:  purch.VATAmount,
		Payable:   payable,
		IsRefund:  payable.IsNegative(),
	}, nil
}

// sideTotals — تجمیع یک طرف (فروش یا خرید) با تفکیک مأخذ مشمول/معاف.
func (uc *VATReturnUseCase) sideTotals(
	ctx context.Context, tenantID uuid.UUID, from, to time.Time, kind string,
) (VATSide, error) {
	query := `
		WITH docs AS (` + docsSQL(kind) + `)
		SELECT COALESCE(SUM(cnt), 0),
		       COALESCE(SUM(CASE WHEN tax <> 0 THEN base ELSE 0 END), 0) AS taxable_base,
		       COALESCE(SUM(CASE WHEN tax = 0 THEN base ELSE 0 END), 0) AS exempt_base,
		       COALESCE(SUM(base), 0) AS total_base,
		       COALESCE(SUM(tax), 0) AS vat_amount
		  FROM docs`

	var s VATSide
	err := uc.db.QueryRow(ctx, query, tenantID, from, to).Scan(
		&s.InvoiceCount, &s.TaxableBase, &s.ExemptBase, &s.TotalBase, &s.VATAmount,
	)
	if err != nil {
		return VATSide{}, err
	}
	return s, nil
}
