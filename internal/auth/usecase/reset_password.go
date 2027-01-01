package usecase

import (
	"context"
	"fmt"
	"time"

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
	tokenStore domain.TokenStore // برای ابطال همهٔ نشست‌های قبلی
	sessionTTL time.Duration     // عمر epoch ابطال؛ دست‌کم عمر refresh token
}

// NewResetPasswordUseCase — sessionTTL اختیاری است (پیش‌فرض ۷ روز،
// برابر عمر پیش‌فرض refresh token).
func NewResetPasswordUseCase(
	users domain.UserRepository,
	resetStore domain.PasswordResetStore,
	tokenStore domain.TokenStore,
	sessionTTL ...time.Duration,
) *ResetPasswordUseCase {
	uc := &ResetPasswordUseCase{
		users:      users,
		resetStore: resetStore,
		tokenStore: tokenStore,
		sessionTTL: 7 * 24 * time.Hour,
	}
	if len(sessionTTL) > 0 && sessionTTL[0] > 0 {
		uc.sessionTTL = sessionTTL[0]
	}
	return uc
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

	// ابطال همهٔ نشست‌های قبلی پیش از تغییر رمز: نشست دزدیده‌شده با
	// بازیابی رمز می‌میرد. اگر ابطال شکست بخورد رمز عوض نمی‌شود؛
	// اگر تغییر رمز شکست بخورد، کاربر بازیابی را از نو انجام می‌دهد.
	if uc.tokenStore != nil {
		if err := uc.tokenStore.RevokeAllUserSessions(ctx, userID, uc.sessionTTL); err != nil {
			return err
		}
	}

	return uc.users.UpdatePassword(ctx, userID, string(hash))
}
