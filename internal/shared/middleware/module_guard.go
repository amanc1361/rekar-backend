package middleware

import (
	"net/http"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// RequireModule بررسی subscription ماژول
func RequireModule(code string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !contextkey.HasModule(r.Context(), code) {
				response.Error(w, apperror.ErrModuleNotSubscribed)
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
