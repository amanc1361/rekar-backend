package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	jwtpkg "github.com/saas-accounting/backend/pkg/jwt"
)

type RefreshOutput struct {
	User   *domain.User
	Tokens *AuthTokens
}

type RefreshUseCase struct {
	users      domain.UserRepository
	tokenStore domain.TokenStore
	jwt        *jwtpkg.Service
}

func NewRefreshUseCase(users domain.UserRepository, tokens domain.TokenStore, j *jwtpkg.Service) *RefreshUseCase {
	return &RefreshUseCase{users: users, tokenStore: tokens, jwt: j}
}

func (uc *RefreshUseCase) Execute(ctx context.Context, refreshToken string) (*RefreshOutput, error) {
	claims, err := uc.jwt.ValidateRefresh(refreshToken)
	if err != nil {
		return nil, apperror.ErrInvalidToken.Wrap(err)
	}

	// مصرف اتمیک (GETDEL) — از دو درخواست هم‌زمان با یک توکن فقط یکی
	// نشست تازه می‌گیرد؛ دومی توکن را مصرف‌شده می‌بیند.
	storedUserID, err := uc.tokenStore.ConsumeRefreshToken(ctx, refreshToken)
	if err != nil || storedUserID != claims.UserID {
		return nil, apperror.ErrInvalidToken
	}

	// توکنی که پیش از ابطال کلی نشست‌ها (تغییر/بازیابی رمز) صادر شده
	// باشد معتبر نیست، حتی اگر در ایندکس حذف نشده باشد (توکن‌های قدیمی).
	revokedAt, err := uc.tokenStore.SessionsRevokedAt(ctx, claims.UserID)
	if err != nil {
		return nil, err
	}
	if !revokedAt.IsZero() && !claims.IssuedAtTime().After(revokedAt) {
		return nil, apperror.ErrTokenRevoked
	}

	user, err := uc.users.GetByID(ctx, claims.UserID)
	if err != nil {
		return nil, err
	}
	if !user.CanLogin() {
		return nil, apperror.ErrAccountDisabled
	}
	if !user.IsPhoneVerified() {
		return nil, errPhoneNotVerified()
	}

	tokens, err := issueTokens(ctx, user.ID, uc.tokenStore, uc.jwt)
	if err != nil {
		return nil, err
	}
	return &RefreshOutput{User: user, Tokens: tokens}, nil
}

// issueTokens helper مشترک
func issueTokens(ctx context.Context, userID uuid.UUID, store domain.TokenStore, j *jwtpkg.Service) (*AuthTokens, error) {
	access, err := j.GenerateAccess(userID.String())
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	refresh, err := j.GenerateRefresh(userID.String())
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := store.SaveRefreshToken(ctx, refresh, userID, j.RefreshTTL()); err != nil {
		return nil, err
	}
	return &AuthTokens{
		AccessToken:      access,
		RefreshToken:     refresh,
		AccessExpiresIn:  j.AccessTTL(),
		RefreshExpiresIn: j.RefreshTTL(),
	}, nil
}
