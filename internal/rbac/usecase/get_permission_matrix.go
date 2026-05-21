package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type GetPermissionMatrixUseCase struct {
	memberPerms domain.MemberPermissionRepository
}

func NewGetPermissionMatrix(r domain.MemberPermissionRepository) *GetPermissionMatrixUseCase {
	return &GetPermissionMatrixUseCase{memberPerms: r}
}

func (uc *GetPermissionMatrixUseCase) Execute(ctx context.Context, tenantID uuid.UUID) ([]*domain.PermissionMatrixRow, error) {
	return uc.memberPerms.GetPermissionMatrix(ctx, tenantID)
}
