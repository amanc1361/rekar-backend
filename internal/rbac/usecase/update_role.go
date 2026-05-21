package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// UpdateRoleInput
type UpdateRoleInput struct {
	Name        string
	Description string
}

// UpdateRoleUseCase ویرایش نام/توضیح یک نقش
// فقط نقش‌های custom (غیر سیستمی) قابل ویرایش هستند
type UpdateRoleUseCase struct {
	roles domain.RoleRepository
}

func NewUpdateRoleUseCase(roles domain.RoleRepository) *UpdateRoleUseCase {
	return &UpdateRoleUseCase{roles: roles}
}

func (uc *UpdateRoleUseCase) Execute(
	ctx context.Context,
	tenantID, roleID uuid.UUID,
	in UpdateRoleInput,
) (*domain.Role, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "role name is required", 400)
	}
	if len(in.Name) > 100 {
		return nil, apperror.New("INVALID_INPUT", "role name too long", 400)
	}
	if len(in.Description) > 500 {
		return nil, apperror.New("INVALID_INPUT", "description too long", 400)
	}

	return uc.roles.UpdateRole(ctx, roleID, tenantID, in.Name, in.Description)
}
