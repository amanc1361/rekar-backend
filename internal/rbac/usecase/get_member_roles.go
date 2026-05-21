package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/rbac/domain"
)

type GetMemberRolesUseCase struct {
	memberRoles domain.MemberRoleRepository
	roles       domain.RoleRepository
}

func NewGetMemberRolesUseCase(memberRoles domain.MemberRoleRepository, roles domain.RoleRepository) *GetMemberRolesUseCase {
	return &GetMemberRolesUseCase{memberRoles: memberRoles, roles: roles}
}

type MemberRolesOutput struct {
	Roles       []*domain.Role
	Permissions []*domain.Permission
}

func (uc *GetMemberRolesUseCase) Execute(ctx context.Context, tenantMemberID uuid.UUID) (*MemberRolesOutput, error) {
	roles, err := uc.memberRoles.GetMemberRoles(ctx, tenantMemberID)
	if err != nil {
		return nil, err
	}

	// جمع‌آوری permissions از همه نقش‌ها
	permMap := make(map[uuid.UUID]*domain.Permission)
	for _, role := range roles {
		perms, err := uc.roles.GetRolePermissions(ctx, role.ID)
		if err != nil {
			return nil, err
		}
		for _, p := range perms {
			permMap[p.ID] = p
		}
	}

	perms := make([]*domain.Permission, 0, len(permMap))
	for _, p := range permMap {
		perms = append(perms, p)
	}

	return &MemberRolesOutput{Roles: roles, Permissions: perms}, nil
}
