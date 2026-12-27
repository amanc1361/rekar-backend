package http

import (
	"encoding/json"
	"github.com/saas-accounting/backend/pkg/xlsxreport"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/manufacturing/delivery/dto"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

type Handler struct {
	bom          *usecase.BOMUseCase
	order        *usecase.ProductionOrderUseCase
	issue        *usecase.MaterialIssueUseCase
	receipt      *usecase.ProductionReceiptUseCase
	reports      *usecase.ReportsUseCase
	costing      *usecase.CostingUseCase      // اختیاری — بهای تمام‌شده
	explode      *usecase.ExplodeUseCase      // اختیاری — BOM چندسطحی
	variance     *usecase.VarianceUseCase     // اختیاری — تحلیل انحراف
	availability *usecase.AvailabilityUseCase // اختیاری — تحلیل کفایت مواد
	flow         *usecase.CostFlow            // اختیاری — برگشت مواد و ردیابی بها
}

func NewHandler(
	bom *usecase.BOMUseCase,
	order *usecase.ProductionOrderUseCase,
	issue *usecase.MaterialIssueUseCase,
	receipt *usecase.ProductionReceiptUseCase,
	reports *usecase.ReportsUseCase,
) *Handler {
	return &Handler{bom: bom, order: order, issue: issue, receipt: receipt, reports: reports}
}

// SetCostingUseCase — تزریق use case بهای تمام‌شده (سربار/دستمزد/تنظیمات)
func (h *Handler) SetCostingUseCase(uc *usecase.CostingUseCase) {
	h.costing = uc
}

// SetExplodeUseCase — تزریق use case باز کردن چندسطحی BOM
func (h *Handler) SetExplodeUseCase(uc *usecase.ExplodeUseCase) {
	h.explode = uc
}

// SetVarianceUseCase — تزریق use case تحلیل انحراف
func (h *Handler) SetVarianceUseCase(uc *usecase.VarianceUseCase) {
	h.variance = uc
}

// SetAvailabilityUseCase — تزریق use case تحلیل کفایت مواد
func (h *Handler) SetAvailabilityUseCase(uc *usecase.AvailabilityUseCase) {
	h.availability = uc
}

func tenantFromCtx(r *http.Request) (uuid.UUID, error) {
	t := contextkey.TenantID(r.Context())
	if t == uuid.Nil {
		return uuid.Nil, apperror.New("NO_TENANT", "تنانت در درخواست یافت نشد", 400)
	}
	return t, nil
}

func uuidParam(r *http.Request, key string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, key))
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_ID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

// ── BOM ──────────────────────────────────────────────────────────

func (h *Handler) ListBOMs(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.BOMListFilter{
		Search: q.Get("search"),
	}
	if pid := q.Get("product_id"); pid != "" {
		if u, err := uuid.Parse(pid); err == nil {
			filter.ProductID = &u
		}
	}
	if a := q.Get("is_active"); a != "" {
		if b, err := strconv.ParseBool(a); err == nil {
			filter.IsActive = &b
		}
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.bom.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	resp := make([]dto.BOMResponse, 0, len(items))
	for _, b := range items {
		resp = append(resp, dto.ToBOMResponse(b))
	}
	operationalOK(w, r, map[string]any{"data": resp, "total": total})
}

func (h *Handler) GetBOM(w http.ResponseWriter, r *http.Request) {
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
	b, err := h.bom.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, dto.ToBOMResponse(b))
}

func (h *Handler) CreateBOM(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateBOMRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	items := make([]domain.CreateBOMItemInput, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, domain.CreateBOMItemInput{
			ComponentVariantID: it.ComponentVariantID,
			ComponentProductID: it.ComponentProductID,
			Quantity:           it.Quantity,
			Unit:               it.Unit,
			UnitID:             it.UnitID,
			WastagePercent:     it.WastagePercent,
			SortOrder:          it.SortOrder,
			Notes:              it.Notes,
		})
	}

	b, err := h.bom.Create(r.Context(), tenantID, domain.CreateBOMInput{
		MinutesPerUnit:  req.MinutesPerUnit,
		OutputVariantID: req.OutputVariantID, Purpose: req.Purpose,
		ProductID:      req.ProductID,
		Code:           req.Code,
		Name:           req.Name,
		Description:    req.Description,
		Version:        req.Version,
		OutputQuantity: req.OutputQuantity,
		OutputUnit:     req.OutputUnit,
		IsDefault:      req.IsDefault,
		IsActive:       req.IsActive,
		Notes:          req.Notes,
		Items:          items,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, dto.ToBOMResponse(b))
}

