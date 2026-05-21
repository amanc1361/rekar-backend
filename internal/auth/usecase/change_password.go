package usecase

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/utils"
)

type ChangePasswordInput struct {
	OldPassword string
	NewPassword string
}

type ChangePasswordUseCase struct {
	users domain.UserRepository
}

func NewChangePasswordUseCase(users domain.UserRepository) *ChangePasswordUseCase {
	return &ChangePasswordUseCase{users: users}
}

func (uc *ChangePasswordUseCase) Execute(ctx context.Context, userID uuid.UUID, in ChangePasswordInput) error {
	user, err := uc.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if !utils.CheckPassword(in.OldPassword, user.PasswordHash) {
		return apperror.ErrWrongPassword
	}
	newHash, err := utils.HashPassword(in.NewPassword)
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("hash password: %w", err))
	}
	return uc.users.UpdatePassword(ctx, userID, newHash)
}
