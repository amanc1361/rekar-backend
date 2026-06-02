package http

import (
	"github.com/go-chi/chi/v5"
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

// RegisterAdminRoutes — مسیرهای مدیریت credential توسط مالک شرکت
// این‌ها زیر AuthMW + EnforcedTenantMW اصلی قرار می‌گیرند
func RegisterAdminRoutes(r chi.Router, h *Handler) {
	r.Route("/v1/sales/agents/{agentId}/credential", func(r chi.Router) {
		r.Get("/", h.GetCredentialByAgent)
		r.Post("/", h.CreateCredential)
		r.Put("/", h.UpdateCredential)
		r.Delete("/", h.DeleteCredential)
	})
	r.Route("/v1/sales/agents/{agentId}/sessions", func(r chi.Router) {
		r.Get("/", h.ListAgentSessions)
		r.Delete("/", h.RevokeAgentSessions)
	})
	r.Get("/v1/sales/agent-credentials", h.ListCredentials)
}
