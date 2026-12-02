package http

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// SetProductList — تزریق لیست کالاها و موقعیت (nil-safe)
func (h *Handler) SetProductList(list domain.ProductListRepository, locations domain.ProductLocationRepository) {
	h.productList, h.productLocations = list, locations
}

type productStockRowResp struct {
	TaxItemCode string  `json:"tax_item_code"`
	VariantID   string  `json:"variant_id"`
	ProductID   string  `json:"product_id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Unit        string  `json:"unit"`
	Category    string  `json:"category"`
	Stock       string  `json:"stock"`
	SalePrice   string  `json:"sale_price"`
	Barcode     string  `json:"barcode"`
	WarehouseID *string `json:"warehouse_id"`
	Warehouse   string  `json:"warehouse"`
	Location    string  `json:"location"`
	IsActive    bool    `json:"is_active"`
}

// ProductStockList GET /inventory/products/stock-list
//
//	warehouse_ids=a,b  خالی = همه‌ی انبارها
//	+ پارامترهای مشترک لیست (page، sort، f.<ستون>، export) — listquery
func (h *Handler) ProductStockList(w http.ResponseWriter, r *http.Request) {
	if h.productList == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "لیست کالا پیکربندی نشده", 503))
		return
	}
	q, err := listquery.Parse(r.URL.Query(), repository.ProductStockListSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	var whIDs []uuid.UUID
	for _, part := range strings.Split(r.URL.Query().Get("warehouse_ids"), ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		id, err := uuid.Parse(part)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		whIDs = append(whIDs, id)
	}
	rows, total, err := h.productList.StockList(r.Context(), contextkey.TenantID(r.Context()), whIDs, q)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]productStockRowResp, 0, len(rows))
	for _, x := range rows {
		var wh *string
		if x.WarehouseID != nil {
			s := x.WarehouseID.String()
			wh = &s
		}
		out = append(out, productStockRowResp{x.TaxItemCode, x.VariantID.String(), x.ProductID.String(), x.Code, x.Name, x.Unit, x.Category, x.Stock.String(),
			x.SalePrice.String(), x.Barcode, wh, x.Warehouse, x.Location, x.IsActive})
	}
	response.OKWithMeta(w, out, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: total, TotalPages: q.TotalPages(total)})
}

// GetProductLocation GET /inventory/product-locations?warehouse_id=&variant_id=
func (h *Handler) GetProductLocation(w http.ResponseWriter, r *http.Request) {
	whID, err1 := uuid.Parse(r.URL.Query().Get("warehouse_id"))
	pID, err2 := uuid.Parse(r.URL.Query().Get("variant_id"))
	if err1 != nil || err2 != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	loc, err := h.productLocations.Get(r.Context(), contextkey.TenantID(r.Context()), whID, pID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"location": loc})
}

// SetProductLocation PUT /inventory/product-locations — موقعیت خالی = حذف
func (h *Handler) SetProductLocation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id"`
		VariantID   uuid.UUID `json:"variant_id"`
		Location    string    `json:"location"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if req.WarehouseID == uuid.Nil || req.VariantID == uuid.Nil {
		response.Error(w, apperror.New("INVALID_INPUT", "انبار و کالا را انتخاب کنید", 400))
		return
	}
	if err := h.productLocations.Set(r.Context(), contextkey.TenantID(r.Context()), req.WarehouseID, req.VariantID,
		req.Location, contextkey.UserID(r.Context())); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"saved": true})
}

// ProductUnits GET /inventory/products/units — پیشنهاد واحد در فرم کالا
func (h *Handler) ProductUnits(w http.ResponseWriter, r *http.Request) {
	if h.productList == nil {
		response.OK(w, []string{})
		return
	}
	units, err := h.productList.DistinctUnits(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, units)
}
