package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW, tenantMW)

		// Config
		r.With(middleware.RequirePermission("moadian:config:read")).Get("/moadian/config", h.GetConfig)
		r.With(middleware.RequirePermission("moadian:config:update")).Put("/moadian/config", h.SaveConfig)

		// Submissions
		r.With(middleware.RequirePermission("moadian:submit:read")).Get("/moadian/submissions", h.ListSubmissions)
		r.With(middleware.RequirePermission("moadian:submit:read")).Get("/moadian/submissions/{id}", h.GetSubmission)
		r.With(middleware.RequirePermission("moadian:submit:read")).Get("/moadian/sales-documents/{id}/submission", h.GetSubmissionBySalesDoc)
		r.With(middleware.RequirePermission("moadian:submit:create")).Post("/moadian/sales-documents/{id}/submit", h.SubmitSalesDoc)
		r.With(middleware.RequirePermission("moadian:submit:read")).Post("/moadian/submissions/{id}/inquire", h.InquireSubmission)

		// گزارش فصلی (ماده ۱۶۹)
		r.With(middleware.RequirePermission("moadian:submit:read")).Get("/moadian/seasonal-report", h.SeasonalReport)

		// اظهارنامه ارزش افزوده
		r.With(middleware.RequirePermission("moadian:submit:read")).Get("/moadian/vat-return", h.VATReturn)
	})
}
