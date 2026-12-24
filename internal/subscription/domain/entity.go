package domain

import (
	"time"

	"github.com/google/uuid"
)

// Plan — پلن قابل خرید
type Plan struct {
	ID              uuid.UUID
	Code            string
	Name            string
	Description     string
	DurationDays    int
	PriceIRR        int64
	DiscountPercent float64
	IsActive        bool
	Limits          []byte // JSON
	DisplayOrder    int
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Status — وضعیت اشتراک
type Status string

const (
	StatusTrial     Status = "trial"
	StatusActive    Status = "active"
	StatusExpired   Status = "expired"
	StatusCancelled Status = "cancelled"
)

// Subscription — اشتراک یک شرکت
type Subscription struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	PlanID             *uuid.UUID
	Status             Status
	TrialStartsAt      time.Time
	TrialEndsAt        time.Time
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	HasUsedTrial       bool
	CancelledAt        *time.Time
	CancelReason       string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// IsActive — آیا کاربر می‌تواند از سیستم استفاده کند
func (s *Subscription) IsActive() bool {
	now := time.Now()
	if s.Status == StatusActive && s.CurrentPeriodEnd != nil && s.CurrentPeriodEnd.After(now) {
		return true
	}
	if s.Status == StatusTrial && s.TrialEndsAt.After(now) {
		return true
	}
	return false
}

// EffectiveEndsAt — تاریخ پایان مؤثر اشتراک
func (s *Subscription) EffectiveEndsAt() time.Time {
	if s.Status == StatusTrial {
		return s.TrialEndsAt
	}
	if s.CurrentPeriodEnd != nil {
		return *s.CurrentPeriodEnd
	}
	return time.Time{}
}

// DaysRemaining — تعداد روز باقی‌مانده
func (s *Subscription) DaysRemaining() int {
	end := s.EffectiveEndsAt()
	if end.IsZero() {
		return 0
	}
	diff := end.Sub(time.Now())
	if diff < 0 {
		return 0
	}
	return int(diff.Hours()/24) + 1
}

// PaymentStatus — وضعیت پرداخت
type PaymentStatus string

const (
	PaymentPending    PaymentStatus = "pending"
	PaymentRedirected PaymentStatus = "redirected"
	PaymentPaid       PaymentStatus = "paid"
	PaymentFailed     PaymentStatus = "failed"
	PaymentVerified   PaymentStatus = "verified"
	PaymentRefunded   PaymentStatus = "refunded"
)

// Payment — یک تلاش پرداخت برای خرید اشتراک
type Payment struct {
	ID                      uuid.UUID
	TenantID                uuid.UUID
	PlanID                  uuid.UUID
	AmountIRR               int64
	Status                  PaymentStatus
	Gateway                 string
	GatewayAuthority        string
	GatewayRefID            string
	GatewayCardPAN          string
	GatewayResponse         []byte
	ActivatedSubscriptionID *uuid.UUID
	InitiatedAt             time.Time
	PaidAt                  *time.Time
	VerifiedAt              *time.Time
	FailedAt                *time.Time
	FailureReason           string
	InitiatedBy             *uuid.UUID
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

// ZarinpalConfig — تنظیمات سیستم
type ZarinpalConfig struct {
	Provider         string
	MerchantID       string
	ParsianPIN       string
	ZibalMerchant    string
	HasZibalMerchant bool
	HasParsianPIN    bool
	IsSandbox        bool
	CallbackURL      string
	UpdatedAt        time.Time
}
