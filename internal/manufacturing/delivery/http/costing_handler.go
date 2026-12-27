package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) costingReady(w http.ResponseWriter) bool {
	if h.costing == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس بهای تمام‌شده در دسترس نیست", 500))
		return false
	}
	return true
}

// ── Cost rows ─────────────────────────────────────────────────────

type addCostReq struct {
	ReceiptID           *uuid.UUID      `json:"receipt_id"`
	CostDate            string          `json:"cost_date"`
	CalculationBasis    string          `json:"calculation_basis"`
	BasisQuantity       decimal.Decimal `json:"basis_quantity"`
	UnitRate            decimal.Decimal `json:"unit_rate"`
	WorkLabel           string          `json:"work_label"`
	OperationID         *uuid.UUID      `json:"operation_id"`
	SourceJournalLineID *uuid.UUID      `json:"source_journal_line_id"`
	RequestKey          string          `json:"request_key"`
	CostType            string          `json:"cost_type"` // overhead | labor
	Description         string          `json:"description"`
	Amount              string          `json:"amount"`
	SourceAccountID     string          `json:"source_account_id"`
}

func (h *Handler) AddProductionCost(w http.ResponseWriter, r *http.Request) {
	if !h.costingReady(w) {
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
	var req addCostReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if req.Amount == "" && req.CalculationBasis != "" && req.CalculationBasis != "amount" {
		req.Amount = "0"
	}
	amount, parseErr := decimal.NewFromString(req.Amount)
	if parseErr != nil {
		response.Error(w, apperror.New("INVALID_AMOUNT", "مبلغ نامعتبر است", 400))
		return
	}
	var srcPtr *uuid.UUID
	if req.SourceAccountID != "" {
		id, e := uuid.Parse(req.SourceAccountID)
		if e != nil {
			response.Error(w, apperror.New("INVALID_ACCOUNT", "شناسه حساب نامعتبر است", 400))
			return
		}
		srcPtr = &id
	}
	var costDate *time.Time
	if req.CostDate != "" {
		d, err := time.Parse("2006-01-02", req.CostDate)
		if err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "تاریخ هزینه معتبر نیست", 400))
			return
		}
		costDate = &d
	}
	c, err := h.costing.AddCost(r.Context(), tenantID, &domain.AddProductionCostInput{
		ProductionOrderID: orderID, ReceiptID: req.ReceiptID, CostDate: costDate,
		CalculationBasis: req.CalculationBasis, BasisQuantity: req.BasisQuantity, UnitRate: req.UnitRate, WorkLabel: req.WorkLabel,
		SourceJournalLineID: req.SourceJournalLineID, OperationID: req.OperationID, RequestKey: req.RequestKey,
		CostType:        domain.ProdCostType(req.CostType),
		Description:     req.Description,
		Amount:          amount,
		SourceAccountID: srcPtr,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, costToResponse(c))
}

func (h *Handler) ListProductionCosts(w http.ResponseWriter, r *http.Request) {
	if !h.costingReady(w) {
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
	list, err := h.costing.ListCosts(r.Context(), tenantID, orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, c := range list {
		out = append(out, costToResponse(c))
	}
	operationalOK(w, r, out)
}

func (h *Handler) DeleteProductionCost(w http.ResponseWriter, r *http.Request) {
	if !h.costingReady(w) {
		return
	}
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	costID, err := uuid.Parse(chi.URLParam(r, "costId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه هزینه نامعتبر", 400))
		return
	}
	if err := h.costing.DeleteCost(r.Context(), tenantID, costID); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]any{"success": true})
}

func (h *Handler) ApplyDefaultRates(w http.ResponseWriter, r *http.Request) {
	if !h.costingReady(w) {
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
	added, err := h.costing.ApplyDefaultRates(r.Context(), tenantID, orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]map[string]any, 0, len(added))
	for _, c := range added {
		out = append(out, costToResponse(c))
	}
	operationalOK(w, r, out)
}

func costToResponse(c *domain.ProductionOrderCost) map[string]any {
	var src *string
	if c.SourceAccountID != nil {
		s := c.SourceAccountID.String()
		src = &s
	}
	return map[string]any{
		"id":                  c.ID,
		"receipt_id":          c.ReceiptID,
		"production_order_id": c.ProductionOrderID,
		"cost_type":           c.CostType,
		"cost_date":           c.CostDate.Format("2006-01-02"),
		"calculation_basis":   c.CalculationBasis, "basis_quantity": c.BasisQuantity.String(), "unit_rate": c.UnitRate.String(), "work_label": c.WorkLabel,
		"description":            c.Description,
		"amount":                 c.Amount.String(),
		"source_account_id":      src,
		"source_journal_line_id": c.SourceJournalLineID, "request_key": c.RequestKey, "operation_id": c.OperationID,
	}
}

// ── Settings ──────────────────────────────────────────────────────

func (h *Handler) GetManufacturingSettings(w http.ResponseWriter, r *http.Request) {
	if !h.costingReady(w) {
		return
	}
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	s, err := h.costing.GetSettings(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, settingsToResponse(s))
}

type updateSettingsReq struct {
	DefaultOverheadPercent string `json:"default_overhead_percent"`
	DefaultLaborPerUnit    string `json:"default_labor_per_unit"`
	OverheadAccountID      string `json:"overhead_account_id"`
	LaborAccountID         string `json:"labor_account_id"`
	AutoApplyDefaults      bool   `json:"auto_apply_defaults"`
}

func (h *Handler) UpdateManufacturingSettings(w http.ResponseWriter, r *http.Request) {
	if !h.costingReady(w) {
		return
	}
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req updateSettingsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	oh, _ := decimal.NewFromString(req.DefaultOverheadPercent)
	lab, _ := decimal.NewFromString(req.DefaultLaborPerUnit)
	s := &domain.ManufacturingSettings{
		TenantID:               tenantID,
		DefaultOverheadPercent: oh,
		DefaultLaborPerUnit:    lab,
		AutoApplyDefaults:      req.AutoApplyDefaults,
	}
	if req.OverheadAccountID != "" {
		if id, e := uuid.Parse(req.OverheadAccountID); e == nil {
			s.OverheadAccountID = &id
		}
	}
	if req.LaborAccountID != "" {
		if id, e := uuid.Parse(req.LaborAccountID); e == nil {
			s.LaborAccountID = &id
		}
	}
	if err := h.costing.UpdateSettings(r.Context(), s); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, settingsToResponse(s))
}

func settingsToResponse(s *domain.ManufacturingSettings) map[string]any {
	var oh, lab *string
	if s.OverheadAccountID != nil {
		v := s.OverheadAccountID.String()
		oh = &v
	}
	if s.LaborAccountID != nil {
		v := s.LaborAccountID.String()
		lab = &v
	}
	return map[string]any{
		"default_overhead_percent": s.DefaultOverheadPercent.String(),
		"default_labor_per_unit":   s.DefaultLaborPerUnit.String(),
		"overhead_account_id":      oh,
		"labor_account_id":         lab,
		"auto_apply_defaults":      s.AutoApplyDefaults,
	}
}
