package http

import (
	"net/http"

	"github.com/saas-accounting/backend/internal/accounting/usecase/closing"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// PreviewCloseRevenueExpense GET /accounting/fiscal-years/{id}/preview-close-re
func (h *Handler) PreviewCloseRevenueExpense(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	preview, err := h.closingEngine.PreviewCloseRevenueExpense(r.Context(), tenantID, fyID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, previewToResponse(preview))
}

func (h *Handler) PreviewTransferProfitLoss(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	preview, err := h.closingEngine.PreviewTransferProfitLoss(r.Context(), tenantID, fyID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, previewToResponse(preview))
}

func (h *Handler) PreviewCloseBalanceSheet(w http.ResponseWriter, r *http.Request) {
	fyID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	preview, err := h.closingEngine.PreviewCloseBalanceSheet(r.Context(), tenantID, fyID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, previewToResponse(preview))
}

type previewLineResponse struct {
	AccountID   string `json:"account_id"`
	AccountCode string `json:"account_code"`
	AccountName string `json:"account_name"`
	Description string `json:"description"`
	Debit       string `json:"debit"`
	Credit      string `json:"credit"`
}

type previewResponse struct {
	Step        string                `json:"step"`
	Description string                `json:"description"`
	Lines       []previewLineResponse `json:"lines"`
	TotalDebit  string                `json:"total_debit"`
	TotalCredit string                `json:"total_credit"`
	NetEffect   string                `json:"net_effect"`
}

func previewToResponse(p *closing.ClosingPreview) *previewResponse {
	if p == nil {
		return nil
	}
	out := &previewResponse{
		Step:        p.Step,
		Description: p.Description,
		Lines:       make([]previewLineResponse, len(p.Lines)),
		TotalDebit:  p.TotalDebit.String(),
		TotalCredit: p.TotalCredit.String(),
		NetEffect:   p.NetEffect,
	}
	for i, l := range p.Lines {
		out.Lines[i] = previewLineResponse{
			AccountID: l.AccountID.String(), AccountCode: l.AccountCode, AccountName: l.AccountName,
			Description: l.Description, Debit: l.Debit.String(), Credit: l.Credit.String(),
		}
	}
	return out
}
