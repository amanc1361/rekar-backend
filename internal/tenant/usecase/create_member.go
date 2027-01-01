package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

// UserCreator — پورت ساخت کاربرِ تاییدشده (پیاده‌سازی در container با auth.UserRepository).
type UserCreator interface {
	CreateVerifiedUser(ctx context.Context, phone, email, fullName, passwordHash string) (uuid.UUID, error)
}

// CreateMemberInput — ورودی ساخت مستقیم کاربر توسط مالک شرکت.
type CreateMemberInput struct {
	Phone    string
	Email    string
	FullName string
	Password string
	RoleIDs  []uuid.UUID // اجباری؛ اعتبار و ضد افزایش دسترسی در handler (GrantGuard)
}

// CreateMemberUseCase — ساخت مستقیم کاربر با رمز عبور توسط مالک شرکت و افزودن به‌عنوان عضو.
// برخلاف دعوت (که کاربر خودش رمز می‌سازد)، اینجا مالک رمز اولیه را تعیین می‌کند.
// تخصیص نقش/دسترسی جداگانه از طریق endpointهای RBAC انجام می‌شود.
type CreateMemberUseCase struct {
	members    domain.MemberRepository
	userLookup UserLookup
	creator    UserCreator
	roles      domain.RoleInitializer
}

func NewCreateMemberUseCase(
	members domain.MemberRepository,
	userLookup UserLookup,
	creator UserCreator,
	roles domain.RoleInitializer,
) *CreateMemberUseCase {
	return &CreateMemberUseCase{members: members, userLookup: userLookup, creator: creator, roles: roles}
}

func (uc *CreateMemberUseCase) Execute(
	ctx context.Context, tenantID, ownerID uuid.UUID, in CreateMemberInput,
) (*domain.TenantMember, error) {
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	in.FullName = strings.TrimSpace(in.FullName)

	if in.Phone == "" && in.Email == "" {
		return nil, apperror.New("INVALID_INPUT", "شماره موبایل یا ایمیل لازم است", 400)
	}
	if in.FullName == "" {
		return nil, apperror.New("MISSING_NAME", "نام کامل لازم است", 400)
	}
	if len(in.Password) < 8 {
		return nil, apperror.New("WEAK_PASSWORD", "رمز عبور باید حداقل ۸ کاراکتر باشد", 400)
	}

	// مالک یا عضوی که مجوز «دعوت/ساخت کاربر» دارد (مسیر با tenant:member:invite محافظت می‌شود)
	if len(in.RoleIDs) == 0 {
		return nil, apperror.New("ROLE_REQUIRED", "نقش کاربر را انتخاب کنید", 400)
	}
	caller, err := uc.members.GetMember(ctx, tenantID, ownerID)
	if err != nil {
		return nil, err
	}
	if caller == nil || !caller.IsActive {
		return nil, apperror.ErrNotTenantMember
	}

	// اگر کاربری با این شماره/ایمیل از قبل هست، کاربر جدید نمی‌سازیم؛ فقط عضوش می‌کنیم.
	var targetUserID uuid.UUID
	var found bool
	if in.Phone != "" {
		if uid, verified, err := lookupVerifiedUser(ctx, uc.userLookup, in.Phone, ""); err == nil {
			if !verified {
				return nil, apperror.New("USER_NOT_VERIFIED",
					"کاربری با این شماره ثبت‌نام ناتمام دارد؛ از دعوت‌نامه استفاده کنید.", 409)
			}
			targetUserID, found = uid, true
		} else if !isUserNotFound(err) {
			return nil, err
		}
	}
	if !found && in.Email != "" {
		if uid, verified, err := lookupVerifiedUser(ctx, uc.userLookup, "", in.Email); err == nil {
			if !verified {
				return nil, apperror.New("USER_NOT_VERIFIED",
					"کاربری با این ایمیل ثبت‌نام ناتمام دارد؛ از دعوت‌نامه استفاده کنید.", 409)
			}
			targetUserID, found = uid, true
		} else if !isUserNotFound(err) {
			return nil, err
		}
	}

	if found {
		// اگر از قبل عضو فعال است → خطا
		existing, err := uc.members.GetMember(ctx, tenantID, targetUserID)
		if err != nil {
			return nil, err
		}
		if existing != nil && existing.IsActive {
			return nil, apperror.ErrUserAlreadyMember
		}
	}

	// بررسی سقف کاربران اشتراک
	used, limit, err := uc.members.SeatUsage(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if limit > 0 && used >= limit {
		return nil, apperror.ErrSeatLimitReached
	}

	// ساخت کاربر جدید در صورت نبودن
	if !found {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		uid, err := uc.creator.CreateVerifiedUser(ctx, in.Phone, in.Email, in.FullName, string(hash))
		if err != nil {
			return nil, err
		}
		targetUserID = uid
	}

	member, err := uc.members.AddMember(ctx, tenantID, targetUserID)
	if err != nil {
		return nil, err
	}
	if uc.roles != nil {
		if err := uc.roles.AssignRoles(ctx, tenantID, member.ID, in.RoleIDs); err != nil {
			return nil, err
		}
	}
	return member, nil
}
