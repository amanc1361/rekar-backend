package middleware

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/subscription/usecase"
)

// EnforceSubscription — اگر اشتراک tenant فعال نباشه، فقط API های اشتراک قابل دسترسی هستن
func EnforceSubscription(subUC *usecase.SubscriptionUseCase) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path

			// allowlist — مسیرهایی که همیشه قابل دسترسی هستند
			if isAllowlistedPath(path) {
				next.ServeHTTP(w, r)
				return
			}

			tenantID := contextkey.TenantID(r.Context())
			if tenantID == uuid.Nil {
				next.ServeHTTP(w, r)
				return
			}

			sub, err := subUC.GetByTenant(r.Context(), tenantID)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			if !sub.IsActive() {
				response.JSON(w, http.StatusPaymentRequired, map[string]any{
					"error": map[string]any{
						"code":    "SUBSCRIPTION_REQUIRED",
						"message": "اشتراک شما منقضی شده است. لطفاً برای ادامه کار، اشتراک جدید خریداری کنید.",
						"status":  string(sub.Status),
					},
				})
				return
			}

			next.ServeHTTP(w, r)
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
