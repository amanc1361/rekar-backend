package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/delivery/dto"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ═══════════════════════════════════════════════════════════════════════
// API کاتالوگ کالا. شرکت همیشه از context (نه از درخواست).
// ═══════════════════════════════════════════════════════════════════════

func idParam(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

func tenantOf(r *http.Request) uuid.UUID { return contextkey.TenantID(r.Context()) }

// ── کالا ────────────────────────────────────────────────────────────────

// ListProducts GET /inventory/products — لیست سبک با صفحه‌بندی و فیلتر سرور
func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	q, err := listquery.Parse(r.URL.Query(), repository.CatalogListSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, total, err := h.catalog.ListProducts(r.Context(), tenantOf(r), q)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.ProductListResp, 0, len(rows))
	for _, x := range rows {
		out = append(out, dto.ToProductListResp(x))
	}
	response.OKWithMeta(w, out, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: total, TotalPages: q.TotalPages(total)})
}

func (h *Handler) saveRequest(r *http.Request) (*domain.SaveProductInput, error) {
	var req dto.SaveProductRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	return req.ToInput()
}

// CreateProduct POST /inventory/products
func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	in, err := h.saveRequest(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := h.catalog.CreateProduct(r.Context(), tenantOf(r), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	h.respondDetail(w, r, id, http.StatusCreated)
}

// GetProduct GET /inventory/products/{id} — جزئیات کامل برای فرم ویرایش
func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	h.respondDetail(w, r, id, http.StatusOK)
}

func (h *Handler) respondDetail(w http.ResponseWriter, r *http.Request, id uuid.UUID, status int) {
	d, err := h.catalog.GetProduct(r.Context(), tenantOf(r), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if status == http.StatusCreated {
		response.Created(w, dto.ToProductDetailResp(d))
		return
	}
	response.OK(w, dto.ToProductDetailResp(d))
}

// UpdateProduct PUT /inventory/products/{id} — همان ساختار تعریف
func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	in, err := h.saveRequest(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.catalog.UpdateProduct(r.Context(), tenantOf(r), id, in); err != nil {
		response.Error(w, err)
		return
	}
	h.respondDetail(w, r, id, http.StatusOK)
}

// DeleteProduct DELETE /inventory/products/{id} — فقط کالای بدون گردش
func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.catalog.DeleteProduct(r.Context(), tenantOf(r), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// GenerateVariants POST /inventory/products/variants/generate — ترکیب‌ها به
// ترتیب قطعی، با حفظ گونه‌های موجود (بدون ذخیره)
func (h *Handler) GenerateVariants(w http.ResponseWriter, r *http.Request) {
	var req dto.GenerateVariantsReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	sel := make([]catalog.AttributeSelection, 0, len(req.Attributes))
	for _, a := range req.Attributes {
		sel = append(sel, catalog.AttributeSelection{AttributeID: a.AttributeID, ValueIDs: a.ValueIDs})
	}
	existing := make([]domain.VariantInput, 0, len(req.Existing))
	byKey := map[string]dto.VariantReq{}
	for _, v := range req.Existing {
		vi := domain.VariantInput{ID: v.ID, SKU: v.SKU, IsActive: v.IsActive}
		for _, vv := range v.Values {
			vi.Values = append(vi.Values, domain.VariantValue{AttributeID: vv.AttributeID, ValueID: vv.ValueID})
		}
		existing = append(existing, vi)
		byKey[domain.CombinationKey(vi.Values)] = v
	}
	out := []dto.VariantReq{}
	for _, v := range catalog.GenerateCombinations(sel, existing) {
		if e, ok := byKey[domain.CombinationKey(v.Values)]; ok {
			out = append(out, e) // گونه‌ی موجود با همه‌ی اطلاعاتش
			continue
		}
		vr := dto.VariantReq{IsActive: true, Values: []dto.VariantValueReq{}, Barcodes: []dto.BarcodeReq{}, Prices: []dto.PriceReq{}}
		for _, vv := range v.Values {
			vr.Values = append(vr.Values, dto.VariantValueReq{AttributeID: vv.AttributeID, ValueID: vv.ValueID})
		}
		out = append(out, vr)
	}
	response.OK(w, out)
}

// SearchVariants GET /inventory/variants/search?q=&limit= — برای انتخابگرها
func (h *Handler) SearchVariants(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := h.catalog.Repo().SearchVariants(r.Context(), tenantOf(r), r.URL.Query().Get("q"), limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.VariantInfoResp, 0, len(list))
	for _, v := range list {
		out = append(out, dto.ToVariantInfoResp(v))
	}
	response.OK(w, out)
}

// GetVariant GET /inventory/variants/{id}
func (h *Handler) GetVariant(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.variants.GetVariant(r.Context(), tenantOf(r), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToVariantInfoResp(v))
}

// FindBarcode GET /inventory/barcodes/{barcode} — گونه و واحد
func (h *Handler) FindBarcode(w http.ResponseWriter, r *http.Request) {
	vid, pu, err := h.catalog.Repo().FindByBarcode(r.Context(), tenantOf(r), chi.URLParam(r, "barcode"))
	if err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.variants.GetVariant(r.Context(), tenantOf(r), vid)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"variant": dto.ToVariantInfoResp(v), "product_unit_id": pu})
}

