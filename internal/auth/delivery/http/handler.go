package http

import (
	"encoding/json"
	"net/http"
	"strings"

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
	getMe                 *usecase.GetMeUseCase
	forgotPasswordRequest *usecase.ForgotPasswordRequestUseCase
	forgotPasswordVerify  *usecase.ForgotPasswordVerifyUseCase
	resetPassword         *usecase.ResetPasswordUseCase
}

func NewHandler(
	register *usecase.RegisterUseCase,
	verifyOTP *usecase.VerifyOTPUseCase,
	resendOTP *usecase.ResendOTPUseCase,
	login *usecase.LoginUseCase,
	refresh *usecase.RefreshUseCase,
	logout *usecase.LogoutUseCase,
	changePassword *usecase.ChangePasswordUseCase,
	getMe *usecase.GetMeUseCase,
	forgotPasswordRequest *usecase.ForgotPasswordRequestUseCase,
	forgotPasswordVerify *usecase.ForgotPasswordVerifyUseCase,
	resetPassword *usecase.ResetPasswordUseCase,
) *Handler {
	return &Handler{
		register: register, verifyOTP: verifyOTP, resendOTP: resendOTP,
		login: login, refresh: refresh, logout: logout,
		changePassword: changePassword, getMe: getMe,
		forgotPasswordRequest: forgotPasswordRequest,
		forgotPasswordVerify:  forgotPasswordVerify,
		resetPassword:         resetPassword,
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
		Phone: req.Phone, Code: req.Code,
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
	if err := h.logout.Execute(r.Context(), token, ""); err != nil {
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
