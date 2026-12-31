package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	r.Get("/public/subscription/zibal/callback/{kind}/{id}", h.ZibalCallback)
	r.Post("/public/subscription/zibal/callback/{kind}/{id}", h.ZibalCallback)
	// Plans — لیست عمومی برای صفحه قیمت‌گذاری (فقط نیاز به auth)
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Get("/plans", h.ListPlans)
		r.Get("/plans/{id}", h.GetPlan)
	})

	// Subscription per-tenant (نیازی به permission خاص نیست، چون tenantMW چک می‌کنه که کاربر عضو این تنانت است)
	r.Group(func(r chi.Router) {
		r.Use(authMW, tenantMW)

		r.With(middleware.RequirePermission("subscription:read")).Get("/subscription", h.GetMySubscription)
		// وضعیت روشن/خاموش ماژول‌ها (بدون اطلاعات مالی) برای همه‌ی اعضا: منو و فرم‌ها به آن نیاز دارند
		r.Get("/subscription/entitlements", h.GetMyEntitlements)
		r.With(middleware.RequirePermission("subscription:cancel")).Post("/subscription/cancel", h.CancelSubscription)

		// Payments
		r.With(middleware.RequirePermission("subscription:buy")).Post("/subscription/payments", h.InitiatePayment)

		// خرید ماژولی
		r.Get("/subscription/modules/catalog", h.ModuleCatalog)
		r.Get("/subscription/modules/status", h.ModuleStatus)
		// خرید و تمدید اشتراک فقط برای مالک/مدیر شرکت (subscription:buy)؛ اعضا پرداختی ندارند
		r.With(middleware.RequirePermission("subscription:buy")).Post("/subscription/modules/quote", h.ModuleQuote)
		r.With(middleware.RequirePermission("subscription:buy")).Post("/subscription/modules/purchase", h.PurchaseModules)
		r.With(middleware.RequirePermission("subscription:buy")).Post("/subscription/modules/verify", h.VerifyModulePurchase)
		r.With(middleware.RequirePermission("subscription:read")).Get("/subscription/payments", h.ListMyPayments)
		r.With(middleware.RequirePermission("subscription:read")).Get("/subscription/payments/{id}", h.GetPayment)
		// Verify — auth کافیه (callback بعد از redirect از زرین‌پال)
		r.With(middleware.RequirePermission("subscription:buy")).Post("/subscription/payments/{id}/verify", h.VerifyPayment)
	})

	// Admin endpoints (global, نه per-tenant)
	r.Group(func(r chi.Router) {
		r.Use(authMW)

		r.With(middleware.RequirePermission("admin:plans:manage")).Post("/admin/plans", h.CreatePlan)
		r.With(middleware.RequirePermission("admin:plans:manage")).Put("/admin/plans/{id}", h.UpdatePlan)
		r.With(middleware.RequirePermission("admin:plans:manage")).Delete("/admin/plans/{id}", h.DeletePlan)

		r.With(middleware.RequirePermission("admin:payments:read")).Get("/admin/payments", h.ListAllPayments)

		r.With(middleware.RequirePermission("admin:zarinpal:config")).Get("/admin/zarinpal", h.GetZarinpalConfig)
		r.With(middleware.RequirePermission("admin:zarinpal:config")).Put("/admin/zarinpal", h.SaveZarinpalConfig)
	})
}

// RegisterPlatformRoutes — تنظیم درگاه زرین‌پال از پنل مدیریت پلتفرم (پشت محافظ مدیر پلتفرم؛ AddProtectedRoutes)
func (h *Handler) RegisterPlatformRoutes(r chi.Router) {
	r.Get("/platform-admin/zarinpal", h.GetZarinpalConfig)
	r.Put("/platform-admin/zarinpal", h.SaveZarinpalConfig)
}
