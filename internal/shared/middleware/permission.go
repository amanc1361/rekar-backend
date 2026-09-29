package middleware

import (
	"context"
	"net/http"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// RequirePermission — middleware که فقط اگر کاربر یکی از permissions مشخص شده را داشته باشد، اجازه‌ی عبور می‌دهد
//
// استفاده:
//
//	r.With(middleware.RequirePermission("sales:invoice:create")).Post("/sales/invoices", h.Create)
//	r.With(middleware.RequirePermission("sales:invoice:read", "sales:invoice:list")).Get("/sales/invoices", h.List)
//
// نکته: مالک شرکت همیشه از همه‌ی permission ها برخوردار است (در LoadContextData)
//
// در صورت نبود دسترسی: 403 Forbidden با کد PERMISSION_DENIED
func RequirePermission(codes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if Allowed(r.Context(), codes...) {
				next.ServeHTTP(w, r)
				return
			}

			response.Error(w, apperror.New(
				"PERMISSION_DENIED",
				"شما اجازه‌ی این عملیات را ندارید",
				http.StatusForbidden,
			))
		})
	}
}

// RequireAllPermissions — مثل RequirePermission ولی AND
func RequireAllPermissions(codes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if contextkey.IsOwner(r.Context()) {
				next.ServeHTTP(w, r)
				return
			}

			perms := contextkey.Permissions(r.Context())
			permSet := make(map[string]struct{}, len(perms))
			for _, p := range perms {
				permSet[p] = struct{}{}
			}

			for _, code := range codes {
				if _, ok := permSet[code]; !ok {
					response.Error(w, apperror.New(
						"PERMISSION_DENIED",
						"شما اجازه‌ی این عملیات را ندارید",
						http.StatusForbidden,
					))
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RequireOwner — middleware فقط برای مالکان
func RequireOwner() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !contextkey.IsOwner(r.Context()) {
				response.Error(w, apperror.New(
					"OWNER_ONLY",
					"این عملیات فقط برای مالک شرکت مجاز است",
					http.StatusForbidden,
				))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Allowed — همان منطق RequirePermission برای تصمیم داخل handler (مثلاً
// نمایش یا پنهان کردن ارزش ریالی): مالک شرکت همه‌چیز را دارد؛ از میان
// کدها داشتن یکی کافی است (OR). یک منطق واحد تا middleware و handler هرگز
// از هم جدا نشوند.
func Allowed(ctx context.Context, codes ...string) bool {
	if contextkey.IsOwner(ctx) {
		return true
	}
	perms := contextkey.Permissions(ctx)
	for _, p := range perms {
		for _, c := range codes {
			if p == c {
				return true
			}
		}
	}
	return false
}
