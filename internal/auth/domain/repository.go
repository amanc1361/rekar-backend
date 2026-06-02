package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// UserRepository — فقط contract، بدون SQL
type UserRepository interface {
	Create(ctx context.Context, user *CreateUserInput) (*User, error)
	// CreateVerified — برای accept-invitation: کاربر با is_verified=true و phone_verified_at=NOW()
	CreateVerified(ctx context.Context, user *CreateUserInput) (*User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByPhone(ctx context.Context, phone string) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	UpdateLastLogin(ctx context.Context, id uuid.UUID) error
	UpdatePassword(ctx context.Context, id uuid.UUID, newHash string) error
	UpdateProfile(ctx context.Context, id uuid.UUID, fullName, email, avatarURL *string) (*User, error)
	MarkPhoneVerified(ctx context.Context, id uuid.UUID) error
}

// TokenStore — ذخیره و بررسی token ها در Redis
type TokenStore interface {
	SaveRefreshToken(ctx context.Context, token string, userID uuid.UUID, ttl time.Duration) error
	GetRefreshToken(ctx context.Context, token string) (uuid.UUID, error)
	DeleteRefreshToken(ctx context.Context, token string) error
	BlacklistToken(ctx context.Context, token string, ttl time.Duration) error
	IsBlacklisted(ctx context.Context, token string) bool
}

// OTPNamespace جداسازی OTP های مختلف (registration vs password-reset)
// این باعث می‌شود کلیدهای Redis از هم تفکیک شوند و عملیات با هم تداخل نداشته باشد
type OTPNamespace string

const (
	OTPNamespaceRegistration  OTPNamespace = "reg"
	OTPNamespacePasswordReset OTPNamespace = "pwd"
)

// OTPStore ذخیره OTP و rate limit در Redis — با پشتیبانی از namespace
type OTPStore interface {
	SaveOTP(ctx context.Context, ns OTPNamespace, phone, code string, ttl time.Duration) error
	GetOTP(ctx context.Context, ns OTPNamespace, phone string) (*OTPRecord, error)
	IncrementAttempts(ctx context.Context, ns OTPNamespace, phone string) (int, error)
	DeleteOTP(ctx context.Context, ns OTPNamespace, phone string) error
	CheckResendCooldown(ctx context.Context, ns OTPNamespace, phone string) (time.Duration, error)
	SetResendCooldown(ctx context.Context, ns OTPNamespace, phone string, cooldown time.Duration) error
	CheckHourlyLimit(ctx context.Context, ns OTPNamespace, phone string, limit int) error
}

// PasswordResetStore ذخیره reset token (مرحله ۲ بعد از تایید OTP)
// reset token فقط یکبار قابل استفاده است (atomic GETDEL)
type PasswordResetStore interface {
	CreateResetToken(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, error)
	ConsumeResetToken(ctx context.Context, token string) (uuid.UUID, error)
}

// OTPRecord داده‌های ذخیره شده برای OTP
type OTPRecord struct {
	Code     string
	Attempts int
}

// CreateUserInput ورودی ایجاد کاربر
type CreateUserInput struct {
	Phone        string
	Email        string
	PasswordHash string
	FullName     string
}
