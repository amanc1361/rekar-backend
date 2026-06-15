package checkout

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SalesIntegration — adapter به sales module
//
// از inside POS، برای جلوگیری از circular dependency استفاده می‌شود.
// پیاده‌سازی در container زندگی می‌کند که هر دو ماژول را می‌شناسد.
type SalesIntegration interface {
	// CreateAndConfirm یک فاکتور فروش می‌سازد و آن را confirm می‌کند
	// (که خودش inventory + journal posting انجام می‌دهد).
	// خروجی: ID سند، شماره سند، journal entry ID
	CreateAndConfirm(
		ctx context.Context,
		in CreateAndConfirmInput,
	) (CreateAndConfirmOutput, error)

	// Void یک فاکتور را باطل می‌کند (inventory و journal را reverse می‌کند)
	Void(
		ctx context.Context,
		tenantID, documentID, userID uuid.UUID,
		reason string,
	) error
}

type CreateAndConfirmInput struct {
	TenantID     uuid.UUID
	FiscalYearID uuid.UUID
	DocumentDate time.Time
	CustomerID   uuid.UUID
	WarehouseID  *uuid.UUID
	Reference    string // مثلاً POS-20260610-0001
	Description  string

	// تخفیف کلی
	OverallDiscount decimal.Decimal

	Lines []SaleLine

	CreatedBy uuid.UUID
}

type SaleLine struct {
	ProductID   uuid.UUID
	Quantity    decimal.Decimal
	UnitPrice   decimal.Decimal
	DiscountAmt decimal.Decimal // مبلغ تخفیف خط
	TaxRate     decimal.Decimal // درصد
	Description string
}

type CreateAndConfirmOutput struct {
	DocumentID     uuid.UUID
	DocumentNumber int
	JournalEntryID *uuid.UUID

	// محاسبات نهایی برای persistence
	Subtotal       decimal.Decimal
	DiscountAmount decimal.Decimal
	TaxAmount      decimal.Decimal
	TotalAmount    decimal.Decimal
}

// CustomerIntegration — adapter به customer module
//
// برای validation مشتری و افزایش بدهی (on_account).
type CustomerIntegration interface {
	// EnsureExists بررسی می‌کند مشتری در tenant موجود است
	EnsureExists(ctx context.Context, tenantID, customerID uuid.UUID) error

	// GetDefaultCustomerID مشتری متفرقه پیش‌فرض tenant را برمی‌گرداند
	// (برای فروش بدون انتخاب مشتری)
	GetDefaultCustomerID(ctx context.Context, tenantID uuid.UUID) (uuid.UUID, error)
}

// FiscalYearProvider — تعیین سال مالی فعال
type FiscalYearProvider interface {
	GetActiveID(ctx context.Context, tenantID uuid.UUID, date time.Time) (uuid.UUID, error)
}

// UserResolver — یافتن یک user_id معتبر برای ثبت سند (created_by).
// صندوقدار ممکن است user_id لینک‌شده داشته باشد؛ در غیر این صورت کاربر
// مالک/پیش‌فرض tenant استفاده می‌شود (چون journal_entries.created_by به users
// ارجاع FK دارد و cashier_id معتبر نیست).
type UserResolver interface {
	ResolveCashierUser(ctx context.Context, tenantID, cashierID uuid.UUID) (uuid.UUID, error)
}

// TreasuryIntegration — adapter به treasury module برای واریز پرداخت‌های فروشگاه
// به صندوق/بانک و تسویه‌ی مطالبات. پیاده‌سازی در container است.
type TreasuryIntegration interface {
	// RecordPOSReceipt یک دریافت ثبت می‌کند:
	//   بدهکار: صندوق (نقد) یا حساب بانکی (کارت) — طبق روش پرداخت
	//   بستانکار: حساب مطالبات (تسویه‌ی بدهی مشتری ناشی از فاکتور)
	// خروجی: شناسه تراکنش خزانه.
	RecordPOSReceipt(ctx context.Context, in POSReceiptInput) (uuid.UUID, error)
}

type POSReceiptInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	Date            time.Time
	Method          string // "cash" | "card" | "cheque"
	Amount          decimal.Decimal
	CashBoxID       *uuid.UUID // برای نقد
	BankAccountID   *uuid.UUID // برای کارت
	ReceivableAccID uuid.UUID  // حساب طرف مقابل (مطالبات فاکتور)
	CustomerID      *uuid.UUID // برای resolve تفصیلی مشتری روی خط مطالبات
	Reference       string     // شماره فروش POS
	Description      string
	CreatedBy       uuid.UUID
}
