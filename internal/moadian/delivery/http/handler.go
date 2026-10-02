package http

import (
	"net/http"
	"strconv"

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

// گزارش فصلی خرید و فروش (ماده ۱۶۹ مکرر)
func (h *Handler) SeasonalReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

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
