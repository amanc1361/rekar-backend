package usecase

import (
	"context"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/pkg/jwt"
)

type LogoutUseCase struct {
	tokens domain.TokenStore
	jwt    *jwt.Service
}

func NewLogoutUseCase(tokens domain.TokenStore, j *jwt.Service) *LogoutUseCase {
	return &LogoutUseCase{tokens: tokens, jwt: j}
}

func (uc *LogoutUseCase) Execute(ctx context.Context, accessToken, refreshToken string) error {
	// blacklist کردن access token تا expire شود
	if claims, err := uc.jwt.ValidateAccess(accessToken); err == nil {
		ttl := time.Until(claims.ExpiresAt.Time)
		if ttl > 0 {
			_ = uc.tokens.BlacklistToken(ctx, accessToken, ttl)
		}
	}
	// حذف refresh token
	if refreshToken != "" {
		_ = uc.tokens.DeleteRefreshToken(ctx, refreshToken)
	}
	return nil
}
