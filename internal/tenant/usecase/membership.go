package usecase

// چرخه‌ی عضویت از سوی خود عضو و مالک: خروج از شرکت، انتقال مالکیت

import (
	"context"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

// MembershipNotifier — اعلان درون‌برنامه (ماژول اعلان‌ها؛ تزریق در container — tenant به آن وابسته نمی‌شود)
type MembershipNotifier interface {
	NotifyUser(ctx context.Context, tenantID, userID uuid.UUID, title, message, actionURL string) error
}

type MembershipUseCase struct {
	members     domain.MemberRepository
	notifier    MembershipNotifier
	offboarders offboarders
}

func NewMembershipUseCase(members domain.MemberRepository) *MembershipUseCase {
	return &MembershipUseCase{members: members}
}

func (uc *MembershipUseCase) SetNotifier(n MembershipNotifier) { uc.notifier = n }

// SetOffboarders — همان قلاب‌های واگذاری کار در خروج داوطلبانه
func (uc *MembershipUseCase) SetOffboarders(o ...Offboarder) { uc.offboarders = o }

// Leave — عضو خودش از شرکت خارج می‌شود (بدون تأیید مدیر): دارای سابقه ← غیرفعال (تاریخچه حفظ)، بی‌سابقه ← حذف.
// مالک خارج نمی‌شود مگر نخست مالکیت را منتقل کند. مالک شرکت اعلان می‌گیرد.
func (uc *MembershipUseCase) Leave(ctx context.Context, tenantID, userID uuid.UUID) error {
	me, err := uc.members.GetMember(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if me == nil || !me.IsActive {
		return apperror.ErrNotTenantMember
	}
	if me.IsOwner {
		return apperror.New("OWNER_CANNOT_LEAVE", "مالک شرکت نمی‌تواند خارج شود؛ ابتدا مالکیت را به عضو دیگری منتقل کنید", 409)
	}
	table, err := uc.members.MemberActivity(ctx, tenantID, me.ID)
	if err != nil {
		return err
	}
	// نام و مالک پیش از حذف عضویت خوانده می‌شوند (پس از حذف دیگر در فهرست اعضا نیست)
	leaverName, ownerUser := uc.ownerAndName(ctx, tenantID, userID)
	if err := uc.offboarders.run(ctx, tenantID, userID); err != nil {
		return err
	}
	if table == "" {
		err = uc.members.DeleteMember(ctx, tenantID, me.ID)
	} else {
		err = uc.members.SetMemberActive(ctx, tenantID, me.ID, false)
	}
	if err != nil {
		return err
	}
	if uc.notifier != nil && ownerUser != uuid.Nil {
		if leaverName == "" {
			leaverName = "یکی از اعضا"
		}
		_ = uc.notifier.NotifyUser(ctx, tenantID, ownerUser, "خروج عضو از شرکت", leaverName+" از شرکت خارج شد.", "/tenants/"+tenantID.String()+"/members")
	}
	return nil
}

func (uc *MembershipUseCase) ownerAndName(ctx context.Context, tenantID, leaverUserID uuid.UUID) (string, uuid.UUID) {
	name, owner := "", uuid.Nil
	for page := 1; page <= 100; page++ { // صفحه‌به‌صفحه (هر صفحه حداکثر ۱۰۰ عضو) تا یافتن هر دو
		list, total, err := uc.members.ListMembers(ctx, tenantID, page, 100)
		if err != nil || len(list) == 0 {
			break
		}
		for _, m := range list {
			if m.UserID == leaverUserID {
				name = m.FullName
			}
			if m.IsOwner {
				owner = m.UserID
			}
		}
		if (name != "" && owner != uuid.Nil) || int64(page*100) >= total {
			break
		}
	}
	return name, owner
}

// TransferOwnership — مالک فعلی مالکیت را به عضو فعال دیگری می‌دهد؛ مالک قبلی با نقش «مدیر» در شرکت می‌ماند
func (uc *MembershipUseCase) TransferOwnership(ctx context.Context, tenantID, callerUserID, targetMemberID uuid.UUID) error {
	me, err := uc.members.GetMember(ctx, tenantID, callerUserID)
	if err != nil {
		return err
	}
	if me == nil || !me.IsOwner {
		return apperror.New("OWNER_ONLY", "فقط مالک شرکت می‌تواند مالکیت را منتقل کند", 403)
	}
	if targetMemberID == me.ID {
		return apperror.New("INVALID_TARGET", "شما هم‌اکنون مالک شرکت هستید", 400)
	}
	return uc.members.TransferOwnership(ctx, tenantID, me.ID, targetMemberID)
}
