// Package contract — قرارداد عمومی ماژول «سامانه مالیاتی» برای ماژول‌های مبدأ (فروشگاه، …).
//
// ماژول مبدأ (مثلاً فاکتور فروش) نسخه‌ی عمومی سند را ثبت می‌کند؛ سامانه‌ی مالیاتی هیچ
// وابستگی به موجودیت‌های مبدأ ندارد و تبدیل به payload رسمی، امضا و ارسال کار خود اوست.
// ثبت در صف یعنی «آماده‌ی ارسال گروهی به دست کاربر» — نه ارسال فوری.
package contract

import (
	"context"
	"encoding/json"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// SourceType — نوع مدرک مبدأ صورتحساب مالیاتی
type SourceType string

const (
	SourceSaleVoid    SourceType = "SALE_VOID"
	SourceSaleInvoice SourceType = "SALE_INVOICE"
	SourceSaleReturn  SourceType = "SALE_RETURN" // آینده
)

// Party — اطلاعات هویتی خریدار در زمان ثبت
type Party struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	LegalKind    string `json:"legal_kind"` // individual | legal
	NationalID   string `json:"national_id"`
	EconomicCode string `json:"economic_code"`
	PostalCode   string `json:"postal_code"`
	Mobile       string `json:"mobile"`
}

// Line — ردیف عمومی صورتحساب
type Line struct {
	LineType  string          `json:"line_type"` // goods | service
	ItemID    uuid.UUID       `json:"item_id"`   // گونه‌ی کالا یا خدمت (برای نگاشت شناسه‌ی مالیاتی کالا/خدمت)
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	Unit      string          `json:"unit"`
	Quantity  decimal.Decimal `json:"quantity"`
	UnitPrice decimal.Decimal `json:"unit_price"`
	Gross     decimal.Decimal `json:"gross"`
	Discount  decimal.Decimal `json:"discount"`
	Net       decimal.Decimal `json:"net"`
	Allocated decimal.Decimal `json:"allocated"` // سهم اضافات منهای کسورات
	VATRate   decimal.Decimal `json:"vat_rate"`
	VATAmount decimal.Decimal `json:"vat_amount"`
}

// Candidate — نسخه‌ی عمومی سند مبدأ برای صف سامانه‌ی مالیاتی
type Candidate struct {
	SourceType     SourceType `json:"source_type"`
	SourceID       uuid.UUID  `json:"source_id"`
	SourceNumber   string     `json:"source_number"`
	SourceDate     time.Time  `json:"source_date"`
	SettlementType string     `json:"settlement_type"`
	// InvoiceSubject is normally inferred from SourceType. Sale returns may set
	// 3 for a full cancellation or 4 for a partial return.
	InvoiceSubject int `json:"invoice_subject,omitempty"`
	// مدرک اصلی (برای برگشت از فروش: فاکتور فروش اصلی)؛ شناسه‌های رسمی آن را ماژول مالیاتی از صف خودش می‌یابد
	OriginalSourceType   SourceType      `json:"original_source_type,omitempty"`
	OriginalSourceID     *uuid.UUID      `json:"original_source_id,omitempty"`
	OriginalSourceNumber string          `json:"original_source_number,omitempty"`
	Party                Party           `json:"party"`
	Lines                []Line          `json:"lines"`
	Gross                decimal.Decimal `json:"gross"`
	Discount             decimal.Decimal `json:"discount"`
	Additions            decimal.Decimal `json:"additions"`
	Deductions           decimal.Decimal `json:"deductions"`
	VAT                  decimal.Decimal `json:"vat"`
	Final                decimal.Decimal `json:"final"`
	// TaxData is produced only by the owning business module. The Moadian UI
	// never accepts arbitrary JSON for it; the registered pattern adapter owns
	// its schema and validation.
	TaxData json.RawMessage `json:"tax_data,omitempty"`
}

// Registry — ثبت/به‌روزرسانی/خروج نامزد صف، در تراکنش ماژول مبدأ
type Registry interface {
	// Register — ثبت یا به‌روزرسانی (اگر هنوز ارسال نشده)؛ هر مدرک یک رکورد
	Register(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, c *Candidate) error
	// Withdraw — خارج کردن از صف (تیک خاموش یا حذف مدرک)؛ تاریخچه می‌ماند
	Withdraw(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, t SourceType, sourceID uuid.UUID) error
	// Locked — صورتحساب به سامانه‌ی رسمی رفته (یا در حال رفتن) است؛ ویرایش/حذف عادی مدرک ممنوع
	Locked(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, t SourceType, sourceID uuid.UUID) (bool, error)
}

// ModuleEnabled — ماژول «سامانه مالیاتی» برای شرکتِ این درخواست فعال است؟ فهرست ماژول‌ها در درخواست‌های HTTP همیشه بار
// می‌شود؛ در فراخوانی‌های داخلی (بدون فهرست) فعال فرض می‌شود. ماژول‌های دیگر (فروشگاه) فقط با این، در صف ثبت می‌کنند.
func ModuleEnabled(ctx context.Context) bool {
	mods := contextkey.ActiveModules(ctx)
	if mods == nil {
		return true
	}
	return contextkey.HasModule(ctx, "MOADIAN")
}
