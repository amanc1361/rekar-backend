package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW, tenantMW)
		// خزانه‌ی قدیمی فقط برای صندوق فروشگاهی (POS) تا بازطراحی آن: تعریف صندوق و حساب بانکی صندوق فروشگاهی
		r.Use(middleware.RequireModule("SAL"))

		// ── Cash Boxes ──────────────────────────────────────
		r.With(middleware.RequirePermission("treasury:cash_box:read")).Get("/treasury/cash-boxes", h.ListCashBoxes)
		r.With(middleware.RequirePermission("treasury:cash_box:read")).Get("/treasury/cash-boxes/{id}", h.GetCashBox)
		r.With(middleware.RequirePermission("treasury:cash_box:create")).Post("/treasury/cash-boxes", h.CreateCashBox)
		r.With(middleware.RequirePermission("treasury:cash_box:update")).Put("/treasury/cash-boxes/{id}", h.UpdateCashBox)
		r.With(middleware.RequirePermission("treasury:cash_box:delete")).Delete("/treasury/cash-boxes/{id}", h.DeleteCashBox)

		// ── Bank Accounts ───────────────────────────────────
		r.With(middleware.RequirePermission("treasury:bank:read")).Get("/treasury/banks", h.ListBanks)
		r.With(middleware.RequirePermission("treasury:bank:read")).Get("/treasury/banks/{id}", h.GetBank)
		r.With(middleware.RequirePermission("treasury:bank:create")).Post("/treasury/banks", h.CreateBank)
		r.With(middleware.RequirePermission("treasury:bank:update")).Put("/treasury/banks/{id}", h.UpdateBank)
		r.With(middleware.RequirePermission("treasury:bank:delete")).Delete("/treasury/banks/{id}", h.DeleteBank)

	})
}