func (h *Handler) UpdateBOM(w http.ResponseWriter, r *http.Request) {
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
	var req dto.UpdateBOMRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	items := make([]domain.CreateBOMItemInput, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, domain.CreateBOMItemInput{
			ComponentVariantID: it.ComponentVariantID,
			ComponentProductID: it.ComponentProductID,
			Quantity:           it.Quantity,
			Unit:               it.Unit,
			UnitID:             it.UnitID,
			WastagePercent:     it.WastagePercent,
			SortOrder:          it.SortOrder,
			Notes:              it.Notes,
		})
	}

	b, err := h.bom.Update(r.Context(), tenantID, id, domain.UpdateBOMInput{
		MinutesPerUnit:  req.MinutesPerUnit,
		OutputVariantID: req.OutputVariantID, Purpose: req.Purpose,
		Name:           req.Name,
		Description:    req.Description,
		Version:        req.Version,
		OutputQuantity: req.OutputQuantity,
		OutputUnit:     req.OutputUnit,
		IsDefault:      req.IsDefault,
		IsActive:       req.IsActive,
		Notes:          req.Notes,
		Items:          items,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, dto.ToBOMResponse(b))
}

func (h *Handler) DeleteBOM(w http.ResponseWriter, r *http.Request) {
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
	if err := h.bom.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"deleted": true})
}

// ── Production Orders ─────────────────────────────────────────────

func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.ProductionOrderListFilter{
		Search: q.Get("search"),
	}
	if s := q.Get("status"); s != "" {
		st := domain.ProductionOrderStatus(s)
		filter.Status = &st
	}
	if pid := q.Get("product_id"); pid != "" {
		if u, err := uuid.Parse(pid); err == nil {
			filter.ProductID = &u
		}
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.order.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	resp := make([]dto.OrderResponse, 0, len(items))
	for _, o := range items {
		resp = append(resp, dto.ToOrderResponse(o))
	}
	operationalOK(w, r, map[string]any{"data": resp, "total": total})
}

func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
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
	o, err := h.order.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, dto.ToOrderResponse(o))
}

func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	o, err := h.order.Create(r.Context(), tenantID, domain.CreateProductionOrderInput{
		OrderNo:                req.OrderNo,
		ProductID:              req.ProductID,
		BOMID:                  req.BOMID,
		PlannedQuantity:        req.PlannedQuantity,
		SourceWarehouseID:      req.SourceWarehouseID,
		DestinationWarehouseID: req.DestinationWarehouseID,
		CostCenterID:           req.CostCenterID,
		PlannedStartDate:       req.PlannedStartDate.Ptr(),
		PlannedEndDate:         req.PlannedEndDate.Ptr(),
		FiscalYearID:           req.FiscalYearID,
		CostAllocMethod:        domain.CostAllocMethod(req.CostAllocMethod),
		ScrapMethod:            domain.ScrapCostMethod(req.ScrapMethod),
		Notes:                  req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, dto.ToOrderResponse(o))
}

func (h *Handler) UpdateOrder(w http.ResponseWriter, r *http.Request) {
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
	var req dto.UpdateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	o, err := h.order.Update(r.Context(), tenantID, id, domain.UpdateProductionOrderInput{
		PlannedQuantity:        req.PlannedQuantity,
		SourceWarehouseID:      req.SourceWarehouseID,
		DestinationWarehouseID: req.DestinationWarehouseID,
		CostCenterID:           req.CostCenterID,
		PlannedStartDate:       req.PlannedStartDate.Ptr(),
		PlannedEndDate:         req.PlannedEndDate.Ptr(),
		CostAllocMethod:        domain.CostAllocMethod(req.CostAllocMethod),
		ScrapMethod:            domain.ScrapCostMethod(req.ScrapMethod),
		Notes:                  req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, dto.ToOrderResponse(o))
}

func (h *Handler) DeleteOrder(w http.ResponseWriter, r *http.Request) {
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
	if err := h.order.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"deleted": true})
}

