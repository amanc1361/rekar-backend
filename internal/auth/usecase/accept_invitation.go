package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/jwt"
	"golang.org/x/crypto/bcrypt"
)

// InvitationStore واسط: backend tenant.InvitationRepository را به این UC وصل می‌کند
// با adapter pattern (مثل سایر cross-module dependencies)
type InvitationStore interface {
	GetByToken(ctx context.Context, token string) (*Invitation, error)
	MarkAccepted(ctx context.Context, invitationID, userID uuid.UUID) error
}

// Invitation نمای ساده‌شده (DTO داخلی)
type Invitation struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	Phone    string
	Email    string
	FullName string
	// Channel کانال ارسال لینک است: "sms" یا "email". فقط کانال پیامکی
	// مالکیت شماره را ثابت می‌کند. خالی یعنی آداپتور هنوز کانال را
	// نمی‌رساند و رفتار قبلی (لینک رسیده به شماره) فرض می‌شود.
	Channel    string
	ExpiresAt  time.Time
	AcceptedAt *time.Time
	RevokedAt  *time.Time
	RoleIDs    []uuid.UUID // نقش‌های انتخاب‌شده هنگام دعوت
}

// TenantAdder واسط: عضو کردن user جدید به tenant
type TenantAdder interface {
	AddMember(ctx context.Context, tenantID, userID uuid.UUID) (memberID uuid.UUID, err error)
	AssignDefaultRole(ctx context.Context, tenantID, memberID uuid.UUID) error
	AssignRoles(ctx context.Context, tenantID, memberID uuid.UUID, roleIDs []uuid.UUID) error
}

// AcceptInvitationInput
type AcceptInvitationInput struct {
	Token    string
	Password string
	FullName string // اگر invitation نام نداشت
}

// AcceptInvitationOutput
type AcceptInvitationOutput struct {
	UserID       uuid.UUID
	AccessToken  string
	RefreshToken string
	TenantID     uuid.UUID
}

// AcceptInvitationDeps وابستگی‌های اختیاری پذیرش دعوت.
// Tokens برای ذخیرهٔ refresh token لازم است (بدون آن refresh صادرشده
// در Redis نیست و تمدید نشست شکست می‌خورد). Guard حدس رمز حساب موجود
// را با همان قفل ورود محدود می‌کند.
type AcceptInvitationDeps struct {
	Tokens domain.TokenStore
	Guard  domain.LoginGuard
}

type AcceptInvitationUseCase struct {
	users       domain.UserRepository
	invitations InvitationStore
	tenants     TenantAdder
	jwtSvc      *jwt.Service
	tokens      domain.TokenStore
	guard       domain.LoginGuard
}

func NewAcceptInvitationUseCase(
	users domain.UserRepository,
	invitations InvitationStore,
	tenants TenantAdder,
	jwtSvc *jwt.Service,
	deps ...AcceptInvitationDeps,
) *AcceptInvitationUseCase {
	uc := &AcceptInvitationUseCase{
		users:       users,
		invitations: invitations,
		tenants:     tenants,
		jwtSvc:      jwtSvc,
		guard:       NewMemoryLoginGuard(),
	}
	if len(deps) > 0 {
		uc.tokens = deps[0].Tokens
		if deps[0].Guard != nil {
			uc.guard = deps[0].Guard
		}
	}
	return uc
}

