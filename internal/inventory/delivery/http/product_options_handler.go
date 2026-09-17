package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/delivery/dto"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

func parseDecPtr(s *string) *decimal.Decimal {
	if s == nil || *s == "" {
		return nil
	}
	d, err := decimal.NewFromString(*s)
	if err != nil {
		return nil
	}
	return &d
}

func parseDec(s string) decimal.Decimal {
	if s == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

// GET /inventory/products/{id}/options
func (h *Handler) ListProductOptions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	opts, err := h.products.ListOptions(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.ProductOptionResponse, 0, len(opts))
	for _, o := range opts {
		out = append(out, dto.ToProductOptionResponse(o))
	}
	response.OK(w, out)
}

// PUT /inventory/products/{id}/options — جایگزینی کامل گزینه‌ها
func (h *Handler) ReplaceProductOptions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.ReplaceProductOptionsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	in := make([]domain.ProductOptionInput, 0, len(req.Options))
	for i, o := range req.Options {
		vals := make([]domain.ProductOptionValueInput, 0, len(o.Values))
		for j, v := range o.Values {
			vals = append(vals, domain.ProductOptionValueInput{
				Value: v.Value, PriceDelta: parseDec(v.PriceDelta),
				DeltaMode: domain.PriceDeltaMode(v.DeltaMode), SortOrder: j,
			})
		}
		in = append(in, domain.ProductOptionInput{
			Key: o.Key, Label: o.Label, Kind: domain.OptionKind(o.Kind), Role: domain.OptionRole(o.Role),
			IsRequired: o.IsRequired, SortOrder: i,
			MinValue: parseDecPtr(o.MinValue), MaxValue: parseDecPtr(o.MaxValue),
			StepValue: parseDecPtr(o.StepValue), DefaultValue: parseDecPtr(o.DefaultValue),
			UnitLabel: o.UnitLabel, AddonPrice: parseDec(o.AddonPrice),
			AddonPriceMode: domain.PriceDeltaMode(o.AddonPriceMode), Values: vals,
		})
	}
	if err := h.products.ReplaceOptions(r.Context(), tenantID, id, in); err != nil {
		response.Error(w, err)
		return
	}
	h.ListProductOptions(w, r)
}

// PUT /inventory/products/{id}/pricing — روش قیمت‌گذاری + قیمت پایه
func (h *Handler) UpdateProductPricing(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.UpdateProductPricingRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.products.UpdatePricing(r.Context(), tenantID, id, domain.PricingMode(req.PricingMode), parseDec(req.BasePrice), req.PricingUnitLabel); err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.products.GetByID(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToProductResponse(p))
}

// POST /inventory/products/{id}/price-quote — محاسبه‌ی قیمت با گزینه‌های انتخابی
func (h *Handler) PriceQuote(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.PriceQuoteRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	sel := make([]domain.OptionSelection, 0, len(req.Selections))
	for _, s := range req.Selections {
		sel = append(sel, domain.OptionSelection{Key: s.Key, Value: s.Value, Num: parseDec(s.Num)})
	}
	bd, err := h.products.Quote(r.Context(), tenantID, id, sel)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPriceQuoteResponse(bd))
}


// ── واریانت ─────────────────────────────────────────────────────

// GET /inventory/products/{id}/variants
func (h *Handler) ListVariants(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	vs, err := h.products.ListVariants(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ProductResponse, 0, len(vs))
	for _, v := range vs {
		out = append(out, dto.ToProductResponse(v))
	}
	response.OK(w, out)
}

// POST /inventory/products/{id}/variants/generate — ساخت همه‌ی ترکیب‌ها از گزینه‌های انتخابی
func (h *Handler) GenerateVariants(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.GenerateVariantsRequest
	_ = decode(r, &req) // بدنه اختیاری
	vs, err := h.products.GenerateVariants(r.Context(), tenantID, id, req.OptionKeys)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ProductResponse, 0, len(vs))
	for _, v := range vs {
		out = append(out, dto.ToProductResponse(v))
	}
	response.OK(w, out)
}

// PATCH /inventory/products/variants/{id} — بارکد/فعال‌بودن یک واریانت
func (h *Handler) UpdateVariant(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.UpdateVariantRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.products.UpdateVariant(r.Context(), tenantID, id, req.Barcode, req.IsActive); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ok": true})
}


// PUT /inventory/products/{id}/production-mode
// «ساخت بر اساس سفارش»: با تأیید فاکتور، سفارش تولید خودکار ساخته شود.
func (h *Handler) UpdateProductionMode(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req struct {
		ProductionMode    string `json:"production_mode"     validate:"required,oneof=none on_order manual"`
		MTOQuantitySource string `json:"mto_quantity_source" validate:"omitempty,oneof=quantity base_units"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.products.UpdateProductionMode(r.Context(), tenantID, id,
		domain.ProductionMode(req.ProductionMode), domain.MTOQuantitySource(req.MTOQuantitySource)); err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.products.GetByID(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToProductResponse(p))
}