// ResolvePrice GET /inventory/prices/resolve?variant_id=&price_list_id=&unit_id=&date=
func (h *Handler) ResolvePrice(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	vid, err := uuid.Parse(q.Get("variant_id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	req := catalog.PriceRequest{VariantID: vid}
	if v := q.Get("price_list_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		req.PriceListID = &id
	}
	if v := q.Get("unit_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		req.UnitID = &id
	}
	if v := q.Get("date"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "تاریخ نامعتبر است", 400))
			return
		}
		req.At = t
	}
	p, err := h.catalog.ResolvePrice(r.Context(), tenantOf(r), req)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"price": p.Price.String(), "price_list_id": p.PriceListID, "derived": p.Derived, "from_base_unit": p.FromBase})
}

// ── فهرست‌های پایه ──────────────────────────────────────────────────────

func (h *Handler) ListUnits(w http.ResponseWriter, r *http.Request) {
	list, err := h.catalog.Repo().ListUnits(r.Context(), tenantOf(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

func (h *Handler) CreateUnit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`
		Group string `json:"group"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	u, err := h.catalog.Repo().CreateUnit(r.Context(), tenantOf(r), req.Name, domain.UnitGroup(req.Group))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, u)
}

func (h *Handler) ListTaxProfiles(w http.ResponseWriter, r *http.Request) {
	list, err := h.catalog.Repo().ListTaxProfiles(r.Context(), tenantOf(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.TaxProfileResp, 0, len(list))
	for _, t := range list {
		out = append(out, dto.ToTaxProfileResp(t))
	}
	response.OK(w, out)
}

func (h *Handler) SaveTaxProfile(w http.ResponseWriter, r *http.Request) {
	id := uuid.Nil
	if chi.URLParam(r, "id") != "" {
		var err error
		if id, err = idParam(r, "id"); err != nil {
			response.Error(w, err)
			return
		}
	}
	var req dto.TaxProfileReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	t, err := req.ToDomain(id)
	if err != nil {
		response.Error(w, err)
		return
	}
	saved, err := h.catalog.Repo().SaveTaxProfile(r.Context(), tenantOf(r), t)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTaxProfileResp(saved))
}

func (h *Handler) ListAttributes(w http.ResponseWriter, r *http.Request) {
	list, err := h.catalog.Repo().ListAttributes(r.Context(), tenantOf(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.AttributeResp, 0, len(list))
	for _, a := range list {
		out = append(out, dto.ToAttributeResp(a))
	}
	response.OK(w, out)
}

func (h *Handler) SaveAttribute(w http.ResponseWriter, r *http.Request) {
	id := uuid.Nil
	if chi.URLParam(r, "id") != "" {
		var err error
		if id, err = idParam(r, "id"); err != nil {
			response.Error(w, err)
			return
		}
	}
	var req dto.AttributeReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	saved, err := h.catalog.Repo().SaveAttribute(r.Context(), tenantOf(r), req.ToDomain(id))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAttributeResp(saved))
}

func (h *Handler) ListPriceLists(w http.ResponseWriter, r *http.Request) {
	list, err := h.catalog.Repo().ListPriceLists(r.Context(), tenantOf(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.PriceListResp, 0, len(list))
	for _, p := range list {
		out = append(out, dto.ToPriceListResp(p))
	}
	response.OK(w, out)
}

func (h *Handler) SavePriceList(w http.ResponseWriter, r *http.Request) {
	id := uuid.Nil
	if chi.URLParam(r, "id") != "" {
		var err error
		if id, err = idParam(r, "id"); err != nil {
			response.Error(w, err)
			return
		}
	}
	var req dto.PriceListReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	p, err := req.ToDomain(id)
	if err != nil {
		response.Error(w, err)
		return
	}
	saved, err := h.catalog.Repo().SavePriceList(r.Context(), tenantOf(r), p)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPriceListResp(saved))
}

// ── ردیابی ──────────────────────────────────────────────────────────────

// CreateBatch POST /inventory/batches
func (h *Handler) CreateBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VariantID      uuid.UUID `json:"variant_id"`
		BatchNumber    string    `json:"batch_number"`
		ProductionDate *string   `json:"production_date"`
		ExpirationDate *string   `json:"expiration_date"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	b := &domain.InventoryBatch{VariantID: req.VariantID, BatchNumber: req.BatchNumber}
	for _, x := range []struct {
		in  *string
		out **time.Time
	}{{req.ProductionDate, &b.ProductionDate}, {req.ExpirationDate, &b.ExpirationDate}} {
		if x.in != nil && *x.in != "" {
			t, err := time.Parse("2006-01-02", *x.in)
			if err != nil {
				response.Error(w, apperror.New("INVALID_DATE", "تاریخ نامعتبر است", 400))
				return
			}
			*x.out = &t
		}
	}
	saved, err := h.catalog.Repo().CreateBatch(r.Context(), tenantOf(r), b)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, map[string]any{"id": saved.ID})
}

// RegisterSerials POST /inventory/serials
func (h *Handler) RegisterSerials(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VariantID uuid.UUID `json:"variant_id"`
		Serials   []string  `json:"serials"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.catalog.Repo().RegisterSerials(r.Context(), tenantOf(r), req.VariantID, req.Serials); err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, map[string]int{"registered": len(req.Serials)})
}

// NextProductCode GET /inventory/products/next-code — کد پیشنهادی کالای تازه
func (h *Handler) NextProductCode(w http.ResponseWriter, r *http.Request) {
	code, err := h.catalog.Repo().NextProductCode(r.Context(), tenantOf(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"code": code})
}
