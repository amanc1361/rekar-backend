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

		// فروش قدیمی: نوشتنی‌ها (ساخت/ویرایش/حذف/تأیید/ابطال سند، پرداخت،
		// پیوست، تنظیمات) بسته‌اند و 410 می‌دهند؛ خواندن تاریخی و گزارش‌ها
		// بازند. گیت SAL به‌تنهایی کافی نبود چون همان ماژول زنده‌ی فروشگاه
		// است. فروش زنده از مسیر store/POS/آنلاین می‌رود و دست‌نخورده است.

		// ── Customers ───────────────────────────────────────────
		r.With(middleware.RequirePermission("sales:customer:read")).Get("/sales/customers/{id}/outstanding-invoices", h.ListOutstandingInvoices)

		// ── Documents ───────────────────────────────────────────
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents", h.ListSalesDocs)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}", h.GetSalesDoc)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}/attachments", h.ListAttachments)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}/attachments/{attId}/download", h.DownloadAttachment)
		r.With(middleware.RequirePermission("sales:invoice:update")).Post("/sales/documents/{id}/lines/{lineId}/attachments", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:invoice:update")).Delete("/sales/attachments/{attId}", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:invoice:create")).Post("/sales/documents", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:invoice:update")).Put("/sales/documents/{id}", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:invoice:delete")).Delete("/sales/documents/{id}", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:invoice:confirm")).Post("/sales/documents/{id}/confirm", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:invoice:void")).Post("/sales/documents/{id}/void", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:invoice:create")).Post("/sales/documents/{id}/convert-to-invoice", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:invoice:create")).Post("/sales/documents/{id}/duplicate", middleware.LegacyWriteClosed)
		// Phase 2: Returns
		r.With(middleware.RequirePermission("sales:invoice:create")).Post("/sales/documents/{id}/create-return", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}/returns", h.ListReturnsForInvoice)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}/returnable-quantities", h.GetReturnableQuantities)
		// Phase 3.1: Document Agents (split shares persistence)
		r.With(middleware.RequirePermission("sales:invoice:read")).Get("/sales/documents/{id}/agents", h.GetDocumentAgents)

		// ── Payments ────────────────────────────────────────────
		r.With(middleware.RequirePermission("sales:payment:read")).Get("/sales/payments", h.ListPayments)
		r.With(middleware.RequirePermission("sales:payment:read")).Get("/sales/payments/{id}", h.GetPayment)
		r.With(middleware.RequirePermission("sales:payment:create")).Post("/sales/payments", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:payment:void")).Post("/sales/payments/{id}/void", middleware.LegacyWriteClosed)
		r.With(middleware.RequirePermission("sales:payment:read")).Get("/sales/payments/{id}/allocations", h.GetPaymentAllocations)

		// ── Settings — فقط مدیران ───────────────────────────────
		r.With(middleware.RequirePermission("sales:settings:read")).Get("/sales/settings", h.GetSettings)
		r.With(middleware.RequirePermission("sales:settings:update")).Put("/sales/settings", middleware.LegacyWriteClosed)

		// ── Reports ─────────────────────────────────────────────
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/summary", h.SalesSummary)
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/by-period", h.SalesByPeriod)
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/top-customers", h.TopCustomers)
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/top-products", h.TopProducts)
		r.With(middleware.RequirePermission("sales:report:read")).Get("/sales/reports/aging", h.ReceivablesAging)
	})
}
