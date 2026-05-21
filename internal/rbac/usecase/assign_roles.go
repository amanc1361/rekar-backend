package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type AssignRolesInput struct {
	RoleIDs []uuid.UUID
}

type AssignRolesToMemberUseCase struct {
	memberRoles domain.MemberRoleRepository
}

func NewAssignRolesToMemberUseCase(memberRoles domain.MemberRoleRepository) *AssignRolesToMemberUseCase {
	return &AssignRolesToMemberUseCase{memberRoles: memberRoles}
}

// Execute تنظیم نقش‌های یک عضو — tenantMemberID همان ID در جدول tenant_users است
func (uc *AssignRolesToMemberUseCase) Execute(ctx context.Context, tenantMemberID uuid.UUID, in AssignRolesInput) error {
	roleIDs := in.RoleIDs
	if roleIDs == nil {
		roleIDs = []uuid.UUID{}
	}
	return uc.memberRoles.AssignRolesToMember(ctx, tenantMemberID, roleIDs)
}
