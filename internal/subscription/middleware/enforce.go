package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	sharedmw "github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ActiveChecker — آیا شرکت دست‌کم یک ماژول فعال و منقضی‌نشده (آزمایشی یا خریداری‌شده) دارد
type ActiveChecker interface {
	HasActiveModule(ctx context.Context, tenantID uuid.UUID) (bool, error)
}

// EnforceSubscription — اشتراک مال شرکت است: تا دست‌کم یک ماژول آن فعال است، همه‌ی اعضا کار می‌کنند؛ وقتی همه‌ی
// ماژول‌ها تمام شده‌اند، فقط مسیرهای اشتراک (خرید/تمدید) باز است. وضعیت از مدل ماژولی (tenant_subscriptions)
// خوانده می‌شود، نه ردیف اشتراک پلنی قدیمی که خرید ماژول هرگز به‌روزش نمی‌کرد.
// اگر بررسی خطا داد، درخواست رد نمی‌شود (خطای گذرای دیتابیس نباید همه‌ی شرکت‌ها را ببندد).
func EnforceSubscription(checker ActiveChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isAllowlistedPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			tenantID := contextkey.TenantID(r.Context())
			if tenantID == uuid.Nil {
				next.ServeHTTP(w, r)
				return
			}
			active, err := checker.HasActiveModule(r.Context(), tenantID)
			if err != nil {
				// fail-open فعلی حفظ می‌شود (فاز ۲ فقط‌لاگ): خطای بررسی
				// با محدودسازی نرخ ثبت می‌شود تا معلوم شود چقدر رخ می‌دهد؛
				// درخواست مثل قبل عبور می‌کند.
				sharedmw.LogSubscriptionCheckError(r, err)
				next.ServeHTTP(w, r)
				return
			}
			if active {
				next.ServeHTTP(w, r)
				return
			}
			msg := "اشتراک شرکت به پایان رسیده است. برای تمدید با مالک یا مدیر شرکت تماس بگیرید."
			if contextkey.IsOwner(r.Context()) || contextkey.HasPermission(r.Context(), "subscription:buy") {
				msg = "اشتراک شرکت به پایان رسیده است. برای ادامه، از بخش «اشتراک» طرح را تمدید کنید."
			}
			response.JSON(w, http.StatusPaymentRequired, map[string]any{
				"success": false,
				"error":   map[string]any{"code": "SUBSCRIPTION_REQUIRED", "message": msg},
			})
		})
	}
}

// isAllowlistedPath — مسیرهایی که حتی با اشتراک منقضی باز هستند
func isAllowlistedPath(path string) bool {
	// همه subscription endpoints اجازه دارند (داخل tenant)
	if strings.Contains(path, "/subscription") {
		return true
	}
	if strings.Contains(path, "/plans") {
		return true
	}
	// auth و profile و tenant list
	allowedPrefixes := []string{
		"/api/v1/auth/",
		"/api/v1/me",
	}
	for _, p := range allowedPrefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	// /api/v1/tenants (list یا create) ولی نه /api/v1/tenants/{id}/something
	if strings.HasPrefix(path, "/api/v1/tenants") {
		rest := strings.TrimPrefix(path, "/api/v1/tenants")
		if rest == "" || rest == "/" {
			return true
		}
		// /api/v1/tenants/{uuid} → فقط مسیر اصلی tenant
		trimmed := strings.Trim(rest, "/")
		if !strings.Contains(trimmed, "/") {
			return true
		}
	}
	return false
}
