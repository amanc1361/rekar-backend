package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// Receipt — payload کامل برای چاپ فیش
// ════════════════════════════════════════════════════════════════════

// ReceiptHeader اطلاعات فروشگاه و شیفت
type ReceiptHeader struct {
	TenantName    string
	TenantTaxID   string
	TenantPhone   string
	TenantAddress string

	CashierName string
	RegisterNo  string
	SessionDate time.Time
}

// ReceiptLine یک قلم فاکتور با نام محصول (joined از products)
type ReceiptLine struct {
	LineNo      int
	ProductName string
	ProductCode string
	Barcode     string
	Unit        string
	Quantity    decimal.Decimal
	UnitPrice   decimal.Decimal
	Discount    decimal.Decimal
	TaxAmount   decimal.Decimal
	LineTotal   decimal.Decimal
}

// ReceiptPayment یک پرداخت
type ReceiptPayment struct {
	Method PaymentMethod
	Amount decimal.Decimal
	// خلاصه‌ی جزئیات برای چاپ (مثلاً "چک شماره 123456 — بانک ملت")
	Detail string
}

// Receipt payload کامل
type Receipt struct {
	Header ReceiptHeader

	// شناسه‌های فاکتور
	SaleID          uuid.UUID
	SaleNumber      string
	DocumentNumber  int
	JournalEntryID  *uuid.UUID

	// مشتری
	CustomerName string

	// زمان
	IssuedAt time.Time

	// خطوط
	Lines []ReceiptLine

	// جمع‌ها
	Subtotal       decimal.Decimal
	LineDiscount   decimal.Decimal
	GlobalDiscount decimal.Decimal
	TaxAmount      decimal.Decimal
	GrandTotal     decimal.Decimal

	// پرداخت‌ها
	Payments     []ReceiptPayment
	PaidAmount   decimal.Decimal
	ChangeAmount decimal.Decimal

	// یادداشت
	Notes string
}

// ReceiptRepository — endpoint مخصوص خواندن receipt با همه join های لازم
type ReceiptRepository interface {
	Get(ctx context.Context, tenantID, saleID uuid.UUID) (*Receipt, error)
}
