package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type ListRolesUseCase struct {
	roles domain.RoleRepository
}

func NewListRolesUseCase(roles domain.RoleRepository) *ListRolesUseCase {
	return &ListRolesUseCase{roles: roles}
}

func (uc *ListRolesUseCase) Execute(ctx context.Context, tenantID uuid.UUID) ([]*domain.Role, error) {
	return uc.roles.ListRoles(ctx, tenantID)
}
