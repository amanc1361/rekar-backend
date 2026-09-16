package domain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// Payment method enum (matches DB pos_payment_method)
// ════════════════════════════════════════════════════════════════════

type PaymentMethod string

const (
	PaymentCash          PaymentMethod = "cash"
	PaymentCard          PaymentMethod = "card"
	PaymentCheque        PaymentMethod = "cheque"
	PaymentCoupon        PaymentMethod = "coupon"
	PaymentLoyaltyPoints PaymentMethod = "loyalty_points"
	PaymentStoreCredit   PaymentMethod = "store_credit"
	PaymentOnAccount     PaymentMethod = "on_account"
	PaymentChange        PaymentMethod = "change"
)

// IsValid چک می‌کند مقدار معتبر است
func (m PaymentMethod) IsValid() bool {
	switch m {
	case PaymentCash, PaymentCard, PaymentCheque, PaymentCoupon,
		PaymentLoyaltyPoints, PaymentStoreCredit, PaymentOnAccount, PaymentChange:
		return true
	}
	return false
}

// ════════════════════════════════════════════════════════════════════
// Sale Status enum
// ════════════════════════════════════════════════════════════════════

type SaleStatus string

const (
	SaleCompleted SaleStatus = "completed"
	SaleVoided    SaleStatus = "voided"
	SaleReturned  SaleStatus = "returned"
)

// ════════════════════════════════════════════════════════════════════
// Sale entity — wrapper روی sales_documents
// ════════════════════════════════════════════════════════════════════

type Sale struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	SalesDocumentID    uuid.UUID
	SessionID          uuid.UUID
	RegisterID         uuid.UUID
	CashierID          uuid.UUID
	Status             SaleStatus
	SaleNumber         string
	TotalAmount        decimal.Decimal
	PaidAmount         decimal.Decimal
	ChangeAmount       decimal.Decimal
	CustomerName       string // snapshot
	Notes              string
	ReceiptPrinted     bool
	ReceiptPrintCount  int
	ReturnedDocumentID *uuid.UUID
	CreatedAt          time.Time
	VoidedAt           *time.Time
	VoidedBy           *uuid.UUID
	VoidReason         string

	// payments — populated by repo on read
	Payments []Payment
	// ── فروش آفلاین (migration 082) ──
	// ClientUUID — شناسه‌ی یکتای تولیدشده در صندوق. وقتی صف آفلاین دوباره
	// ارسال می‌شود، سرور با این شناسه از ثبت تکراری جلوگیری می‌کند.
	ClientUUID *uuid.UUID
	// OfflineCreatedAt — زمان واقعی فروش در صندوق (نه زمان رسیدن به سرور)
	OfflineCreatedAt *time.Time
	SyncedAt         *time.Time
}

// ════════════════════════════════════════════════════════════════════
// Payment entity
// ════════════════════════════════════════════════════════════════════

type Payment struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	PosSaleID       uuid.UUID
	SortOrder       int
	Method          PaymentMethod
	Amount          decimal.Decimal
	Details         json.RawMessage // JSONB
	ChequeID        *uuid.UUID
	BankAccountID   *uuid.UUID
	CouponID        *uuid.UUID
	CreatedAt       time.Time
}

// ════════════════════════════════════════════════════════════════════
// Checkout — درخواست ساخت یک فروش جدید (atomic)
// ════════════════════════════════════════════════════════════════════

// CheckoutItem یک قلم در سبد POS
type CheckoutItem struct {
	ProductID    uuid.UUID
	WarehouseID  *uuid.UUID       // اگر nil، از register یا tenant warehouse پیش‌فرض
	Quantity     decimal.Decimal
	UnitPrice    decimal.Decimal  // قیمت هر واحد قبل از تخفیف/مالیات
	DiscountAmt  decimal.Decimal  // تخفیف خط (مبلغ، نه درصد)
	TaxRate      decimal.Decimal  // درصد مالیات (مثلاً 9.0)
	Description  string           // override نام (مثلاً برای variant)
	// متادیتای POS-specific (IMEI، سایز، رنگ، گارانتی)
	Metadata     map[string]string
}

