// Package middleware — visitor portal authentication middleware
package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/visitor_auth/usecase/session"
)

// VisitorAuth — middleware برای احراز هویت visitor portal
//
// متفاوت از AuthMW اصلی:
//   - token را با visitor JWT validate می‌کند (نه user JWT)
//   - claims شامل tenant_id + agent_id است
//   - revoke check روی DB sessions انجام می‌شود
//   - context شامل: TenantID, VisitorAgentID, IsVisitor=true, SessionJTI
func VisitorAuth(authUC *session.UseCase) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Authorization: Bearer <token>
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				response.Error(w, apperror.New("MISSING_TOKEN",
					"توکن احراز هویت موجود نیست", 401))
				return
			}
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" || parts[1] == "" {
				response.Error(w, apperror.New("INVALID_AUTH_HEADER",
					"فرمت Authorization header نامعتبر", 401))
				return
			}

			claims, err := authUC.ValidateToken(r.Context(), parts[1])
			if err != nil {
				response.Error(w, err)
				return
			}

			ctx := r.Context()
			ctx = contextkey.WithTenantID(ctx, claims.TenantID)
			ctx = contextkey.WithVisitorAgentID(ctx, claims.AgentID)
			ctx = contextkey.WithIsVisitor(ctx, true)
			ctx = contextkey.WithSessionJTI(ctx, claims.ID)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// ContextWithVisitor — helper for tests
func ContextWithVisitor(ctx context.Context, tenantID, agentID interface{ String() string }) context.Context {
	// noop: کلاینت‌ها از contextkey مستقیم استفاده می‌کنند
	return ctx
}
