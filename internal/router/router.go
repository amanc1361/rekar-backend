package router

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/saas-accounting/backend/internal/container"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/pkg/config"
)

func New(c *container.Container, corsCfg config.CORSConfig) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RealIP)
	r.Use(chimw.Timeout(60 * time.Second))
	r.Use(middleware.Logger)
	r.Use(middleware.Recovery)
	r.Use(buildCORSMiddleware(corsCfg))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", c.HealthHandler)

		// Auth — public + protected
		c.AuthHandler.RegisterPublicRoutes(r)
		c.AuthHandler.RegisterProtectedRoutes(r, c.AuthMW)

		// Tenant — auth required, VerifiedMW برای ساخت
		r.Group(func(r chi.Router) {
			r.Use(c.AuthMW)
			c.TenantHandler.RegisterRoutes(r, c.VerifiedMW)
		})

		// RBAC — auth + tenant required
		c.RBACHandler.RegisterRoutes(r, c.AuthMW, c.TenantMW)

		// Accounting — auth + tenant required
		c.AccountingHandler.RegisterRoutes(r, c.AuthMW, c.TenantMW)

		// Inventory — auth + tenant required
		c.InventoryHandler.RegisterRoutes(r, c.AuthMW, c.TenantMW)

		// Sales — auth + tenant required
		c.SalesHandler.RegisterRoutes(r, c.AuthMW, c.TenantMW)

		// Purchases — auth + tenant required
		c.PurchasesHandler.RegisterRoutes(r, c.AuthMW, c.TenantMW)

		// Treasury — auth + tenant required
		c.TreasuryHandler.RegisterRoutes(r, c.AuthMW, c.TenantMW)
	})

	return r
}

func buildCORSMiddleware(cfg config.CORSConfig) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(cfg.AllowedOrigins))
	allowAny := false
	for _, o := range cfg.AllowedOrigins {
		if o == "*" {
			allowAny = true
		}
		allowed[o] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				if allowAny {
					w.Header().Set("Access-Control-Allow-Origin", "*")
				} else if allowed[origin] {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
					w.Header().Set("Access-Control-Allow-Credentials", "true")
				}
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Accept,Authorization,Content-Type,X-Tenant-ID")
			w.Header().Set("Access-Control-Max-Age", "86400")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
