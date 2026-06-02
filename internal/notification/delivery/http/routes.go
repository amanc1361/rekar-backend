package http

import (
	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

// RegisterRoutes — endpoint های notification
func RegisterRoutes(r chi.Router, h *Handler) {
	// Notifications (read)
	r.With(middleware.RequirePermission("notif:read")).Get("/notifications", h.List)
	r.With(middleware.RequirePermission("notif:read")).Get("/notifications/unread-count", h.UnreadCount)
	r.With(middleware.RequirePermission("notif:read")).Post("/notifications/{id}/read", h.MarkRead)
	r.With(middleware.RequirePermission("notif:read")).Post("/notifications/mark-all-read", h.MarkAllRead)

	// Manage
	r.With(middleware.RequirePermission("notif:manage")).Delete("/notifications/{id}", h.Delete)

	// Rules
	r.With(middleware.RequirePermission("notif:rule:read")).Get("/notifications/rules", h.ListRules)
	r.With(middleware.RequirePermission("notif:rule:read")).Get("/notifications/rules/{id}", h.GetRule)
	r.With(middleware.RequirePermission("notif:rule:manage")).Post("/notifications/rules", h.CreateRule)
	r.With(middleware.RequirePermission("notif:rule:manage")).Put("/notifications/rules/{id}", h.UpdateRule)
	r.With(middleware.RequirePermission("notif:rule:manage")).Delete("/notifications/rules/{id}", h.DeleteRule)

	// Engine
	r.With(middleware.RequirePermission("notif:run")).Post("/notifications/rules/{id}/run", h.RunRule)
	r.With(middleware.RequirePermission("notif:run")).Post("/notifications/run-all", h.RunAll)
}
