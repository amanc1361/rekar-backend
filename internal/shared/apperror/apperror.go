package apperror

import (
	"errors"
	"net/http"
)

// AppError خطای استاندارد همه لایه‌ها
type AppError struct {
	Code    string
	Message string
	Status  int
	Cause   error
}

func (e *AppError) Error() string { return e.Message }
func (e *AppError) Unwrap() error { return e.Cause }

// New ساخت AppError جدید
func New(code, message string, status int) *AppError {
	return &AppError{Code: code, Message: message, Status: status}
}

// Wrap (free function) — بسته‌بندی یک خطای موجود به AppError با status=500
// استفاده: return apperror.Wrap(err, "DB_ERROR", "خطای دیتابیس")
func Wrap(cause error, code, message string) *AppError {
	return &AppError{
		Code:    code,
		Message: message,
		Status:  http.StatusInternalServerError,
		Cause:   cause,
	}
}

// Wrap method پوشاندن خطای موجود روی یک AppError ثابت
func (e *AppError) Wrap(cause error) *AppError {
	return &AppError{Code: e.Code, Message: e.Message, Status: e.Status, Cause: cause}
}

// ── Auth errors ───────────────────────────────────────────────────
var (
	ErrInvalidCredentials = New("INVALID_CREDENTIALS", "invalid email or password", http.StatusUnauthorized)
	ErrAccountDisabled    = New("ACCOUNT_DISABLED", "account is disabled", http.StatusForbidden)
	ErrInvalidToken       = New("INVALID_TOKEN", "invalid or expired token", http.StatusUnauthorized)
	ErrTokenRevoked       = New("TOKEN_REVOKED", "token has been revoked", http.StatusUnauthorized)
	ErrWrongPassword      = New("WRONG_PASSWORD", "current password is incorrect", http.StatusBadRequest)
)

// ── User errors ───────────────────────────────────────────────────
var (
	ErrUserNotFound = New("USER_NOT_FOUND", "user not found", http.StatusNotFound)
	ErrEmailExists  = New("EMAIL_EXISTS", "email already registered", http.StatusConflict)
)

// ── Tenant errors ─────────────────────────────────────────────────
var (
	ErrTenantNotFound    = New("TENANT_NOT_FOUND", "tenant not found", http.StatusNotFound)
	ErrNotTenantMember   = New("NOT_MEMBER", "you are not a member of this organization", http.StatusForbidden)
	ErrNotTenantOwner    = New("NOT_OWNER", "only the owner can perform this action", http.StatusForbidden)
	ErrMemberInactive    = New("MEMBER_INACTIVE", "your membership is inactive", http.StatusForbidden)
	ErrUserAlreadyMember = New("ALREADY_MEMBER", "user is already a member", http.StatusConflict)
)

// ── Fiscal year errors ────────────────────────────────────────────
var (
	ErrFiscalYearNotFound     = New("FISCAL_YEAR_NOT_FOUND", "fiscal year not found", http.StatusNotFound)
	ErrNoActiveFiscalYear     = New("NO_ACTIVE_FISCAL_YEAR", "no active fiscal year — please create one first", http.StatusBadRequest)
	ErrFiscalYearNotOpen      = New("FISCAL_YEAR_NOT_OPEN", "fiscal year is not open", http.StatusBadRequest)
	ErrFiscalYearDateConflict = New("FISCAL_YEAR_DATE_CONFLICT", "fiscal year dates overlap with existing one", http.StatusConflict)
)

// ── RBAC errors ───────────────────────────────────────────────────
var (
	ErrRoleNotFound        = New("ROLE_NOT_FOUND", "role not found", http.StatusNotFound)
	ErrSystemRoleImmutable = New("SYSTEM_ROLE_IMMUTABLE", "system roles cannot be modified or deleted", http.StatusForbidden)
	ErrRoleAlreadyExists   = New("ROLE_EXISTS", "a role with this name already exists", http.StatusConflict)
	ErrPermissionNotFound  = New("PERMISSION_NOT_FOUND", "permission not found", http.StatusNotFound)
	ErrRoleInUse           = New("ROLE_IN_USE", "role is assigned to members and cannot be deleted", http.StatusConflict)
)

// ── Subscription errors ───────────────────────────────────────────
var (
	ErrModuleNotSubscribed = New("MODULE_NOT_SUBSCRIBED", "active subscription required for this module", http.StatusPaymentRequired)
)

// ── General errors ────────────────────────────────────────────────
var (
	ErrNotFound    = New("NOT_FOUND", "resource not found", http.StatusNotFound)
	ErrBadRequest  = New("BAD_REQUEST", "invalid request", http.StatusBadRequest)
	ErrForbidden   = New("FORBIDDEN", "access denied", http.StatusForbidden)
	ErrInternal    = New("INTERNAL_ERROR", "internal server error", http.StatusInternalServerError)
	ErrInvalidJSON = New("INVALID_JSON", "invalid JSON body", http.StatusBadRequest)
	ErrInvalidID   = New("INVALID_ID", "invalid ID format", http.StatusBadRequest)
)

// IsAppError بررسی نوع خطا
func IsAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}
