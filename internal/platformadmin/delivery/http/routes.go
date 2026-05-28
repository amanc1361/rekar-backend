package http

import (
	"github.com/go-chi/chi/v5"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	// عمومی — فرم تماس با ما (بدون auth)
	r.Post("/public/contact", h.SubmitContact)

	// ورود ادمین (بدون auth)
	r.Post("/platform-admin/login", h.Login)

	// مسیرهای محافظت‌شده ادمین
	r.Group(func(r chi.Router) {
		r.Use(h.AdminMW)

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
		r.Get("/platform-admin/plans", h.ListPlans)
		r.Get("/platform-admin/plans/{id}", h.GetPlan)
		r.Post("/platform-admin/plans", h.CreatePlan)
		r.Put("/platform-admin/plans/{id}", h.UpdatePlan)
		r.Delete("/platform-admin/plans/{id}", h.DeletePlan)
	})
}
