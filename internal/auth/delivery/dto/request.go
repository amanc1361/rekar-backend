package dto

// RegisterRequest — phone اجباری، email اختیاری
type RegisterRequest struct {
	Phone    string `json:"phone"     validate:"required,iran_mobile"`
	Password string `json:"password"  validate:"required,min=8,max=72"`
	FullName string `json:"full_name" validate:"required,min=2,max=100"`
	Email    string `json:"email"     validate:"omitempty,email,max=255"`
}

// LoginRequest — لاگین با phone
type LoginRequest struct {
	Phone    string `json:"phone"    validate:"required,iran_mobile"`
	Password string `json:"password" validate:"required"`
}

// VerifyOTPRequest — تایید کد OTP (برای register)
type VerifyOTPRequest struct {
	Phone string `json:"phone" validate:"required,iran_mobile"`
	Code  string `json:"code"  validate:"required,len=6,numeric"`
	// Password رمز حساب است و هنگام تأیید شماره تنظیم می‌شود؛
	// فرانت همان رمزی را که در فرم ثبت‌نام گرفته این‌جا هم می‌فرستد.
	Password string `json:"password" validate:"omitempty,min=8,max=72"`
	FullName string `json:"full_name" validate:"omitempty,min=2,max=100"`
	Email    string `json:"email"     validate:"omitempty,email,max=255"`
}

// ResendOTPRequest — درخواست ارسال مجدد
type ResendOTPRequest struct {
	Phone string `json:"phone" validate:"required,iran_mobile"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8,max=72"`
}

// ── Password Reset ────────────────────────────────────────────────

// ForgotPasswordRequest درخواست ارسال OTP برای reset رمز
type ForgotPasswordRequest struct {
	Phone string `json:"phone" validate:"required,iran_mobile"`
}

// VerifyResetOTPRequest تایید OTP فراموشی رمز
type VerifyResetOTPRequest struct {
	Phone string `json:"phone" validate:"required,iran_mobile"`
	Code  string `json:"code"  validate:"required,len=6,numeric"`
}

// ResetPasswordRequest تنظیم رمز جدید با reset token
type ResetPasswordRequest struct {
	ResetToken  string `json:"reset_token"  validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8,max=72"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type UpdateProfileRequest struct {
	FullName  *string `json:"full_name"  validate:"omitempty,min=2,max=150"`
	Email     *string `json:"email"      validate:"omitempty,email"`
	AvatarURL *string `json:"avatar_url" validate:"omitempty"`
}

// AcceptInvitationRequest — کاربر دعوت‌شده هنگام پذیرش این را می‌فرستد
type AcceptInvitationRequest struct {
	Password string `json:"password"  validate:"required,min=8,max=128"`
	FullName string `json:"full_name" validate:"omitempty,min=2,max=150"`
}
