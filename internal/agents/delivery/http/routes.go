package http

import (
	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

// RegisterRoutes — بازاریاب/کمیسیون قدیمی: نوشتنی‌ها بسته‌اند (410)، خواندن
// تاریخی باز است. این خانواده گیت ماژول نداشت و فقط از فروش قدیمی تغذیه
// می‌شود؛ ثبت بازدید ویزیتور از پورتال خودش (usecase مستقیم) انجام می‌شود و
// از این مسیرها نمی‌گذرد، پس بستن نوشتنی اینجا آن را نمی‌شکند.
func RegisterRoutes(r chi.Router, h *Handler) {
	// ── Agents ──────────────────────────────────────────────
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/agents", h.ListAgents)
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/agents/{id}", h.GetAgent)
	r.With(middleware.RequirePermission("sales:agent:manage")).Post("/sales/agents", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:agent:manage")).Put("/sales/agents/{id}", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:agent:manage")).Delete("/sales/agents/{id}", middleware.LegacyWriteClosed)

	// ── Commission Rules ─────────────────────────────────────
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/agents/{agentId}/rules", h.ListRules)
	r.With(middleware.RequirePermission("sales:agent:manage")).Put("/sales/agents/{agentId}/rules", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:agent:manage")).Delete("/sales/agents/rules/{id}", middleware.LegacyWriteClosed)

	// ── Commissions ──────────────────────────────────────────
	r.With(middleware.RequirePermission("sales:commission:read")).Get("/sales/commissions", h.ListCommissions)
	r.With(middleware.RequirePermission("sales:commission:read")).Get("/sales/commissions/{id}", h.GetCommission)
	r.With(middleware.RequirePermission("sales:commission:read")).Get("/sales/documents/{docId}/commissions", h.ListCommissionsByDoc)
	r.With(middleware.RequirePermission("sales:commission:manage")).Post("/sales/commissions/{id}/approve", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:commission:manage")).Post("/sales/commissions/{id}/cancel", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:commission:pay")).Post("/sales/commissions/{id}/mark-paid", middleware.LegacyWriteClosed)

	// ── Attributions ─────────────────────────────────────────
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/attributions", h.ListAttributions)
	r.With(middleware.RequirePermission("sales:agent:read")).Get("/sales/attributions/{id}", h.GetAttribution)
	r.With(middleware.RequirePermission("sales:agent:manage")).Post("/sales/attributions", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:agent:manage")).Delete("/sales/attributions/{id}", middleware.LegacyWriteClosed)

	// ── Visit Logs ───────────────────────────────────────────
	r.With(middleware.RequirePermission("sales:visit:read")).Get("/sales/visits", h.ListVisits)
	r.With(middleware.RequirePermission("sales:visit:read")).Get("/sales/visits/{id}", h.GetVisit)
	r.With(middleware.RequirePermission("sales:visit:manage")).Post("/sales/visits", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:visit:manage")).Delete("/sales/visits/{id}", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:visit:read")).Get("/sales/agents/{agentId}/visit-stats", h.GetVisitStats)
}
