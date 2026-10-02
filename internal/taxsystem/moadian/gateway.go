package moadian

import (
	"context"
	"errors"
)

// Gateway — اتصال مستقیم به API رسمی سامانه مودیان: ساخت payload رسمی از نسخه‌ی عمومی سند،
// امضا/احراز هویت و ارسال، و استعلام. پیاده‌سازی باید دقیقاً مطابق مستند رسمی روز سامانه باشد؛
// پروتکل حدسی ممنوع. آدرس API از پیکربندی برنامه است، نه ورودی کاربر (جلوگیری از SSRF).
type Gateway interface {
	// Status — وضعیت قابل نمایش اتصال رسمی (برای صفحه‌ی تنظیمات)
	Status() string
	// Check — بررسی رسمی احراز هویت/امضا بدون ساخت صورتحساب (در صورت پشتیبانی API)
	Check(ctx context.Context, c *Credentials) string
	// Send — ارسال یک صورتحساب؛ شناسه‌های رسمی فقط از پاسخ سامانه
	Send(ctx context.Context, c *Credentials, s *Submission) (*SendResult, error)
	// Inquire — استعلام وضعیت با شناسه‌ی پیگیری رسمی
	Inquire(ctx context.Context, c *Credentials, reference string) (*InquiryResult, error)
}

type SendResult struct {
	Reference      string // شناسه‌ی پیگیری رسمی
	TaxID          string // شماره‌ی منحصربه‌فرد مالیاتی صورتحساب (از پاسخ/الگوریتم رسمی)
	OfficialStatus string // وضعیت خام رسمی
	ResponseCode   string
	Message        string
}

type InquiryResult struct {
	Status         string // وضعیت داخلی نگاشت‌شده: submitted | accepted | rejected
	OfficialStatus string // وضعیت خام رسمی
	ResponseCode   string
	Message        string
}

// ErrOfficialNotImplemented — اتصال رسمی هنوز بر اساس مستند رسمی فعلی پیاده‌سازی نشده است
var ErrOfficialNotImplemented = errors.New("اتصال مستقیم به API رسمی سامانه مودیان هنوز بر اساس مستند فنی رسمی فعلی پیاده‌سازی و تأیید نشده است؛ صورتحساب ارسال نشد")

// PendingGateway — تا پیاده‌سازی رسمی: هیچ ارسال یا پاسخ جعلی؛ خطای صریح
type PendingGateway struct{}

func (PendingGateway) Status() string {
	return "پیاده‌سازی نشده — نیازمند مستند فنی رسمی فعلی سامانه مودیان"
}
func (PendingGateway) Check(context.Context, *Credentials) string {
	return "تنظیمات محلی کامل و کلید معتبر است؛ بررسی رسمی انجام نشد چون اتصال رسمی هنوز پیاده‌سازی نشده است"
}
func (PendingGateway) Send(context.Context, *Credentials, *Submission) (*SendResult, error) {
	return nil, ErrOfficialNotImplemented
}
func (PendingGateway) Inquire(context.Context, *Credentials, string) (*InquiryResult, error) {
	return nil, ErrOfficialNotImplemented
}