// Execute:
//
//	۱. token را اعتبارسنجی می‌کند
//	۲. اگر حساب تأییدشده‌ای با شماره/ایمیل دعوت هست، دارندهٔ لینک فقط
//	   با رمز همان حساب پذیرفته و وارد می‌شود؛ لینک به‌تنهایی هرگز
//	   به‌جای کاربر موجود وارد نمی‌شود و دعوت هم مصرف نمی‌شود.
//	۳. اگر فقط ثبت‌نام تأییدنشده‌ای با همان شماره هست و لینک با پیامک
//	   به آن شماره رسیده، همان ثبت‌نام با رمز فرم کامل و تأیید می‌شود
//	   (رمز کاشته‌شدهٔ قبلی پاک می‌شود).
//	۴. اگر کاربری نیست، user جدید با phone_verified ساخته می‌شود
//	   (توکن از طریق SMS رسیده، تأیید phone implicit است).
//	۵. عضو tenant می‌کند و JWT برای auto-login صادر می‌کند.
func (uc *AcceptInvitationUseCase) Execute(
	ctx context.Context, in AcceptInvitationInput,
) (*AcceptInvitationOutput, error) {
	inv, err := uc.validInvitation(ctx, in.Token)
	if err != nil {
		return nil, err
	}

	// اعتبار رمز عبور
	if len(in.Password) < 8 {
		return nil, apperror.New("WEAK_PASSWORD",
			"رمز عبور باید حداقل ۸ کاراکتر باشد", 400)
	}

	// نام: از invitation یا input
	fullName := strings.TrimSpace(in.FullName)
	if fullName == "" {
		fullName = strings.TrimSpace(inv.FullName)
	}
	if fullName == "" {
		return nil, apperror.New("MISSING_NAME", "نام کامل لازم است", 400)
	}

	byPhone, byEmail, err := uc.lookupInvitee(ctx, inv)
	if err != nil {
		return nil, err
	}
	// شماره و ایمیل دعوت به دو حساب متفاوت می‌رسند: معلوم نیست دعوت
	// برای کدام است؛ هیچ‌کدام عضو نمی‌شوند.
	if byPhone != nil && byEmail != nil && byPhone.ID != byEmail.ID {
		return nil, errInvitationIdentityMismatch()
	}
	// ایمیل به حسابی با شمارهٔ دیگر می‌رسد ولی دعوت شماره هم دارد:
	// حساب شمارهٔ دعوت‌شده این نیست.
	if byPhone == nil && byEmail != nil && inv.Phone != "" && byEmail.Phone != inv.Phone {
		return nil, errInvitationIdentityMismatch()
	}

	existing := byPhone
	if existing == nil {
		existing = byEmail
	}
	phoneProven := inv.Phone != "" && inv.Channel != "email" &&
		(byPhone != nil || existing == nil)

	var user *domain.User
	switch {
	case existing != nil && existing.IsPhoneVerified():
		// حساب موجود: اثبات هویت با رمز همان حساب لازم است
		user, err = uc.acceptAsExistingUser(ctx, existing, in.Password, phoneProven)
		if err != nil {
			return nil, err
		}
	case existing != nil:
		// ثبت‌نام تأییدنشده: فقط وقتی لینک مالکیت شماره را ثابت کند
		// (دعوت پیامکی به همان شماره) کامل می‌شود؛ تطابق ایمیلیِ تنها
		// کافی نیست، چون ایمیل تأیید نشده و شماره ثابت نشده است.
		if byPhone == nil || !phoneProven {
			return nil, apperror.New("INVITATION_PHONE_VERIFICATION_REQUIRED",
				"ابتدا شماره موبایل خود را از طریق ثبت‌نام تأیید کنید و بعد دعوت را بپذیرید", 403)
		}
		user, err = uc.completePendingRegistration(ctx, existing, fullName, in.Password)
		if err != nil {
			return nil, err
		}
	default:
		// کاربر تازه: ساخت حساب به شماره نیاز دارد (ورود با شماره است)
		if inv.Phone == "" {
			return nil, apperror.New("INVITATION_PHONE_REQUIRED",
				"برای ساخت حساب شماره موبایل لازم است — ابتدا ثبت‌نام کنید و بعد دعوت را بپذیرید", 400)
		}
		if !phoneProven {
			return nil, apperror.New("INVITATION_PHONE_VERIFICATION_REQUIRED",
				"ابتدا شماره موبایل خود را از طریق ثبت‌نام تأیید کنید و بعد دعوت را بپذیرید", 403)
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if err := uc.users.ReleaseUnverifiedEmail(ctx, inv.Email, uuid.Nil); err != nil {
			return nil, err
		}
		user, err = uc.users.CreateVerified(ctx, &domain.CreateUserInput{
			Phone:        inv.Phone,
			Email:        inv.Email,
			PasswordHash: string(hash),
			FullName:     fullName,
		})
		if err != nil {
			return nil, err
		}
	}

	// عضو tenant — اگر قبلاً عضو شده، خطایی نمی‌دهد (idempotent)
	memberID, err := uc.tenants.AddMember(ctx, inv.TenantID, user.ID)
	if err != nil {
		return nil, err
	}
	// نقش‌های انتخاب‌شده در دعوت (دعوت‌های پیشین بی‌نقش: نقش پیش‌فرض)
	if len(inv.RoleIDs) > 0 {
		if err := uc.tenants.AssignRoles(ctx, inv.TenantID, memberID, inv.RoleIDs); err != nil {
			return nil, err
		}
	} else {
		_ = uc.tenants.AssignDefaultRole(ctx, inv.TenantID, memberID)
	}

	// علامت‌گذاری invitation به‌عنوان پذیرفته‌شده
	_ = uc.invitations.MarkAccepted(ctx, inv.ID, user.ID)

	// JWT برای auto-login؛ refresh در Redis ذخیره می‌شود تا تمدید کار کند
	if uc.tokens != nil {
		tokens, err := issueTokens(ctx, user.ID, uc.tokens, uc.jwtSvc)
		if err != nil {
			return nil, err
		}
		return &AcceptInvitationOutput{
			UserID:       user.ID,
			AccessToken:  tokens.AccessToken,
			RefreshToken: tokens.RefreshToken,
			TenantID:     inv.TenantID,
		}, nil
	}
	access, err := uc.jwtSvc.GenerateAccess(user.ID.String())
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	refresh, err := uc.jwtSvc.GenerateRefresh(user.ID.String())
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return &AcceptInvitationOutput{
		UserID:       user.ID,
		AccessToken:  access,
		RefreshToken: refresh,
		TenantID:     inv.TenantID,
	}, nil
}

// acceptAsExistingUser — پذیرش دعوت برای حساب تأییدشدهٔ موجود فقط با
// رمز همان حساب. حساب بدون رمز فقط وقتی لینک مالکیت شماره را ثابت
// کند می‌تواند همین‌جا رمز بگذارد؛ در غیر این صورت اول بازیابی رمز.
func (uc *AcceptInvitationUseCase) acceptAsExistingUser(
	ctx context.Context, existing *domain.User, password string, phoneProven bool,
) (*domain.User, error) {
	if !existing.CanLogin() {
		return nil, apperror.ErrAccountDisabled
	}
	if !existing.HasPassword() {
		if !phoneProven {
			return nil, errPasswordNotSet()
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if err := uc.users.UpdatePassword(ctx, existing.ID, string(hash)); err != nil {
			return nil, err
		}
		existing.PasswordHash = string(hash)
		return existing, nil
	}
	if retryAfter, err := uc.guard.CheckLocked(ctx, existing.Phone); err == nil && retryAfter > 0 {
		return nil, errAccountLocked(retryAfter)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(existing.PasswordHash), []byte(password)); err != nil {
		_ = uc.guard.RecordFailure(ctx, existing.Phone)
		return nil, apperror.New("EXISTING_ACCOUNT_PASSWORD_MISMATCH",
			"این شماره قبلاً در ریکار ثبت شده است — رمز فعلی همان حساب را وارد کنید", 401)
	}
	_ = uc.guard.RecordSuccess(ctx, existing.Phone)
	return existing, nil
}

// completePendingRegistration — ثبت‌نام تأییدنشده با رمز فرم دعوت کامل
// می‌شود؛ نام از فرم/دعوت و رمز کاشته‌شدهٔ قبلی پاک می‌شود.
func (uc *AcceptInvitationUseCase) completePendingRegistration(
	ctx context.Context, existing *domain.User, fullName, password string,
) (*domain.User, error) {
	if !existing.CanLogin() {
		return nil, apperror.ErrAccountDisabled
	}
	email := ""
	if existing.Email != nil {
		email = *existing.Email
	}
	if err := uc.users.ReleaseUnverifiedEmail(ctx, email, existing.ID); err != nil {
		return nil, err
	}
	if err := uc.users.UpdatePendingRegistration(ctx, existing.ID, fullName, email); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := uc.users.CompletePhoneVerification(ctx, existing.ID, string(hash), fullName, email); err != nil {
		return nil, err
	}
	now := time.Now()
	existing.FullName = fullName
	existing.IsVerified = true
	existing.PhoneVerifiedAt = &now
	existing.PasswordHash = string(hash)
	return existing, nil
}

func errInvitationIdentityMismatch() error {
	return apperror.New("INVITATION_IDENTITY_MISMATCH",
		"شماره موبایل و ایمیل این دعوت‌نامه به یک حساب نمی‌رسند — با دعوت‌کننده هماهنگ کنید", 409)
}

// lookupInvitee کاربر را جدا با شماره و جدا با ایمیل پیدا می‌کند تا
// ناهمخوانی دو شناسه دیده شود.
func (uc *AcceptInvitationUseCase) lookupInvitee(
	ctx context.Context, inv *Invitation,
) (byPhone, byEmail *domain.User, err error) {
	if inv.Phone != "" {
		u, err := uc.users.GetByPhone(ctx, inv.Phone)
		if err != nil && !errors.Is(err, apperror.ErrUserNotFound) {
			return nil, nil, err
		}
		byPhone = u
	}
	if inv.Email != "" {
		u, err := uc.users.GetByEmail(ctx, inv.Email)
		if err != nil && !errors.Is(err, apperror.ErrUserNotFound) {
			return nil, nil, err
		}
		byEmail = u
	}
	return byPhone, byEmail, nil
}

func (uc *AcceptInvitationUseCase) validInvitation(ctx context.Context, token string) (*Invitation, error) {
	if strings.TrimSpace(token) == "" {
		return nil, apperror.New("INVALID_TOKEN", "توکن دعوت نامعتبر است", 400)
	}
	inv, err := uc.invitations.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if inv.AcceptedAt != nil {
		return nil, apperror.New("INVITATION_USED",
			"این دعوت‌نامه قبلاً استفاده شده است", 409)
	}
	if inv.RevokedAt != nil {
		return nil, apperror.New("INVITATION_REVOKED",
			"این دعوت‌نامه لغو شده است", 410)
	}
	if time.Now().After(inv.ExpiresAt) {
		return nil, apperror.New("INVITATION_EXPIRED",
			"این دعوت‌نامه منقضی شده است", 410)
	}
	return inv, nil
}

// GetInvitationInfo برای نمایش صفحه‌ی پذیرش بدون نیاز به submit
func (uc *AcceptInvitationUseCase) GetInvitationInfo(
	ctx context.Context, token string,
) (*Invitation, error) {
	return uc.validInvitation(ctx, token)
}

// HasExistingVerifiedAccount — آیا حساب تأییدشده‌ای با شناسه‌های دعوت
// هست؟ صفحهٔ پذیرش با این می‌داند رمز فعلی حساب را بخواهد، نه رمز تازه.
// فقط دارندهٔ لینک دعوت این پاسخ را می‌بیند.
func (uc *AcceptInvitationUseCase) HasExistingVerifiedAccount(
	ctx context.Context, inv *Invitation,
) bool {
	byPhone, byEmail, err := uc.lookupInvitee(ctx, inv)
	if err != nil {
		return false
	}
	return (byPhone != nil && byPhone.IsPhoneVerified()) ||
		(byEmail != nil && byEmail.IsPhoneVerified())
}
