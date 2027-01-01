package usecase

import (
	"context"
	"errors"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	jwtpkg "github.com/saas-accounting/backend/pkg/jwt"
	"golang.org/x/crypto/bcrypt"
)

type LoginInput struct {
	Phone    string
	Password string
}

type LoginOutput struct {
	User   *domain.User
	Tokens *AuthTokens
}

type LoginUseCase struct {
	users      domain.UserRepository
	tokenStore domain.TokenStore
	jwtSvc     *jwtpkg.Service
	guard      domain.LoginGuard
}

// NewLoginUseCase — guard اختیاری است؛ بدون آن قفل حسابی در حافظهٔ
// همین نمونه کار می‌کند. برای چند نمونهٔ سرور، نسخهٔ Redis تزریق شود.
func NewLoginUseCase(
	users domain.UserRepository,
	tokenStore domain.TokenStore,
	jwtSvc *jwtpkg.Service,
	guard ...domain.LoginGuard,
) *LoginUseCase {
	uc := &LoginUseCase{users: users, tokenStore: tokenStore, jwtSvc: jwtSvc, guard: NewMemoryLoginGuard()}
	if len(guard) > 0 && guard[0] != nil {
		uc.guard = guard[0]
	}
	return uc
}

// dummyHash برای یکسان‌کردن زمان پاسخ شمارهٔ ناشناخته با رمز اشتباه
// (جلوگیری از شمارش شماره‌های ثبت‌شده از روی زمان پاسخ).
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equalization-dummy"), bcrypt.DefaultCost)

func (uc *LoginUseCase) Execute(ctx context.Context, in LoginInput) (*LoginOutput, error) {
	// قفل حسابی، علاوه بر محدودیت IP در middleware. خطای خودِ guard
	// (مثلاً قطعی Redis) ورود را نمی‌بندد؛ رمز همچنان لازم است و
	// محدودیت IP سر جایش است.
	if retryAfter, err := uc.guard.CheckLocked(ctx, in.Phone); err == nil && retryAfter > 0 {
		return nil, errAccountLocked(retryAfter)
	}

	user, err := uc.users.GetByPhone(ctx, in.Phone)
	if err != nil {
		if errors.Is(err, apperror.ErrUserNotFound) {
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
			_ = uc.guard.RecordFailure(ctx, in.Phone)
		}
		// یکسان کردن خطای not-found با bad-credentials برای جلوگیری از enumeration
		return nil, apperror.ErrInvalidCredentials
	}

	// ثبت تأییدنشده هیچ دسترسی‌ای نمی‌سازد و رمز آن هرگز بررسی نمی‌شود
	// (رمز معتبر فقط هنگام تأیید شماره تنظیم شده است).
	if !user.IsPhoneVerified() {
		return nil, errPhoneNotVerified()
	}
	if !user.CanLogin() {
		return nil, apperror.ErrAccountDisabled
	}
	if !user.HasPassword() {
		return nil, errPasswordNotSet()
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)); err != nil {
		_ = uc.guard.RecordFailure(ctx, in.Phone)
		return nil, apperror.ErrInvalidCredentials
	}

	_ = uc.guard.RecordSuccess(ctx, in.Phone)

	tokens, err := issueTokens(ctx, user.ID, uc.tokenStore, uc.jwtSvc)
	if err != nil {
		return nil, err
	}

	_ = uc.users.UpdateLastLogin(ctx, user.ID)
	return &LoginOutput{User: user, Tokens: tokens}, nil
}
