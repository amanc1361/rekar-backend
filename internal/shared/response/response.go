package response

import (
	"encoding/json"
	"net/http"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/logger"
	"go.uber.org/zap"
)

// envelope ساختار استاندارد همه response ها
type envelope struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   *errBody    `json:"error,omitempty"`
	Meta    *Meta       `json:"meta,omitempty"`
}

type errBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

// Meta pagination info
type Meta struct {
	Page       int   `json:"page"`
	PerPage    int   `json:"per_page"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

// ── Success ───────────────────────────────────────────────────────

func OK(w http.ResponseWriter, data interface{}) {
	JSON(w, http.StatusOK, envelope{Success: true, Data: data})
}

func OKWithMeta(w http.ResponseWriter, data interface{}, meta *Meta) {
	JSON(w, http.StatusOK, envelope{Success: true, Data: data, Meta: meta})
}

func Created(w http.ResponseWriter, data interface{}) {
	JSON(w, http.StatusCreated, envelope{Success: true, Data: data})
}

func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// ── Error ─────────────────────────────────────────────────────────

// Error — تنها نقطه ورود برای همه خطاها
// AppError → HTTP status از خود خطا
// خطای دیگر → 500
func Error(w http.ResponseWriter, err error) {
	if appErr, ok := apperror.IsAppError(err); ok {
		if appErr.Cause != nil {
			logger.Error("app error", zap.String("code", appErr.Code), zap.Error(appErr.Cause))
		}
		JSON(w, appErr.Status, envelope{
			Success: false,
			Error:   &errBody{Code: appErr.Code, Message: appErr.Message},
		})
		return
	}
	logger.Error("unhandled error", zap.Error(err))
	JSON(w, http.StatusInternalServerError, envelope{
		Success: false,
		Error:   &errBody{Code: "INTERNAL_ERROR", Message: "internal server error"},
	})
}

// ValidationError خطای validation با جزئیات
func ValidationError(w http.ResponseWriter, details map[string]string) {
	JSON(w, http.StatusUnprocessableEntity, envelope{
		Success: false,
		Error: &errBody{
			Code:    "VALIDATION_ERROR",
			Message: "validation failed",
			Details: details,
		},
	})
}

// ── Core ──────────────────────────────────────────────────────────

func JSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func NewMeta(page, perPage int, total int64) *Meta {
	tp := int(total) / perPage
	if int(total)%perPage != 0 {
		tp++
	}
	return &Meta{Page: page, PerPage: perPage, Total: total, TotalPages: tp}
}
