package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) scNotReady(w http.ResponseWriter) bool {
	if h.stockCount == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس در دسترس نیست", 500))
		return true
	}
	return false
}

type startCountReq struct {
	WarehouseID string `json:"warehouse_id"`
	Description string `json:"description"`
}

func (h *Handler) StartStockCount(w http.ResponseWriter, r *http.Request) {
	if h.scNotReady(w) {
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req startCountReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	whID, err := uuid.Parse(req.WarehouseID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه انبار نامعتبر", 400))
		return
	}
	var uidPtr *uuid.UUID
	if userID != uuid.Nil {
		uidPtr = &userID
	}
	c, err := h.stockCount.Start(r.Context(), &domain.CreateStockCountInput{
		TenantID:    tenantID,
		WarehouseID: whID,
		Description: req.Description,
		CreatedBy:   uidPtr,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, stockCountToResponse(c))
}

func (h *Handler) ListStockCounts(w http.ResponseWriter, r *http.Request) {
	if h.scNotReady(w) {
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	list, err := h.stockCount.List(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, c := range list {
		out = append(out, stockCountToResponse(c))
	}
	response.OK(w, out)
}

func (h *Handler) GetStockCount(w http.ResponseWriter, r *http.Request) {
	if h.scNotReady(w) {
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه نامعتبر", 400))
		return
	}
	c, err := h.stockCount.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, stockCountDetailResponse(c))
}

type recordCountReq struct {
	Lines []struct {
		VariantID       string `json:\"variant_id\"`
		CountedQuantity string `json:"counted_quantity"`
		Note            string `json:"note"`
	} `json:"lines"`
}

func (h *Handler) RecordStockCount(w http.ResponseWriter, r *http.Request) {
	if h.scNotReady(w) {
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه نامعتبر", 400))
		return
	}
	var req recordCountReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	lines := make([]domain.CountLineInput, 0, len(req.Lines))
	for _, l := range req.Lines {
		pid, err := uuid.Parse(l.VariantID)
		if err != nil {
			continue
		}
		qty, _ := decimal.NewFromString(l.CountedQuantity)
		lines = append(lines, domain.CountLineInput{VariantID: pid, CountedQuantity: qty, Note: l.Note})
	}
	if err := h.stockCount.RecordCount(r.Context(), tenantID, id, lines); err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.stockCount.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, stockCountDetailResponse(c))
}

func (h *Handler) FinalizeStockCount(w http.ResponseWriter, r *http.Request) {
	if h.scNotReady(w) {
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه نامعتبر", 400))
		return
	}
	c, err := h.stockCount.Finalize(r.Context(), tenantID, id, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, stockCountDetailResponse(c))
}

func (h *Handler) CancelStockCount(w http.ResponseWriter, r *http.Request) {
	if h.scNotReady(w) {
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_UUID", "شناسه نامعتبر", 400))
		return
	}
	if err := h.stockCount.Cancel(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"success": true})
}

func stockCountToResponse(c *domain.StockCount) map[string]any {
	return map[string]any{
		"id":           c.ID,
		"warehouse_id": c.WarehouseID,
		"count_number": c.CountNumber,
		"count_date":   c.CountDate.Format("2006-01-02"),
		"status":       c.Status,
		"description":  c.Description,
		"created_at":   c.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}

func stockCountDetailResponse(c *domain.StockCount) map[string]any {
	base := stockCountToResponse(c)
	lines := make([]map[string]any, 0, len(c.Lines))
	for _, l := range c.Lines {
		var counted *string
		if l.CountedQuantity != nil {
			s := l.CountedQuantity.String()
			counted = &s
		}
		lines = append(lines, map[string]any{
			"id":               l.ID,
			"product_id":       l.VariantID,
			"product_name":     l.ProductName,
			"product_code":     l.ProductCode,
			"system_quantity":  l.SystemQuantity.String(),
			"counted_quantity": counted,
			"variance":         l.Variance().String(),
			"unit_cost":        l.UnitCost.String(),
			"note":             l.Note,
		})
	}
	base["lines"] = lines
	return base
}
