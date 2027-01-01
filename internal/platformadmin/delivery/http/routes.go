package http

import (
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	// عمومی — فرم تماس با ما (بدون auth)
	r.Post("/public/contact", h.SubmitContact)

	// عمومی — کاتالوگ ماژول‌ها و پلن‌ها برای صفحه‌ی لندینگ (بدون auth)
	r.Get("/public/catalog", h.PublicCatalog)

	// ورود ادمین (بدون auth) — محدودیت نرخ آی‌پی؛ قفل موقت ترکیب
	// IP+نام کاربری و تأخیر شکست داخل خود هندلر است (login_guard.go).
	r.With(middleware.RateLimit("platform-admin-login", 10, 10*time.Minute)).
		Post("/platform-admin/login", h.Login)

	// مسیرهای محافظت‌شده ادمین
	r.Group(func(r chi.Router) {
		r.Use(h.AdminMW)

		// مسیرهای محافظت‌شده‌ی ماژول‌های دیگر (مثل قالب‌های ثبت سند حسابداری)
		for _, register := range h.protectedRoutes {
			register(r)
		}

		r.Post("/platform-admin/users/{id}/support-session", h.StartSupport)
		r.Delete("/platform-admin/support-sessions/{id}", h.EndSupport)
		r.Get("/platform-admin/me", h.Me)
		r.Put("/platform-admin/password", h.ChangePassword)
		r.Get("/platform-admin/dashboard", h.Dashboard)
		r.Get("/platform-admin/users", h.ListUsers)
		r.Put("/platform-admin/users/{id}/active", h.SetUserActive)
		r.Get("/platform-admin/subscriptions", h.ListSubscriptions)
		r.Get("/platform-admin/contacts", h.ListContacts)
		r.Put("/platform-admin/contacts/{id}/status", h.UpdateContactStatus)
		r.Delete("/platform-admin/contacts/{id}", h.DeleteContact)

		// مدیریت ماژول‌ها و پلن‌ها
		r.Get("/platform-admin/modules", h.ListModules)

		// قیمت‌گذاری ماژولی
		r.Get("/platform-admin/billing/catalog", h.BillingCatalog)
		r.Get("/platform-admin/billing/stats", h.ModuleStats)
		r.Post("/platform-admin/billing/quote", h.BillingQuote)
		r.Put("/platform-admin/billing/modules/{code}", h.UpdateModulePrice)
		r.Put("/platform-admin/billing/periods/{code}", h.UpdateBillingPeriod)
		r.Put("/platform-admin/billing/settings", h.UpdateBillingSettings)
		r.Post("/platform-admin/tenants/{tenantId}/billing/grant", h.GrantModules)
		r.Delete("/platform-admin/tenants/{tenantId}/billing/{code}", h.RevokeModule)
		// کنترل سراسری: فعال/غیرفعال‌کردن ماژول و زیرمجموعه برای همه‌ی شرکت‌ها
		r.Put("/platform-admin/modules/{code}/active", h.SetModuleActive)
		r.Put("/platform-admin/features/{id}/active", h.SetFeatureActive)
		// قیمت‌گذاری (مدل سپیدار): قیمت پایه‌ی ماژول و قیمت افزودنیِ زیرماژول
		r.Get("/platform-admin/plans", h.ListPlans)
		r.Get("/platform-admin/plans/{id}", h.GetPlan)
		r.Post("/platform-admin/plans", h.CreatePlan)
		r.Put("/platform-admin/plans/{id}", h.UpdatePlan)
		r.Delete("/platform-admin/plans/{id}", h.DeletePlan)

		// مدیریت شرکت‌ها (Tenants)
		r.Get("/platform-admin/tenants", h.ListTenants)
		r.Get("/platform-admin/tenants/{tenantId}/detail", h.GetTenantDetail)
		r.Post("/platform-admin/tenants/{tenantId}/transfer-ownership", h.TransferTenantOwnership)
		r.Put("/platform-admin/tenants/{tenantId}/active", h.SetTenantActive)
		// مدیریت دستی اشتراک
		r.Get("/platform-admin/tenants/{tenantId}/subscription", h.ListModuleSubscriptions)
		r.Post("/platform-admin/tenants/{tenantId}/subscription", h.ManualSubscription)
		r.Post("/platform-admin/tenants/{tenantId}/subscription/cancel", h.CancelSubscription)

		// حذف قطعی داده‌های یک شرکت. خودِ هندلر تایید نام شرکت را اجباری
		// می‌کند و کل این گروه پشت AdminMW است.
		r.Get("/platform-admin/purge/domains", h.ListPurgeDomains)
		r.Get("/platform-admin/tenants/{tenantId}/fiscal-years", h.ListTenantFiscalYears)
		r.Post("/platform-admin/tenants/{tenantId}/purge", h.PurgeTenantData)

		// زیرمجموعه‌ها و کنترل نمایش per-tenant (000059)
		r.Get("/platform-admin/features", h.ListFeatures)
		r.Get("/platform-admin/tenants/{tenantId}/entitlements", h.GetTenantEntitlements)
		r.Get("/platform-admin/tenants/{tenantId}/overrides", h.ListTenantOverrides)
		r.Put("/platform-admin/tenants/{tenantId}/overrides", h.SetTenantOverride)
		r.Delete("/platform-admin/tenants/{tenantId}/overrides", h.DeleteTenantOverride)
	})
}
