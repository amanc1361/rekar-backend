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

		// ── Customers ───────────────────────────────────────────
		r.With(middleware.RequirePermission("sales:customer:read")).Get("/sales/customers", h.ListCustomers)
		r.With(middleware.RequirePermission("sales:customer:read")).Get("/sales/customers/search", h.SearchCustomers)
		r.With(middleware.RequirePermission("sales:customer:create")).Get("/sales/customers/next-code", h.NextCustomerCode)
		r.With(middleware.RequirePermission("sales:customer:read")).Get("/sales/customers/{id}", h.GetCustomer)
		r.With(middleware.RequirePermission("sales:customer:create")).Post("/sales/customers", h.CreateCustomer)
		r.With(middleware.RequirePermission("sales:customer:update")).Put("/sales/customers/{id}", h.UpdateCustomer)
		r.With(middleware.RequirePermission("sales:customer:delete")).Delete("/sales/customers/{id}", h.DeleteCustomer)
		r.With(middleware.RequirePermission("sales:customer:read")).Get("/sales/customers/{id}/balance", h.GetCustomerBalance)
		r.With(middleware.RequirePermission("sales:customer:read")).Get("/sales/customers/{id}/credit-check", h.CheckCreditLimit)
		r.With(middleware.RequirePermission("sales:customer:read")).Post("/sales/customers/{id}/ensure-floating-sub", h.EnsureCustomerSub)
		r.With(middleware.RequirePermission("sales:customer:read")).Get("/sales/customers/{id}/statement", h.CustomerStatement)
		r.With(middleware.RequirePermission("sales:customer:read")).Get("/sales/customers/{id}/outstanding-invoices", h.ListOutstandingInvoices)

		// ── Documents ───────────────────────────────────────────
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents", h.ListSalesDocs)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}", h.GetSalesDoc)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}/attachments", h.ListAttachments)
		r.With(middleware.RequirePermission("sales:invoice:update")).Post("/sales/documents/{id}/lines/{lineId}/attachments", h.UploadLineAttachment)
		r.With(middleware.RequirePermission("sales:invoice:update")).Delete("/sales/attachments/{attId}", h.DeleteLineAttachment)
		r.With(middleware.RequirePermission("sales:invoice:create")).Post("/sales/documents", h.CreateSalesDoc)
		r.With(middleware.RequirePermission("sales:invoice:update")).Put("/sales/documents/{id}", h.UpdateSalesDoc)
		r.With(middleware.RequirePermission("sales:invoice:delete")).Delete("/sales/documents/{id}", h.DeleteSalesDoc)
		r.With(middleware.RequirePermission("sales:invoice:confirm")).Post("/sales/documents/{id}/confirm", h.ConfirmSalesDoc)
		r.With(middleware.RequirePermission("sales:invoice:void")).Post("/sales/documents/{id}/void", h.VoidSalesDoc)
		r.With(middleware.RequirePermission("sales:invoice:create")).Post("/sales/documents/{id}/convert-to-invoice", h.ConvertSalesDocToInvoice)
		r.With(middleware.RequirePermission("sales:invoice:create")).Post("/sales/documents/{id}/duplicate", h.DuplicateSalesDoc)
		// Phase 2: Returns
		r.With(middleware.RequirePermission("sales:invoice:create")).Post("/sales/documents/{id}/create-return", h.CreateReturnFromInvoice)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}/returns", h.ListReturnsForInvoice)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}/returnable-quantities", h.GetReturnableQuantities)
		// Phase 3.1: Document Agents (split shares persistence)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}/agents", h.GetDocumentAgents)

		// ── Payments ────────────────────────────────────────────
		r.With(middleware.RequirePermission("sales:payment:read")).Get("/sales/payments", h.ListPayments)
		r.With(middleware.RequirePermission("sales:payment:read")).Get("/sales/payments/{id}", h.GetPayment)
		r.With(middleware.RequirePermission("sales:payment:create")).Post("/sales/payments", h.CreatePayment)
		r.With(middleware.RequirePermission("sales:payment:void")).Post("/sales/payments/{id}/void", h.VoidPayment)
		r.With(middleware.RequirePermission("sales:payment:read")).Get("/sales/payments/{id}/allocations", h.GetPaymentAllocations)

		// ── Settings — فقط مدیران ───────────────────────────────
		r.With(middleware.RequirePermission("sales:settings:read")).Get("/sales/settings", h.GetSettings)
		r.With(middleware.RequirePermission("sales:settings:update")).Put("/sales/settings", h.UpdateSettings)

		// ── Reports ─────────────────────────────────────────────
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/summary", h.SalesSummary)
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/by-period", h.SalesByPeriod)
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/top-customers", h.TopCustomers)
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/top-products", h.TopProducts)
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/aging", h.ReceivablesAging)
	})
}
