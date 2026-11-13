package http

import (
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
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
func (h *Handler) RegisterRoutes(r chi.Router, verifiedMW, tenantMW func(http.Handler) http.Handler) {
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

			// سال مالی
			r.Get("/fiscal-years", h.ListFiscalYears)
			r.Post("/fiscal-years", h.CreateFiscalYear)
			r.Post("/fiscal-years/{fyID}/close", h.CloseFiscalYear)

			// اعضا و دعوت‌ها: context شرکت (مالک بودن و مجوزهای عضو) از شناسه‌ی شرکتِ آدرس؛ هر مسیر مجوز خودش را می‌خواهد
			r.Group(func(r chi.Router) {
				r.Use(urlTenantContext(tenantMW))
				// راه‌اندازی خودکار و نمای UI — به شناسه‌ی شرکت در context نیاز دارند (urlTenantContext)
				r.Post("/onboarding", h.RunOnboarding)
				r.Put("/ui-mode", h.SetUIMode)
				r.With(middleware.RequirePermission("tenant:member:invite")).Post("/members/invite", h.InviteUser)
				r.With(middleware.RequirePermission("tenant:member:read")).Get("/members", h.ListMembers)
				r.With(middleware.RequirePermission("tenant:member:invite")).Post("/members", h.CreateMember)
				r.With(middleware.RequirePermission("tenant:member:read")).Get("/members/seats", h.Seats)
				r.With(middleware.RequirePermission("tenant:member:remove")).Delete("/members/{memberID}", h.RemoveMember)
				r.With(middleware.RequirePermission("tenant:member:remove")).Put("/members/{memberID}/status", h.SetMemberStatus)
				r.With(middleware.RequirePermission("tenant:member:read")).Get("/members/{memberID}/company-access", h.MemberCompanyAccess)
				r.With(middleware.RequirePermission("tenant:member:update")).Put("/members/{memberID}/company-access", h.UpdateMemberCompanyAccess)
				r.With(middleware.RequirePermission("tenant:member:read")).Get("/invitations", h.ListInvitations)
				r.With(middleware.RequirePermission("tenant:member:invite")).Delete("/invitations/{invitationID}", h.RevokeInvitation)
				r.With(middleware.RequirePermission("tenant:member:invite")).Post("/invitations/{invitationID}/resend", h.ResendInvitation)
				// هر عضو: خروج از شرکت؛ انتقال مالکیت: بررسی «مالک بودن» در usecase
				r.Post("/leave", h.LeaveTenant)
				r.Post("/transfer-ownership", h.TransferOwnership)
			})
		})
	})
}

// urlTenantContext — context شرکت (TenantMW) برای مسیرهای /tenants/{tenantID}/…: شرکت از آدرس است؛ هدر X-Tenant-ID اگر
// فرستاده شده باید همان باشد (تا عضویت در شرکت دیگری به این شرکت راه ندهد).
func urlTenantContext(tenantMW func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		wrapped := tenantMW(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			urlTenant := chi.URLParam(r, "tenantID")
			if h := r.Header.Get("X-Tenant-ID"); h != "" && h != urlTenant {
				response.Error(w, apperror.New("TENANT_MISMATCH", "شرکت درخواست با شرکت آدرس یکی نیست", http.StatusBadRequest))
				return
			}
			r.Header.Set("X-Tenant-ID", urlTenant)
			wrapped.ServeHTTP(w, r)
		})
	}
}
