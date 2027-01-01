package usecase

import (
	"context"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	jwtpkg "github.com/saas-accounting/backend/pkg/jwt"
	"golang.org/x/crypto/bcrypt"
)

type VerifyOTPInput struct {
	Phone string
	Code  string
	// Password رمز حساب است و فقط همین‌جا، هم‌زمان با اثبات مالکیت
	// شماره، تنظیم می‌شود. اگر خالی باشد حساب تأیید می‌شود ولی بدون
	// رمز می‌ماند (رمز ثبت تأییدنشده هرگز معتبر نمی‌شود) و کاربر باید
	// با بازیابی رمز، رمز بگذارد؛ پاسخ password_set=false دارد.
	Password string
	// FullName/Email اختیاری‌اند و اگر بیایند مشخصات ثبت تأییدنشده را
	// هنگام تأیید بازنویسی می‌کنند.
	FullName string
	Email    string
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
// ۱. علامت‌گذاری کاربر به عنوان verified و تنظیم رمزِ همین درخواست
//
//	در یک UPDATE اتمیک (رمز قبلیِ ثبت تأییدنشده پاک می‌شود)
//
// ۲. صدور access + refresh token
func (uc *VerifyOTPUseCase) Execute(ctx context.Context, in VerifyOTPInput) (*VerifyOTPOutput, error) {
	if in.Password != "" && len(in.Password) < 8 {
		return nil, apperror.New("WEAK_PASSWORD",
			"رمز عبور باید حداقل ۸ کاراکتر باشد", 400)
	}

	record, err := uc.otpStore.GetOTP(ctx, domain.OTPNamespaceRegistration, in.Phone)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, apperror.New("OTP_NOT_FOUND",
			"کد تأیید فعال موجود نیست — کد جدید درخواست کنید", 400)
	}

	// مقایسه constant-time
	if !secureEquals(record.Code, in.Code) {
		// افزایش شمارنده — اگر بیش از حد، خود تابع OTP را پاک می‌کند
		_, incErr := uc.otpStore.IncrementAttempts(ctx, domain.OTPNamespaceRegistration, in.Phone)
		if incErr != nil {
			return nil, incErr
		}
		return nil, apperror.New("OTP_INVALID", "کد تأیید نامعتبر است", 400)
	}

	// یافتن کاربر
	user, err := uc.users.GetByPhone(ctx, in.Phone)
	if err != nil {
		return nil, err
	}
	if !user.CanLogin() {
		return nil, apperror.ErrAccountDisabled
	}

	if !user.IsPhoneVerified() {
		// ثبت‌نام ناتمام منقضی باید از نو شروع شود تا مشخصات و رمز
		// روی درخواست تازهٔ صاحب شماره سوار شود
		if pendingExpired(user, time.Now()) {
			_ = uc.otpStore.DeleteOTP(ctx, domain.OTPNamespaceRegistration, in.Phone)
			return nil, errRegistrationExpired()
		}
		passwordHash := ""
		if in.Password != "" {
			hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
			if err != nil {
				return nil, apperror.ErrInternal.Wrap(err)
			}
			passwordHash = string(hash)
		}
		if err := uc.users.CompletePhoneVerification(ctx, user.ID, passwordHash, in.FullName, in.Email); err != nil {
			return nil, err
		}
		now := time.Now()
		user.IsVerified = true
		user.PhoneVerifiedAt = &now
		user.PasswordHash = passwordHash
		if in.FullName != "" {
			user.FullName = in.FullName
		}
		if in.Email != "" {
			email := in.Email
			user.Email = &email
		}
	}
	// کاربر از قبل تأییدشده: رمز با این مسیر عوض نمی‌شود (بازیابی رمز
	// مسیر خودش را دارد) و فقط توکن صادر می‌شود.

	// کد درست بود و مصرف شد — حذف OTP (خطای حذف، تأیید انجام‌شده را
	// برنمی‌گرداند؛ کد با TTL و سقف تلاش محدود است)
	_ = uc.otpStore.DeleteOTP(ctx, domain.OTPNamespaceRegistration, in.Phone)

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
