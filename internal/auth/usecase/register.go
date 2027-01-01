package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/auth/internal_otp"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/sms"
)

type RegisterInput struct {
	Phone string
	// Password در این مرحله فقط برای سازگاری رابط پذیرفته می‌شود و
	// ذخیره نمی‌شود؛ رمز معتبر هنگام تأیید شماره (verify-otp) تنظیم
	// می‌شود تا رمزِ ثبتِ تأییدنشده هیچ‌وقت وارد حساب تأییدشده نشود.
	Password string
	FullName string
	Email    string // اختیاری
}

type RegisterOutput struct {
	UserID    string
	Phone     string
	OTPSentAt time.Time
	ExpiresIn time.Duration // باقی‌مانده اعتبار OTP
}

type RegisterUseCase struct {
	users     domain.UserRepository
	otpStore  domain.OTPStore
	smsSender sms.Sender
	cfg       OTPConfig
}

func NewRegisterUseCase(
	users domain.UserRepository,
	otpStore domain.OTPStore,
	smsSender sms.Sender,
	cfg OTPConfig,
) *RegisterUseCase {
	return &RegisterUseCase{users: users, otpStore: otpStore, smsSender: smsSender, cfg: cfg}
}

// Execute ثبت‌نام:
// ۱. اگر شماره قبلاً تأیید شده باشد خطای duplicate می‌دهد.
// ۲. اگر ثبت‌نام تأییدنشده‌ای هست (تازه یا منقضی)، با مشخصات همین
//
//	درخواست بازنویسی و رمز ذخیره‌شدهٔ قبلی پاک می‌شود؛ وگرنه ردیف
//	تأییدنشدهٔ تازه بدون رمز ساخته می‌شود.
//
// ۳. کد OTP می‌سازد، در Redis ذخیره می‌کند، با SMS می‌فرستد.
// ۴. توکن نمی‌دهد و هیچ دسترسی‌ای نمی‌سازد — کاربر باید verify کند و
//
//	رمز را همان‌جا تنظیم کند.
func (uc *RegisterUseCase) Execute(ctx context.Context, in RegisterInput) (*RegisterOutput, error) {
	// rate limit ساعتی قبل از هر چیز
	if err := uc.otpStore.CheckHourlyLimit(ctx, domain.OTPNamespaceRegistration, in.Phone, uc.cfg.HourlyLimit); err != nil {
		return nil, err
	}
	// cooldown ارسال کد — ثبت‌نام دوباره نباید راه دورزدن cooldown
	// ارسال مجدد و بمباران پیامکی شمارهٔ دیگری باشد
	remaining, err := uc.otpStore.CheckResendCooldown(ctx, domain.OTPNamespaceRegistration, in.Phone)
	if err != nil {
		return nil, err
	}
	if remaining > 0 {
		return nil, apperror.New("OTP_COOLDOWN",
			fmt.Sprintf("please wait %d seconds before requesting another code",
				int(remaining.Seconds())), 429)
	}

	// آیا کاربر قبلاً وجود دارد؟
	existing, err := uc.users.GetByPhone(ctx, in.Phone)
	if err != nil && !errors.Is(err, apperror.ErrUserNotFound) {
		return nil, err
	}

	var userID string

	if existing != nil {
		if existing.IsPhoneVerified() {
			return nil, apperror.New("PHONE_ALREADY_VERIFIED",
				"این شماره موبایل قبلاً ثبت شده است", 409)
		}
		// ثبت‌نام تأییدنشده (حتی منقضی) با مشخصات صاحب واقعی شماره که
		// حالا درخواست داده بازنویسی می‌شود؛ نام/ایمیل/رمز کاشته‌شدهٔ
		// قبلی نمی‌ماند.
		if err := uc.users.ReleaseUnverifiedEmail(ctx, in.Email, existing.ID); err != nil {
			return nil, err
		}
		if err := uc.users.UpdatePendingRegistration(ctx, existing.ID, in.FullName, in.Email); err != nil {
			return nil, err
		}
		userID = existing.ID.String()
	} else {
		if err := uc.users.ReleaseUnverifiedEmail(ctx, in.Email, uuid.Nil); err != nil {
			return nil, err
		}
		user, err := uc.users.Create(ctx, &domain.CreateUserInput{
			Phone:    in.Phone,
			Email:    in.Email,
			FullName: in.FullName,
			// PasswordHash عمداً خالی است؛ رمز هنگام تأیید شماره تنظیم می‌شود
		})
		if err != nil {
			return nil, err
		}
		userID = user.ID.String()
	}

	// تولید و ارسال OTP
	if err := uc.sendNewOTP(ctx, in.Phone); err != nil {
		return nil, err
	}

	return &RegisterOutput{
		UserID:    userID,
		Phone:     in.Phone,
		OTPSentAt: time.Now(),
		ExpiresIn: uc.cfg.CodeTTL,
	}, nil
}

// sendNewOTP کد جدید می‌سازد، ذخیره می‌کند، می‌فرستد
// و cooldown را تنظیم می‌کند
func (uc *RegisterUseCase) sendNewOTP(ctx context.Context, phone string) error {
	code, err := internal_otp.Generate6Digit()
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if err := uc.otpStore.SaveOTP(ctx, domain.OTPNamespaceRegistration, phone, code, uc.cfg.CodeTTL); err != nil {
		return err
	}

	if err := uc.smsSender.SendOTP(ctx, phone, code); err != nil {
		// اگر SMS fail شد، OTP را پاک کنیم تا کاربر گیر نکند
		_ = uc.otpStore.DeleteOTP(ctx, domain.OTPNamespaceRegistration, phone)
		return apperror.New("SMS_DELIVERY_FAILED",
			"ارسال کد تأیید ناموفق بود — لطفاً دوباره تلاش کنید", 502).Wrap(err)
	}

	if err := uc.otpStore.SetResendCooldown(ctx, domain.OTPNamespaceRegistration, phone, uc.cfg.ResendCooldown); err != nil {
		return err
	}
	return nil
}
