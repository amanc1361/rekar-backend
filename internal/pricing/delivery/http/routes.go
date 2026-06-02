package http

import (
	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func RegisterRoutes(r chi.Router, h *Handler) {
	// Price Lists
	r.With(middleware.RequirePermission("sales:pricelist:read")).Get("/sales/pricelists", h.ListPriceLists)
	r.With(middleware.RequirePermission("sales:pricelist:read")).Get("/sales/pricelists/{id}", h.GetPriceList)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Post("/sales/pricelists", h.CreatePriceList)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Put("/sales/pricelists/{id}", h.UpdatePriceList)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Delete("/sales/pricelists/{id}", h.DeletePriceList)

	// Price List Items
	r.With(middleware.RequirePermission("sales:pricelist:read")).Get("/sales/pricelists/{id}/items", h.ListItems)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Post("/sales/pricelists/{id}/items", h.UpsertItem)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Post("/sales/pricelists/{id}/items/bulk", h.BulkUpsertItems)
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Delete("/sales/pricelists/{id}/items/{itemId}", h.DeleteItem)

	// Resolve Price (utility for invoice form)
	r.With(middleware.RequirePermission("sales:pricelist:read")).Post("/sales/pricelists/resolve", h.ResolvePrice)

	// Customer
	r.With(middleware.RequirePermission("sales:pricelist:manage")).Put("/sales/customers/{customerId}/pricelist", h.SetCustomerPriceList)

	// Coupons
	r.With(middleware.RequirePermission("sales:coupon:read")).Get("/sales/coupons", h.ListCoupons)
	r.With(middleware.RequirePermission("sales:coupon:read")).Get("/sales/coupons/{id}", h.GetCoupon)
	r.With(middleware.RequirePermission("sales:coupon:manage")).Post("/sales/coupons", h.CreateCoupon)
	r.With(middleware.RequirePermission("sales:coupon:manage")).Put("/sales/coupons/{id}", h.UpdateCoupon)
	r.With(middleware.RequirePermission("sales:coupon:manage")).Delete("/sales/coupons/{id}", h.DeleteCoupon)
	r.With(middleware.RequirePermission("sales:coupon:read")).Post("/sales/coupons/validate", h.ValidateCoupon)
}
