package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/saas-accounting/backend/internal/shared/middleware"
)

// RegisterRoutes مسیرهای ماژول را زیر /support ثبت می‌کند.
//
// زنجیره: AuthMW → TenantMW(+Subscription+ActivityLog) → RequireModule →
// RequirePermission. هر مسیر مجوز خودش را دارد تا کارشناسی که فقط اجازه‌ی
// پاسخ دارد نتواند تنظیمات را عوض کند.
func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(tenantMW)
		r.Use(middleware.RequireModule("TICKET"))

		// ── تیکت‌ها ──
		r.With(middleware.RequirePermission("ticketing:ticket:read")).
			Get("/support/tickets", h.ListTickets)
		r.With(middleware.RequirePermission("ticketing:ticket:create")).
			Post("/support/tickets", h.CreateTicket)
		r.With(middleware.RequirePermission("ticketing:ticket:read")).
			Get("/support/tickets/my-open-count", h.MyOpenCount)
		r.With(middleware.RequirePermission("ticketing:ticket:read")).
			Get("/support/tickets/{id}", h.GetTicket)
		r.With(middleware.RequirePermission("ticketing:ticket:read")).
			Get("/support/tickets/{id}/thread", h.GetThread)
		r.With(middleware.RequirePermission("ticketing:ticket:create", "ticketing:ticket:manage")).
			Put("/support/tickets/{id}", h.UpdateTicket)
		r.With(middleware.RequirePermission("ticketing:ticket:manage")).
			Delete("/support/tickets/{id}", h.DeleteTicket)

		// ── گفتگو ──
		r.With(middleware.RequirePermission("ticketing:ticket:reply")).
			Post("/support/tickets/{id}/reply", h.Reply)
		// مجوز دقیق در usecase: ثبت‌کننده یا دارنده‌ی «حل و بستن»
		r.With(middleware.RequirePermission("ticketing:ticket:read")).
			Post("/support/tickets/{id}/status", h.ChangeStatus)
		r.With(middleware.RequirePermission("ticketing:ticket:assign")).
			Post("/support/tickets/{id}/assign", h.Assign)
		r.With(middleware.RequirePermission("ticketing:ticket:assign")).
			Post("/support/tickets/{id}/participants", h.AddParticipant)
		r.With(middleware.RequirePermission("ticketing:ticket:assign")).
			Delete("/support/tickets/{id}/participants/{userId}", h.RemoveParticipant)
		// امتیازدهی مجوز جدا ندارد: خود usecase فقط درخواست‌دهنده را می‌پذیرد
		r.With(middleware.RequirePermission("ticketing:ticket:read")).
			Post("/support/tickets/{id}/rate", h.Rate)

		// ── پیوست‌ها ──
		r.With(middleware.RequirePermission("ticketing:ticket:read")).
			Get("/support/tickets/{id}/attachments", h.ListAttachments)
		r.With(middleware.RequirePermission("ticketing:ticket:read")).
			Get("/support/tickets/{id}/attachments/{attId}/download", h.DownloadAttachment)
		r.With(middleware.RequirePermission("ticketing:ticket:reply")).
			Post("/support/tickets/{id}/attachments", h.UploadAttachment)
		r.With(middleware.RequirePermission("ticketing:ticket:reply")).
			Delete("/support/attachments/{attId}", h.DeleteAttachment)

		// ── گزارش ──
		r.With(middleware.RequirePermission("ticketing:report:read")).
			Get("/support/reports/stats", h.Stats)
		r.With(middleware.RequirePermission("ticketing:report:read")).
			Get("/support/reports/agents", h.AgentStats)

		// ── تنظیمات: واحدها ──
		r.With(middleware.RequirePermission("ticketing:settings:read", "ticketing:ticket:read")).
			Get("/support/departments", h.ListDepartments)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Post("/support/departments", h.CreateDepartment)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Put("/support/departments/{id}", h.UpdateDepartment)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Delete("/support/departments/{id}", h.DeleteDepartment)
		r.With(middleware.RequirePermission("ticketing:settings:read")).
			Get("/support/departments/{id}/members", h.ListDepartmentMembers)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Post("/support/departments/{id}/members", h.AddDepartmentMember)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Delete("/support/departments/{id}/members/{userId}", h.RemoveDepartmentMember)

		// ── تنظیمات: دسته‌ها ──
		r.With(middleware.RequirePermission("ticketing:settings:read", "ticketing:ticket:read")).
			Get("/support/categories", h.ListCategories)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Post("/support/categories", h.CreateCategory)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Put("/support/categories/{id}", h.UpdateCategory)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Delete("/support/categories/{id}", h.DeleteCategory)

		// ── تنظیمات: SLA ──
		r.With(middleware.RequirePermission("ticketing:settings:read")).
			Get("/support/sla-policies", h.ListSLA)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Post("/support/sla-policies", h.CreateSLA)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Put("/support/sla-policies/{id}", h.UpdateSLA)
		r.With(middleware.RequirePermission("ticketing:settings:update")).
			Delete("/support/sla-policies/{id}", h.DeleteSLA)
	})
}

// RegisterAdminRoutes صف پشتیبانی سامانه در پنل ادمین پلتفرم.
//
// این مسیرها tenant header ندارند (ادمین بین همه‌ی شرکت‌ها کار می‌کند)، پس
// جدا از گروه بالا و پشت AdminMW ثبت می‌شوند.
func (h *Handler) RegisterAdminRoutes(r chi.Router, adminMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(adminMW)

		r.Get("/platform-admin/support/tickets", h.AdminListTickets)
		r.Get("/platform-admin/support/tickets/{id}", h.AdminGetThread)
		r.Post("/platform-admin/support/tickets/{id}/reply", h.AdminReply)
		r.Post("/platform-admin/support/tickets/{id}/status", h.AdminChangeStatus)
	})
}
