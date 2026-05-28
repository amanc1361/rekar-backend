package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type UpdateProfileInput struct {
	FullName  *string
	Email     *string
	AvatarURL *string
}

type UpdateProfileUseCase struct {
	users domain.UserRepository
}

func NewUpdateProfileUseCase(users domain.UserRepository) *UpdateProfileUseCase {
	return &UpdateProfileUseCase{users: users}
}

func (uc *UpdateProfileUseCase) Execute(ctx context.Context, userID uuid.UUID, in UpdateProfileInput) (*domain.User, error) {
	// trim و validation سبک
	if in.FullName != nil {
		name := strings.TrimSpace(*in.FullName)
		if name == "" {
			return nil, apperror.New("INVALID_NAME", "نام نمی‌تواند خالی باشد", 400)
		}
		in.FullName = &name
	}
	if in.Email != nil {
		email := strings.TrimSpace(strings.ToLower(*in.Email))
		if email != "" && !strings.Contains(email, "@") {
			return nil, apperror.New("INVALID_EMAIL", "ایمیل نامعتبر است", 400)
		}
		in.Email = &email
	}
	return uc.users.UpdateProfile(ctx, userID, in.FullName, in.Email, in.AvatarURL)
}