func (h *Handler) StartOrder(w http.ResponseWriter, r *http.Request) {
	h.transitionOrder(w, r, domain.OrderStatusInProgress, domain.OrderStatusReleased)
}

func (h *Handler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	h.transitionOrder(w, r, domain.OrderStatusCancelled)
}

// ── Complete Order ────────────────────────────────────────────────

func (h *Handler) CompleteOrder(w http.ResponseWriter, r *http.Request) {
	h.transitionOrder(w, r, domain.OrderStatusCompleted, domain.OrderStatusInProgress)
}

// ── Material Issues ───────────────────────────────────────────────

func (h *Handler) ListIssuesByOrder(w http.ResponseWriter, r *http.Request) {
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
	items, err := h.issue.ListByOrder(r.Context(), tenantID, orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.IssueResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.ToIssueResponse(it))
	}
	operationalOK(w, r, out)
}

func (h *Handler) GetIssue(w http.ResponseWriter, r *http.Request) {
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
	m, err := h.issue.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, dto.ToIssueResponse(m))
}

func (h *Handler) CreateIssue(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateIssueRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := usecase.CreateIssueInput{
		OperationID:       req.OperationID,
		ProductionOrderID: req.ProductionOrderID,
		IssueNo:           req.IssueNo,
		WarehouseID:       req.WarehouseID,
		Notes:             req.Notes,
	}
	if req.IssueDate != nil {
		in.IssueDate = *req.IssueDate
	}
	for _, it := range req.Items {
		in.Items = append(in.Items, usecase.CreateIssueItemInput{
			VariantID: it.VariantID, BatchID: it.BatchID, Serials: it.Serials,
			ProductID: it.ProductID,
			Quantity:  it.Quantity,
			Unit:      it.Unit,
			UnitID:    it.UnitID,
			UnitCost:  it.UnitCost,
			SortOrder: it.SortOrder,
			Notes:     it.Notes,
		})
	}

	m, err := h.issue.Create(r.Context(), tenantID, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, dto.ToIssueResponse(m))
}

func (h *Handler) PostIssue(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	userID := contextkey.UserID(r.Context())
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.issue.Post(r.Context(), tenantID, userID, id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]string{"status": "posted"})
}

func (h *Handler) CancelIssue(w http.ResponseWriter, r *http.Request) {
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
	if err := h.issue.Cancel(r.Context(), tenantID, contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]string{"status": "cancelled"})
}

func (h *Handler) DeleteIssue(w http.ResponseWriter, r *http.Request) {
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
	if err := h.issue.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"deleted": true})
}

// ── Production Receipts ───────────────────────────────────────────

func (h *Handler) ListReceiptsByOrder(w http.ResponseWriter, r *http.Request) {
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
	items, err := h.receipt.ListByOrder(r.Context(), tenantID, orderID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.ReceiptResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.ToReceiptResponse(it))
	}
	operationalOK(w, r, out)
}

func (h *Handler) GetReceipt(w http.ResponseWriter, r *http.Request) {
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
	rec, err := h.receipt.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, dto.ToReceiptResponse(rec))
}

func (h *Handler) CreateReceipt(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateReceiptRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := usecase.CreateReceiptInput{
		ScrapValuationMethod: req.ScrapValuationMethod, ScrapVariantID: req.ScrapVariantID, ScrapWarehouseID: req.ScrapWarehouseID, ScrapRecoveryValue: req.ScrapRecoveryValue,
		VariantID: req.VariantID, BatchNumber: req.BatchNumber, Serials: req.Serials, ProductionDate: req.ProductionDate.Ptr(), ExpirationDate: req.ExpirationDate.Ptr(),
		OverproductionReason: req.OverproductionReason,
		ProductionOrderID:    req.ProductionOrderID,
		ReceiptNo:            req.ReceiptNo,
		WarehouseID:          req.WarehouseID,
		Quantity:             req.Quantity,
		WastedQuantity:       req.WastedQuantity,
		OrderOutputID:        req.OrderOutputID,
		OutputKind:           req.OutputKind, DefectType: req.DefectType, DefectReason: req.DefectReason,
		DefectRecoveryValue: req.DefectRecoveryValue,
		DefectiveQuantity:   req.DefectiveQuantity, DefectiveWarehouseID: req.DefectiveWarehouseID, ActualMinutes: req.ActualMinutes,
		DefectiveBatchNumber: req.DefectiveBatchNumber, DefectiveSerials: req.DefectiveSerials, DefectiveProductionDate: req.DefectiveProductionDate.Ptr(), DefectiveExpirationDate: req.DefectiveExpirationDate.Ptr(),
		Notes: req.Notes,
	}
	if req.ReceiptDate != nil {
		in.ReceiptDate = *req.ReceiptDate
	}

	rec, err := h.receipt.Create(r.Context(), tenantID, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, dto.ToReceiptResponse(rec))
}

