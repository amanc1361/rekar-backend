package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
)

type GetMeUseCase struct {
	users domain.UserRepository
}

func NewGetMeUseCase(users domain.UserRepository) *GetMeUseCase {
	return &GetMeUseCase{users: users}
}

func (uc *GetMeUseCase) Execute(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	return uc.users.GetByID(ctx, userID)
}
