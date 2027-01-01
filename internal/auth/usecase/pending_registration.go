package usecase

import (
	"fmt"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// PendingRegistrationTTL — عمر ثبت‌نام ناتمام (تأییدنشده).
// ثبت‌نام تأییدنشده هیچ دسترسی‌ای نمی‌سازد و رمز ندارد؛ اگر در این مدت
// شماره تأیید نشود، ثبت‌نام منقضی است و کاربر باید از نو ثبت‌نام کند
// (ثبت‌نام تازه همان ردیف را با مشخصات تازه بازنویسی می‌کند و رمز
// احتمالیِ کاشته‌شدهٔ قبلی را پاک می‌کند). ردیف حذف نمی‌شود تا عضویت‌ها
// و ارجاع‌های احتمالی نشکنند.
const PendingRegistrationTTL = 7 * 24 * time.Hour

func pendingExpired(user *domain.User, now time.Time) bool {
	return !user.IsPhoneVerified() && now.Sub(user.UpdatedAt) > PendingRegistrationTTL
}

func errRegistrationExpired() error {
	return apperror.New("REGISTRATION_EXPIRED",
		"ثبت‌نام ناتمام منقضی شده است — دوباره ثبت‌نام کنید", 410)
}

func errPhoneNotVerified() error {
	return apperror.New("PHONE_NOT_VERIFIED",
		"شماره موبایل تأیید نشده است — ابتدا با کد یکبارمصرف تأیید کنید", 403)
}

func errPasswordNotSet() error {
	return apperror.New("PASSWORD_NOT_SET",
		"برای این حساب رمز عبور تنظیم نشده است — از «فراموشی رمز» رمز بگذارید", 403)
}

func errAccountLocked(retryAfter time.Duration) error {
	minutes := int(retryAfter.Minutes()) + 1
	return apperror.New("ACCOUNT_TEMPORARILY_LOCKED",
		fmt.Sprintf("به دلیل تلاش‌های ناموفق، ورود موقتاً قفل است — حدود %d دقیقه دیگر تلاش کنید", minutes), 429)
}
