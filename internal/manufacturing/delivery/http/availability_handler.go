package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// CheckBOMAvailability — GET /manufacturing/boms/{id}/availability?quantity=&warehouse_id=
// نیازمندی مواد یک BOM را با موجودی انبار مقایسه می‌کند.
func (h *Handler) CheckBOMAvailability(w http.ResponseWriter, r *http.Request) {
	if h.availability == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس تحلیل کفایت مواد در دسترس نیست", 500))
		return
	}
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	bomID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه فرمول نامعتبر", 400))
		return
	}

	qty := decimal.NewFromInt(1)
	if q := r.URL.Query().Get("quantity"); q != "" {
		if parsed, e := decimal.NewFromString(q); e == nil {
			qty = parsed
		}
	}

	var warehouseID *uuid.UUID
	if wid := r.URL.Query().Get("warehouse_id"); wid != "" {
		if parsed, e := uuid.Parse(wid); e == nil {
			warehouseID = &parsed
		}
	}

	result, err := h.availability.Check(r.Context(), tenantID, bomID, qty, warehouseID)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, result)
}
