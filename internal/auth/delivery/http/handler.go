package http

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/auth/delivery/dto"
	"github.com/saas-accounting/backend/internal/auth/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

type Handler struct {
	register              *usecase.RegisterUseCase
	verifyOTP             *usecase.VerifyOTPUseCase
	resendOTP             *usecase.ResendOTPUseCase
	login                 *usecase.LoginUseCase
	refresh               *usecase.RefreshUseCase
	logout                *usecase.LogoutUseCase
	changePassword        *usecase.ChangePasswordUseCase
	updateProfile         *usecase.UpdateProfileUseCase
	getMe                 *usecase.GetMeUseCase
	forgotPasswordRequest *usecase.ForgotPasswordRequestUseCase
	forgotPasswordVerify  *usecase.ForgotPasswordVerifyUseCase
	resetPassword         *usecase.ResetPasswordUseCase
	acceptInvitation      *usecase.AcceptInvitationUseCase
}

func NewHandler(
	register *usecase.RegisterUseCase,
	verifyOTP *usecase.VerifyOTPUseCase,
	resendOTP *usecase.ResendOTPUseCase,
	login *usecase.LoginUseCase,
	refresh *usecase.RefreshUseCase,
	logout *usecase.LogoutUseCase,
	changePassword *usecase.ChangePasswordUseCase,
	updateProfile *usecase.UpdateProfileUseCase,
	getMe *usecase.GetMeUseCase,
	forgotPasswordRequest *usecase.ForgotPasswordRequestUseCase,
	forgotPasswordVerify *usecase.ForgotPasswordVerifyUseCase,
	resetPassword *usecase.ResetPasswordUseCase,
	acceptInvitation *usecase.AcceptInvitationUseCase,
) *Handler {
	return &Handler{
		register: register, verifyOTP: verifyOTP, resendOTP: resendOTP,
		login: login, refresh: refresh, logout: logout,
		changePassword: changePassword, updateProfile: updateProfile, getMe: getMe,
		forgotPasswordRequest: forgotPasswordRequest, forgotPasswordVerify: forgotPasswordVerify,
		resetPassword:    resetPassword,
		acceptInvitation: acceptInvitation,
	}
}

// Register POST /auth/register
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.register.Execute(r.Context(), usecase.RegisterInput{
		Phone: req.Phone, Password: req.Password,
		FullName: req.FullName, Email: req.Email,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.Created(w, dto.RegisterResponse{
		UserID:    out.UserID,
		Phone:     out.Phone,
		Message:   "verification code sent",
		ExpiresIn: int64(out.ExpiresIn.Seconds()),
	})
}

// VerifyOTP POST /auth/verify-otp
func (h *Handler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req dto.VerifyOTPRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.verifyOTP.Execute(r.Context(), usecase.VerifyOTPInput{
		Phone: req.Phone, Code: req.Code, Password: req.Password,
		FullName: req.FullName, Email: req.Email,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.AuthResponse{
		User:   dto.ToUserResponse(out.User),
		Tokens: dto.ToAuthTokensResponse(out.Tokens),
	})
}

// ResendOTP POST /auth/resend-otp
func (h *Handler) ResendOTP(w http.ResponseWriter, r *http.Request) {
	var req dto.ResendOTPRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.resendOTP.Execute(r.Context(), usecase.ResendOTPInput{Phone: req.Phone})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.OTPResponse{
		Message:   "verification code sent",
		ExpiresIn: int64(out.ExpiresIn.Seconds()),
	})
}

// Login POST /auth/login
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.login.Execute(r.Context(), usecase.LoginInput{
		Phone: req.Phone, Password: req.Password,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.AuthResponse{
		User:   dto.ToUserResponse(out.User),
		Tokens: dto.ToAuthTokensResponse(out.Tokens),
	})
}

// Refresh POST /auth/refresh
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req dto.RefreshRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.refresh.Execute(r.Context(), req.RefreshToken)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.AuthResponse{
		User:   dto.ToUserResponse(out.User),
		Tokens: dto.ToAuthTokensResponse(out.Tokens),
	})
}

// Logout POST /auth/logout
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		response.Error(w, apperror.ErrInvalidToken)
		return
	}

	var req dto.LogoutRequest
	_ = decode(r, &req) // refresh_token در body اختیاری است

	if err := h.logout.Execute(r.Context(), token, req.RefreshToken); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ChangePassword PUT /auth/change-password
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req dto.ChangePasswordRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	userID := contextkey.UserID(r.Context())
	if err := h.changePassword.Execute(r.Context(), userID, usecase.ChangePasswordInput{
		OldPassword: req.OldPassword,
		NewPassword: req.NewPassword,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// GetMe GET /auth/me
func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	userID := contextkey.UserID(r.Context())
	user, err := h.getMe.Execute(r.Context(), userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToUserResponse(user))
}

// ── Password Reset ────────────────────────────────────────────────

// ForgotPassword POST /auth/forgot-password
func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req dto.ForgotPasswordRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.forgotPasswordRequest.Execute(r.Context(), usecase.ForgotPasswordRequestInput{Phone: req.Phone})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.OTPResponse{
		Message:   "if the phone is registered, a code has been sent",
		ExpiresIn: int64(out.ExpiresIn.Seconds()),
	})
}

