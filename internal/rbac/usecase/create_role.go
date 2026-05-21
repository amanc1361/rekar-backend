package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type CreateRoleInput struct {
	Name        string
	Description string
}

type CreateRoleUseCase struct {
	roles domain.RoleRepository
}

func NewCreateRoleUseCase(roles domain.RoleRepository) *CreateRoleUseCase {
	return &CreateRoleUseCase{roles: roles}
}

func (uc *CreateRoleUseCase) Execute(ctx context.Context, tenantID uuid.UUID, in CreateRoleInput) (*domain.Role, error) {
	return uc.roles.CreateRole(ctx, &domain.CreateRoleInput{
		TenantID:    tenantID,
		Name:        in.Name,
		Description: in.Description,
	})
}
