package http

import (
	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

// RegisterRoutes — قیمت‌گذاری قدیمی: نوشتنی‌ها بسته‌اند (410)، خواندن تاریخی
// باز است. لیست قیمت و کوپن قدیمی روی جدول مشترک زنده‌اند (price_lists و
// discount_coupons): حذف قدیمی قیمت‌های گونه‌ی زنده را آبشاری پاک می‌کرد و
// ویرایش کوپن قدیمی بازه‌ی ساعتی فروشگاه آنلاین را null می‌کرد. مسیر زنده‌ی
// لیست قیمت /inventory/price-lists و کوپن آنلاین /shop/growth/coupons است و
// دست‌نخورده می‌ماند. resolve و validate فقط خواندنی‌اند و باز مانده‌اند.
func RegisterRoutes(r chi.Router, h *Handler) {
	// Price Lists
	r.With(middleware.RequirePermission("sales:pricelist:read")).Get("/sales/pricelists", h.ListPriceLists)
	r.With(middleware.RequirePermission("sales:pricelist:read")).Get("/sales/pricelists/{id}", h.GetPriceList)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Post("/sales/pricelists", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Put("/sales/pricelists/{id}", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Delete("/sales/pricelists/{id}", middleware.LegacyWriteClosed)

	// Price List Items
	r.With(middleware.RequirePermission("sales:pricelist:read")).Get("/sales/pricelists/{id}/items", h.ListItems)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Post("/sales/pricelists/{id}/items", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Post("/sales/pricelists/{id}/items/bulk", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Delete("/sales/pricelists/{id}/items/{itemId}", middleware.LegacyWriteClosed)

	// Resolve Price (utility for invoice form)
	r.With(middleware.RequirePermission("sales:pricelist:read")).Post("/sales/pricelists/resolve", h.ResolvePrice)

	// Customer
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Put("/sales/customers/{customerId}/pricelist", middleware.LegacyWriteClosed)

	// Coupons
	r.With(middleware.RequirePermission("sales:coupon:read")).Get("/sales/coupons", h.ListCoupons)
	r.With(middleware.RequirePermission("sales:coupon:read")).Get("/sales/coupons/{id}", h.GetCoupon)
	r.With(middleware.RequirePermission("sales:coupon:manage")).Post("/sales/coupons", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:coupon:manage")).Put("/sales/coupons/{id}", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:coupon:manage")).Delete("/sales/coupons/{id}", middleware.LegacyWriteClosed)
	r.With(middleware.RequirePermission("sales:coupon:read")).Post("/sales/coupons/validate", h.ValidateCoupon)
}
