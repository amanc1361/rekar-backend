package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(
	r chi.Router,
	authMW, tenantMW func(http.Handler) http.Handler,
) {
	r.Group(func(r chi.Router) {
		r.Use(authMW, tenantMW)

		r.With(middleware.RequirePermission("backup:read")).
			Get("/backup", h.List)

		r.With(middleware.RequirePermission("backup:create")).
			Post("/backup", h.Create)

		r.With(middleware.RequirePermission("backup:read")).
			Get("/backup/{id}", h.Get)

		r.With(middleware.RequirePermission("backup:download")).
			Get("/backup/{id}/download", h.Download)

		r.With(middleware.RequirePermission("backup:create")).
			Post("/backup/{id}/email", h.SendEmail)

		r.With(middleware.RequirePermission("backup:restore")).
			Post("/backup/{id}/restore", h.Restore)

		r.With(middleware.RequirePermission("backup:delete")).
			Delete("/backup/{id}", h.Delete)

		r.With(middleware.RequirePermission("backup:schedule:read")).
			Get("/backup/schedule", h.GetSchedule)

		r.With(middleware.RequirePermission("backup:schedule:update")).
			Put("/backup/schedule", h.SaveSchedule)
	})
}
