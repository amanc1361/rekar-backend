package usecase

import (
	"context"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	jwtpkg "github.com/saas-accounting/backend/pkg/jwt"
)

type VerifyOTPInput struct {
	Phone string
	Code  string
}

type AuthTokens struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresIn  time.Duration
	RefreshExpiresIn time.Duration
}

type VerifyOTPOutput struct {
	User   *domain.User
	Tokens *AuthTokens
}

type VerifyOTPUseCase struct {
	users      domain.UserRepository
	otpStore   domain.OTPStore
	tokenStore domain.TokenStore
	jwtSvc     *jwtpkg.Service
}

func NewVerifyOTPUseCase(
	users domain.UserRepository,
	otpStore domain.OTPStore,
	tokenStore domain.TokenStore,
	jwtSvc *jwtpkg.Service,
) *VerifyOTPUseCase {
	return &VerifyOTPUseCase{
		users: users, otpStore: otpStore, tokenStore: tokenStore, jwtSvc: jwtSvc,
	}
}

// Execute بررسی OTP و در صورت موفقیت:
// ۱. علامت‌گذاری کاربر به عنوان verified
// ۲. صدور access + refresh token
func (uc *VerifyOTPUseCase) Execute(ctx context.Context, in VerifyOTPInput) (*VerifyOTPOutput, error) {
	record, err := uc.otpStore.GetOTP(ctx, domain.OTPNamespaceRegistration, in.Phone)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, apperror.New("OTP_NOT_FOUND",
			"no active verification code — please request a new one", 400)
	}

	// مقایسه constant-time
	if !secureEquals(record.Code, in.Code) {
		// افزایش شمارنده — اگر بیش از حد، خود تابع OTP را پاک می‌کند
		_, incErr := uc.otpStore.IncrementAttempts(ctx, domain.OTPNamespaceRegistration, in.Phone)
		if incErr != nil {
			return nil, incErr
		}
		return nil, apperror.New("OTP_INVALID", "invalid verification code", 400)
	}

	// کد درست بود — حذف OTP
	if err := uc.otpStore.DeleteOTP(ctx, domain.OTPNamespaceRegistration, in.Phone); err != nil {
		return nil, err
	}

	// یافتن کاربر
	user, err := uc.users.GetByPhone(ctx, in.Phone)
	if err != nil {
		return nil, err
	}
	if !user.CanLogin() {
		return nil, apperror.ErrAccountDisabled
	}

	// علامت‌گذاری verified (idempotent)
	if !user.IsPhoneVerified() {
		if err := uc.users.MarkPhoneVerified(ctx, user.ID); err != nil {
			return nil, err
		}
		now := time.Now()
		user.IsVerified = true
		user.PhoneVerifiedAt = &now
	}

	// صدور توکن
	tokens, err := issueTokens(ctx, user.ID, uc.tokenStore, uc.jwtSvc)
	if err != nil {
		return nil, err
	}

	// آخرین لاگین
	_ = uc.users.UpdateLastLogin(ctx, user.ID)

	return &VerifyOTPOutput{User: user, Tokens: tokens}, nil
}

// secureEquals مقایسه‌ای که زمان آن به محتوای رشته‌ها بستگی ندارد
// از حملات timing جلوگیری می‌کند
func secureEquals(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}
