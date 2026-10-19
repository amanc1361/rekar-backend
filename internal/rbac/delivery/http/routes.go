package http

import (
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"net/http"

	"github.com/go-chi/chi/v5"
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

		r.Route("/tenants/{tenantID}/roles", func(r chi.Router) {
			r.With(middleware.RequirePermission("tenant:role:read")).Get("/", h.ListRoles)
			r.With(middleware.RequirePermission("tenant:role:create")).Post("/", h.CreateRole)
			r.With(middleware.RequirePermission("tenant:role:read")).Get("/{roleID}", h.GetRole)
			r.With(middleware.RequirePermission("tenant:role:update")).Put("/{roleID}", h.UpdateRole)
			r.With(middleware.RequirePermission("tenant:role:delete")).Delete("/{roleID}", h.DeleteRole)
			r.With(middleware.RequirePermission("tenant:permission:manage")).Put("/{roleID}/permissions", h.AssignPermissions)
		})

		// مسیرهای کامل (نه زیرروتر روی …/members/{memberID}): زیرروتر همه‌ی …/members/<هرچیز> را می‌گرفت و
		// مسیرهای ماژول شرکت (members/invite، members/seats، حذف عضو) ۴۰۴ می‌شدند.
		const member = "/tenants/{tenantID}/members/{memberID}"
		r.With(middleware.RequirePermission("tenant:member:read")).Get(member+"/roles", h.GetMemberRoles)
		r.With(middleware.RequirePermission("tenant:role:assign")).Put(member+"/roles", h.AssignRolesToMember)
		r.With(middleware.RequirePermission("tenant:member:read")).Get(member+"/permissions", h.GetMemberPermissions)
		r.With(middleware.RequirePermission("tenant:permission:manage")).Put(member+"/permissions", h.SetMemberPermissions)
		r.With(middleware.RequirePermission("tenant:member:read")).Get(member+"/effective-permissions", h.GetMemberEffectivePermissions)

		// Tenant-level
		r.With(middleware.RequirePermission("tenant:role:read")).Get("/tenants/{tenantID}/permission-matrix", h.GetPermissionMatrix)
		r.Get("/tenants/{tenantID}/my-permissions", h.GetMyPermissions)
	})
}
