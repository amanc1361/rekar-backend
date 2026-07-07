package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

// RegisterRoutes ثبت route های RBAC
func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	// Permissions — فقط auth لازم است
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Get("/permissions", h.ListPermissions)
	})

	// Roles & Member-level — auth + tenant
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(tenantMW)

		// نقش‌ها — مدیریت نقش‌ها فقط با دسترسی مربوطه (مالک به‌صورت خودکار مجاز است)
		r.Route("/tenants/{tenantID}/roles", func(r chi.Router) {
			r.With(middleware.RequirePermission("tenant:role:read")).Get("/", h.ListRoles)
			r.With(middleware.RequirePermission("tenant:role:create")).Post("/", h.CreateRole)
			r.With(middleware.RequirePermission("tenant:role:read")).Get("/{roleID}", h.GetRole)
			r.With(middleware.RequirePermission("tenant:role:update")).Put("/{roleID}", h.UpdateRole)
			r.With(middleware.RequirePermission("tenant:role:delete")).Delete("/{roleID}", h.DeleteRole)
			r.With(middleware.RequirePermission("tenant:role:update")).Put("/{roleID}/permissions", h.AssignPermissions)
		})

		// اعضا — مشاهده/تغییر نقش و دسترسیِ اعضا فقط با دسترسی مربوطه
		r.Route("/tenants/{tenantID}/members/{memberID}", func(r chi.Router) {
			r.With(middleware.RequirePermission("tenant:member:read")).Get("/roles", h.GetMemberRoles)
			r.With(middleware.RequirePermission("tenant:role:assign")).Put("/roles", h.AssignRolesToMember)
			r.With(middleware.RequirePermission("tenant:member:read")).Get("/permissions", h.GetMemberPermissions)
			r.With(middleware.RequirePermission("tenant:member:update")).Put("/permissions", h.SetMemberPermissions)
			r.With(middleware.RequirePermission("tenant:member:read")).Get("/effective-permissions", h.GetMemberEffectivePermissions)
		})

		// Tenant-level
		r.With(middleware.RequirePermission("tenant:member:read")).Get("/tenants/{tenantID}/permission-matrix", h.GetPermissionMatrix)
		// دسترسی‌های خودِ کاربر — هر عضوی می‌تواند مال خودش را ببیند
		r.Get("/tenants/{tenantID}/my-permissions", h.GetMyPermissions)
	})
}
