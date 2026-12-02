package middleware

import (
	"net/http"
	"strings"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/jwt"
)

// TokenChecker interface — وابستگی به redis مستقیم نیست
type TokenChecker interface {
	IsBlacklisted(ctx interface{ Value(interface{}) interface{} }, token string) (bool, error)
}

// Auth JWT middleware
// برای جلوگیری از circular import، blacklist check را از auth domain می‌گیرد
type authMiddleware struct {
	jwtSvc        *jwt.Service
	isBlacklisted func(token string) bool
	checkSupport  func(*http.Request, *jwt.Claims) bool
}

func NewAuth(jwtSvc *jwt.Service, isBlacklisted func(token string) bool, support ...func(*http.Request, *jwt.Claims) bool) func(http.Handler) http.Handler {
	m := &authMiddleware{jwtSvc: jwtSvc, isBlacklisted: isBlacklisted}
	if len(support) > 0 {
		m.checkSupport = support[0]
	}
	return m.handle
}

func (m *authMiddleware) handle(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			response.Error(w, apperror.ErrInvalidToken)
			return
		}
		if m.isBlacklisted(token) {
			response.Error(w, apperror.ErrTokenRevoked)
			return
		}
		claims, err := m.jwtSvc.ValidateAccess(token)
		if err != nil && m.checkSupport != nil {
			claims, err = m.jwtSvc.ValidateSupport(token)
			if err == nil {
				// Support cannot change account identity, password, avatar or logout the customer.
				if strings.Contains(r.URL.Path, "/auth/") && !(r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/auth/me")) {
					response.Error(w, apperror.New("SUPPORT_ACCOUNT_PROTECTED", "تغییر حساب کاربری در حالت پشتیبانی مجاز نیست", 403))
					return
				}
				if !m.checkSupport(r, claims) {
					response.Error(w, apperror.ErrInvalidToken)
					return
				}
			}
		}
		if err != nil {
			response.Error(w, apperror.ErrInvalidToken.Wrap(err))
			return
		}
		ctx := contextkey.WithUserID(r.Context(), claims.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h == "" {
		return ""
	}
	parts := strings.SplitN(h, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
