package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/utils"
)

type ChangePasswordInput struct {
	OldPassword string
	NewPassword string
}

// ChangePasswordDeps وابستگی‌های ابطال نشست هنگام تغییر رمز.
// Tokens باید تزریق شود تا نشست‌های قبلی (از جمله نشست فعلی) باطل
// شوند و کاربر با رمز تازه دوباره وارد شود. SessionTTL عمر epoch
// ابطال است و باید دست‌کم عمر refresh token باشد.
type ChangePasswordDeps struct {
	Tokens     domain.TokenStore
	SessionTTL time.Duration
}

type ChangePasswordUseCase struct {
	users      domain.UserRepository
	tokens     domain.TokenStore
	sessionTTL time.Duration
}

func NewChangePasswordUseCase(users domain.UserRepository, deps ...ChangePasswordDeps) *ChangePasswordUseCase {
	uc := &ChangePasswordUseCase{users: users, sessionTTL: 7 * 24 * time.Hour}
	if len(deps) > 0 {
		uc.tokens = deps[0].Tokens
		if deps[0].SessionTTL > 0 {
			uc.sessionTTL = deps[0].SessionTTL
		}
	}
	return uc
}

func (uc *ChangePasswordUseCase) Execute(ctx context.Context, userID uuid.UUID, in ChangePasswordInput) error {
	user, err := uc.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if !user.HasPassword() {
		return errPasswordNotSet()
	}
	if !utils.CheckPassword(in.OldPassword, user.PasswordHash) {
		return apperror.ErrWrongPassword
	}
	newHash, err := utils.HashPassword(in.NewPassword)
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("hash password: %w", err))
	}
	// ابطال نشست‌ها پیش از تغییر رمز: اگر ابطال شکست بخورد رمز عوض
	// نمی‌شود و کاربر دوباره تلاش می‌کند؛ اگر تغییر رمز بعد از ابطال
	// شکست بخورد، فقط نشست‌ها مرده‌اند و رمز قبلی هنوز کار می‌کند.
	if uc.tokens != nil {
		if err := uc.tokens.RevokeAllUserSessions(ctx, userID, uc.sessionTTL); err != nil {
			return err
		}
	}
	return uc.users.UpdatePassword(ctx, userID, newHash)
}
