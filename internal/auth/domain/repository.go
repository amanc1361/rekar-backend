package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// UserRepository — فقط contract، بدون SQL
type UserRepository interface {
	// Create — ساخت ثبت‌نام تأییدنشده. رمز عبور در این مرحله هرگز ذخیره
	// نمی‌شود (password_hash خالی می‌ماند) تا رمزِ ثبتِ تأییدنشده معتبر نشود
	// و پیش‌تصاحب حساب ممکن نباشد؛ رمز فقط هنگام تأیید شماره تنظیم می‌شود.
	Create(ctx context.Context, user *CreateUserInput) (*User, error)
	// CreateVerified — برای accept-invitation: کاربر با is_verified=true و phone_verified_at=NOW()
	CreateVerified(ctx context.Context, user *CreateUserInput) (*User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByPhone(ctx context.Context, phone string) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	UpdateLastLogin(ctx context.Context, id uuid.UUID) error
	UpdatePassword(ctx context.Context, id uuid.UUID, newHash string) error
	UpdateProfile(ctx context.Context, id uuid.UUID, fullName, email, avatarURL *string) (*User, error)
	// UpdatePendingRegistration — بازنویسی ثبت‌نام تأییدنشده با مشخصات
	// درخواست تازه (نام/ایمیل) و پاک‌کردن هر رمز ذخیره‌شدهٔ قبلی.
	// فقط روی کاربر تأییدنشده اثر دارد؛ در غیر این صورت خطا می‌دهد.
	UpdatePendingRegistration(ctx context.Context, id uuid.UUID, fullName, email string) error
	// CompletePhoneVerification — تأیید شماره و تنظیم رمز در یک UPDATE اتمیک،
	// فقط اگر هنوز تأیید نشده باشد. passwordHash خالی یعنی «رمز تنظیم نشده»
	// (کاربر بعداً با بازیابی رمز، رمز می‌گذارد)؛ رمز قبلی در هر حال پاک می‌شود.
	// fullName/email غیرخالیِ درخواست تأیید، مشخصات ثبت تأییدنشده را
	// بازنویسی می‌کند تا نام/ایمیل کاشته‌شده نماند.
	CompletePhoneVerification(ctx context.Context, id uuid.UUID, passwordHash, fullName, email string) error
	// ReleaseUnverifiedEmail — ایمیلِ کاربر تأییدنشده ادعای انحصاری نیست
	// (ایمیل هرگز تأیید نشده است)؛ هنگام ثبت‌نام تازه با همان ایمیل،
	// از ثبت‌نام‌های تأییدنشدهٔ دیگر آزاد می‌شود تا شمارهٔ دیگری را قفل نکند.
	// ایمیل کاربر تأییدشده دست نمی‌خورد.
	ReleaseUnverifiedEmail(ctx context.Context, email string, exceptUserID uuid.UUID) error
}

// TokenStore — ذخیره و بررسی token ها در Redis
type TokenStore interface {
	SaveRefreshToken(ctx context.Context, token string, userID uuid.UUID, ttl time.Duration) error
	GetRefreshToken(ctx context.Context, token string) (uuid.UUID, error)
	DeleteRefreshToken(ctx context.Context, token string) error
	// ConsumeRefreshToken — خواندن و حذف اتمیک (GETDEL): یک refresh token
	// حداکثر یک بار مصرف می‌شود، حتی با درخواست‌های هم‌زمان.
	ConsumeRefreshToken(ctx context.Context, token string) (uuid.UUID, error)
	// RevokeAllUserSessions — ابطال همهٔ نشست‌های کاربر: حذف همهٔ refresh
	// tokenهای شناخته‌شده و ثبت epoch ابطال، تا access tokenهای صادرشده
	// پیش از آن (و refreshهای قدیمیِ بدون ایندکس) هم رد شوند.
	// ttl باید دست‌کم عمر refresh token باشد.
	RevokeAllUserSessions(ctx context.Context, userID uuid.UUID, ttl time.Duration) error
	// SessionsRevokedAt — زمان آخرین ابطال کلی نشست‌های کاربر (صفر اگر نبوده).
	SessionsRevokedAt(ctx context.Context, userID uuid.UUID) (time.Time, error)
	BlacklistToken(ctx context.Context, token string, ttl time.Duration) error
	IsBlacklisted(ctx context.Context, token string) bool
}

// LoginGuard — قفل موقت حساب پس از تلاش‌های ناموفق ورود.
// کلید، شمارهٔ موبایل است (حتی اگر حسابی با آن شماره نباشد) تا
// وضعیت قفل، وجود یا نبود حساب را لو ندهد.
type LoginGuard interface {
	// CheckLocked — اگر حساب قفل است، مدت باقی‌ماندهٔ قفل را برمی‌گرداند.
	CheckLocked(ctx context.Context, phone string) (time.Duration, error)
	// RecordFailure — یک تلاش ناموفق ثبت می‌کند؛ با رسیدن به سقف، قفل می‌شود.
	RecordFailure(ctx context.Context, phone string) error
	// RecordSuccess — شمارنده و قفل را پاک می‌کند.
	RecordSuccess(ctx context.Context, phone string) error
}

// سیاست قفل ورود: پس از این تعداد شکست پیاپی، حساب به این مدت قفل می‌شود.
const (
	LoginMaxFailures  = 5
	LoginLockDuration = 15 * time.Minute
	// پنجرهٔ شمارش شکست‌ها؛ شکست قدیمی‌تر از این، شمرده نمی‌شود.
	LoginFailureWindow = 15 * time.Minute
)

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
