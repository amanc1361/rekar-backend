package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// ManageRoutes — مسیرهای مدیریتی (نیاز به user login = AuthMW + TenantMW)
// در router با r.Use(AuthMW, enforcedTenantMW) مونت می‌شود.
func (h *Handler) ManageRoutes(r chi.Router) {
	r.Route("/storefront/cashiers", func(r chi.Router) {
		r.Get("/", h.ListCashiers)
		r.Post("/", h.CreateCashier)
		r.Get("/{cashierID}", h.GetCashier)
		r.Patch("/{cashierID}", h.UpdateCashier)
		r.Delete("/{cashierID}", h.DeleteCashier)
		r.Post("/{cashierID}/pin", h.ChangePIN)
	})

	r.Get("/storefront/sessions", h.ListSessions)

	// مدیریت صندوق‌های فروشگاه (شامل اتصال به صندوق/بانک خزانه)
	r.Route("/storefront/registers", func(r chi.Router) {
		r.Get("/", h.ListRegisters)
		r.Post("/", h.CreateRegister)
		r.Get("/{registerID}", h.GetRegister)
		r.Patch("/{registerID}", h.UpdateRegister)
	})
}

// PublicLoginRoutes — endpoint های public برای POS login
// نیاز به tenant_id در URL (چون هنوز user login نشده)
// در router بدون AuthMW مونت می‌شود.
func (h *Handler) PublicLoginRoutes(r chi.Router) {
	r.Route("/pos/{tenantID}", func(r chi.Router) {
		r.Get("/cashiers", h.PosListCashiersPublic)
		r.Post("/login", h.PosLogin)
	})
}

// PosRoutes — endpoint های POS terminal (نیاز به CashierToken)
// در router با CashierAuth middleware مونت می‌شود.
func (h *Handler) PosRoutes(r chi.Router) {
	r.Route("/pos/session", func(r chi.Router) {
		r.Get("/", h.GetMySession)
		r.Post("/open", h.OpenSession)
		r.Post("/{sessionID}/close", h.CloseSession)
	})

	// فروش POS — checkout و مدیریت فاکتورها
	r.Post("/pos/checkout", h.PosCheckout)
	r.Route("/pos/sales", func(r chi.Router) {
		r.Get("/", h.PosListSales)
		r.Get("/{id}", h.PosGetSale)
		r.Get("/{id}/receipt", h.PosGetReceipt)
		r.Post("/{id}/void", h.PosVoidSale)
	})

	// کاتالوگ محصولات
	r.Route("/pos/products", func(r chi.Router) {
		r.Get("/", h.PosListProducts)
		r.Get("/lookup", h.PosLookupProduct)
		r.Post("/quick", h.PosQuickCreateProduct) // تعریف سریع کالای ناشناس
	})
}

// EnsureHandlerImplements — compile-time check
var _ http.Handler = http.HandlerFunc(nil)
