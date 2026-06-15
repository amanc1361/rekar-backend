package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func parseDatePtr(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}

// ── Batch handlers ────────────────────────────────────────────────

type createBatchReq struct {
	ProductID       string `json:"product_id"`
	WarehouseID     string `json:"warehouse_id"`
	BatchNumber     string `json:"batch_number"`
	ManufactureDate string `json:"manufacture_date"`
	ExpiryDate      string `json:"expiry_date"`
	Quantity        string `json:"quantity"`
	UnitCost        string `json:"unit_cost"`
}

func (h *Handler) CreateBatch(w http.ResponseWriter, r *http.Request) {
	if h.tracking == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس در دسترس نیست", 500))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req createBatchReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	productID, err := uuid.Parse(req.ProductID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه کالا نامعتبر", 400))
		return
	}
	warehouseID, err := uuid.Parse(req.WarehouseID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه انبار نامعتبر", 400))
		return
	}
	qty, _ := decimal.NewFromString(req.Quantity)
	cost, _ := decimal.NewFromString(req.UnitCost)

	b, err := h.tracking.CreateBatch(r.Context(), &domain.CreateBatchInput{
		TenantID:        tenantID,
		ProductID:       productID,
		WarehouseID:     warehouseID,
		BatchNumber:     req.BatchNumber,
		ManufactureDate: parseDatePtr(req.ManufactureDate),
		ExpiryDate:      parseDatePtr(req.ExpiryDate),
		Quantity:        qty,
		UnitCost:        cost,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, batchToResponse(b))
}

func (h *Handler) ListBatches(w http.ResponseWriter, r *http.Request) {
	if h.tracking == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس در دسترس نیست", 500))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "productId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه کالا نامعتبر", 400))
		return
	}
	var whPtr *uuid.UUID
	if wh := r.URL.Query().Get("warehouse_id"); wh != "" {
		if id, err := uuid.Parse(wh); err == nil {
			whPtr = &id
		}
	}
	list, err := h.tracking.ListBatches(r.Context(), tenantID, productID, whPtr)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, b := range list {
		out = append(out, batchToResponse(b))
	}
	response.OK(w, out)
}

func (h *Handler) ListExpiringBatches(w http.ResponseWriter, r *http.Request) {
	if h.tracking == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس در دسترس نیست", 500))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	days := 90
	if d := r.URL.Query().Get("within_days"); d != "" {
		if n, err := strconv.Atoi(d); err == nil {
			days = n
		}
	}
	list, err := h.tracking.ListExpiring(r.Context(), tenantID, days)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, b := range list {
		out = append(out, batchToResponse(b))
	}
	response.OK(w, out)
}

func batchToResponse(b *domain.Batch) map[string]any {
	var mfg, exp *string
	if b.ManufactureDate != nil {
		s := b.ManufactureDate.Format("2006-01-02")
		mfg = &s
	}
	if b.ExpiryDate != nil {
		s := b.ExpiryDate.Format("2006-01-02")
		exp = &s
	}
	return map[string]any{
		"id":               b.ID,
		"product_id":       b.ProductID,
		"warehouse_id":     b.WarehouseID,
		"batch_number":     b.BatchNumber,
		"manufacture_date": mfg,
		"expiry_date":      exp,
		"quantity":         b.Quantity.String(),
		"unit_cost":        b.UnitCost.String(),
		"is_active":        b.IsActive,
	}
}

// ── Serial handlers ───────────────────────────────────────────────

type createSerialsReq struct {
	ProductID     string   `json:"product_id"`
	WarehouseID   string   `json:"warehouse_id"`
	SerialNumbers []string `json:"serial_numbers"`
	UnitCost      string   `json:"unit_cost"`
	BatchID       string   `json:"batch_id"`
}

func (h *Handler) CreateSerials(w http.ResponseWriter, r *http.Request) {
	if h.tracking == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس در دسترس نیست", 500))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req createSerialsReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	productID, err := uuid.Parse(req.ProductID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه کالا نامعتبر", 400))
		return
	}
	var whPtr *uuid.UUID
	if req.WarehouseID != "" {
		if id, err := uuid.Parse(req.WarehouseID); err == nil {
			whPtr = &id
		}
	}
	var batchPtr *uuid.UUID
	if req.BatchID != "" {
		if id, err := uuid.Parse(req.BatchID); err == nil {
			batchPtr = &id
		}
	}
	cost, _ := decimal.NewFromString(req.UnitCost)

	list, err := h.tracking.BulkCreateSerials(r.Context(), tenantID, productID, whPtr, req.SerialNumbers, cost, batchPtr)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, s := range list {
		out = append(out, serialToResponse(s))
	}
	response.OK(w, out)
}

func (h *Handler) ListSerials(w http.ResponseWriter, r *http.Request) {
	if h.tracking == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس در دسترس نیست", 500))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "productId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه کالا نامعتبر", 400))
		return
	}
	var statusPtr *domain.SerialStatus
	if s := r.URL.Query().Get("status"); s != "" {
		st := domain.SerialStatus(s)
		statusPtr = &st
	}
	list, err := h.tracking.ListSerials(r.Context(), tenantID, productID, statusPtr)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, s := range list {
		out = append(out, serialToResponse(s))
	}
	response.OK(w, out)
}

type updateSerialReq struct {
	Status      string `json:"status"`
	WarehouseID string `json:"warehouse_id"`
}

func (h *Handler) UpdateSerialStatus(w http.ResponseWriter, r *http.Request) {
	if h.tracking == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس در دسترس نیست", 500))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	serialID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه سریال نامعتبر", 400))
		return
	}
	var req updateSerialReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	var whPtr *uuid.UUID
	if req.WarehouseID != "" {
		if id, err := uuid.Parse(req.WarehouseID); err == nil {
			whPtr = &id
		}
	}
	if err := h.tracking.UpdateSerialStatus(r.Context(), tenantID, serialID, domain.SerialStatus(req.Status), whPtr); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"success": true})
}

func serialToResponse(s *domain.Serial) map[string]any {
	var soldAt *string
	if s.SoldAt != nil {
		v := s.SoldAt.Format(time.RFC3339)
		soldAt = &v
	}
	return map[string]any{
		"id":            s.ID,
		"product_id":    s.ProductID,
		"warehouse_id":  s.WarehouseID,
		"serial_number": s.SerialNumber,
		"status":        s.Status,
		"batch_id":      s.BatchID,
		"unit_cost":     s.UnitCost.String(),
		"sold_at":       soldAt,
		"note":          s.Note,
	}
}
