package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/auth/internal_otp"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/sms"
	"golang.org/x/crypto/bcrypt"
)

type RegisterInput struct {
	Phone    string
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
// ۱. کاربر را در دیتابیس می‌سازد (is_verified=false)
// ۲. اگر موبایل قبلاً ثبت شده ولی verify نشده، اجازه می‌دهد (resend OTP)
// ۳. اگر موبایل قبلاً ثبت شده و verify شده، خطای duplicate
// ۴. کد OTP می‌سازد، در Redis ذخیره می‌کند، با SMS می‌فرستد
// ۵. توکن نمی‌دهد — کاربر باید verify کند
func (uc *RegisterUseCase) Execute(ctx context.Context, in RegisterInput) (*RegisterOutput, error) {
	// rate limit ساعتی قبل از هر چیز
	if err := uc.otpStore.CheckHourlyLimit(ctx, domain.OTPNamespaceRegistration, in.Phone, uc.cfg.HourlyLimit); err != nil {
		return nil, err
	}

	// hash رمز
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// آیا کاربر قبلاً وجود دارد؟
	existing, err := uc.users.GetByPhone(ctx, in.Phone)
	if err != nil && !errors.Is(err, apperror.ErrUserNotFound) {
		return nil, err
	}

	var userID string

	if existing != nil {
		// کاربر قبلاً verify شده → خطا
		if existing.IsPhoneVerified() {
			return nil, apperror.New("PHONE_ALREADY_VERIFIED",
				"this phone number is already registered", 409)
		}
		// در غیر اینصورت اجازه resend می‌دهیم
		userID = existing.ID.String()
	} else {
		// ساخت کاربر جدید
		user, err := uc.users.Create(ctx, &domain.CreateUserInput{
			Phone:        in.Phone,
			Email:        in.Email,
			PasswordHash: string(hash),
			FullName:     in.FullName,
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
			"failed to send verification code — please try again", 502).Wrap(err)
	}

	if err := uc.otpStore.SetResendCooldown(ctx, domain.OTPNamespaceRegistration, phone, uc.cfg.ResendCooldown); err != nil {
		return err
	}
	return nil
}
