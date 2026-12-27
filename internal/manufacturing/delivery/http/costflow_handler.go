package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/go-chi/chi/v5"

	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// SetCostFlow — برگشت مواد از تولید و ردیابی بها (مالکیت بها: Inventory/Production/Accounting)
func (h *Handler) SetCostFlow(f *usecase.CostFlow) { h.flow = f }

func (h *Handler) registerCostFlowRoutes(r chi.Router) {
	if h.flow == nil {
		return
	}
	r.With(middleware.RequirePermission("prd:issue:read")).Get("/manufacturing/orders/{orderID}/returns", h.ListReturns)
	r.With(middleware.RequirePermission("prd:issue:read")).Get("/manufacturing/orders/{orderID}/returnable", h.Returnable)
	r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/orders/{orderID}/cost-trace", h.CostTrace)
	r.With(middleware.RequirePermission("prd:cost:read")).Get("/manufacturing/receipts/{id}/cost-breakdown", h.ReceiptCostBreakdown)
	r.With(middleware.RequirePermission("prd:issue:read")).Get("/manufacturing/orders/{orderID}/remaining-materials", h.RemainingMaterials)
	r.With(middleware.RequireAllPermissions("prd:issue:post", "prd:order:correct")).Post("/manufacturing/orders/{orderID}/legacy-convert", h.ConvertLegacy)
	r.With(middleware.RequirePermission("prd:issue:create")).Post("/manufacturing/returns", h.CreateReturn)
	r.With(middleware.RequirePermission("prd:issue:post")).Post("/manufacturing/returns/{id}/post", h.PostReturn)
	r.With(middleware.RequirePermission("prd:issue:post")).Post("/manufacturing/returns/{id}/cancel", h.CancelReturn)
	r.With(middleware.RequirePermission("prd:issue:create")).Delete("/manufacturing/returns/{id}", h.DeleteReturn)
	r.With(middleware.RequireAllPermissions("prd:issue:post", "prd:receipt:post", "prd:cost:create")).Post("/manufacturing/receipts/{id}/post-with-issues", h.PostReceiptWithIssues)
}

func (h *Handler) ReceiptCostBreakdown(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.flow.ReceiptCost(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}

func (h *Handler) PostReceiptWithIssues(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var body struct {
		IssueIDs []uuid.UUID `json:"issue_ids"`
		CostIDs  []uuid.UUID `json:"cost_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, apperror.New("INVALID_BODY", "ورودی نامعتبر", 400))
		return
	}
	if err := h.flow.PostReceiptWithIssues(r.Context(), tenantID, contextkey.UserID(r.Context()), id, body.IssueIDs, body.CostIDs); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]string{"status": "posted"})
}

func (h *Handler) ListReturns(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	orderID, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.flow.ListReturns(r.Context(), tenantID, orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if out == nil {
		out = []usecase.ReturnView{}
	}
	operationalOK(w, r, out)
}

func (h *Handler) Returnable(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	orderID, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.flow.Returnable(r.Context(), tenantID, orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}

func (h *Handler) CostTrace(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	orderID, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.flow.Trace(r.Context(), tenantID, orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}

func (h *Handler) CreateReturn(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var body struct {
		usecase.CreateReturnInput
		ReturnDate string `json:"return_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, apperror.New("INVALID_BODY", "ورودی نامعتبر", 400))
		return
	}
	in := body.CreateReturnInput
	if body.ReturnDate != "" {
		d, err := time.Parse("2006-01-02", body.ReturnDate)
		if err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "تاریخ برگشت نامعتبر", 400))
			return
		}
		in.ReturnDate = d
	}
	id, err := h.flow.CreateReturn(r.Context(), tenantID, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, map[string]string{"id": id.String()})
}

func (h *Handler) PostReturn(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.flow.PostReturn(r.Context(), tenantID, contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]string{"status": "posted"})
}

func (h *Handler) CancelReturn(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.flow.CancelReturn(r.Context(), tenantID, contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]string{"status": "cancelled"})
}

func (h *Handler) DeleteReturn(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.flow.DeleteReturn(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]string{"status": "deleted"})
}

func (h *Handler) RemainingMaterials(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	orderID, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.flow.Remaining(r.Context(), tenantID, orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}

func (h *Handler) ConvertLegacy(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	orderID, err := uuidParam(r, "orderID")
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.flow.ConvertLegacy(r.Context(), tenantID, contextkey.UserID(r.Context()), orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}
