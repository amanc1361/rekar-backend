package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type DeleteRoleUseCase struct {
	roles domain.RoleRepository
}

func NewDeleteRoleUseCase(roles domain.RoleRepository) *DeleteRoleUseCase {
	return &DeleteRoleUseCase{roles: roles}
}

func (uc *DeleteRoleUseCase) Execute(ctx context.Context, tenantID, roleID uuid.UUID) error {
	return uc.roles.DeleteRole(ctx, roleID, tenantID)
}
