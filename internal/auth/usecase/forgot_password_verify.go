package usecase

import (
	"context"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const passwordResetTokenTTL = 10 * time.Minute

type ForgotPasswordVerifyInput struct {
	Phone string
	Code  string
}

type ForgotPasswordVerifyOutput struct {
	ResetToken string
	ExpiresIn  time.Duration
}

type ForgotPasswordVerifyUseCase struct {
	users      domain.UserRepository
	otpStore   domain.OTPStore
	resetStore domain.PasswordResetStore
}

func NewForgotPasswordVerifyUseCase(
	users domain.UserRepository,
	otpStore domain.OTPStore,
	resetStore domain.PasswordResetStore,
) *ForgotPasswordVerifyUseCase {
	return &ForgotPasswordVerifyUseCase{users: users, otpStore: otpStore, resetStore: resetStore}
}

// Execute بررسی OTP و در صورت موفقیت، صدور reset token موقت
// reset token برای 10 دقیقه معتبر است و فقط یکبار قابل استفاده
func (uc *ForgotPasswordVerifyUseCase) Execute(ctx context.Context, in ForgotPasswordVerifyInput) (*ForgotPasswordVerifyOutput, error) {
	record, err := uc.otpStore.GetOTP(ctx, domain.OTPNamespacePasswordReset, in.Phone)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, apperror.New("OTP_NOT_FOUND",
			"کد بازیابی فعال موجود نیست — کد جدید درخواست کنید", 400)
	}

	if !secureEquals(record.Code, in.Code) {
		_, incErr := uc.otpStore.IncrementAttempts(ctx, domain.OTPNamespacePasswordReset, in.Phone)
		if incErr != nil {
			return nil, incErr
		}
		return nil, apperror.New("OTP_INVALID", "کد بازیابی نامعتبر است", 400)
	}

	if err := uc.otpStore.DeleteOTP(ctx, domain.OTPNamespacePasswordReset, in.Phone); err != nil {
		return nil, err
	}

	user, err := uc.users.GetByPhone(ctx, in.Phone)
	if err != nil {
		return nil, err
	}
	if !user.CanLogin() {
		return nil, apperror.ErrAccountDisabled
	}

	token, err := uc.resetStore.CreateResetToken(ctx, user.ID, passwordResetTokenTTL)
	if err != nil {
		return nil, err
	}

	return &ForgotPasswordVerifyOutput{
		ResetToken: token,
		ExpiresIn:  passwordResetTokenTTL,
	}, nil
}
