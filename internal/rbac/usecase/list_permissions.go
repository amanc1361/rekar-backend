package usecase

import (
	"context"

	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type ListPermissionsUseCase struct {
	perms domain.PermissionRepository
}

func NewListPermissionsUseCase(perms domain.PermissionRepository) *ListPermissionsUseCase {
	return &ListPermissionsUseCase{perms: perms}
}

func (uc *ListPermissionsUseCase) Execute(ctx context.Context, moduleCode string) ([]*domain.Permission, error) {
	if moduleCode != "" {
		return uc.perms.ListByModule(ctx, moduleCode)
	}
	return uc.perms.ListAll(ctx)
}
