package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Customer ─────────────────────────────────────────────────────

type CustomerType string

const (
	CustomerTypePerson  CustomerType = "person"
	CustomerTypeCompany CustomerType = "company"
)

type Customer struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	Code                string
	Name                string
	CustomerType        CustomerType
	Phone               string
	Email               string
	Address             string
	PostalCode          string
	City                string
	NationalID          string
	TaxID               string
	EconomicCode        string
	CreditLimit         decimal.Decimal
	PaymentTermsDays    int
	ReceivableAccountID *uuid.UUID
	FloatingSubID       *uuid.UUID
	IsActive            bool
	Notes               string
	CreatedAt           time.Time
	UpdatedAt           time.Time

	// Phase 4.3: static GPS coordinates (optional)
	Latitude  *decimal.Decimal
	Longitude *decimal.Decimal
}

type CreateCustomerInput struct {
	TenantID            uuid.UUID
	Code                string
	Name                string
	CustomerType        CustomerType
	Phone               string
	Email               string
	Address             string
	PostalCode          string
	City                string
	NationalID          string
	TaxID               string
	EconomicCode        string
	CreditLimit         decimal.Decimal
	PaymentTermsDays    int
	ReceivableAccountID *uuid.UUID
	Notes               string
}

type UpdateCustomerInput struct {
	Name                string
	CustomerType        CustomerType
	Phone               string
	Email               string
	Address             string
	PostalCode          string
	City                string
	NationalID          string
	TaxID               string
	EconomicCode        string
	CreditLimit         decimal.Decimal
	PaymentTermsDays    int
	ReceivableAccountID *uuid.UUID
	IsActive            bool
	Notes               string
}

// ── Sales Document ───────────────────────────────────────────────

type SalesDocType string

const (
	SalesDocQuote   SalesDocType = "quote"
	SalesDocOrder   SalesDocType = "order"
	SalesDocInvoice SalesDocType = "invoice"
	SalesDocReturn  SalesDocType = "return"
)

type SalesDocStatus string

const (
	SalesStatusDraft     SalesDocStatus = "draft"
	SalesStatusConfirmed SalesDocStatus = "confirmed"
	SalesStatusInvoiced  SalesDocStatus = "invoiced"
	SalesStatusVoided    SalesDocStatus = "voided"
)

type SalesDocument struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	FiscalYearID       uuid.UUID
	DocumentType       SalesDocType
	DocumentNumber     int
	Status             SalesDocStatus
	DocumentDate       time.Time
	DueDate            *time.Time
	CustomerID         uuid.UUID
	WarehouseID        *uuid.UUID
	Reference          string
	Description        string
	ParentDocumentID   *uuid.UUID
	Subtotal           decimal.Decimal
	DiscountAmount     decimal.Decimal // مجموع تخفیف‌های ردیفی + overall (legacy)
	OverallDiscount    decimal.Decimal // تخفیف کلی سند (legacy)
	OverallDiscountPct decimal.Decimal // درصد تخفیف کلی (legacy)
	// ── فیلدهای جدید فاز ۱ (Pricing & Discounts) ─────────────────
	PriceListID          *uuid.UUID      // لیست قیمت اعمال‌شده
	DocDiscountType      string          // "percentage" یا "fixed"
	DocDiscountValue     decimal.Decimal // مقدار/درصد
	DocDiscountAmount    decimal.Decimal // مبلغ نهایی تخفیف سند
	CouponID             *uuid.UUID      // کوپن اعمال‌شده
	CouponDiscountAmount decimal.Decimal // مبلغ نهایی تخفیف کوپن
	TotalDiscountAmount  decimal.Decimal // جمع همه تخفیف‌ها (item + doc + coupon)
	// ── فاز ۳: agent ───────────────────────────────────────────
	SalesAgentID      *uuid.UUID
	AgentRoleSnapshot string // snapshot از agent_type هنگام صدور
	// ──────────────────────────────────────────────────────────────
	TaxAmount              decimal.Decimal
	TotalAmount            decimal.Decimal
	PaidAmount             decimal.Decimal
	// نحوه‌ی تسویه (migration 069): credit=نسیه، cash/card/transfer=خودکار هنگام تأیید دریافت ثبت می‌شود
	SettlementMethod    SettlementMethod
	SettlementAccountID *uuid.UUID // حساب صندوق/بانک برای تسویه‌ی خودکار (nil = پیش‌فرض تنظیمات)
	AutoPaymentID       *uuid.UUID // پرداختی که Confirm خودکار ساخته (برای void هماهنگ)
	JournalEntryID         *uuid.UUID
	InventoryDocID         *uuid.UUID
	ReversalJournalEntryID *uuid.UUID
	ConfirmedAt            *time.Time
	ConfirmedBy            *uuid.UUID
	VoidedAt               *time.Time
	VoidedBy               *uuid.UUID
	VoidReason             string
	CreatedAt              time.Time
	CreatedBy              uuid.UUID
	UpdatedAt              time.Time
	Lines                  []*SalesDocumentLine
}

