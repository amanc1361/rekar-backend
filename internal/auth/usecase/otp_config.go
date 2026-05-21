package usecase

import "time"

// OTPConfig تنظیمات قابل پیکربندی OTP
type OTPConfig struct {
	CodeTTL          time.Duration // اعتبار کد (مثلاً ۲ دقیقه)
	ResendCooldown   time.Duration // فاصله بین درخواست‌های resend (مثلاً ۶۰ ثانیه)
	HourlyLimit      int           // حداکثر OTP در ساعت (مثلاً ۵)
}

func DefaultOTPConfig() OTPConfig {
	return OTPConfig{
		CodeTTL:        2 * time.Minute,
		ResendCooldown: 60 * time.Second,
		HourlyLimit:    5,
	}
}
