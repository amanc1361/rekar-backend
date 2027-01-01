package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/auth/internal_otp"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/sms"
)

type ResendOTPInput struct {
	Phone string
}

type ResendOTPOutput struct {
	ExpiresIn time.Duration
}

type ResendOTPUseCase struct {
	users     domain.UserRepository
	otpStore  domain.OTPStore
	smsSender sms.Sender
	cfg       OTPConfig
}

func NewResendOTPUseCase(
	users domain.UserRepository,
	otpStore domain.OTPStore,
	smsSender sms.Sender,
	cfg OTPConfig,
) *ResendOTPUseCase {
	return &ResendOTPUseCase{users: users, otpStore: otpStore, smsSender: smsSender, cfg: cfg}
}

// Execute ارسال مجدد OTP — با rate limit
// شرایط ارسال:
// ۱. کاربر باید وجود داشته باشد
// ۲. اگر در cooldown است، خطا با باقی‌مانده زمان
// ۳. حد ساعتی نباید رد شده باشد
func (uc *ResendOTPUseCase) Execute(ctx context.Context, in ResendOTPInput) (*ResendOTPOutput, error) {
	// کاربر باید وجود داشته باشد
	user, err := uc.users.GetByPhone(ctx, in.Phone)
	if err != nil {
		// برای امنیت، خطای generic می‌دهیم تا نتوانند phone enumeration کنند
		if errors.Is(err, apperror.ErrUserNotFound) {
			return nil, apperror.New("OTP_RESEND_FAILED",
				"ارسال کد ممکن نشد — شماره موبایل را بررسی کنید", 400)
		}
		return nil, err
	}

	// ثبت‌نام ناتمام منقضی — ارسال مجدد کافی نیست، ثبت‌نام تازه لازم است
	if pendingExpired(user, time.Now()) {
		return nil, errRegistrationExpired()
	}

	// قبلاً verify شده — نیازی به resend نیست
	if user.IsPhoneVerified() {
		return nil, apperror.New("PHONE_ALREADY_VERIFIED",
			"این شماره موبایل قبلاً تأیید شده است", 400)
	}

	// cooldown چک
	remaining, err := uc.otpStore.CheckResendCooldown(ctx, domain.OTPNamespaceRegistration, in.Phone)
	if err != nil {
		return nil, err
	}
	if remaining > 0 {
		return nil, apperror.New("OTP_COOLDOWN",
			fmt.Sprintf("please wait %d seconds before requesting another code",
				int(remaining.Seconds())), 429)
	}

	// محدودیت ساعتی
	if err := uc.otpStore.CheckHourlyLimit(ctx, domain.OTPNamespaceRegistration, in.Phone, uc.cfg.HourlyLimit); err != nil {
		return nil, err
	}

	// تولید و ارسال
	code, err := internal_otp.Generate6Digit()
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := uc.otpStore.SaveOTP(ctx, domain.OTPNamespaceRegistration, in.Phone, code, uc.cfg.CodeTTL); err != nil {
		return nil, err
	}
	if err := uc.smsSender.SendOTP(ctx, in.Phone, code); err != nil {
		_ = uc.otpStore.DeleteOTP(ctx, domain.OTPNamespaceRegistration, in.Phone)
		return nil, apperror.New("SMS_DELIVERY_FAILED",
			"ارسال کد تأیید ناموفق بود", 502).Wrap(err)
	}
	if err := uc.otpStore.SetResendCooldown(ctx, domain.OTPNamespaceRegistration, in.Phone, uc.cfg.ResendCooldown); err != nil {
		return nil, err
	}

	return &ResendOTPOutput{ExpiresIn: uc.cfg.CodeTTL}, nil
}
