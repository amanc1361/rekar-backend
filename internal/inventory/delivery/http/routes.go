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
		// دسترسی ماژولی: بدون اشتراک این ماژول، هیچ endpointی پاسخ نمی‌دهد.
		// قبلاً فقط منو پنهان می‌شد که امنیت نیست — آدرس مستقیم کار می‌کرد.
		r.Use(middleware.RequireModule("INV"))

		// Categories
		r.With(middleware.RequirePermission("inv:category:read")).Get("/inventory/categories", h.ListCategories)
		r.With(middleware.RequirePermission("inv:category:create")).Post("/inventory/categories", h.CreateCategory)
		r.With(middleware.RequirePermission("inv:category:update")).Put("/inventory/categories/{id}", h.UpdateCategory)
		r.With(middleware.RequirePermission("inv:category:delete")).Delete("/inventory/categories/{id}", h.DeleteCategory)

		// Products
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products", h.ListProducts)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/search", h.SearchProducts)
		r.With(middleware.RequirePermission("inv:product:create")).Get("/inventory/products/next-code", h.NextProductCode)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/{id}", h.GetProduct)
		r.With(middleware.RequirePermission("inv:product:create")).Post("/inventory/products", h.CreateProduct)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/{id}", h.UpdateProduct)
		r.With(middleware.RequirePermission("inv:product:delete")).Delete("/inventory/products/{id}", h.DeleteProduct)
		// Phase 4.2: image upload
		r.With(middleware.RequirePermission("inv:product:update")).Post("/inventory/products/{id}/image", h.UploadProductImage)
		r.With(middleware.RequirePermission("inv:product:update")).Delete("/inventory/products/{id}/image", h.DeleteProductImage)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/{id}/units", h.ListProductUnits)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/{id}/units", h.ReplaceProductUnits)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/{id}/options", h.ListProductOptions)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/{id}/options", h.ReplaceProductOptions)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/{id}/pricing", h.UpdateProductPricing)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/{id}/production-mode", h.UpdateProductionMode)
		r.With(middleware.RequirePermission("inv:product:read")).Post("/inventory/products/{id}/price-quote", h.PriceQuote)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/{id}/variants", h.ListVariants)
		r.With(middleware.RequirePermission("inv:product:create")).Post("/inventory/products/{id}/variants/generate", h.GenerateVariants)
		r.With(middleware.RequirePermission("inv:product:update")).Patch("/inventory/products/variants/{id}", h.UpdateVariant)
		// گالری تصاویر (بهینه‌شده: سه سایز)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/{id}/images", h.ListProductImages)
		r.With(middleware.RequirePermission("inv:product:update")).Post("/inventory/products/{id}/images", h.UploadProductGalleryImage)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/{id}/images/order", h.ReorderProductImages)
		r.With(middleware.RequirePermission("inv:product:update")).Delete("/inventory/products/images/{imageId}", h.DeleteProductGalleryImage)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/images/{imageId}/primary", h.SetPrimaryProductImage)

		// Warehouses
		r.With(middleware.RequirePermission("inv:warehouse:read")).Get("/inventory/warehouses", h.ListWarehouses)
		r.With(middleware.RequirePermission("inv:warehouse:create")).Get("/inventory/warehouses/next-code", h.NextWarehouseCode)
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
		// لیست کالاها (کالا × انبار) و موقعیت کالا در انبار
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/stock-list", h.ProductStockList)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/units", h.ProductUnits)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/product-locations", h.GetProductLocation)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/product-locations", h.SetProductLocation)
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock/products/{id}", h.ProductStock)
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/products/{id}/last-purchase-price", h.LastPurchasePrice)
		r.With(middleware.RequirePermission("inv:report:read")).Get("/inventory/reports/kardex/{productId}", h.Kardex)
		r.With(middleware.RequirePermission("inv:report:read")).Get("/inventory/reports/goods-movement", h.GoodsMovement)
		r.With(middleware.RequirePermission("inv:report:read")).Get("/inventory/reports/low-stock", h.LowStock)
		r.With(middleware.RequirePermission("inv:report:read")).Get("/inventory/reports/reorder-suggestions", h.ReorderSuggestions)
		// ارزش‌گذاری و کارت حسابداری: علاوه بر گزارش انبار، مجوز حسابداری لازم است
		r.With(middleware.RequirePermission("inv:report:read"), middleware.RequirePermission("acc:report:read")).Get("/inventory/reports/valuation", h.Valuation)
		r.With(middleware.RequirePermission("inv:report:read"), middleware.RequirePermission("acc:report:read")).Get("/inventory/reports/accounting-kardex", h.AccountingKardex)

		// Settings
		r.With(middleware.RequirePermission("inv:settings:read")).Get("/inventory/settings", h.GetSettings)
		r.With(middleware.RequirePermission("inv:settings:update")).Put("/inventory/settings", h.UpdateSettings)

		// بچ/سری ساخت و انقضا
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/products/{productId}/batches", h.ListBatches)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/batches", h.CreateBatch)
		r.With(middleware.RequirePermission("inv:report:read")).Get("/inventory/reports/expiring-batches", h.ListExpiringBatches)

		// شماره سریال
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/products/{productId}/serials", h.ListSerials)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/serials", h.CreateSerials)
		r.With(middleware.RequirePermission("inv:stock:update")).Put("/inventory/serials/{id}/status", h.UpdateSerialStatus)

		// انبارگردانی
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock-counts", h.ListStockCounts)
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock-counts/{id}", h.GetStockCount)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts", h.StartStockCount)
		r.With(middleware.RequirePermission("inv:stock:update")).Put("/inventory/stock-counts/{id}/record", h.RecordStockCount)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts/{id}/finalize", h.FinalizeStockCount)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts/{id}/cancel", h.CancelStockCount)
	})
}
