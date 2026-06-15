package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// VerifiedChecker یک متد نیاز دارد: آیا کاربر verified است؟
type VerifiedChecker interface {
	IsUserVerified(ctx context.Context, userID uuid.UUID) (bool, error)
}

// RequireVerified middleware — قبل از ساخت tenant و عملیات حساس
// نیاز به authMW قبل از خود دارد (تا UserID در context باشد)
func RequireVerified(checker VerifiedChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := contextkey.UserID(r.Context())
			if userID == uuid.Nil {
				response.Error(w, apperror.ErrInvalidToken)
				return
			}

			verified, err := checker.IsUserVerified(r.Context(), userID)
			if err != nil {
				response.Error(w, err)
				return
			}
			if !verified {
				response.Error(w, apperror.New("PHONE_NOT_VERIFIED",
					"این عملیات نیاز به شماره موبایل تأیید شده دارد", http.StatusForbidden))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
