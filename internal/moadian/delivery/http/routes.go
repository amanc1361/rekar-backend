package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW, tenantMW, middleware.RequireModule("MOADIAN"), middleware.RequireFeature("tax.seasonal_report"))

		// گزارش فصلی (ماده ۱۶۹)
		r.With(middleware.RequirePermission("moadian:submit:read")).Get("/moadian/seasonal-report", h.SeasonalReport)

		// اظهارنامه ارزش افزوده
		r.With(middleware.RequirePermission("moadian:submit:read")).Get("/moadian/vat-return", h.VATReturn)
	})
}
