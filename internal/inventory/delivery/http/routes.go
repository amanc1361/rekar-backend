package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(tenantMW)

		// Categories
		r.With(middleware.RequirePermission("inv:category:read")).Get("/inventory/categories", h.ListCategories)
		r.With(middleware.RequirePermission("inv:category:create")).Post("/inventory/categories", h.CreateCategory)
		r.With(middleware.RequirePermission("inv:category:update")).Put("/inventory/categories/{id}", h.UpdateCategory)
		r.With(middleware.RequirePermission("inv:category:delete")).Delete("/inventory/categories/{id}", h.DeleteCategory)

		// Products
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products", h.ListProducts)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/search", h.SearchProducts)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/{id}", h.GetProduct)
		r.With(middleware.RequirePermission("inv:product:create")).Post("/inventory/products", h.CreateProduct)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/{id}", h.UpdateProduct)
		r.With(middleware.RequirePermission("inv:product:delete")).Delete("/inventory/products/{id}", h.DeleteProduct)
		// Phase 4.2: image upload
		r.With(middleware.RequirePermission("inv:product:update")).Post("/inventory/products/{id}/image", h.UploadProductImage)
		r.With(middleware.RequirePermission("inv:product:update")).Delete("/inventory/products/{id}/image", h.DeleteProductImage)

		// Warehouses
		r.With(middleware.RequirePermission("inv:warehouse:read")).Get("/inventory/warehouses", h.ListWarehouses)
		r.With(middleware.RequirePermission("inv:warehouse:read")).Get("/inventory/warehouses/{id}", h.GetWarehouse)
		r.With(middleware.RequirePermission("inv:warehouse:create")).Post("/inventory/warehouses", h.CreateWarehouse)
		r.With(middleware.RequirePermission("inv:warehouse:update")).Put("/inventory/warehouses/{id}", h.UpdateWarehouse)
		r.With(middleware.RequirePermission("inv:warehouse:delete")).Delete("/inventory/warehouses/{id}", h.DeleteWarehouse)
		r.With(middleware.RequirePermission("inv:warehouse:update")).Post("/inventory/warehouses/{id}/set-default", h.SetDefaultWarehouse)

		// Documents
		r.With(middleware.RequirePermission("inv:document:read")).Get("/inventory/documents", h.ListDocuments)
		r.With(middleware.RequirePermission("inv:document:read")).Get("/inventory/documents/{id}", h.GetDocument)
		r.With(middleware.RequirePermission("inv:document:create")).Post("/inventory/documents", h.CreateDocument)
		r.With(middleware.RequirePermission("inv:document:update")).Put("/inventory/documents/{id}", h.UpdateDocument)
		r.With(middleware.RequirePermission("inv:document:delete")).Delete("/inventory/documents/{id}", h.DeleteDocument)
		r.With(middleware.RequirePermission("inv:document:confirm")).Post("/inventory/documents/{id}/confirm", h.ConfirmDocument)
		r.With(middleware.RequirePermission("inv:document:void")).Post("/inventory/documents/{id}/void", h.VoidDocument)

		// Stock + Reports
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock", h.ListStock)
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock/products/{id}", h.ProductStock)
		r.With(middleware.RequirePermission("inv:report:read")).Get("/inventory/reports/kardex/{productId}", h.Kardex)
		r.With(middleware.RequirePermission("inv:report:read")).Get("/inventory/reports/low-stock", h.LowStock)
		r.With(middleware.RequirePermission("inv:report:read")).Get("/inventory/reports/valuation", h.Valuation)

		// Settings
		r.With(middleware.RequirePermission("inv:settings:read")).Get("/inventory/settings", h.GetSettings)
		r.With(middleware.RequirePermission("inv:settings:update")).Put("/inventory/settings", h.UpdateSettings)
	})
}
