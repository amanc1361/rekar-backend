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
	opts, err := h.catalog.ListOptions(r.Context(), tenantID, id)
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
	if err := h.catalog.ReplaceOptions(r.Context(), tenantID, id, in); err != nil {
		response.Error(w, err)
		return
	}
	h.ListProductOptions(w, r)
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
	bd, err := h.catalog.Quote(r.Context(), tenantID, id, sel)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPriceQuoteResponse(bd))
}

// ── واریانت ─────────────────────────────────────────────────────

