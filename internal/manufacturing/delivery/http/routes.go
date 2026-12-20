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
		r.Use(middleware.RequireModule("PRD"))

		// BOM
		r.With(middleware.RequirePermission("prd:bom:read")).Get("/manufacturing/boms", h.ListBOMs)
		r.With(middleware.RequirePermission("prd:bom:read")).Get("/manufacturing/boms/{id}", h.GetBOM)
		r.With(middleware.RequirePermission("prd:bom:create")).Post("/manufacturing/boms", h.CreateBOM)
		r.With(middleware.RequirePermission("prd:bom:update")).Put("/manufacturing/boms/{id}", h.UpdateBOM)
		r.With(middleware.RequirePermission("prd:bom:delete")).Delete("/manufacturing/boms/{id}", h.DeleteBOM)
		r.With(middleware.RequirePermission("prd:bom:read")).Get("/manufacturing/boms/{id}/explode", h.ExplodeBOM)
		r.With(middleware.RequirePermission("prd:bom:read")).Get("/manufacturing/boms/{id}/availability", h.CheckBOMAvailability)

		r.With(middleware.RequirePermission("prd:bom:publish")).Post("/manufacturing/boms/{id}/publish", h.PublishBOM)
		r.With(middleware.RequirePermission("prd:bom:create")).Post("/manufacturing/boms/{id}/revisions", h.ReviseBOM)

		// Production Orders
		r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/orders", h.ListOrders)
		r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/orders/{id}", h.GetOrder)
		r.With(middleware.RequirePermission("prd:order:create")).Post("/manufacturing/orders", h.CreateOrder)
		r.With(middleware.RequirePermission("prd:order:update")).Put("/manufacturing/orders/{id}", h.UpdateOrder)
		r.With(middleware.RequirePermission("prd:order:release")).Post("/manufacturing/orders/{id}/start", h.StartOrder)
		r.With(middleware.RequirePermission("prd:order:complete")).Post("/manufacturing/orders/{id}/complete", h.CompleteOrder)
		r.With(middleware.RequirePermission("prd:order:cancel")).Post("/manufacturing/orders/{id}/cancel", h.CancelOrder)
		r.With(middleware.RequirePermission("prd:order:delete")).Delete("/manufacturing/orders/{id}", h.DeleteOrder)

		r.With(middleware.RequirePermission("prd:order:approve")).Post("/manufacturing/orders/{id}/approve", h.ApproveOrder)
		r.With(middleware.RequirePermission("prd:order:release")).Post("/manufacturing/orders/{id}/release", h.ReleaseOrder)
		r.With(middleware.RequirePermission("prd:order:hold")).Post("/manufacturing/orders/{id}/hold", h.HoldOrder)
		r.With(middleware.RequirePermission("prd:order:hold")).Post("/manufacturing/orders/{id}/resume", h.ResumeOrder)
		r.With(middleware.RequirePermission("prd:order:correct")).Post("/manufacturing/orders/{id}/reopen", h.ReopenOrder)
		r.With(middleware.RequireAllPermissions("prd:order:close", "prd:cost:read")).Post("/manufacturing/orders/{id}/close", h.CloseOrder)
		r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/orders/{id}/history", h.OrderHistory)
		r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/orders/{id}/bom", h.OrderBOM)

		// Material Issues — nested under order
		r.With(middleware.RequirePermission("prd:issue:read")).Get("/manufacturing/orders/{orderID}/issues", h.ListIssuesByOrder)
		// Material Issues — independent
		r.With(middleware.RequirePermission("prd:issue:read")).Get("/manufacturing/issues", h.ListIssues)
		r.With(middleware.RequirePermission("prd:issue:create")).Post("/manufacturing/issues", h.CreateIssue)
		r.With(middleware.RequirePermission("prd:issue:read")).Get("/manufacturing/issues/{id}", h.GetIssue)
		r.With(middleware.RequirePermission("prd:issue:post")).Post("/manufacturing/issues/{id}/post", h.PostIssue)
		r.With(middleware.RequirePermission("prd:issue:post")).Post("/manufacturing/issues/{id}/cancel", h.CancelIssue)
		r.With(middleware.RequirePermission("prd:issue:create")).Delete("/manufacturing/issues/{id}", h.DeleteIssue)

		// Production Receipts
		r.With(middleware.RequirePermission("prd:receipt:read")).Get("/manufacturing/orders/{orderID}/receipts", h.ListReceiptsByOrder)
		r.With(middleware.RequirePermission("prd:receipt:read")).Get("/manufacturing/receipts", h.ListReceipts)
		r.With(middleware.RequirePermission("prd:receipt:create")).Post("/manufacturing/receipts", h.CreateReceipt)
		r.With(middleware.RequirePermission("prd:receipt:read")).Get("/manufacturing/receipts/{id}", h.GetReceipt)
		r.With(middleware.RequirePermission("prd:receipt:post")).Post("/manufacturing/receipts/{id}/post", h.PostReceipt)
		r.With(middleware.RequirePermission("prd:receipt:post")).Post("/manufacturing/receipts/{id}/cancel", h.CancelReceipt)
		r.With(middleware.RequirePermission("prd:receipt:create")).Delete("/manufacturing/receipts/{id}", h.DeleteReceipt)
		h.registerCostFlowRoutes(r)
		h.registerRoutingRoutes(r)
		h.registerQualityRoutes(r)
		h.registerStandardRoutes(r)

		// Reports
		r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/reports/production-cost", h.ReportProductionCost)
		r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/reports/wastage", h.ReportWastage)
		r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/reports/material-consumption", h.ReportMaterialConsumption)
		r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/reports/in-progress", h.ReportInProgress)
		r.With(middleware.RequirePermission("prd:order:read")).Get("/manufacturing/dashboard", h.Dashboard)

		// بهای تمام‌شده — سربار/دستمزد per سفارش
		r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/orders/{orderId}/costs", h.ListProductionCosts)
		r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/orders/{orderId}/variance", h.OrderVariance)
		r.With(middleware.RequirePermission("prd:cost:create")).Post("/manufacturing/orders/{orderId}/costs", h.AddProductionCost)
		r.With(middleware.RequirePermission("prd:cost:create")).Post("/manufacturing/orders/{orderId}/apply-default-rates", h.ApplyDefaultRates)
		r.With(middleware.RequirePermission("prd:cost:delete")).Delete("/manufacturing/costs/{costId}", h.DeleteProductionCost)

		// تنظیمات تولید
		r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/settings", h.GetManufacturingSettings)
		r.With(middleware.RequirePermission("prd:settings:update")).Put("/manufacturing/settings", h.UpdateManufacturingSettings)
	})
}