// CheckoutPayment یک خط پرداخت
type CheckoutPayment struct {
	Method  PaymentMethod
	Amount  decimal.Decimal
	Details map[string]interface{} // JSON برای method-specific data
}

// CheckoutInput درخواست ساخت یک sale POS
type CheckoutInput struct {
	TenantID    uuid.UUID
	SessionID   uuid.UUID
	RegisterID  uuid.UUID
	CashierID   uuid.UUID

	// مشتری — اگر nil، مشتری متفرقه استفاده می‌شود
	CustomerID   *uuid.UUID
	CustomerName string // برای snapshot

	// اقلام
	Items []CheckoutItem

	// تخفیف کلی (علاوه بر تخفیف خطی)
	GlobalDiscount decimal.Decimal

	// پرداخت‌ها
	Payments []CheckoutPayment

	// متفرقه
	Notes      string
	FiscalYearID uuid.UUID
	// ── فروش آفلاین ──
	ClientUUID       *uuid.UUID
	OfflineCreatedAt *time.Time
}

// CheckoutResult خروجی checkout
type CheckoutResult struct {
	Sale            *Sale
	SaleNumber      string  // شماره فاکتور برای نمایش
	SalesDocumentID uuid.UUID
	JournalEntryID  uuid.UUID
	ChangeAmount    decimal.Decimal // پسماند برای مشتری
	// Duplicate — این فروش قبلاً با همین ClientUUID ثبت شده بود
	// (ارسال مجدد صف آفلاین). فروش جدیدی ساخته نشده.
	Duplicate bool
}

// ════════════════════════════════════════════════════════════════════
// Repository interfaces
// ════════════════════════════════════════════════════════════════════

type SaleRepository interface {
	// Create — بدون transaction (transaction در usecase مدیریت می‌شود)
	CreateInTx(ctx context.Context, tx pgx.Tx, sale *Sale) error
	AddPaymentInTx(ctx context.Context, tx pgx.Tx, p *Payment) error
	NextSaleNumber(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) (string, error)

	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*Sale, error)
	GetByDocumentID(ctx context.Context, documentID, tenantID uuid.UUID) (*Sale, error)
	List(ctx context.Context, filter SaleFilter) ([]*Sale, error)

	// آمار شیفت (برای closing)
	GetSessionTotals(ctx context.Context, sessionID uuid.UUID) (SessionTotals, error)

	Void(ctx context.Context, id, tenantID, voidedBy uuid.UUID, reason string) error
	// FindByClientUUID — برای idempotency فروش آفلاین
	FindByClientUUID(ctx context.Context, tenantID, clientUUID uuid.UUID) (*Sale, error)
}

// SaleFilter
type SaleFilter struct {
	TenantID   uuid.UUID
	SessionID  *uuid.UUID
	CashierID  *uuid.UUID
	Status     *SaleStatus
	From       *time.Time
	To         *time.Time
	Limit      int
	Offset     int
}

// Repository interfaces استفاده می‌کنند از pgx.Tx مستقیم
// (در فایل repo import می‌شود).

// ════════════════════════════════════════════════════════════════════
// Store Credit
// ════════════════════════════════════════════════════════════════════

type StoreCredit struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	CustomerID uuid.UUID
	Balance    decimal.Decimal
	Notes      string
	ExpiresAt  *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type StoreCreditMovement struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	StoreCreditID uuid.UUID
	Direction     string // 'credit' or 'debit'
	Amount        decimal.Decimal
	Source        string
	ReferenceID   *uuid.UUID
	Notes         string
	CreatedAt     time.Time
	CreatedBy     *uuid.UUID
}

type StoreCreditRepository interface {
	GetByCustomer(ctx context.Context, tenantID, customerID uuid.UUID) (*StoreCredit, error)
	// DebitInTx کسر اعتبار (برای استفاده در checkout) — atomic
	DebitInTx(ctx context.Context, tx pgx.Tx,
		tenantID, customerID uuid.UUID, amount decimal.Decimal,
		referenceID uuid.UUID, notes string) error
	// Credit شارژ اعتبار (مثلاً برگشت)
	Credit(ctx context.Context, tenantID, customerID uuid.UUID,
		amount decimal.Decimal, source string, referenceID *uuid.UUID,
		notes string, createdBy uuid.UUID) error
}
