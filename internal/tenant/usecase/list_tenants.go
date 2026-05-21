package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

type ListTenantsUseCase struct {
	tenants domain.TenantRepository
}

func NewListTenantsUseCase(t domain.TenantRepository) *ListTenantsUseCase {
	return &ListTenantsUseCase{tenants: t}
}

func (uc *ListTenantsUseCase) Execute(ctx context.Context, userID uuid.UUID) ([]*domain.TenantListItem, error) {
	return uc.tenants.ListByUserID(ctx, userID)
}
