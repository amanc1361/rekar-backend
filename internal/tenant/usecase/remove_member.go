package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

type RemoveMemberUseCase struct {
	members domain.MemberRepository
}

func NewRemoveMemberUseCase(members domain.MemberRepository) *RemoveMemberUseCase {
	return &RemoveMemberUseCase{members: members}
}

// Execute غیرفعال‌سازی عضو — فقط owner می‌تواند حذف کند
// عضو owner قابل حذف نیست
func (uc *RemoveMemberUseCase) Execute(ctx context.Context, tenantID, callerID, memberID uuid.UUID) error {
	// بررسی اینکه caller عضو این tenant است
	caller, err := uc.members.GetMember(ctx, tenantID, callerID)
	if err != nil {
		return err
	}
	if caller == nil || !caller.IsActive {
		return apperror.ErrNotTenantMember
	}

	// نمی‌توان خودت را حذف کنی
	if memberID == caller.ID {
		return apperror.New("CANNOT_REMOVE_SELF", "شما نمی‌توانید خودتان را از فروشگاه حذف کنید", 400)
	}

	// مالک شرکت حذف‌شدنی نیست (پرس‌وجوی حذف is_owner را کنار می‌گذارد)؛ مسیر با tenant:member:remove محافظت می‌شود
	return uc.members.RemoveMember(ctx, tenantID, memberID)
}
