package domain

import (
	"context"

	"github.com/google/uuid"
)

type PlanRepository interface {
	List(ctx context.Context, onlyActive bool) ([]*Plan, error)
	GetByID(ctx context.Context, id uuid.UUID) (*Plan, error)
	GetByCode(ctx context.Context, code string) (*Plan, error)
	Create(ctx context.Context, p *Plan) error
	Update(ctx context.Context, p *Plan) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type SubscriptionRepository interface {
	GetByTenantID(ctx context.Context, tenantID uuid.UUID) (*Subscription, error)
	Create(ctx context.Context, s *Subscription) error
	Update(ctx context.Context, s *Subscription) error
	// MarkExpired — اشتراک‌هایی که تاریخ‌شون گذشته رو expire می‌کنه
	MarkExpired(ctx context.Context) (int, error)
}

type PlanPaymentCompletion struct {
	RefID        string
	CardPAN      string
	RawResponse  []byte
	DurationDays int
}

type PaymentRepository interface {
	CompletePlanPayment(ctx context.Context, id uuid.UUID, in PlanPaymentCompletion) error
	Create(ctx context.Context, p *Payment) error
	GetByID(ctx context.Context, id uuid.UUID) (*Payment, error)
	GetByAuthority(ctx context.Context, authority string) (*Payment, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status PaymentStatus, fields map[string]any) error
	ListByTenant(ctx context.Context, tenantID uuid.UUID, page, perPage int) ([]*Payment, int64, error)
	ListAll(ctx context.Context, status *PaymentStatus, page, perPage int) ([]*Payment, int64, error)
}

type ConfigRepository interface {
	Get(ctx context.Context) (*ZarinpalConfig, error)
	Save(ctx context.Context, c *ZarinpalConfig) error
}
