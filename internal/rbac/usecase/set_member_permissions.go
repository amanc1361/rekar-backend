package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type SetMemberPermissionsUseCase struct {
	memberPerms domain.MemberPermissionRepository
}

func NewSetMemberPermissions(r domain.MemberPermissionRepository) *SetMemberPermissionsUseCase {
	return &SetMemberPermissionsUseCase{memberPerms: r}
}

type SetMemberPermissionsInput struct {
	TenantMemberID uuid.UUID
	Grants         []string // codes (granted = true)
	Denies         []string // codes (granted = false)
}

func (uc *SetMemberPermissionsUseCase) Execute(ctx context.Context, in *SetMemberPermissionsInput) error {
	overrides := make([]domain.MemberPermissionOverride, 0, len(in.Grants)+len(in.Denies))
	for _, code := range in.Grants {
		overrides = append(overrides, domain.MemberPermissionOverride{
			TenantMemberID: in.TenantMemberID,
			PermissionCode: code,
			Granted:        true,
		})
	}
	for _, code := range in.Denies {
		overrides = append(overrides, domain.MemberPermissionOverride{
			TenantMemberID: in.TenantMemberID,
			PermissionCode: code,
			Granted:        false,
		})
	}
	return uc.memberPerms.SetPermissionsForMember(ctx, in.TenantMemberID, overrides)
}