// VerifyResetOTP POST /auth/verify-reset-otp
func (h *Handler) VerifyResetOTP(w http.ResponseWriter, r *http.Request) {
	var req dto.VerifyResetOTPRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.forgotPasswordVerify.Execute(r.Context(), usecase.ForgotPasswordVerifyInput{
		Phone: req.Phone, Code: req.Code,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.VerifyResetOTPResponse{
		ResetToken: out.ResetToken,
		ExpiresIn:  int64(out.ExpiresIn.Seconds()),
		Message:    "code verified — proceed to set new password",
	})
}

// ResetPassword POST /auth/reset-password
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req dto.ResetPasswordRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if err := h.resetPassword.Execute(r.Context(), usecase.ResetPasswordInput{
		ResetToken: req.ResetToken, NewPassword: req.NewPassword,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── helpers ───────────────────────────────────────────────────────

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON.Wrap(err)
	}
	return nil
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if h == "" {
		return ""
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(h, prefix) {
		return ""
	}
	return h[len(prefix):]
}

// UpdateProfile PUT /auth/profile
func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	userID := contextkey.UserID(r.Context())

	var req dto.UpdateProfileRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	user, err := h.updateProfile.Execute(r.Context(), userID, usecase.UpdateProfileInput{
		FullName:  req.FullName,
		Email:     req.Email,
		AvatarURL: req.AvatarURL,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToUserResponse(user))
}

// UploadAvatar POST /auth/avatar
// Multipart/form-data — field: avatar — ذخیره به‌صورت data URL base64
func (h *Handler) UploadAvatar(w http.ResponseWriter, r *http.Request) {
	userID := contextkey.UserID(r.Context())

	const maxAvatarBytes = 2 << 20 // 2MB
	if err := r.ParseMultipartForm(maxAvatarBytes); err != nil {
		response.Error(w, apperror.New("INVALID_FORM", "خطا در پردازش فرم", 400))
		return
	}

	file, header, err := r.FormFile("avatar")
	if err != nil {
		response.Error(w, apperror.New("AVATAR_REQUIRED", "فایل آواتار الزامی است", 400))
		return
	}
	defer file.Close()

	if header.Size > maxAvatarBytes {
		response.Error(w, apperror.New("AVATAR_TOO_LARGE", "حجم آواتار نباید بیشتر از ۲ مگابایت باشد", 400))
		return
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	var mime string
	switch ext {
	case ".png":
		mime = "image/png"
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".gif":
		mime = "image/gif"
	case ".webp":
		mime = "image/webp"
	default:
		response.Error(w, apperror.New("UNSUPPORTED_FORMAT", "فرمت تصویر پشتیبانی نمی‌شود (png, jpg, gif, webp)", 400))
		return
	}

	buf := make([]byte, header.Size)
	if _, err := io.ReadFull(file, buf); err != nil {
		response.Error(w, apperror.New("READ_FAILED", "خطا در خواندن فایل", 500))
		return
	}

	dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(buf)

	user, err := h.updateProfile.Execute(r.Context(), userID, usecase.UpdateProfileInput{
		AvatarURL: &dataURL,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToUserResponse(user))
}

// ── Accept Invitation ──────────────────────────────────────────────

// GetInvitation GET /auth/invitations/{token}
// عمومی — برای نمایش پیش‌نمایش دعوت قبل از پذیرش
func (h *Handler) GetInvitation(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if token == "" {
		response.Error(w, apperror.New("INVALID_TOKEN", "توکن لازم است", 400))
		return
	}
	inv, err := h.acceptInvitation.GetInvitationInfo(r.Context(), token)
	if err != nil {
		response.Error(w, err)
		return
	}
	// مخفی نگه‌داشتن کامل phone/email — فقط آخرین چند رقم نشان داده می‌شود
	response.OK(w, map[string]any{
		"tenant_id":    inv.TenantID,
		"phone_masked": maskPhone(inv.Phone),
		"email_masked": maskEmail(inv.Email),
		"full_name":    inv.FullName,
		"expires_at":   inv.ExpiresAt,
		"has_phone":    inv.Phone != "",
		"has_email":    inv.Email != "",
		// true یعنی حساب تأییدشده هست و پذیرش با رمز فعلی همان حساب است
		"account_exists": h.acceptInvitation.HasExistingVerifiedAccount(r.Context(), inv),
	})
}

// AcceptInvitation POST /auth/invitations/{token}/accept
// عمومی — کاربر رمز عبور را تنظیم می‌کند، حساب ساخته می‌شود، خودکار وارد می‌شود
func (h *Handler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")

	var req dto.AcceptInvitationRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.acceptInvitation.Execute(r.Context(), usecase.AcceptInvitationInput{
		Token:    token,
		Password: req.Password,
		FullName: req.FullName,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{
		"access_token":  out.AccessToken,
		"refresh_token": out.RefreshToken,
		"user_id":       out.UserID,
		"tenant_id":     out.TenantID,
	})
}

// maskPhone — مثال: 09141677287 → 0914******287
func maskPhone(phone string) string {
	if len(phone) < 7 {
		return strings.Repeat("*", len(phone))
	}
	return phone[:4] + strings.Repeat("*", len(phone)-7) + phone[len(phone)-3:]
}

// maskEmail — مثال: user@example.com → u**r@example.com
func maskEmail(email string) string {
	at := strings.Index(email, "@")
	if at < 2 {
		return email
	}
	name := email[:at]
	domain := email[at:]
	if len(name) <= 2 {
		return name[:1] + strings.Repeat("*", len(name)-1) + domain
	}
	return name[:1] + strings.Repeat("*", len(name)-2) + name[len(name)-1:] + domain
}
