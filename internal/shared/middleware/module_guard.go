package middleware

import (
	"net/http"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// RequireModule بررسی subscription ماژول
func RequireModule(code string) func(http.Handler) http.Handler {
	return RequireAnyModule(code)
}

// RequireAnyModule permits a shared engine through any explicitly enabled product.
func RequireAnyModule(codes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, code := range codes {
				if contextkey.HasModule(r.Context(), code) {
					next.ServeHTTP(w, r)
					return
				}
			}
			// فقط‌لاگ (فاز ۲): رد شدن به‌خاطر نبود ماژول هم مشاهده می‌شود
			// تا تصویر کامل دسترسی بدون اشتراک معلوم باشد؛ پاسخ عوض نمی‌شود.
			logModuleGate(r, "missing_module_blocked", codes, nil)
			response.Error(w, apperror.ErrModuleNotSubscribed)
		})
	}
}

// RequireFeature — زیرمجموعه‌ی ماژول برای شرکت روشن باشد (همان منطق «ماژول‌ها و قابلیت‌ها»ی پنل مدیریت:
// خاموشی سراسری، پلن و تنظیم دستی هر شرکت). منوی خاموش فقط پنهان نمی‌شود؛ API آن هم بسته است.
func RequireFeature(code string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !contextkey.FeatureEnabled(r.Context(), code) {
				response.Error(w, apperror.New("FEATURE_DISABLED", "این بخش برای شرکت شما فعال نیست", http.StatusForbidden))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireFiscalYear بررسی وجود سال مالی فعال
func RequireFiscalYear(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if contextkey.FiscalYearID(r.Context()) == nil {
			response.Error(w, apperror.ErrNoActiveFiscalYear)
			return
		}
		next.ServeHTTP(w, r)
	})
}
