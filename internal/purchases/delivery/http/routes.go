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
		r.Use(middleware.RequireModule("SAL"))

		// ── Suppliers ───────────────────────────────────────────
		r.With(middleware.RequirePermission("purchases:supplier:read")).Get("/purchases/suppliers", h.ListSuppliers)
		r.With(middleware.RequirePermission("purchases:supplier:read")).Get("/purchases/suppliers/search", h.SearchSuppliers)
		r.With(middleware.RequirePermission("purchases:supplier:read")).Get("/purchases/suppliers/{id}", h.GetSupplier)
		r.With(middleware.RequirePermission("purchases:supplier:read")).Get("/purchases/suppliers/{id}/balance", h.GetSupplierBalance)
		r.With(middleware.RequirePermission("purchases:supplier:read")).Get("/purchases/suppliers/{id}/outstanding-invoices", h.ListSupplierOutstandingInvoices)
		r.With(middleware.RequirePermission("purchases:supplier:read")).Post("/purchases/suppliers/{id}/ensure-floating-sub", h.EnsureSupplierSub)
		r.With(middleware.RequirePermission("purchases:supplier:create")).Post("/purchases/suppliers", h.CreateSupplier)
		r.With(middleware.RequirePermission("purchases:supplier:update")).Put("/purchases/suppliers/{id}", h.UpdateSupplier)
		r.With(middleware.RequirePermission("purchases:supplier:delete")).Delete("/purchases/suppliers/{id}", h.DeleteSupplier)

		// ── Documents ───────────────────────────────────────────
		r.With(middleware.RequirePermission("purchases:invoice:read")).Get("/purchases/documents", h.ListPurchaseDocs)
		r.With(middleware.RequirePermission("purchases:invoice:read")).Get("/purchases/documents/{id}", h.GetPurchaseDoc)
		r.With(middleware.RequirePermission("purchases:invoice:create")).Post("/purchases/documents", h.CreatePurchaseDoc)
		r.With(middleware.RequirePermission("purchases:invoice:update")).Put("/purchases/documents/{id}", h.UpdatePurchaseDoc)
		r.With(middleware.RequirePermission("purchases:invoice:delete")).Delete("/purchases/documents/{id}", h.DeletePurchaseDoc)
		r.With(middleware.RequirePermission("purchases:invoice:confirm")).Post("/purchases/documents/{id}/confirm", h.ConfirmPurchaseDoc)
		r.With(middleware.RequirePermission("purchases:invoice:void")).Post("/purchases/documents/{id}/void", h.VoidPurchaseDoc)
		r.With(middleware.RequirePermission("purchases:invoice:create")).Post("/purchases/documents/{id}/convert-to-invoice", h.ConvertOrderToInvoice)
		r.With(middleware.RequirePermission("purchases:invoice:create")).Post("/purchases/documents/{id}/duplicate", h.DuplicatePurchaseDoc)

		// ── Payments ────────────────────────────────────────────
		r.With(middleware.RequirePermission("purchases:payment:read")).Get("/purchases/payments", h.ListPurchasePayments)
		r.With(middleware.RequirePermission("purchases:payment:read")).Get("/purchases/payments/{id}", h.GetPurchasePayment)
		r.With(middleware.RequirePermission("purchases:payment:create")).Post("/purchases/payments", h.CreatePurchasePayment)
		r.With(middleware.RequirePermission("purchases:payment:void")).Post("/purchases/payments/{id}/void", h.VoidPurchasePayment)

		// ── Settings ────────────────────────────────────────────
		r.With(middleware.RequirePermission("purchases:settings:read")).Get("/purchases/settings", h.GetSettings)
		r.With(middleware.RequirePermission("purchases:settings:update")).Put("/purchases/settings", h.UpdateSettings)

		// ── Reports ─────────────────────────────────────────────
		r.With(middleware.RequirePermission("purchases:report:read")).Get("/purchases/reports/summary", h.PurchasesSummary)
		r.With(middleware.RequirePermission("purchases:report:read")).Get("/purchases/reports/by-period", h.PurchasesByPeriod)
		r.With(middleware.RequirePermission("purchases:report:read")).Get("/purchases/reports/top-suppliers", h.TopSuppliers)
		r.With(middleware.RequirePermission("purchases:report:read")).Get("/purchases/reports/top-products", h.TopProducts)
		r.With(middleware.RequirePermission("purchases:report:read")).Get("/purchases/reports/aging", h.PayablesAging)

		// ── Supplier Statement ──────────────────────────────────
		r.With(middleware.RequirePermission("purchases:supplier:read")).Get("/purchases/suppliers/{id}/statement", h.SupplierStatement)
	})
}
