package http

import (
	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

// RegisterPublicRoutes — مسیرهای login که نیازی به authentication ندارند
// این‌ها در router اصلی، بدون هیچ middleware ای اضافه می‌شوند
func RegisterPublicRoutes(r chi.Router, h *Handler) {
	r.Route("/v1/visitor/auth", func(r chi.Router) {
		r.Post("/login", h.Login)
	})
}

// RegisterVisitorRoutes — مسیرهایی که نیاز به visitor middleware دارند
// (یعنی توسط خود visitor در PWA استفاده می‌شوند)
//
// visitorMW در router اصلی اعمال می‌شود.
func RegisterVisitorRoutes(r chi.Router, h *Handler) {
	r.Route("/v1/visitor", func(r chi.Router) {
		r.Get("/me", h.Me)
		r.Post("/logout", h.Logout)
		r.Get("/sessions", h.MySessions)
	})
}

// RegisterAdminRoutes — مدیریت credential ویزیتور توسط شرکت.
// زیر AuthMW + EnforcedTenantMW اصلی قرار می‌گیرد و مجوز موجودیت بازاریاب
// می‌خواهد (همان sales:agent:* مسیرهای agents): خواندن با read و ساخت/
// ویرایش/حذف credential و ابطال جلسه با manage. قبلاً هر عضو فعال شرکت
// بدون هیچ مجوزی می‌توانست رمز ویزیتور را عوض یا حذف کند و به‌جای او
// وارد شود.
func RegisterAdminRoutes(r chi.Router, h *Handler) {
	read := middleware.RequirePermission("sales:agent:read", "sales:agent:manage")
	manage := middleware.RequirePermission("sales:agent:manage")
	r.Route("/v1/sales/agents/{agentId}/credential", func(r chi.Router) {
		r.With(read).Get("/", h.GetCredentialByAgent)
		r.With(manage).Post("/", h.CreateCredential)
		r.With(manage).Put("/", h.UpdateCredential)
		r.With(manage).Delete("/", h.DeleteCredential)
	})
	r.Route("/v1/sales/agents/{agentId}/sessions", func(r chi.Router) {
		r.With(read).Get("/", h.ListAgentSessions)
		r.With(manage).Delete("/", h.RevokeAgentSessions)
	})
	r.With(read).Get("/v1/sales/agent-credentials", h.ListCredentials)
}
