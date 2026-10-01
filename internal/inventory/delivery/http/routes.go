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

		// کاتالوگ کالا: کالا، گونه، واحد، ویژگی، مالیات، فهرست قیمت، حل قیمت
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products", h.ListProducts)
		r.With(middleware.RequirePermission("inv:product:create")).Get("/inventory/products/next-code", h.NextProductCode)
		r.With(middleware.RequirePermission("inv:product:create")).Post("/inventory/products/variants/generate", h.GenerateVariants)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/{id}", h.GetProduct)
		r.With(middleware.RequirePermission("inv:product:create")).Post("/inventory/products", h.CreateProduct)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/{id}", h.UpdateProduct)
		r.With(middleware.RequirePermission("inv:product:delete")).Delete("/inventory/products/{id}", h.DeleteProduct)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/{id}/options", h.ListProductOptions)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/products/{id}/options", h.ReplaceProductOptions)
		r.With(middleware.RequirePermission("inv:product:read")).Post("/inventory/products/{id}/price-quote", h.PriceQuote)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/variants/search", h.SearchVariants)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/variants/{id}", h.GetVariant)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/barcodes/{barcode}", h.FindBarcode)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/prices/resolve", h.ResolvePrice)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/units", h.ListUnits)
		r.With(middleware.RequirePermission("inv:product:create")).Post("/inventory/units", h.CreateUnit)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/attributes", h.ListAttributes)
		r.With(middleware.RequirePermission("inv:product:create")).Post("/inventory/attributes", h.SaveAttribute)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/attributes/{id}", h.SaveAttribute)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/tax-profiles", h.ListTaxProfiles)
		r.With(middleware.RequirePermission("inv:product:create")).Post("/inventory/tax-profiles", h.SaveTaxProfile)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/tax-profiles/{id}", h.SaveTaxProfile)
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/price-lists", h.ListPriceLists)
		r.With(middleware.RequirePermission("inv:product:create")).Post("/inventory/price-lists", h.SavePriceList)
		r.With(middleware.RequirePermission("inv:product:update")).Put("/inventory/price-lists/{id}", h.SavePriceList)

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
		// رسید و حواله (مجوزهای inv:document:* موجود)
		r.With(middleware.RequirePermission("inv:document:read")).Get("/inventory/transaction-types", h.ListTransactionTypes)
		r.With(middleware.RequirePermission("inv:document:read")).Get("/inventory/transactions", h.ListTransactions)
		r.With(middleware.RequirePermission("inv:document:read")).Get("/inventory/batches/available", h.AvailableBatches)
		r.With(middleware.RequirePermission("inv:document:read")).Get("/inventory/transactions/{id}", h.GetTransaction)
		r.With(middleware.RequirePermission("inv:document:create")).Post("/inventory/transactions", h.CreateTransaction)
		r.With(middleware.RequirePermission("inv:document:update")).Put("/inventory/transactions/{id}", h.UpdateTransaction)
		r.With(middleware.RequirePermission("inv:document:delete")).Delete("/inventory/transactions/{id}", h.DeleteTransaction)
		r.With(middleware.RequirePermission("inv:document:confirm")).Post("/inventory/transactions/{id}/finalize", h.FinalizeTransaction)
		r.With(middleware.RequirePermission("inv:document:void")).Post("/inventory/transactions/{id}/cancel", h.CancelTransaction)

		// Stock + Reports
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock", h.ListStock)
		// لیست کالاها (کالا × انبار) و موقعیت کالا در انبار
		r.With(middleware.RequirePermission("inv:product:read")).Get("/inventory/products/stock-list", h.ProductStockList)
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

		// ردیابی: بچ و سریال (زیرساخت؛ اتصال به رسید و حواله در کار بعدی)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/batches", h.CreateBatch)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/serials", h.RegisterSerials)

		// انبارگردانی
		// انبارگردانی
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock-counts", h.ListStockCounts)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts", h.CreateStockCount)
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock-counts/{id}", h.GetStockCount)
		r.With(middleware.RequirePermission("inv:stock:update")).Put("/inventory/stock-counts/{id}", h.UpdateStockCount)
		r.With(middleware.RequirePermission("inv:stock:update")).Delete("/inventory/stock-counts/{id}", h.DeleteStockCount)
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock-counts/{id}/lines", h.StockCountLines)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts/{id}/lines", h.AddStockCountLines)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts/{id}/load-warehouse-products", h.LoadWarehouseProducts)
		r.With(middleware.RequirePermission("inv:stock:update")).Delete("/inventory/stock-counts/{id}/lines/{lineId}", h.RemoveStockCountLine)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts/{id}/start", h.StartStockCount)
		r.With(middleware.RequirePermission("inv:stock:update")).Patch("/inventory/stock-counts/{id}/lines/{lineId}/count", h.SetLineCount)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts/{id}/counts/batch", h.SetCountsBatch)
		r.With(middleware.RequirePermission("inv:stock:update")).Put("/inventory/stock-counts/{id}/lines/{lineId}/batches", h.SetLineBatches)
		r.With(middleware.RequirePermission("inv:stock:update")).Put("/inventory/stock-counts/{id}/lines/{lineId}/serials", h.SetLineSerials)
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock-counts/{id}/lines/{lineId}/tracking", h.LineTracking)
		r.With(middleware.RequirePermission("inv:stock:read")).Get("/inventory/stock-counts/{id}/barcode/{code}", h.LineByBarcode)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts/{id}/finalize", h.FinalizeStockCount)
		r.With(middleware.RequirePermission("inv:stock:update")).Post("/inventory/stock-counts/{id}/cancel", h.CancelStockCount)
	})
}
