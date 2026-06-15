package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// Payment Gateway — تنظیمات یک درگاه پرداخت per-tenant per-provider
// ════════════════════════════════════════════════════════════════════

type PaymentGateway struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Provider   string // "zarinpal", "idpay", ...
	IsEnabled  bool
	IsSandbox  bool
	IsDefault  bool

	// credentials — در DB رمزنگاری ذخیره می‌شود، در memory plaintext
	MerchantID string
	APIKey     string

	CallbackURL string
	// AdditionalConfig — JSON برای تنظیمات provider-specific
	AdditionalConfig map[string]interface{}

	CreatedAt time.Time
	UpdatedAt time.Time
	CreatedBy *uuid.UUID
}

// ════════════════════════════════════════════════════════════════════
// Payment Transaction
// ════════════════════════════════════════════════════════════════════

type PaymentStatus string

const (
	PaymentInitiated PaymentStatus = "initiated"
	PaymentPending   PaymentStatus = "pending"
	PaymentSucceeded PaymentStatus = "succeeded"
	PaymentFailed    PaymentStatus = "failed"
	PaymentCancelled PaymentStatus = "cancelled"
	PaymentExpired   PaymentStatus = "expired"
	PaymentRefunded  PaymentStatus = "refunded"
)

func (s PaymentStatus) IsValid() bool {
	switch s {
	case PaymentInitiated, PaymentPending, PaymentSucceeded,
		PaymentFailed, PaymentCancelled, PaymentExpired, PaymentRefunded:
		return true
	}
	return false
}

// IsFinal — true اگر transaction به انتهای lifecycle رسیده باشد
// (دیگر تغییری ندارد، به جز refund). برای idempotency استفاده می‌شود.
func (s PaymentStatus) IsFinal() bool {
	return s == PaymentSucceeded || s == PaymentFailed ||
		s == PaymentCancelled || s == PaymentExpired
}

type PaymentTransaction struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	OrderID             uuid.UUID
	Provider            string
	GatewayID           *uuid.UUID
	Status              PaymentStatus

	Amount              decimal.Decimal
	CurrencyCode        string

	ProviderAuthority   string // Zarinpal: Authority, IDPay: id
	ProviderRefID       string // bank tracking number

	CallbackURL         string

	InitiatedAt         time.Time
	CompletedAt         *time.Time

	FailureCode         string
	FailureReason       string

	RawInitiateResponse []byte // JSON
	RawVerifyResponse   []byte

	ClientIP            string
	UserAgent           string

	Version             int
}

// ════════════════════════════════════════════════════════════════════
// Provider interface — implementations: Zarinpal, IDPay, ...
// ════════════════════════════════════════════════════════════════════

// Provider — interface که هر درگاه پیاده می‌کند
type Provider interface {
	// Name — string identifier (مثل "zarinpal")
	Name() string

	// Initiate — درخواست شروع پرداخت به gateway می‌فرستد
	// خروجی: authority + redirect URL برای ارسال کاربر
	Initiate(ctx context.Context, gw *PaymentGateway, in *InitiateInput) (*InitiateResult, error)

	// Verify — پس از callback، gateway را verify می‌کند
	// خروجی: success + ref_id (بانکی)
	Verify(ctx context.Context, gw *PaymentGateway, in *VerifyInput) (*VerifyResult, error)
}

type InitiateInput struct {
	Amount      decimal.Decimal
	CallbackURL string
	Description string
	Mobile      string
	Email       string
	OrderID     string // برای reference در gateway portal
}

type InitiateResult struct {
	// Authority شناسه‌ی provider-side (Zarinpal Authority، IDPay id)
	Authority string
	// RedirectURL آدرسی که کاربر را به آن می‌فرستیم
	RedirectURL string
	// RawResponse برای ذخیره در DB
	RawResponse []byte
}

type VerifyInput struct {
	Authority string
	Amount    decimal.Decimal
	// CallbackParams — query params که gateway در callback می‌فرستد
	// (مثل Zarinpal's Status=OK/NOK)
	CallbackParams map[string]string
}

type VerifyResult struct {
	Success       bool
	RefID         string
	FailureCode   string
	FailureReason string
	RawResponse   []byte
}

// ════════════════════════════════════════════════════════════════════
// Repositories
// ════════════════════════════════════════════════════════════════════

type GatewayRepository interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]*PaymentGateway, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*PaymentGateway, error)
	GetByProvider(ctx context.Context, tenantID uuid.UUID, provider string) (*PaymentGateway, error)
	GetDefault(ctx context.Context, tenantID uuid.UUID) (*PaymentGateway, error)
	Upsert(ctx context.Context, gw *PaymentGateway) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	SetDefault(ctx context.Context, tenantID, id uuid.UUID) error
}

type TransactionRepository interface {
	Create(ctx context.Context, tx *PaymentTransaction) error
	GetByID(ctx context.Context, id uuid.UUID) (*PaymentTransaction, error)
	GetByAuthority(ctx context.Context, provider, authority string) (*PaymentTransaction, error)
	ListByOrder(ctx context.Context, orderID uuid.UUID) ([]*PaymentTransaction, error)
	// UpdateStatus — با optimistic locking بر اساس version
	// اگر version mismatch، یعنی concurrent update — error می‌دهد
	UpdateStatus(ctx context.Context, id uuid.UUID, expectedVersion int, update *TransactionUpdate) error
	// UpdateAfterInitiate — مخصوص step بعد از Initiate موفق:
	// authority و raw_initiate_response را ذخیره می‌کند، status را به pending می‌برد
	UpdateAfterInitiate(ctx context.Context, id uuid.UUID, expectedVersion int, authority string, rawResponse []byte) error
}

// TransactionUpdate — fields ای که در یک update تغییر می‌کنند
type TransactionUpdate struct {
	Status              PaymentStatus
	ProviderRefID       string
	CompletedAt         *time.Time
	FailureCode         string
	FailureReason       string
	RawVerifyResponse   []byte
}
