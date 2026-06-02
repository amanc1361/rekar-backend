package http

import (
	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func RegisterRoutes(r chi.Router, h *Handler) {
	// ── Agents ──────────────────────────────────────────────
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/agents", h.ListAgents)
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/agents/{id}", h.GetAgent)
	r.With(middleware.RequirePermission("sales:agent:manage")).Post("/sales/agents", h.CreateAgent)
	r.With(middleware.RequirePermission("sales:agent:manage")).Put("/sales/agents/{id}", h.UpdateAgent)
	r.With(middleware.RequirePermission("sales:agent:manage")).Delete("/sales/agents/{id}", h.DeleteAgent)

	// ── Commission Rules ─────────────────────────────────────
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/agents/{agentId}/rules", h.ListRules)
	r.With(middleware.RequirePermission("sales:agent:manage")).Put("/sales/agents/{agentId}/rules", h.UpsertRule)
	r.With(middleware.RequirePermission("sales:agent:manage")).Delete("/sales/agents/rules/{id}", h.DeleteRule)

	// ── Commissions ──────────────────────────────────────────
	r.With(middleware.RequirePermission("sales:commission:read")).Get("/sales/commissions", h.ListCommissions)
	r.With(middleware.RequirePermission("sales:commission:read")).Get("/sales/commissions/{id}", h.GetCommission)
	r.With(middleware.RequirePermission("sales:commission:read")).Get("/sales/documents/{docId}/commissions", h.ListCommissionsByDoc)
	r.With(middleware.RequirePermission("sales:commission:manage")).Post("/sales/commissions/{id}/approve", h.ApproveCommission)
	r.With(middleware.RequirePermission("sales:commission:manage")).Post("/sales/commissions/{id}/cancel", h.CancelCommission)
	r.With(middleware.RequirePermission("sales:commission:pay")).Post("/sales/commissions/{id}/mark-paid", h.MarkCommissionPaid)

	// ── Attributions ─────────────────────────────────────────
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/attributions", h.ListAttributions)
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/attributions/{id}", h.GetAttribution)
	r.With(middleware.RequirePermission("sales:agent:manage")).Post("/sales/attributions", h.CreateAttribution)
	r.With(middleware.RequirePermission("sales:agent:manage")).Delete("/sales/attributions/{id}", h.RevokeAttribution)

	// ── Visit Logs ───────────────────────────────────────────
	r.With(middleware.RequirePermission("sales:visit:read")).Get("/sales/visits", h.ListVisits)
	r.With(middleware.RequirePermission("sales:visit:read")).Get("/sales/visits/{id}", h.GetVisit)
	r.With(middleware.RequirePermission("sales:visit:manage")).Post("/sales/visits", h.CreateVisit)
	r.With(middleware.RequirePermission("sales:visit:manage")).Delete("/sales/visits/{id}", h.DeleteVisit)
	r.With(middleware.RequirePermission("sales:visit:read")).Get("/sales/agents/{agentId}/visit-stats", h.GetVisitStats)
}
