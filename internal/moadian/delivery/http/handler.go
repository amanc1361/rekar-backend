package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/moadian/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Handler — گزارش فصلی و اظهارنامه‌ی ارزش افزوده. صف و ارسال صورتحساب و تنظیمات اتصال
// به ماژول «سامانه مالیاتی» (internal/taxsystem) منتقل شده است.
type Handler struct {
	seasonal  *usecase.SeasonalReportUseCase
	vatReturn *usecase.VATReturnUseCase
}

func NewHandler(sr *usecase.SeasonalReportUseCase, vr *usecase.VATReturnUseCase) *Handler {
	return &Handler{seasonal: sr, vatReturn: vr}
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_UUID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

// dateRange — بازه‌ی دلخواه از پارامترهای from و to (ISO، هر دو روز شامل)؛ ok=false یعنی بازه نیامده
func dateRange(r *http.Request) (from, to time.Time, ok bool, err error) {
	f, t := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if f == "" && t == "" {
		return from, to, false, nil
	}
	if from, err = time.Parse("2006-01-02", f); err != nil {
		return from, to, true, apperror.New("INVALID_FROM_DATE", "تاریخ شروع نامعتبر است", 400)
	}
	if to, err = time.Parse("2006-01-02", t); err != nil {
		return from, to, true, apperror.New("INVALID_TO_DATE", "تاریخ پایان نامعتبر است", 400)
	}
	if to.Before(from) {
		return from, to, true, apperror.New("INVALID_DATE_RANGE", "تاریخ پایان نمی‌تواند پیش از تاریخ شروع باشد", 400)
	}
	return from, to, true, nil
}

// گزارش فصلی خرید و فروش (ماده ۱۶۹ مکرر) — یک فصل (year، quarter) یا بازه‌ی دلخواه (from، to)
func (h *Handler) SeasonalReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if from, to, ok, err := dateRange(r); ok {
		if err != nil {
			response.Error(w, err)
			return
		}
		report, err := h.seasonal.GenerateRange(r.Context(), tenantID, from, to)
		if err != nil {
			response.Error(w, err)
			return
		}
		response.OK(w, report)
		return
	}

	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil || year < 1300 || year > 1500 {
		response.Error(w, apperror.New("INVALID_YEAR", "سال شمسی نامعتبر است", 400))
		return
	}
	quarter, err := strconv.Atoi(r.URL.Query().Get("quarter"))
	if err != nil || quarter < 1 || quarter > 4 {
		response.Error(w, apperror.New("INVALID_QUARTER", "فصل باید بین ۱ تا ۴ باشد", 400))
		return
	}

	report, err := h.seasonal.Generate(r.Context(), tenantID, year, quarter)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, report)
}

// GET /moadian/vat-return?year=1404&quarter=2
// اظهارنامه فصلی مالیات بر ارزش افزوده
func (h *Handler) VATReturn(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if from, to, ok, err := dateRange(r); ok {
		if err != nil {
			response.Error(w, err)
			return
		}
		report, err := h.vatReturn.GenerateRange(r.Context(), tenantID, from, to)
		if err != nil {
			response.Error(w, err)
			return
		}
		response.OK(w, report)
		return
	}

	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil || year < 1300 || year > 1500 {
		response.Error(w, apperror.New("INVALID_YEAR", "سال شمسی نامعتبر است", 400))
		return
	}
	quarter, err := strconv.Atoi(r.URL.Query().Get("quarter"))
	if err != nil || quarter < 1 || quarter > 4 {
		response.Error(w, apperror.New("INVALID_QUARTER", "فصل باید بین ۱ تا ۴ باشد", 400))
		return
	}

	report, err := h.vatReturn.Generate(r.Context(), tenantID, year, quarter)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, report)
}
