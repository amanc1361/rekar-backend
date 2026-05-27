package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/subscription/domain"
)

type SubscriptionRepo struct {
	db *pgxpool.Pool
}

func NewSubscriptionRepo(db *pgxpool.Pool) *SubscriptionRepo {
	return &SubscriptionRepo{db: db}
}

func (r *SubscriptionRepo) GetByTenantID(ctx context.Context, tenantID uuid.UUID) (*domain.Subscription, error) {
	s := &domain.Subscription{}
	var cancelReason *string
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, plan_id, status,
		       trial_starts_at, trial_ends_at,
		       current_period_start, current_period_end,
		       has_used_trial, cancelled_at, cancel_reason,
		       created_at, updated_at
		FROM subscriptions WHERE tenant_id = $1`, tenantID).Scan(
		&s.ID, &s.TenantID, &s.PlanID, &s.Status,
		&s.TrialStartsAt, &s.TrialEndsAt,
		&s.CurrentPeriodStart, &s.CurrentPeriodEnd,
		&s.HasUsedTrial, &s.CancelledAt, &cancelReason,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrNotFound
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن اشتراک")
	}
	if cancelReason != nil {
		s.CancelReason = *cancelReason
	}
	return s, nil
}

func (r *SubscriptionRepo) Create(ctx context.Context, s *domain.Subscription) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO subscriptions (id, tenant_id, plan_id, status,
		                            trial_starts_at, trial_ends_at,
		                            current_period_start, current_period_end,
		                            has_used_trial)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		s.ID, s.TenantID, s.PlanID, s.Status,
		s.TrialStartsAt, s.TrialEndsAt,
		s.CurrentPeriodStart, s.CurrentPeriodEnd,
		s.HasUsedTrial,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ایجاد اشتراک")
	}
	return nil
}

func (r *SubscriptionRepo) Update(ctx context.Context, s *domain.Subscription) error {
	_, err := r.db.Exec(ctx, `
		UPDATE subscriptions SET
			plan_id = $2, status = $3,
			current_period_start = $4, current_period_end = $5,
			cancelled_at = $6, cancel_reason = NULLIF($7,''),
			updated_at = NOW()
		WHERE id = $1`,
		s.ID, s.PlanID, s.Status,
		s.CurrentPeriodStart, s.CurrentPeriodEnd,
		s.CancelledAt, s.CancelReason,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در به‌روزرسانی اشتراک")
	}
	return nil
}

func (r *SubscriptionRepo) MarkExpired(ctx context.Context) (int, error) {
	// trialهایی که گذشتن
	tag, err := r.db.Exec(ctx, `
		UPDATE subscriptions SET status = 'expired', updated_at = NOW()
		WHERE status = 'trial' AND trial_ends_at < NOW()`)
	if err != nil {
		return 0, apperror.Wrap(err, "DB_ERROR", "خطا در expire اشتراک‌ها")
	}
	n1 := int(tag.RowsAffected())

	// activeهایی که period_end‌شون گذشته
	tag2, err := r.db.Exec(ctx, `
		UPDATE subscriptions SET status = 'expired', updated_at = NOW()
		WHERE status = 'active' AND current_period_end IS NOT NULL AND current_period_end < NOW()`)
	if err != nil {
		return n1, apperror.Wrap(err, "DB_ERROR", "خطا در expire اشتراک‌های فعال")
	}
	return n1 + int(tag2.RowsAffected()), nil
}
