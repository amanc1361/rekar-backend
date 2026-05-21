package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type AssignPermissionsInput struct {
	PermissionCodes []string
}

type AssignPermissionsUseCase struct {
	roles domain.RoleRepository
}

func NewAssignPermissionsUseCase(roles domain.RoleRepository) *AssignPermissionsUseCase {
	return &AssignPermissionsUseCase{roles: roles}
}

// Execute تنظیم permissions یک نقش — فقط nقش‌های tenant-specific قابل ویرایش‌اند
func (uc *AssignPermissionsUseCase) Execute(ctx context.Context, tenantID, roleID uuid.UUID, in AssignPermissionsInput) error {
	role, err := uc.roles.GetRoleByID(ctx, roleID, tenantID)
	if err != nil {
		return err
	}
	if role.IsSystem {
		return apperror.ErrSystemRoleImmutable
	}

	return uc.roles.AssignPermissions(ctx, roleID, in.PermissionCodes)
}
