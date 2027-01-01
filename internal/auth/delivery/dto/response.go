package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/auth/usecase"
)

type UserResponse struct {
	ID         uuid.UUID `json:"id"`
	Phone      string    `json:"phone"`
	Email      *string   `json:"email"`
	FullName   string    `json:"full_name"`
	AvatarURL  *string   `json:"avatar_url"`
	IsVerified bool      `json:"is_verified"`
	// PasswordSet false یعنی حساب رمز ندارد و ورود با رمز ممکن نیست
	// تا کاربر با بازیابی رمز، رمز بگذارد.
	PasswordSet bool      `json:"password_set"`
	CreatedAt   time.Time `json:"created_at"`
}

type AuthTokensResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	AccessExpiresIn  int64  `json:"access_expires_in"`  // ثانیه
	RefreshExpiresIn int64  `json:"refresh_expires_in"` // ثانیه
	TokenType        string `json:"token_type"`
}

type AuthResponse struct {
	User   *UserResponse       `json:"user"`
	Tokens *AuthTokensResponse `json:"tokens"`
}

// RegisterResponse — توکن نمی‌دهد، فقط می‌گوید OTP فرستاده شد
type RegisterResponse struct {
	UserID    string `json:"user_id"`
	Phone     string `json:"phone"`
	Message   string `json:"message"`
	ExpiresIn int64  `json:"expires_in"` // ثانیه‌ تا انقضا کد
}

// OTPResponse برای resend
type OTPResponse struct {
	Message   string `json:"message"`
	ExpiresIn int64  `json:"expires_in"`
}

// ── Converters ────────────────────────────────────────────────────

func ToUserResponse(u *domain.User) *UserResponse {
	return &UserResponse{
		ID:          u.ID,
		Phone:       u.Phone,
		Email:       u.Email,
		FullName:    u.FullName,
		AvatarURL:   u.AvatarURL,
		IsVerified:  u.IsVerified,
		PasswordSet: u.HasPassword(),
		CreatedAt:   u.CreatedAt,
	}
}

func ToAuthTokensResponse(t *usecase.AuthTokens) *AuthTokensResponse {
	return &AuthTokensResponse{
		AccessToken:      t.AccessToken,
		RefreshToken:     t.RefreshToken,
		AccessExpiresIn:  int64(t.AccessExpiresIn.Seconds()),
		RefreshExpiresIn: int64(t.RefreshExpiresIn.Seconds()),
		TokenType:        "Bearer",
	}
}

// VerifyResetOTPResponse — بعد از تایید OTP فراموشی، توکن reset برمی‌گردد
type VerifyResetOTPResponse struct {
	ResetToken string `json:"reset_token"`
	ExpiresIn  int64  `json:"expires_in"`
	Message    string `json:"message"`
}
