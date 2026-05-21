package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type GetRoleUseCase struct {
	roles domain.RoleRepository
}

func NewGetRoleUseCase(roles domain.RoleRepository) *GetRoleUseCase {
	return &GetRoleUseCase{roles: roles}
}

type RoleDetailOutput struct {
	Role        *domain.Role
	Permissions []*domain.Permission
}

func (uc *GetRoleUseCase) Execute(ctx context.Context, tenantID, roleID uuid.UUID) (*RoleDetailOutput, error) {
	role, err := uc.roles.GetRoleByID(ctx, roleID, tenantID)
	if err != nil {
		return nil, err
	}
	perms, err := uc.roles.GetRolePermissions(ctx, roleID)
	if err != nil {
		return nil, err
	}
	return &RoleDetailOutput{Role: role, Permissions: perms}, nil
}
