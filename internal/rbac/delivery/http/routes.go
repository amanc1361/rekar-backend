package http

import (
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
			r.Get("/", h.ListRoles)
			r.Post("/", h.CreateRole)
			r.Get("/{roleID}", h.GetRole)
			r.Put("/{roleID}", h.UpdateRole)
			r.Delete("/{roleID}", h.DeleteRole)
			r.Put("/{roleID}/permissions", h.AssignPermissions)
		})

		// مسیرهای کامل (نه زیرروتر روی …/members/{memberID}): زیرروتر همه‌ی …/members/<هرچیز> را می‌گرفت و
		// مسیرهای ماژول شرکت (members/invite، members/seats، حذف عضو) ۴۰۴ می‌شدند.
		const member = "/tenants/{tenantID}/members/{memberID}"
		r.Get(member+"/roles", h.GetMemberRoles)
		r.Put(member+"/roles", h.AssignRolesToMember)
		r.Get(member+"/permissions", h.GetMemberPermissions)
		r.Put(member+"/permissions", h.SetMemberPermissions)
		r.Get(member+"/effective-permissions", h.GetMemberEffectivePermissions)

		// Tenant-level
		r.Get("/tenants/{tenantID}/permission-matrix", h.GetPermissionMatrix)
		r.Get("/tenants/{tenantID}/my-permissions", h.GetMyPermissions)
	})
}
