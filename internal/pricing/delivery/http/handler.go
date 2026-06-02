package http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/pricing/delivery/dto"
	"github.com/saas-accounting/backend/internal/pricing/domain"
	"github.com/saas-accounting/backend/internal/pricing/usecase/coupon"
	"github.com/saas-accounting/backend/internal/pricing/usecase/pricelist"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

type Handler struct {
	priceListUC *pricelist.UseCase
	couponUC    *coupon.UseCase
}

func NewHandler(p *pricelist.UseCase, c *coupon.UseCase) *Handler {
	return &Handler{priceListUC: p, couponUC: c}
}

// ── Helpers ─────────────────────────────────────────────────────

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.New("INVALID_JSON", "JSON نامعتبر: "+err.Error(), 400)
	}
	return nil
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	s := chi.URLParam(r, name)
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_ID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

// ════════════════════════════════════════════════════════════════
// Price Lists
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListPriceLists(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	filters := domain.PriceListFilters{
		OnlyActive: r.URL.Query().Get("only_active") == "true",
		Search:     r.URL.Query().Get("search"),
	}
	items, err := h.priceListUC.List(r.Context(), tenantID, filters)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.PriceListResponse, len(items))
	for i, it := range items {
		out[i] = dto.ToPriceListResponse(it)
	}
	response.OK(w, out)
}

func (h *Handler) GetPriceList(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	pl, err := h.priceListUC.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPriceListResponse(pl))
}

func (h *Handler) CreatePriceList(w http.ResponseWriter, r *http.Request) {
	var req dto.CreatePriceListRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	pl, err := h.priceListUC.Create(r.Context(), req.ToDomain(tenantID, userID))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPriceListResponse(pl))
}

func (h *Handler) UpdatePriceList(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdatePriceListRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	pl, err := h.priceListUC.Update(r.Context(), tenantID, id, req.ToDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPriceListResponse(pl))
}

func (h *Handler) DeletePriceList(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.priceListUC.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ── Price List Items ────────────────────────────────────────────

func (h *Handler) ListItems(w http.ResponseWriter, r *http.Request) {
	priceListID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	items, err := h.priceListUC.ListItems(r.Context(), tenantID, priceListID, r.URL.Query().Get("search"))
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.PriceListItemResponse, len(items))
	for i, it := range items {
		out[i] = dto.ToItemResponse(it)
	}
	response.OK(w, out)
}

func (h *Handler) UpsertItem(w http.ResponseWriter, r *http.Request) {
	priceListID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpsertItemRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	item, err := h.priceListUC.UpsertItem(r.Context(), req.ToDomain(tenantID, priceListID))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToItemResponse(item))
}

func (h *Handler) DeleteItem(w http.ResponseWriter, r *http.Request) {
	itemID, err := uuidParam(r, "itemId")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.priceListUC.DeleteItem(r.Context(), tenantID, itemID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

func (h *Handler) BulkUpsertItems(w http.ResponseWriter, r *http.Request) {
	priceListID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.BulkUpsertItemsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	inputs := make([]*domain.UpsertPriceListItemInput, len(req.Items))
	for i, it := range req.Items {
		inputs[i] = it.ToDomain(tenantID, priceListID)
	}
	count, err := h.priceListUC.BulkUpsert(r.Context(), inputs)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"upserted": count})
}

// ── Resolve Price ───────────────────────────────────────────────

func (h *Handler) ResolvePrice(w http.ResponseWriter, r *http.Request) {
	var req dto.ResolvePriceRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	quantity := decimal.NewFromInt(1)
	if req.Quantity != "" {
		if v, err := decimal.NewFromString(req.Quantity); err == nil {
			quantity = v
		}
	}
	basePrice := decimal.Zero
	if req.BasePrice != "" {
		if v, err := decimal.NewFromString(req.BasePrice); err == nil {
			basePrice = v
		}
	}
	plID := uuid.Nil
	if req.PriceListID != nil {
		plID = *req.PriceListID
	}
	res, err := h.priceListUC.ResolvePrice(r.Context(), tenantID, plID, req.ProductID, basePrice, quantity)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToResolvePriceResponse(res))
}

// ── Set Customer Price List ─────────────────────────────────────

func (h *Handler) SetCustomerPriceList(w http.ResponseWriter, r *http.Request) {
	customerID, err := uuidParam(r, "customerId")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.SetCustomerPriceListRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.priceListUC.SetCustomerPriceList(r.Context(), tenantID, customerID, req.PriceListID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"updated": true})
}

// ════════════════════════════════════════════════════════════════
// Coupons
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListCoupons(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	filters := domain.CouponFilters{
		OnlyActive: r.URL.Query().Get("only_active") == "true",
		OnlyValid:  r.URL.Query().Get("only_valid") == "true",
		Search:     r.URL.Query().Get("search"),
	}
	items, err := h.couponUC.List(r.Context(), tenantID, filters)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.CouponResponse, len(items))
	for i, c := range items {
		out[i] = dto.ToCouponResponse(c)
	}
	response.OK(w, out)
}

func (h *Handler) GetCoupon(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	c, err := h.couponUC.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCouponResponse(c))
}

func (h *Handler) CreateCoupon(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateCouponRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	in, err := req.ToDomain(tenantID, userID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده نامعتبر: "+err.Error(), 400))
		return
	}
	c, err := h.couponUC.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCouponResponse(c))
}

func (h *Handler) UpdateCoupon(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateCouponRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	in, err := req.ToDomain()
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده نامعتبر: "+err.Error(), 400))
		return
	}
	c, err := h.couponUC.Update(r.Context(), tenantID, id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCouponResponse(c))
}

func (h *Handler) DeleteCoupon(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.couponUC.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

func (h *Handler) ValidateCoupon(w http.ResponseWriter, r *http.Request) {
	var req dto.ValidateCouponRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	amt, err := decimal.NewFromString(req.InvoiceAmount)
	if err != nil {
		response.Error(w, apperror.New("INVALID_AMOUNT", "مبلغ نامعتبر", 400))
		return
	}
	customerID := uuid.Nil
	if req.CustomerID != nil {
		customerID = *req.CustomerID
	}
	res, err := h.couponUC.Validate(r.Context(), tenantID, req.Code, customerID, amt)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToValidationResponse(res))
}
