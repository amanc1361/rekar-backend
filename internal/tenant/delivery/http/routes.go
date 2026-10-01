package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// RegisterRoutes ثبت route های tenant
// نکته: Auth middleware از بیرون اعمال شده است
// verifiedMW برای ساخت tenant (می‌خواهیم فقط verified ها بسازند)
//
// مهم: همه‌ی route ها داخل یک r.Route("/tenants", ...) قرار گرفتند تا
// chi router دچار ابهام در nested mounting نشود. ساختار قبلی که از
// r.Get("/tenants", ...) در کنار r.Route("/tenants/{tenantID}", ...)
// استفاده می‌کرد، در برخی نسخه‌های chi باعث 404 برای route های nested
// مثل /tenants/{id}/members/invite می‌شد.
func (h *Handler) RegisterRoutes(r chi.Router, verifiedMW func(http.Handler) http.Handler) {
	r.Route("/tenants", func(r chi.Router) {
		// لیست tenants — هر کاربر می‌تواند ببیند
		r.Get("/", h.List)

		// ساخت tenant — حتماً موبایل تایید شده باشد
		r.With(verifiedMW).Post("/", h.Create)

		// زیر-روت‌های یک tenant خاص
		r.Route("/{tenantID}", func(r chi.Router) {
			r.Get("/", h.Get)
			r.Patch("/info", h.UpdateTenant)
			r.Delete("/", h.DeleteTenant)
			r.Post("/logo", h.UploadLogo)
			r.Put("/settings", h.UpdateSettings)

			// راه‌اندازی خودکار و نمای UI
			r.Post("/onboarding", h.RunOnboarding)
			r.Put("/ui-mode", h.SetUIMode)

			// سال مالی
			r.Get("/fiscal-years", h.ListFiscalYears)
			r.Post("/fiscal-years", h.CreateFiscalYear)
			r.Post("/fiscal-years/{fyID}/close", h.CloseFiscalYear)

			// اعضا
			r.Post("/members/invite", h.InviteUser)
			r.Get("/members", h.ListMembers)
			// ساخت مستقیم کاربر توسط مالک (بدون دعوت‌نامه). کنترل دسترسی در
			// خود usecase است: اگر درخواست‌دهنده مالک نباشد رد می‌شود.
			r.Post("/members", h.CreateMember)
			r.Get("/members/seats", h.Seats)
			r.Delete("/members/{memberID}", h.RemoveMember)

			// دعوت‌نامه‌های در حال انتظار
			r.Get("/invitations", h.ListInvitations)
			r.Delete("/invitations/{invitationID}", h.RevokeInvitation)
		})
	})
}