func (h *Handler) PostReceipt(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	userID := contextkey.UserID(r.Context())
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.receipt.Post(r.Context(), tenantID, userID, id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]string{"status": "posted"})
}

func (h *Handler) CancelReceipt(w http.ResponseWriter, r *http.Request) {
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
	if err := h.receipt.Cancel(r.Context(), tenantID, contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]string{"status": "cancelled"})
}

func (h *Handler) DeleteReceipt(w http.ResponseWriter, r *http.Request) {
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
	if err := h.receipt.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"deleted": true})
}

// ── Reports ───────────────────────────────────────────────────────

func parseDateQuery(r *http.Request, key string) time.Time {
	v := r.URL.Query().Get(key)
	if v == "" {
		return time.Time{}
	}
	// تلاش با چند format
	for _, layout := range []string{"2006-01-02", time.RFC3339} {
		if t, err := time.Parse(layout, v); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (h *Handler) ReportProductionCost(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	from := parseDateQuery(r, "from")
	to := parseDateQuery(r, "to")
	rows, err := h.reports.ProductionCost(r.Context(), tenantID, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := usecase.ExportProductionCost(rows, r.URL.Query().Get("period_label"))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "production-cost.xlsx", buf)
		return
	}
	operationalOK(w, r, rows)
}

func (h *Handler) ReportWastage(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	from := parseDateQuery(r, "from")
	to := parseDateQuery(r, "to")
	rows, err := h.reports.WastageAnalysis(r.Context(), tenantID, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := usecase.ExportWastage(rows, r.URL.Query().Get("period_label"))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "wastage.xlsx", buf)
		return
	}
	operationalOK(w, r, rows)
}

func (h *Handler) ReportMaterialConsumption(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("format") == "xlsx" && !middleware.Allowed(r.Context(), "prd:cost:read") {
		response.Error(w, apperror.New("PERMISSION_DENIED", "برای خروجی هزینه‌ای مجوز مشاهده هزینه لازم است", 403))
		return
	}
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	from := parseDateQuery(r, "from")
	to := parseDateQuery(r, "to")
	rows, err := h.reports.MaterialConsumption(r.Context(), tenantID, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := usecase.ExportMaterialConsumption(rows, r.URL.Query().Get("period_label"))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "material-consumption.xlsx", buf)
		return
	}
	operationalOK(w, r, rows)
}

func (h *Handler) ReportInProgress(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.reports.InProgressOrders(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := usecase.ExportInProgress(rows)
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "in-progress.xlsx", buf)
		return
	}
	operationalOK(w, r, rows)
}

// ── Material Issues / Receipts: List (مستقل از سفارش) ─────────────

func (h *Handler) ListIssues(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.MaterialIssueListFilter{
		Search: q.Get("search"),
	}
	if s := q.Get("status"); s != "" {
		st := domain.MaterialIssueStatus(s)
		filter.Status = &st
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.issue.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.IssueResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.ToIssueResponse(it))
	}
	operationalOK(w, r, map[string]any{"data": out, "total": total})
}

func (h *Handler) ListReceipts(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.ProductionReceiptListFilter{
		Search: q.Get("search"),
	}
	if s := q.Get("status"); s != "" {
		st := domain.ProductionReceiptStatus(s)
		filter.Status = &st
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.receipt.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.ReceiptResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.ToReceiptResponse(it))
	}
	operationalOK(w, r, map[string]any{"data": out, "total": total})
}

// Dashboard — GET /manufacturing/dashboard
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	d, err := h.reports.Dashboard(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, d)
}
