package http

import (
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/pkg/xlsxreport"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// OrderVariance GET /manufacturing/orders/{orderId}/variance
// تحلیل انحراف برنامه‌ریزی از واقعی برای یک سفارش تولید
func (h *Handler) OrderVariance(w http.ResponseWriter, r *http.Request) {
	if h.variance == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس تحلیل انحراف در دسترس نیست", 500))
		return
	}
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "orderId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه سفارش نامعتبر", 400))
		return
	}
	result, err := h.variance.Analyze(r.Context(), tenantID, orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := usecase.ExportOrderVariance(result)
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "production-variance.xlsx", buf)
		return
	}
	operationalOK(w, r, result)
}
