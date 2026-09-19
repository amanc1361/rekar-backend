package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW, tenantMW)
		// دسترسی ماژولی: بدون اشتراک، هیچ endpointی پاسخ نمی‌دهد
		r.Use(middleware.RequireModule("FA"))

		// Categories
		r.With(middleware.RequirePermission("fa:category:read")).Get("/fixed-assets/categories", h.ListCategories)
		r.With(middleware.RequirePermission("fa:category:read")).Get("/fixed-assets/categories/{id}", h.GetCategory)
		r.With(middleware.RequirePermission("fa:category:create")).Post("/fixed-assets/categories", h.CreateCategory)
		r.With(middleware.RequirePermission("fa:category:create")).Post("/fixed-assets/categories/seed-defaults", h.SeedDefaultCategories)
		r.With(middleware.RequirePermission("fa:category:update")).Put("/fixed-assets/categories/{id}", h.UpdateCategory)
		r.With(middleware.RequirePermission("fa:category:delete")).Delete("/fixed-assets/categories/{id}", h.DeleteCategory)

		// Assets
		r.With(middleware.RequirePermission("fa:asset:read")).Get("/fixed-assets/assets", h.ListAssets)
		r.With(middleware.RequirePermission("fa:asset:read")).Get("/fixed-assets/assets/{id}", h.GetAsset)
		r.With(middleware.RequirePermission("fa:asset:create")).Post("/fixed-assets/assets", h.CreateAsset)
		r.With(middleware.RequirePermission("fa:asset:update")).Put("/fixed-assets/assets/{id}", h.UpdateAsset)
		r.With(middleware.RequirePermission("fa:asset:update")).Post("/fixed-assets/assets/{id}/status", h.ChangeAssetStatus)
		r.With(middleware.RequirePermission("fa:asset:delete")).Delete("/fixed-assets/assets/{id}", h.DeleteAsset)

		// Depreciation Periods
		r.With(middleware.RequirePermission("fa:depreciation:read")).Get("/fixed-assets/dep-periods", h.ListDepPeriods)
		r.With(middleware.RequirePermission("fa:depreciation:read")).Get("/fixed-assets/dep-periods/{id}", h.GetDepPeriod)
		r.With(middleware.RequirePermission("fa:depreciation:run")).Post("/fixed-assets/dep-periods", h.CreateDepPeriod)
		r.With(middleware.RequirePermission("fa:depreciation:run")).Delete("/fixed-assets/dep-periods/{id}", h.DeleteDepPeriod)
		r.With(middleware.RequirePermission("fa:depreciation:run")).Post("/fixed-assets/dep-periods/{id}/calculate", h.BatchCalculate)
		r.With(middleware.RequirePermission("fa:depreciation:finalize")).Post("/fixed-assets/dep-periods/{id}/finalize", h.FinalizeDepPeriod)
		r.With(middleware.RequirePermission("fa:depreciation:finalize")).Post("/fixed-assets/dep-periods/{id}/reopen", h.ReopenDepPeriod)
		r.With(middleware.RequirePermission("fa:depreciation:read")).Get("/fixed-assets/dep-periods/{periodID}/lines", h.ListDepLines)
		r.With(middleware.RequirePermission("fa:depreciation:read")).Get("/fixed-assets/assets/{id}/dep-history", h.ListAssetDepHistory)
		r.With(middleware.RequirePermission("fa:depreciation:read")).Get("/fixed-assets/schedule", h.AnnualSchedule)

		// Disposals
		r.With(middleware.RequirePermission("fa:disposal:read")).Get("/fixed-assets/disposals", h.ListDisposals)
		r.With(middleware.RequirePermission("fa:disposal:read")).Get("/fixed-assets/disposals/{id}", h.GetDisposal)
		r.With(middleware.RequirePermission("fa:disposal:create")).Post("/fixed-assets/disposals", h.CreateDisposal)
		r.With(middleware.RequirePermission("fa:disposal:read")).Get("/fixed-assets/assets/{id}/disposals", h.ListAssetDisposals)

		// Maintenance
		r.With(middleware.RequirePermission("fa:maintenance:read")).Get("/fixed-assets/maintenance", h.ListMaintenance)
		r.With(middleware.RequirePermission("fa:maintenance:read")).Get("/fixed-assets/maintenance/{id}", h.GetMaintenance)
		r.With(middleware.RequirePermission("fa:maintenance:create")).Post("/fixed-assets/maintenance", h.CreateMaintenance)
		r.With(middleware.RequirePermission("fa:maintenance:create")).Delete("/fixed-assets/maintenance/{id}", h.DeleteMaintenance)
		r.With(middleware.RequirePermission("fa:maintenance:read")).Get("/fixed-assets/assets/{id}/maintenance", h.ListAssetMaintenance)

		// Reports
		r.With(middleware.RequirePermission("fa:asset:read")).Get("/fixed-assets/reports/asset-register", h.ReportAssetRegister)
		r.With(middleware.RequirePermission("fa:asset:read")).Get("/fixed-assets/reports/asset-aging", h.ReportAssetAging)
		r.With(middleware.RequirePermission("fa:disposal:read")).Get("/fixed-assets/reports/disposal-summary", h.ReportDisposalSummary)
	})
}
