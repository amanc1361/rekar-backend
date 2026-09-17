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
	ErrInvalidCredentials = New("INVALID_CREDENTIALS", "ایمیل یا رمز عبور اشتباه است", http.StatusUnauthorized)
	ErrAccountDisabled    = New("ACCOUNT_DISABLED", "این حساب غیرفعال شده است", http.StatusForbidden)
	ErrInvalidToken       = New("INVALID_TOKEN", "توکن نامعتبر یا منقضی شده است", http.StatusUnauthorized)
	ErrTokenRevoked       = New("TOKEN_REVOKED", "این توکن باطل شده است", http.StatusUnauthorized)
	ErrWrongPassword      = New("WRONG_PASSWORD", "رمز عبور فعلی نادرست است", http.StatusBadRequest)
)

// ── User errors ───────────────────────────────────────────────────
var (
	ErrUserNotFound = New("USER_NOT_FOUND", "کاربر یافت نشد", http.StatusNotFound)
	ErrEmailExists  = New("EMAIL_EXISTS", "این ایمیل قبلاً ثبت شده است", http.StatusConflict)
)

// ── Tenant errors ─────────────────────────────────────────────────
var (
	ErrTenantNotFound    = New("TENANT_NOT_FOUND", "فروشگاه یافت نشد", http.StatusNotFound)
	ErrNotTenantMember   = New("NOT_MEMBER", "شما عضو این فروشگاه نیستید", http.StatusForbidden)
	ErrNotTenantOwner    = New("NOT_OWNER", "فقط مالک می‌تواند این کار را انجام دهد", http.StatusForbidden)
	ErrMemberInactive    = New("MEMBER_INACTIVE", "عضویت شما غیرفعال است", http.StatusForbidden)
	ErrUserAlreadyMember = New("ALREADY_MEMBER", "این کاربر از قبل عضو است", http.StatusConflict)
)

// ── Fiscal year errors ────────────────────────────────────────────
var (
	ErrFiscalYearNotFound     = New("FISCAL_YEAR_NOT_FOUND", "سال مالی یافت نشد", http.StatusNotFound)
	ErrNoActiveFiscalYear     = New("NO_ACTIVE_FISCAL_YEAR", "سال مالی فعالی وجود ندارد — لطفاً ابتدا یک سال مالی ایجاد کنید", http.StatusBadRequest)
	ErrFiscalYearNotOpen      = New("FISCAL_YEAR_NOT_OPEN", "سال مالی باز نیست", http.StatusBadRequest)
	ErrFiscalYearDateConflict = New("FISCAL_YEAR_DATE_CONFLICT", "بازه سال مالی با سال مالی موجود تداخل دارد", http.StatusConflict)
)

// ── RBAC errors ───────────────────────────────────────────────────
var (
	ErrRoleNotFound        = New("ROLE_NOT_FOUND", "نقش یافت نشد", http.StatusNotFound)
	ErrSystemRoleImmutable = New("SYSTEM_ROLE_IMMUTABLE", "نقش‌های سیستمی قابل ویرایش یا حذف نیستند", http.StatusForbidden)
	ErrRoleAlreadyExists   = New("ROLE_EXISTS", "نقشی با این نام از قبل وجود دارد", http.StatusConflict)
	ErrPermissionNotFound  = New("PERMISSION_NOT_FOUND", "دسترسی یافت نشد", http.StatusNotFound)
	ErrRoleInUse           = New("ROLE_IN_USE", "این نقش به اعضا اختصاص داده شده و قابل حذف نیست", http.StatusConflict)
)

// ── Subscription errors ───────────────────────────────────────────
var (
	ErrModuleNotSubscribed = New("MODULE_NOT_SUBSCRIBED", "برای استفاده از این بخش، اشتراک فعال لازم است", http.StatusPaymentRequired)
)

// ── General errors ────────────────────────────────────────────────
var (
	ErrNotFound    = New("NOT_FOUND", "موردی یافت نشد", http.StatusNotFound)
	ErrBadRequest  = New("BAD_REQUEST", "درخواست نامعتبر است", http.StatusBadRequest)
	ErrForbidden   = New("FORBIDDEN", "دسترسی شما به این بخش مجاز نیست", http.StatusForbidden)
	ErrInternal    = New("INTERNAL_ERROR", "خطای داخلی سرور رخ داد", http.StatusInternalServerError)
	ErrInvalidJSON = New("INVALID_JSON", "ساختار JSON ارسال‌شده نامعتبر است", http.StatusBadRequest)
	ErrInvalidID   = New("INVALID_ID", "شناسه ارسال‌شده نامعتبر است", http.StatusBadRequest)
	// ── حفظ‌شده از مخزن ──
	ErrSeatLimitReached  = New("SEAT_LIMIT_REACHED", "به سقف تعداد کاربران مجاز اشتراک رسیده‌اید. برای افزودن کاربر بیشتر، اشتراک را ارتقا دهید.", http.StatusConflict)
)

// IsAppError بررسی نوع خطا
func IsAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}
