// Package attribution — مدیریت ارجاع‌های بازاریاب
package attribution

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/agents/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type UseCase struct {
	repo domain.Repository
}

func New(repo domain.Repository) *UseCase {
	return &UseCase{repo: repo}
}

func (uc *UseCase) Create(
	ctx context.Context, in *domain.CreateAttributionInput,
) (*domain.MarketerAttribution, error) {
	// چک: agent باید marketer باشد
	agent, err := uc.repo.GetAgent(ctx, in.TenantID, in.MarketerAgentID)
	if err != nil {
		return nil, err
	}
	if agent.AgentType != domain.AgentMarketer {
		return nil, apperror.New("NOT_MARKETER",
			"فقط برای agent از نوع بازاریاب قابل تنظیم است", 400)
	}
	if in.AttributedAt.IsZero() {
		in.AttributedAt = time.Now().Truncate(24 * time.Hour)
	}
	return uc.repo.CreateAttribution(ctx, in)
}

func (uc *UseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.MarketerAttribution, error) {
	return uc.repo.GetAttribution(ctx, tenantID, id)
}

func (uc *UseCase) Revoke(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.RevokeAttribution(ctx, tenantID, id)
}

func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, marketerID, customerID *uuid.UUID,
) ([]*domain.MarketerAttribution, error) {
	return uc.repo.ListAttributions(ctx, tenantID, marketerID, customerID)
}

// FindActiveForCustomer — اگر مشتری توسط بازاریابی فعال معرفی شده، آن را برمی‌گرداند
// مفید برای auto-attach marketer به فاکتور
func (uc *UseCase) FindActiveForCustomer(
	ctx context.Context, tenantID, customerID uuid.UUID, atDate time.Time,
) (*domain.MarketerAttribution, error) {
	return uc.repo.FindActiveAttribution(ctx, tenantID, customerID, atDate)
}
