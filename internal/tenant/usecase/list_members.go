package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

type ListMembersUseCase struct {
	members domain.MemberRepository
}

func NewListMembersUseCase(members domain.MemberRepository) *ListMembersUseCase {
	return &ListMembersUseCase{members: members}
}

func (uc *ListMembersUseCase) Execute(ctx context.Context, tenantID uuid.UUID, page, perPage int) ([]*domain.TenantMemberWithUser, int64, error) {
	list, total, err := uc.members.ListMembers(ctx, tenantID, page, perPage)
	if err != nil {
		return nil, 0, err
	}
	if list == nil {
		list = []*domain.TenantMemberWithUser{}
	}
	return list, total, nil
}
