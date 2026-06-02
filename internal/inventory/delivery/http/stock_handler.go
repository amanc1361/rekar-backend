package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/delivery/dto"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// GET /inventory/stock?warehouse_id=...
func (h *Handler) ListStock(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var warehouseID *uuid.UUID
	if v := r.URL.Query().Get("warehouse_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			warehouseID = &id
		}
	}
	rows, err := h.stock.ListAll(r.Context(), tenantID, warehouseID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.StockBalanceResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, dto.ToStockBalanceResponse(row))
	}
	response.OK(w, out)
}

// GET /inventory/stock/products/{id}
func (h *Handler) ProductStock(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	items, err := h.stock.ProductStock(r.Context(), tenantID, productID)
	if err != nil {
		response.Error(w, err)
		return
	}

	type itemResp struct {
		ProductID   uuid.UUID `json:"product_id"`
		WarehouseID uuid.UUID `json:"warehouse_id"`
		Quantity    string    `json:"quantity"`
		AvgCost     string    `json:"avg_cost"`
		TotalValue  string    `json:"total_value"`
	}
	out := make([]itemResp, 0, len(items))
	for _, i := range items {
		out = append(out, itemResp{
			ProductID: i.ProductID, WarehouseID: i.WarehouseID,
			Quantity: i.Quantity.String(), AvgCost: i.AvgCost.String(),
			TotalValue: i.TotalValue.String(),
		})
	}
	response.OK(w, out)
}

// GET /inventory/reports/kardex/{productID}?warehouse=...&from=...&to=...
func (h *Handler) Kardex(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "productId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var warehouseID *uuid.UUID
	if v := r.URL.Query().Get("warehouse_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			warehouseID = &id
		}
	}
	var fromDate, toDate *time.Time
	if v := r.URL.Query().Get("from_date"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			fromDate = &t
		}
	}
	if v := r.URL.Query().Get("to_date"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			toDate = &t
		}
	}

	moves, err := h.reports.Kardex(r.Context(), tenantID, productID, warehouseID, fromDate, toDate)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.StockMovementResponse, 0, len(moves))
	for _, m := range moves {
		out = append(out, dto.ToStockMovementResponse(m))
	}
	response.OK(w, out)
}

// GET /inventory/reports/low-stock
func (h *Handler) LowStock(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	rows, err := h.reports.LowStock(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.StockBalanceResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, dto.ToStockBalanceResponse(row))
	}
	response.OK(w, out)
}

// GET /inventory/reports/valuation
func (h *Handler) Valuation(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	rows, err := h.reports.Valuation(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	type item struct {
		WarehouseID   string `json:"warehouse_id"`
		WarehouseName string `json:"warehouse_name"`
		ItemCount     int    `json:"item_count"`
		TotalQuantity string `json:"total_quantity"`
		TotalValue    string `json:"total_value"`
	}
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{
			WarehouseID:   r.WarehouseID.String(),
			WarehouseName: r.WarehouseName,
			ItemCount:     r.ItemCount,
			TotalQuantity: r.TotalQuantity.String(),
			TotalValue:    r.TotalValue.String(),
		})
	}
	response.OK(w, out)
}
