package middleware

import (
	"net/http"
	"strings"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/jwt"
)

// CashierAuth — middleware برای endpoint های POS terminal
// JWT با type=cashier را اعتبارسنجی می‌کند و cashier_id + tenant_id را به ctx می‌ریزد.
func CashierAuth(jwtSvc *jwt.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				response.Error(w, apperror.New("UNAUTHORIZED",
					"توکن لازم است", 401))
				return
			}
			token := strings.TrimPrefix(authHeader, "Bearer ")
			claims, err := jwtSvc.ValidateCashier(token)
			if err != nil {
				response.Error(w, apperror.New("INVALID_TOKEN",
					"توکن نامعتبر یا منقضی شده", 401))
				return
			}
			if claims.CashierID == nil || claims.TenantID == nil {
				response.Error(w, apperror.New("INVALID_TOKEN",
					"توکن ناقص است", 401))
				return
			}

			ctx := r.Context()
			ctx = contextkey.WithCashierID(ctx, *claims.CashierID)
			ctx = contextkey.WithCashierTenantID(ctx, *claims.TenantID)
			ctx = contextkey.WithIsCashier(ctx, true)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
