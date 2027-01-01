package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

// UserLookup یافتن UUID کاربر — از ماژول auth جدا شده
// از هر دو فیلد phone یا email پشتیبانی می‌کند
type UserLookup interface {
	GetByPhone(ctx context.Context, phone string) (uuid.UUID, error)
	GetByEmail(ctx context.Context, email string) (uuid.UUID, error)
}

// VerifiedUserLookup وضعیت تأیید شماره کاربر را هم می‌دهد. کاربر تأییدنشده
// نباید خودکار عضو شرکت شود: ثبت کاشته‌شده با ایمیل قربانی و شماره مهاجم
// می‌تواند عضویت قصدشده برای صاحب ایمیل را به مهاجم بدهد.
type VerifiedUserLookup interface {
	LookupByPhone(ctx context.Context, phone string) (uuid.UUID, bool, error)
	LookupByEmail(ctx context.Context, email string) (uuid.UUID, bool, error)
}

// lookupVerifiedUser کاربر را با وضعیت تأیید برمی‌گرداند؛ اگر پیاده‌سازی
// وضعیت تأیید ندهد، برای سازگاری کاربر تأییدشده فرض می‌شود.
func lookupVerifiedUser(ctx context.Context, lookup UserLookup, phone, email string) (uuid.UUID, bool, error) {
	if vl, ok := lookup.(VerifiedUserLookup); ok {
		if phone != "" {
			return vl.LookupByPhone(ctx, phone)
		}
		return vl.LookupByEmail(ctx, email)
	}
	if phone != "" {
		id, err := lookup.GetByPhone(ctx, phone)
		return id, err == nil, err
	}
	id, err := lookup.GetByEmail(ctx, email)
	return id, err == nil, err
}

type InviteUserInput struct {
	Phone string // اختیاری
	Email string // اختیاری — حداقل یکی از این دو باید باشد
}

type InviteUserUseCase struct {
	members    domain.MemberRepository
	userLookup UserLookup
	roles      domain.RoleInitializer
}

func NewInviteUserUseCase(
	members domain.MemberRepository,
	userLookup UserLookup,
	roles domain.RoleInitializer,
) *InviteUserUseCase {
	return &InviteUserUseCase{members: members, userLookup: userLookup, roles: roles}
}

// Execute اضافه کردن کاربر موجود به tenant
// ابتدا سعی می‌کند با phone پیدا کند، اگر نبود با email
func (uc *InviteUserUseCase) Execute(ctx context.Context, tenantID, inviterID uuid.UUID, in InviteUserInput) (*domain.TenantMember, error) {
	// حداقل یکی از phone یا email باید باشد
	if in.Phone == "" && in.Email == "" {
		return nil, apperror.New("INVALID_INVITE",
			"ارسال شماره موبایل یا ایمیل الزامی است", 400)
	}

	// بررسی عضویت inviter
	inviter, err := uc.members.GetMember(ctx, tenantID, inviterID)
	if err != nil {
		return nil, err
	}
	if inviter == nil {
		return nil, apperror.ErrNotTenantMember
	}

	// یافتن کاربر هدف
	targetUserID, verified, err := lookupVerifiedUser(ctx, uc.userLookup, in.Phone, in.Email)
	if err == nil && !verified {
		return nil, apperror.New("USER_NOT_VERIFIED",
			"این کاربر هنوز شماره‌اش را تأیید نکرده است؛ از دعوت‌نامه استفاده کنید.", 409)
	}
	if err != nil {
		// پیام واضح به‌جای wrapped error
		identifier := in.Phone
		if identifier == "" {
			identifier = in.Email
		}
		return nil, apperror.New("USER_NOT_FOUND",
			"کاربری با این "+identityKind(in)+" یافت نشد. ابتدا کاربر باید در سامانه ثبت‌نام کرده باشد.",
			404)
	}

	// بررسی عضو نبودن قبلی
	existing, err := uc.members.GetMember(ctx, tenantID, targetUserID)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.IsActive {
		return nil, apperror.ErrUserAlreadyMember
	}

	// افزودن
	member, err := uc.members.AddMember(ctx, tenantID, targetUserID)
	if err != nil {
		return nil, err
	}

	// نقش پیش‌فرض — non-fatal
	if uc.roles != nil {
		_ = uc.roles.AssignDefaultRole(ctx, tenantID, member.ID)
	}

	return member, nil
}

func identityKind(in InviteUserInput) string {
	if in.Phone != "" {
		return "شماره موبایل"
	}
	return "ایمیل"
}
