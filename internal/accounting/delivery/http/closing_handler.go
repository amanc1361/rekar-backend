package http

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// CloseRevenueExpense POST /accounting/fiscal-years/{id}/close-revenue-expense
// مرحله ۱ از بستن: بستن حساب‌های درآمد/هزینه و انتقال به سود/زیان جاری
func (h *Handler) CloseRevenueExpense(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	entry, err := h.closingEngine.CloseRevenueExpense(r.Context(), tenantID, fyID, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if entry == nil {
		// هیچ حساب درآمد/هزینه‌ای برای بستن نبود — مرحله انجام شد بدون ساخت سند
		response.Created(w, map[string]any{"id": nil, "empty": true, "message": "حساب درآمد/هزینه‌ای برای بستن نبود؛ این مرحله رد شد"})
		return
	}
	response.Created(w, dto.ToJournalResponse(entry))
}

// TransferProfitLoss POST /accounting/fiscal-years/{id}/transfer-profit-loss
// مرحله ۲: انتقال سود/زیان به سود انباشته
func (h *Handler) TransferProfitLoss(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	entry, err := h.closingEngine.TransferProfitLoss(r.Context(), tenantID, fyID, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToJournalResponse(entry))
}

// CloseBalanceSheet POST /accounting/fiscal-years/{id}/close-balance-sheet
// مرحله ۳: صدور سند اختتامیه
func (h *Handler) CloseBalanceSheet(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	entry, err := h.closingEngine.CloseBalanceSheet(r.Context(), tenantID, fyID, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToJournalResponse(entry))
}

// CreateOpeningEntry POST /accounting/fiscal-years/{id}/opening-entry
// مرحله ۴: صدور سند افتتاحیه برای سال بعد
//
// در body باید next_fiscal_year_id باشد
type CreateOpeningRequest struct {
	NextFiscalYearID string `json:"next_fiscal_year_id" validate:"required,uuid"`
}

func (h *Handler) CreateOpeningEntry(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req CreateOpeningRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	nextFYID, err := uuid.Parse(req.NextFiscalYearID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه‌ی سال مالی بعدی نامعتبر است", 400))
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	entry, err := h.closingEngine.CreateOpeningEntry(r.Context(), tenantID, fyID, nextFYID, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToJournalResponse(entry))
}
