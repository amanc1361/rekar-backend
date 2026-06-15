package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/auth/internal_otp"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/sms"
)

type ForgotPasswordRequestInput struct {
	Phone string
}

type ForgotPasswordRequestOutput struct {
	ExpiresIn time.Duration
}

type ForgotPasswordRequestUseCase struct {
	users     domain.UserRepository
	otpStore  domain.OTPStore
	smsSender sms.Sender
	cfg       OTPConfig
}

func NewForgotPasswordRequestUseCase(
	users domain.UserRepository,
	otpStore domain.OTPStore,
	smsSender sms.Sender,
	cfg OTPConfig,
) *ForgotPasswordRequestUseCase {
	return &ForgotPasswordRequestUseCase{users: users, otpStore: otpStore, smsSender: smsSender, cfg: cfg}
}

// Execute درخواست reset:
// — همیشه پاسخ موفقیت می‌دهد (enumeration protection)
// — اگر کاربر وجود ندارد، هیچ SMS نمی‌فرستد ولی همان پاسخ را می‌دهد
// — اگر کاربر هست و verified است، OTP می‌فرستد
// — اگر کاربر verified نیست، می‌گوید (چون قبلاً phone-verification نشده)
func (uc *ForgotPasswordRequestUseCase) Execute(ctx context.Context, in ForgotPasswordRequestInput) (*ForgotPasswordRequestOutput, error) {
	if err := uc.otpStore.CheckHourlyLimit(ctx, domain.OTPNamespacePasswordReset, in.Phone, uc.cfg.HourlyLimit); err != nil {
		return nil, err
	}

	remaining, err := uc.otpStore.CheckResendCooldown(ctx, domain.OTPNamespacePasswordReset, in.Phone)
	if err != nil {
		return nil, err
	}
	if remaining > 0 {
		return nil, apperror.New("RESEND_COOLDOWN_ACTIVE",
			"لطفاً قبل از درخواست کد جدید کمی صبر کنید", 429)
	}

	user, err := uc.users.GetByPhone(ctx, in.Phone)
	if err != nil && !errors.Is(err, apperror.ErrUserNotFound) {
		return nil, err
	}

	if user == nil {
		// enumeration protection
		return &ForgotPasswordRequestOutput{ExpiresIn: uc.cfg.CodeTTL}, nil
	}

	if !user.IsPhoneVerified() {
		return nil, apperror.New("PHONE_NOT_VERIFIED",
			"ابتدا شماره موبایل خود را از طریق فرایند ثبت‌نام تأیید کنید", 403)
	}

	code, err := internal_otp.Generate6Digit()
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	if err := uc.otpStore.SaveOTP(ctx, domain.OTPNamespacePasswordReset, in.Phone, code, uc.cfg.CodeTTL); err != nil {
		return nil, err
	}

	if err := uc.smsSender.SendOTP(ctx, in.Phone, code); err != nil {
		_ = uc.otpStore.DeleteOTP(ctx, domain.OTPNamespacePasswordReset, in.Phone)
		return nil, apperror.New("SMS_DELIVERY_FAILED",
			"ارسال کد بازیابی ناموفق بود — لطفاً دوباره تلاش کنید", 502).Wrap(err)
	}

	if err := uc.otpStore.SetResendCooldown(ctx, domain.OTPNamespacePasswordReset, in.Phone, uc.cfg.ResendCooldown); err != nil {
		return nil, err
	}

	return &ForgotPasswordRequestOutput{ExpiresIn: uc.cfg.CodeTTL}, nil
}
