package settings

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/domain"
)

type UseCase struct {
	settings domain.SettingsRepository
}

func NewUseCase(s domain.SettingsRepository) *UseCase {
	return &UseCase{settings: s}
}

func (uc *UseCase) Get(ctx context.Context, tenantID uuid.UUID) (*domain.SalesSettings, error) {
	return uc.settings.Get(ctx, tenantID)
}

func (uc *UseCase) Update(ctx context.Context, tenantID uuid.UUID, in *domain.UpdateSalesSettingsInput) (*domain.SalesSettings, error) {
	return uc.settings.Upsert(ctx, tenantID, in)
}