type SalesDocumentLine struct {
	ID             uuid.UUID
	DocumentID     uuid.UUID
	LineNo         int
	ProductID      uuid.UUID
	Quantity       decimal.Decimal
	UnitPrice      decimal.Decimal // قیمت نهایی (بعد از price list)
	DiscountPct    decimal.Decimal // legacy
	DiscountAmount decimal.Decimal // مجموع تخفیف ردیف (item discount + share از doc/coupon discount)
	TaxRate        decimal.Decimal
	TaxAmount      decimal.Decimal
	LineSubtotal   decimal.Decimal
	LineTotal      decimal.Decimal
	Description    string
	// ── فیلدهای جدید فاز ۱ ────────────────────────────────────────
	BaseUnitPrice      decimal.Decimal // قیمت پایه قبل از price list
	ItemDiscountType   string          // "percentage" یا "fixed"
	ItemDiscountValue  decimal.Decimal // مقدار/درصد تخفیف ردیفی
	ItemDiscountAmount decimal.Decimal // مبلغ نهایی تخفیف ردیف
	// ── واحد فرعی (فقط نمایش/چاپ — quantity و unit_price به واحد پایه‌اند) ──
	UnitName         string
	UnitQuantity     decimal.Decimal
	ConversionFactor decimal.Decimal
	// محصول پارامتری: گزینه‌های انتخابی (JSON) و خلاصه‌ی چاپی
	OptionsSnapshot  string // JSON
	OptionsSummary   string
}

type CreateSalesDocInput struct {
	TenantID           uuid.UUID
	FiscalYearID       uuid.UUID
	DocumentType       SalesDocType
	DocumentDate       time.Time
	DueDate            *time.Time
	CustomerID         uuid.UUID
	WarehouseID        *uuid.UUID
	SettlementMethod    SettlementMethod // خالی = credit
	SettlementAccountID *uuid.UUID
	Reference          string
	Description        string
	ParentDocumentID   *uuid.UUID
	OverallDiscount    decimal.Decimal // legacy
	OverallDiscountPct decimal.Decimal // legacy
	// ── فیلدهای جدید فاز ۱ ────────────────────────────────────────
	PriceListID      *uuid.UUID
	DocDiscountType  string          // "percentage" یا "fixed"
	DocDiscountValue decimal.Decimal // مقدار/درصد
	CouponCode       string          // کد کوپن (resolved به ID در usecase)
	// ── فیلدهای جدید فاز ۳ ────────────────────────────────────────
	SalesAgentID     *uuid.UUID        // primary agent (denormalized)
	CommissionShares []CommissionShare // optional split
	// ──────────────────────────────────────────────────────────────
	Lines     []SalesLineInput
	CreatedBy uuid.UUID
	// تسویه‌ی ترکیبی — اگر پر باشد بر SettlementMethod اولویت دارد
	SettlementLines []SettlementLineInput
}

// CommissionShare — برای split commission per agent
type CommissionShare struct {
	AgentID      uuid.UUID
	SharePercent decimal.Decimal // 0-100
}

// SalesDocumentAgent — رکورد ذخیره‌شده‌ی split commission per (doc × agent)
// Phase 3.1
type SalesDocumentAgent struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	SalesDocumentID uuid.UUID
	AgentID         uuid.UUID
	SharePercent    decimal.Decimal
	IsPrimary       bool
	Notes           string
	CreatedAt       time.Time
	// computed
	AgentName string
	AgentCode string
	AgentType string
}

type SalesLineInput struct {
	ProductID      uuid.UUID
	Quantity       decimal.Decimal
	UnitPrice      decimal.Decimal // اگر BaseUnitPrice خالی است، این به‌عنوان base هم استفاده می‌شود
	DiscountPct    decimal.Decimal // legacy
	DiscountAmount decimal.Decimal // legacy
	TaxRate        decimal.Decimal
	Description    string
	// ── فیلدهای جدید فاز ۱ ────────────────────────────────────────
	ItemDiscountType  string          // "percentage" یا "fixed"
	ItemDiscountValue decimal.Decimal // مقدار/درصد
	// ── واحد فرعی (اختیاری) ───────────────────────────────────────
	UnitName         string
	UnitQuantity     decimal.Decimal
	ConversionFactor decimal.Decimal
	// محصول پارامتری: گزینه‌های انتخابی (JSON) و خلاصه‌ی چاپی
	OptionsSnapshot  string // JSON
	OptionsSummary   string
}

// ── Payment ──────────────────────────────────────────────────────

// SettlementMethod — نحوه‌ی تسویه‌ی فاکتور (انتخاب کاربر هنگام ثبت)
type SettlementMethod string

const (
	SettlementCredit   SettlementMethod = "credit"   // نسیه — فقط بدهکاران/درآمد
	SettlementCash     SettlementMethod = "cash"     // نقدی → صندوق
	SettlementCard     SettlementMethod = "card"     // کارتخوان → بانک
	SettlementTransfer SettlementMethod = "transfer" // حواله/کارت‌به‌کارت → بانک
)

