package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type GetEffectivePermissionsUseCase struct {
	memberPerms domain.MemberPermissionRepository
}

func NewGetEffectivePermissions(r domain.MemberPermissionRepository) *GetEffectivePermissionsUseCase {
	return &GetEffectivePermissionsUseCase{memberPerms: r}
}

// ByMemberID
func (uc *GetEffectivePermissionsUseCase) ByMember(ctx context.Context, tenantMemberID uuid.UUID) ([]string, error) {
	return uc.memberPerms.GetEffectivePermissions(ctx, tenantMemberID)
}

// ByUserAndTenant
func (uc *GetEffectivePermissionsUseCase) ByUser(ctx context.Context, userID, tenantID uuid.UUID) ([]string, error) {
	return uc.memberPerms.GetEffectivePermissionsForUser(ctx, userID, tenantID)
}

// MemberOverrides (raw)
func (uc *GetEffectivePermissionsUseCase) GetOverrides(ctx context.Context, tenantMemberID uuid.UUID) ([]*domain.MemberPermissionOverride, error) {
	return uc.memberPerms.GetPermissionsForMember(ctx, tenantMemberID)
}
