package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ExplodeBOM GET /manufacturing/boms/{id}/explode?quantity=...
// باز کردن چندسطحی فرمول ساخت: درخت اجزا + فهرست تجمیعی مواد خام
func (h *Handler) ExplodeBOM(w http.ResponseWriter, r *http.Request) {
	if h.explode == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس باز کردن فرمول در دسترس نیست", 500))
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
	result, err := h.explode.Explode(r.Context(), tenantID, bomID, qty)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, result)
}
