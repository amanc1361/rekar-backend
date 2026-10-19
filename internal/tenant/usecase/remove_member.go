package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

type RemoveMemberUseCase struct {
	offboarders offboarders
	members     domain.MemberRepository
}

func NewRemoveMemberUseCase(members domain.MemberRepository) *RemoveMemberUseCase {
	return &RemoveMemberUseCase{members: members}
}

// activityLabels — نام فارسی جدول‌های پرتکرار برای پیام «سابقه دارد»
var activityLabels = map[string]string{
	"journal_entries": "سند حسابداری", "inventory_transactions": "سند انبار", "sales_invoices": "فاکتور فروش", "purchase_invoices": "فاکتور خرید",
	"treasury_transactions": "تراکنش خزانه‌داری", "pos_sales": "فروش صندوق", "fa_asset_events": "عملیات دارایی ثابت", "production_orders": "دستور تولید",
	"pay_slips": "فیش حقوق", "tickets": "تیکت",
}

func (uc *RemoveMemberUseCase) guard(ctx context.Context, tenantID, callerID, memberID uuid.UUID) error {
	caller, err := uc.members.GetMember(ctx, tenantID, callerID)
	if err != nil {
		return err
	}
	if caller == nil || !caller.IsActive {
		return apperror.ErrNotTenantMember
	}
	if memberID == caller.ID {
		return apperror.New("CANNOT_REMOVE_SELF", "نمی‌توانید عضویت خودتان را حذف یا غیرفعال کنید", 400)
	}
	return nil
}

// Execute — حذف واقعی عضو بی‌فعالیت. عضوی که در شرکت رکوردی ثبت کرده (سند، فاکتور، تراکنش…) حذف نمی‌شود تا تاریخچه
// و ردیابی حفظ شود؛ پیام پیشنهاد غیرفعال‌سازی می‌دهد. مالک شرکت حذف‌شدنی نیست (پرس‌وجو is_owner را کنار می‌گذارد).
func (uc *RemoveMemberUseCase) Execute(ctx context.Context, tenantID, callerID, memberID uuid.UUID) error {
	if err := uc.guard(ctx, tenantID, callerID, memberID); err != nil {
		return err
	}
	table, err := uc.members.MemberActivity(ctx, tenantID, memberID)
	if err != nil {
		return err
	}
	if table != "" {
		what := activityLabels[table]
		if what == "" {
			what = "رکورد ثبت‌شده"
		}
		return apperror.New("MEMBER_HAS_ACTIVITY", "این عضو در شرکت سابقه دارد ("+what+") و حذف‌شدنی نیست؛ برای قطع دسترسی، غیرفعالش کنید", 409)
	}
	if err := uc.offboard(ctx, tenantID, memberID); err != nil {
		return err
	}
	return uc.members.DeleteMember(ctx, tenantID, memberID)
}

// SetOffboarders — قلاب‌های واگذاری کار ماژول‌ها (تیکت، صندوق فروشگاهی…)
func (uc *RemoveMemberUseCase) SetOffboarders(o ...Offboarder) { uc.offboarders = o }

func (uc *RemoveMemberUseCase) offboard(ctx context.Context, tenantID, memberID uuid.UUID) error {
	if len(uc.offboarders) == 0 {
		return nil
	}
	userID, err := uc.members.MemberUserID(ctx, tenantID, memberID)
	if err != nil {
		return err
	}
	return uc.offboarders.run(ctx, tenantID, userID)
}

// SetActive — غیرفعال‌سازی (قطع دسترسی، حفظ تاریخچه) یا فعال‌سازی دوباره (با بررسی ظرفیت کاربر)
func (uc *RemoveMemberUseCase) SetActive(ctx context.Context, tenantID, callerID, memberID uuid.UUID, active bool) error {
	if err := uc.guard(ctx, tenantID, callerID, memberID); err != nil {
		return err
	}
	if active {
		used, limit, err := uc.members.SeatUsage(ctx, tenantID)
		if err != nil {
			return err
		}
		if limit > 0 && used >= limit {
			return apperror.New("SEAT_LIMIT", "ظرفیت کاربران شرکت پر است", 409)
		}
	}
	if !active {
		if err := uc.offboard(ctx, tenantID, memberID); err != nil {
			return err
		}
	}
	return uc.members.SetMemberActive(ctx, tenantID, memberID, active)
}
