package usecase

import (
	"context"
	"fmt"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"golang.org/x/crypto/bcrypt"
)

// ── 3. ResetPassword: تنظیم رمز جدید با reset token ──────────────

type ResetPasswordInput struct {
	ResetToken  string
	NewPassword string
}

type ResetPasswordUseCase struct {
	users      domain.UserRepository
	resetStore domain.PasswordResetStore
	tokenStore domain.TokenStore // برای invalidate کردن session های قبلی
}

func NewResetPasswordUseCase(
	users domain.UserRepository,
	resetStore domain.PasswordResetStore,
	tokenStore domain.TokenStore,
) *ResetPasswordUseCase {
	return &ResetPasswordUseCase{
		users:      users,
		resetStore: resetStore,
		tokenStore: tokenStore,
	}
}

func (uc *ResetPasswordUseCase) Execute(ctx context.Context, in ResetPasswordInput) error {
	// ConsumeResetToken یک عملیات atomic (GETDEL) است:
	// همزمان توکن را می‌خواند و حذف می‌کند، تا یکبار-مصرف بودن تضمین شود.
	// اگر دو درخواست همزمان برسند، فقط یکی موفق خواهد شد.
	userID, err := uc.resetStore.ConsumeResetToken(ctx, in.ResetToken)
	if err != nil {
		return err
	}

	// hash رمز جدید
	hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("hash password: %w", err))
	}

	// به‌روزرسانی رمز در DB
	if err := uc.users.UpdatePassword(ctx, userID, string(hash)); err != nil {
		return err
	}

	// نکته امنیتی: تمام refresh token های قبلی این کاربر را invalidate نمی‌کنیم
	// چون نیاز به ایندکس روی userID داریم. در آینده اگر کاربر بخواهد همه session ها
	// را خروج بزند، endpoint جداگانه‌ای می‌توان داشت.

	return nil
}
