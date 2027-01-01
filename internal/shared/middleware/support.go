package middleware

import (
	"net/http"
	"strings"

	"github.com/saas-accounting/backend/pkg/jwt"
)

// سیاست جلسه‌ی پشتیبانی (فاز ۲):
//   - پیش‌فرض فقط‌خواندنی: فقط GET/HEAD/OPTIONS.
//   - مسیرهای حساس در هیچ حالتی برای پشتیبانی باز نیستند: حساب
//     کاربری مشتری (رمز/پروفایل/خروج) و بکاپ (مشاهده، دانلود،
//     ساخت، بازیابی، حذف) و خروجی‌گرفتن انبوه (export) — پشتیبانی
//     برای دیدن و اصلاح داده است،
//     نه برداشتن نسخه‌ی کامل داده یا تغییر هویت مشتری.
//   - حالت نوشتنی فقط با mode=write صریح در توکن (و ردیف جلسه)؛
//     بقیه‌ی نوشتن‌ها در آن حالت مجاز است.
//
// برگشت: (مجاز، کد خطا)
func supportAllowed(method, path, mode string) (bool, string) {
	if strings.Contains(path, "/auth/") &&
		!(method == http.MethodGet && strings.HasSuffix(path, "/auth/me")) {
		return false, "SUPPORT_ACCOUNT_PROTECTED"
	}
	if strings.Contains(path, "/backup") || strings.Contains(path, "/export") {
		return false, "SUPPORT_SENSITIVE_PATH"
	}
	if mode == jwt.SupportModeWrite {
		return true, ""
	}
	// فقط‌خواندنی (شامل توکن قدیمی بدون mode)
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true, ""
	}
	return false, "SUPPORT_READ_ONLY"
}

func supportErrorMessage(code string) string {
	switch code {
	case "SUPPORT_ACCOUNT_PROTECTED":
		return "تغییر حساب کاربری در حالت پشتیبانی مجاز نیست"
	case "SUPPORT_SENSITIVE_PATH":
		return "دسترسی به بکاپ و خروجی‌گرفتن در حالت پشتیبانی مجاز نیست"
	default:
		return "جلسه‌ی پشتیبانی فقط‌خواندنی است؛ برای تغییر داده، جلسه‌ی نوشتنی با دلیل جدا لازم است"
	}
}
