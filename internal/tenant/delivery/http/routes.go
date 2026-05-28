package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// RegisterRoutes ثبت route های tenant
// نکته: Auth middleware از بیرون اعمال شده است
// verifiedMW برای ساخت tenant (می‌خواهیم فقط verified ها بسازند)
func (h *Handler) RegisterRoutes(r chi.Router, verifiedMW func(http.Handler) http.Handler) {
	// لیست tenants — هر کاربر می‌تواند ببیند
	r.Get("/tenants", h.List)

	// ساخت tenant — حتماً موبایل تایید شده باشد
	r.With(verifiedMW).Post("/tenants", h.Create)

	r.Route("/tenants/{tenantID}", func(r chi.Router) {
		r.Get("/", h.Get)
		r.Patch("/info", h.UpdateTenant)
		r.Post("/logo", h.UploadLogo)
		r.Put("/settings", h.UpdateSettings)

		// سال مالی
		r.Get("/fiscal-years", h.ListFiscalYears)
		r.Post("/fiscal-years", h.CreateFiscalYear)
		r.Post("/fiscal-years/{fyID}/close", h.CloseFiscalYear)

		// اعضا
		r.Post("/members/invite", h.InviteUser)
		r.Get("/members", h.ListMembers)
		r.Delete("/members/{memberID}", h.RemoveMember)
	})
}
