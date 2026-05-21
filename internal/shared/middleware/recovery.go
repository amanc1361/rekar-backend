package middleware

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/logger"
	"go.uber.org/zap"
)

func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				err := fmt.Errorf("panic: %v", rec)
				logger.Error("panic recovered",
					zap.Error(err),
					zap.String("stack", string(debug.Stack())),
				)
				response.Error(w, err)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
