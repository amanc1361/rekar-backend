package usecase

import (
	"context"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	jwtpkg "github.com/saas-accounting/backend/pkg/jwt"
	"golang.org/x/crypto/bcrypt"
)

type LoginInput struct {
	Phone    string
	Password string
}

type LoginOutput struct {
	User   *domain.User
	Tokens *AuthTokens
}

type LoginUseCase struct {
	users      domain.UserRepository
	tokenStore domain.TokenStore
	jwtSvc     *jwtpkg.Service
}

func NewLoginUseCase(
	users domain.UserRepository,
	tokenStore domain.TokenStore,
	jwtSvc *jwtpkg.Service,
) *LoginUseCase {
	return &LoginUseCase{users: users, tokenStore: tokenStore, jwtSvc: jwtSvc}
}

func (uc *LoginUseCase) Execute(ctx context.Context, in LoginInput) (*LoginOutput, error) {
	user, err := uc.users.GetByPhone(ctx, in.Phone)
	if err != nil {
		// یکسان کردن خطای not-found با bad-credentials برای جلوگیری از enumeration
		return nil, apperror.ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)); err != nil {
		return nil, apperror.ErrInvalidCredentials
	}

	if !user.CanLogin() {
		return nil, apperror.ErrAccountDisabled
	}

	// اگر verify نشده، نمی‌گذاریم وارد شود
	// خطای خاص برمی‌گردانیم تا فرانت بتواند به صفحه verify هدایت کند
	if !user.IsPhoneVerified() {
		return nil, apperror.New("PHONE_NOT_VERIFIED",
			"شماره موبایل تأیید نشده است — ابتدا با کد یکبارمصرف تأیید کنید", 403)
	}

	tokens, err := issueTokens(ctx, user.ID, uc.tokenStore, uc.jwtSvc)
	if err != nil {
		return nil, err
	}

	_ = uc.users.UpdateLastLogin(ctx, user.ID)
	return &LoginOutput{User: user, Tokens: tokens}, nil
}
