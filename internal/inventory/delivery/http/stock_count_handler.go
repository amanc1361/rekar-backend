package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/usecase/stockcount"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// ═══════════════════════════════════════════════════════════════════════
// API انبارگردانی. backend منبع حقیقت است: snapshot، تبدیل واحد، اختلاف،
// سندهای اصلاحی و قفل انبار. counted_quantity: null یعنی «شمارش نشده»، "0" یعنی صفر.
// ═══════════════════════════════════════════════════════════════════════

func (h *Handler) sc(w http.ResponseWriter) *stockcount.Service {
	if h.stockCount == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "انبارگردانی پیکربندی نشده", 503))
		return nil
	}
	return h.stockCount
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

// ListStockCounts GET /inventory/stock-counts
func (h *Handler) ListStockCounts(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	list, err := svc.List(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

// CreateStockCount POST /inventory/stock-counts — پیش‌نویس
func (h *Handler) CreateStockCount(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	var q struct {
		WarehouseID uuid.UUID `json:"warehouse_id"`
		Title       string    `json:"title"`
		Description string    `json:"description"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	tn := contextkey.TenantID(r.Context())
	id, err := svc.Create(r.Context(), tn, contextkey.UserID(r.Context()), q.WarehouseID, q.Title, q.Description)
	if err != nil {
		response.Error(w, err)
		return
	}
	c, err := svc.Get(r.Context(), tn, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, c)
}

// GetStockCount GET /inventory/stock-counts/{id} — سرصفحه و خلاصه
func (h *Handler) GetStockCount(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	c, err := svc.Get(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, c)
}

// UpdateStockCount PUT /inventory/stock-counts/{id}
func (h *Handler) UpdateStockCount(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	if err := svc.UpdateDraft(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, q.Title, q.Description); err != nil {
		response.Error(w, err)
		return
	}
	h.GetStockCount(w, r)
}

// DeleteStockCount DELETE /inventory/stock-counts/{id} — فقط پیش‌نویس
func (h *Handler) DeleteStockCount(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := svc.DeleteDraft(r.Context(), contextkey.TenantID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// StockCountLines GET /inventory/stock-counts/{id}/lines?status=&q=&page=&per_page=
func (h *Handler) StockCountLines(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 500 {
		per = 100
	}
	lines, total, err := svc.Lines(r.Context(), contextkey.TenantID(r.Context()), id,
		stockcount.LineFilter{Status: q.Get("status"), Search: q.Get("q"), Limit: per, Offset: (page - 1) * per})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, lines, &response.Meta{Page: page, PerPage: per, Total: total, TotalPages: int((total + int64(per) - 1) / int64(per))})
}

// AddStockCountLines POST /inventory/stock-counts/{id}/lines — {"variant_ids": [...]}
func (h *Handler) AddStockCountLines(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q struct {
		VariantIDs []uuid.UUID `json:"variant_ids"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	n, err := svc.AddVariants(r.Context(), contextkey.TenantID(r.Context()), id, q.VariantIDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]int{"added": n})
}

// LoadWarehouseProducts POST /inventory/stock-counts/{id}/load-warehouse-products
func (h *Handler) LoadWarehouseProducts(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	n, err := svc.LoadWarehouseProducts(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]int{"added": n})
}

// RemoveStockCountLine DELETE /inventory/stock-counts/{id}/lines/{lineId} — فقط پیش‌نویس
func (h *Handler) RemoveStockCountLine(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err1 := uuidParam(r, "id")
	lineID, err2 := uuidParam(r, "lineId")
	if err1 != nil || err2 != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := svc.RemoveLine(r.Context(), contextkey.TenantID(r.Context()), id, lineID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// StartStockCount POST /inventory/stock-counts/{id}/start — snapshot و قفل انبار
func (h *Handler) StartStockCount(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := svc.Start(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	h.GetStockCount(w, r)
}

type countReq struct {
	LineID   uuid.UUID  `json:"line_id"`
	Quantity *string    `json:"counted_quantity"` // null = پاک کردن شمارش
	UnitID   *uuid.UUID `json:"count_unit_id"`
	Version  int        `json:"version"`
}

func (q countReq) toInput() (stockcount.CountInput, error) {
	in := stockcount.CountInput{LineID: q.LineID, UnitID: q.UnitID, Version: q.Version}
	if q.Quantity != nil && *q.Quantity != "" {
		d, err := decimal.NewFromString(*q.Quantity)
		if err != nil {
			return in, apperror.New("INVALID_NUMBER", "مقدار شمارش‌شده نامعتبر است: "+*q.Quantity, 400)
		}
		in.Quantity = &d
	}
	return in, nil
}

// SetLineCount PATCH /inventory/stock-counts/{id}/lines/{lineId}/count — شمارش یک ردیف
func (h *Handler) SetLineCount(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err1 := uuidParam(r, "id")
	lineID, err2 := uuidParam(r, "lineId")
	if err1 != nil || err2 != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var q countReq
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	q.LineID = lineID
	in, err := q.toInput()
	if err != nil {
		response.Error(w, err)
		return
	}
	lines, err := svc.SetCounts(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, []stockcount.CountInput{in})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, lines[0])
}

// SetCountsBatch POST /inventory/stock-counts/{id}/counts/batch — {"counts": [{line_id, counted_quantity, count_unit_id, version}]}
func (h *Handler) SetCountsBatch(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q struct {
		Counts []countReq `json:"counts"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	in := make([]stockcount.CountInput, 0, len(q.Counts))
	for _, c := range q.Counts {
		x, err := c.toInput()
		if err != nil {
			response.Error(w, err)
			return
		}
		in = append(in, x)
	}
	lines, err := svc.SetCounts(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, lines)
}

// SetLineBatches PUT /inventory/stock-counts/{id}/lines/{lineId}/batches
func (h *Handler) SetLineBatches(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err1 := uuidParam(r, "id")
	lineID, err2 := uuidParam(r, "lineId")
	if err1 != nil || err2 != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var q struct {
		Version int `json:"version"`
		Batches []struct {
			BatchNumber    string  `json:"batch_number"`
			Counted        string  `json:"counted_quantity"`
			ProductionDate *string `json:"production_date"`
			ExpirationDate *string `json:"expiration_date"`
		} `json:"batches"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	in := make([]stockcount.BatchCountInput, 0, len(q.Batches))
	for _, b := range q.Batches {
		c, err := decimal.NewFromString(b.Counted)
		if err != nil {
			response.Error(w, apperror.New("INVALID_NUMBER", "مقدار بچ «"+b.BatchNumber+"» نامعتبر است", 400))
			return
		}
		x := stockcount.BatchCountInput{BatchNumber: b.BatchNumber, Counted: c}
		for _, p := range []struct {
			s   *string
			dst **time.Time
		}{{b.ProductionDate, &x.ProductionDate}, {b.ExpirationDate, &x.ExpirationDate}} {
			if p.s != nil && *p.s != "" {
				t, err := time.Parse("2006-01-02", *p.s)
				if err != nil {
					response.Error(w, apperror.New("INVALID_DATE", "تاریخ نامعتبر: "+*p.s, 400))
					return
				}
				*p.dst = &t
			}
		}
		in = append(in, x)
	}
	l, err := svc.SetBatchCounts(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, lineID, q.Version, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, l)
}

// SetLineSerials PUT /inventory/stock-counts/{id}/lines/{lineId}/serials — {"version", "serials": [...]}
func (h *Handler) SetLineSerials(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err1 := uuidParam(r, "id")
	lineID, err2 := uuidParam(r, "lineId")
	if err1 != nil || err2 != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var q struct {
		Version int      `json:"version"`
		Serials []string `json:"serials"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	l, err := svc.SetSerialCounts(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, lineID, q.Version, q.Serials)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, l)
}

// LineTracking GET /inventory/stock-counts/{id}/lines/{lineId}/tracking — بچ‌ها و سریال‌ها
func (h *Handler) LineTracking(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err1 := uuidParam(r, "id")
	lineID, err2 := uuidParam(r, "lineId")
	if err1 != nil || err2 != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	b, s, err := svc.Tracking(r.Context(), contextkey.TenantID(r.Context()), id, lineID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"batches": b, "serials": s})
}

// LineByBarcode GET /inventory/stock-counts/{id}/barcode/{code} — ردیف و واحدِ بارکد
func (h *Handler) LineByBarcode(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	l, unit, err := svc.LineByBarcode(r.Context(), contextkey.TenantID(r.Context()), id, chi.URLParam(r, "code"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"line": l, "unit_id": unit})
}

// FinalizeStockCount POST /inventory/stock-counts/{id}/finalize — اتمی و idempotent
func (h *Handler) FinalizeStockCount(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	res, err := svc.Finalize(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

// CancelStockCount POST /inventory/stock-counts/{id}/cancel
func (h *Handler) CancelStockCount(w http.ResponseWriter, r *http.Request) {
	svc := h.sc(w)
	if svc == nil {
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := svc.Cancel(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	h.GetStockCount(w, r)
}
