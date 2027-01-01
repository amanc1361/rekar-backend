package http

import (
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

// RegisterPublicRoutes — endpoint های بدون نیاز به authentication
//
// نکته معماری: chi اجازه نمی‌دهد دو بار r.Route("/auth", ...) صدا زده شود
// به همین خاطر public و protected جدا هستند ولی هیچ‌کدام از Route() گروهی استفاده نمی‌کند
// بلکه مسیر کامل را مستقیم می‌نویسیم.
func (h *Handler) RegisterPublicRoutes(r chi.Router) {
	// Register flow
	r.Post("/auth/register", h.Register)
	r.Post("/auth/verify-otp", h.VerifyOTP)
	r.Post("/auth/resend-otp", h.ResendOTP)

	// Login
	r.With(middleware.RateLimit("auth-login", 10, time.Minute)).Post("/auth/login", h.Login) // جلوگیری از حدس رمز
	r.Post("/auth/refresh", h.Refresh)

	// Password reset flow
	r.Post("/auth/forgot-password", h.ForgotPassword)
	r.Post("/auth/verify-reset-otp", h.VerifyResetOTP)
	r.Post("/auth/reset-password", h.ResetPassword)

	// Accept invitation (Phase 4.7) — کاربر دعوت‌شده اولین ورود
	r.Get("/auth/invitations/{token}", h.GetInvitation)
	// پذیرش دعوت برای حساب موجود رمز همان حساب را می‌خواهد؛ حدس رمز
	// هم با محدودیت IP و هم با قفل حسابی ورود محدود می‌شود
	r.With(middleware.RateLimit("auth-invitation-accept", 10, 10*time.Minute)).
		Post("/auth/invitations/{token}/accept", h.AcceptInvitation)
}

// RegisterProtectedRoutes — endpoint های نیازمند JWT
// به خاطر محدودیت chi درباره mount دوباره روی همان path،
// مسیرها در یک Group جدا با authMW ثبت می‌شوند، نه در r.Route("/auth")
func (h *Handler) RegisterProtectedRoutes(r chi.Router, authMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Get("/auth/me", h.GetMe)
		r.Post("/auth/logout", h.Logout)
		r.Put("/auth/change-password", h.ChangePassword)
		r.Put("/auth/profile", h.UpdateProfile)
		r.Post("/auth/avatar", h.UploadAvatar)
	})
}