func (m SettlementMethod) IsImmediate() bool {
	return m == SettlementCash || m == SettlementCard || m == SettlementTransfer
}

// PaymentMethodFor — نگاشت به روش پرداخت خزانه
func (m SettlementMethod) PaymentMethodFor() PaymentMethod {
	switch m {
	case SettlementCard:
		return PaymentMethodCard
	case SettlementTransfer:
		return PaymentMethodBankTransfer
	default:
		return PaymentMethodCash
	}
}

type PaymentMethod string

const (
	PaymentMethodCash         PaymentMethod = "cash"
	PaymentMethodCard         PaymentMethod = "card"
	PaymentMethodCheque       PaymentMethod = "cheque"
	PaymentMethodBankTransfer PaymentMethod = "bank_transfer"
	PaymentMethodOnline       PaymentMethod = "online"
)

type SalesPayment struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	FiscalYearID           uuid.UUID
	PaymentNumber          int
	PaymentDate            time.Time
	CustomerID             uuid.UUID
	SalesDocumentID        *uuid.UUID
	Method                 PaymentMethod
	Amount                 decimal.Decimal
	Reference              string
	Description            string
	CashAccountID          *uuid.UUID
	JournalEntryID         *uuid.UUID
	ReversalJournalEntryID *uuid.UUID
	Status                 SalesDocStatus
	VoidedAt               *time.Time
	VoidedBy               *uuid.UUID
	VoidReason             string
	CreatedAt              time.Time
	CreatedBy              uuid.UUID
	UpdatedAt              time.Time
}

type CreatePaymentInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	PaymentDate     time.Time
	CustomerID      uuid.UUID
	SalesDocumentID *uuid.UUID        // legacy single-invoice link (deprecated when allocations provided)
	Allocations     []AllocationInput // optional: multi-invoice allocation
	Method          PaymentMethod
	Amount          decimal.Decimal
	Reference       string
	Description     string
	CashAccountID   *uuid.UUID
	CreatedBy       uuid.UUID
}

// ── Settings ─────────────────────────────────────────────────────

type SalesSettings struct {
	TenantID                   uuid.UUID
	DefaultWarehouseID         *uuid.UUID
	DefaultReceivableAccountID *uuid.UUID
	DefaultRevenueAccountID    *uuid.UUID
	DefaultTaxPayableAccountID *uuid.UUID
	DefaultDiscountAccountID   *uuid.UUID
	DefaultCashAccountID       *uuid.UUID
	// Phase 3.1: commission accounts
	CommissionExpenseAccountID *uuid.UUID
	CommissionPayableAccountID *uuid.UUID
	DefaultTaxRate             decimal.Decimal
	AutoPostJournal            bool
	AutoCreateInventoryDoc     bool
	UpdatedAt                  time.Time
}

type UpdateSalesSettingsInput struct {
	DefaultWarehouseID         *uuid.UUID
	DefaultReceivableAccountID *uuid.UUID
	DefaultRevenueAccountID    *uuid.UUID
	DefaultTaxPayableAccountID *uuid.UUID
	DefaultDiscountAccountID   *uuid.UUID
	DefaultCashAccountID       *uuid.UUID
	// Phase 3.1
	CommissionExpenseAccountID *uuid.UUID
	CommissionPayableAccountID *uuid.UUID
	DefaultTaxRate             decimal.Decimal
	AutoPostJournal            bool
	AutoCreateInventoryDoc     bool
}

// ── Payment Allocation — تقسیم یک پرداخت بین چند فاکتور ──────────

type PaymentAllocation struct {
	ID              uuid.UUID
	PaymentID       uuid.UUID
	SalesDocumentID uuid.UUID
	Amount          decimal.Decimal
	CreatedAt       time.Time
}

// AllocationInput - input برای ایجاد allocation هنگام Create payment
type AllocationInput struct {
	SalesDocumentID uuid.UUID
	Amount          decimal.Decimal
}

// OutstandingInvoice — فاکتور باز (پرداخت‌نشده یا ناقص) یک مشتری برای تسویه
type OutstandingInvoice struct {
	ID             uuid.UUID       `json:"id"`
	DocumentNumber int             `json:"document_number"`
	DocumentDate   time.Time       `json:"document_date"`
	TotalAmount    decimal.Decimal `json:"total_amount"`
	PaidAmount     decimal.Decimal `json:"paid_amount"`
	Remaining      decimal.Decimal `json:"remaining"`
}

// ── پیوست خط فاکتور (طرح مشتری برای بنر / مشخصات سفارش تولیدی) ────

type SalesLineAttachment struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	LineID      uuid.UUID
	FileName    string
	FileURL     string
	StorageKey  string
	ContentType string
	SizeBytes   int64
	Note        string
	CreatedAt   time.Time
}
