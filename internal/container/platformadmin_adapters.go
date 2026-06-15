package container

import (
	"context"

	"github.com/google/uuid"

	platformadminuc "github.com/saas-accounting/backend/internal/platformadmin/usecase"
	subuc "github.com/saas-accounting/backend/internal/subscription/usecase"
)

// platformAdminSubAdapter — آداپتور بین SubscriptionUseCase و
// رابط SubscriptionManager پنل ادمین (تطبیق امضای بازگشتی any).
type platformAdminSubAdapter struct {
	sub *subuc.SubscriptionUseCase
}

var _ platformadminuc.SubscriptionManager = (*platformAdminSubAdapter)(nil)

func (a *platformAdminSubAdapter) ActivateFromPayment(
	ctx context.Context, tenantID, planID uuid.UUID, durationDays int,
) (any, error) {
	return a.sub.ActivateFromPayment(ctx, tenantID, planID, durationDays)
}

func (a *platformAdminSubAdapter) Cancel(ctx context.Context, tenantID uuid.UUID, reason string) error {
	return a.sub.Cancel(ctx, tenantID, reason)
}
