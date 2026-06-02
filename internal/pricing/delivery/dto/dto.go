package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/pricing/domain"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Price List
// ════════════════════════════════════════════════════════════════

type PriceListResponse struct {
	ID                     uuid.UUID `json:"id"`
	Name                   string    `json:"name"`
	Code                   string    `json:"code"`
	Description            string    `json:"description"`
	DefaultPricingMethod   string    `json:"default_pricing_method"`
	CurrencyCode           string    `json:"currency_code"`
	FallbackToProductPrice bool      `json:"fallback_to_product_price"`
	IsActive               bool      `json:"is_active"`
	IsDefault              bool      `json:"is_default"`
	ValidFrom              string    `json:"valid_from"`
	ValidTo                string    `json:"valid_to"`
	ItemCount              int       `json:"item_count"`
	CreatedAt              time.Time `json:"created_at"`
}

func ToPriceListResponse(p *domain.PriceList) *PriceListResponse {
	r := &PriceListResponse{
		ID:                     p.ID,
		Name:                   p.Name,
		Code:                   p.Code,
		Description:            p.Description,
		DefaultPricingMethod:   string(p.DefaultPricingMethod),
		CurrencyCode:           p.CurrencyCode,
		FallbackToProductPrice: p.FallbackToProductPrice,
		IsActive:               p.IsActive,
		IsDefault:              p.IsDefault,
		ItemCount:              p.ItemCount,
		CreatedAt:              p.CreatedAt,
	}
	if p.ValidFrom != nil {
		r.ValidFrom = p.ValidFrom.Format("2006-01-02")
	}
	if p.ValidTo != nil {
		r.ValidTo = p.ValidTo.Format("2006-01-02")
	}
	return r
}

type CreatePriceListRequest struct {
	Name                   string `json:"name"`
	Code                   string `json:"code"`
	Description            string `json:"description"`
	DefaultPricingMethod   string `json:"default_pricing_method"`
	CurrencyCode           string `json:"currency_code"`
	FallbackToProductPrice bool   `json:"fallback_to_product_price"`
	IsActive               bool   `json:"is_active"`
	IsDefault              bool   `json:"is_default"`
	ValidFrom              string `json:"valid_from"`
	ValidTo                string `json:"valid_to"`
}

func (r *CreatePriceListRequest) ToDomain(tenantID, userID uuid.UUID) *domain.CreatePriceListInput {
	in := &domain.CreatePriceListInput{
		TenantID:               tenantID,
		Name:                   r.Name,
		Code:                   r.Code,
		Description:            r.Description,
		DefaultPricingMethod:   domain.PricingMethod(r.DefaultPricingMethod),
		CurrencyCode:           r.CurrencyCode,
		FallbackToProductPrice: r.FallbackToProductPrice,
		IsActive:               r.IsActive,
		IsDefault:              r.IsDefault,
		CreatedBy:              userID,
	}
	if r.ValidFrom != "" {
		if t, err := time.Parse("2006-01-02", r.ValidFrom); err == nil {
			in.ValidFrom = &t
		}
	}
	if r.ValidTo != "" {
		if t, err := time.Parse("2006-01-02", r.ValidTo); err == nil {
			in.ValidTo = &t
		}
	}
	return in
}

type UpdatePriceListRequest struct {
	Name                   string `json:"name"`
	Code                   string `json:"code"`
	Description            string `json:"description"`
	DefaultPricingMethod   string `json:"default_pricing_method"`
	FallbackToProductPrice bool   `json:"fallback_to_product_price"`
	IsActive               bool   `json:"is_active"`
	IsDefault              bool   `json:"is_default"`
	ValidFrom              string `json:"valid_from"`
	ValidTo                string `json:"valid_to"`
}

func (r *UpdatePriceListRequest) ToDomain() *domain.UpdatePriceListInput {
	in := &domain.UpdatePriceListInput{
		Name:                   r.Name,
		Code:                   r.Code,
		Description:            r.Description,
		DefaultPricingMethod:   domain.PricingMethod(r.DefaultPricingMethod),
		FallbackToProductPrice: r.FallbackToProductPrice,
		IsActive:               r.IsActive,
		IsDefault:              r.IsDefault,
	}
	if r.ValidFrom != "" {
		if t, err := time.Parse("2006-01-02", r.ValidFrom); err == nil {
			in.ValidFrom = &t
		}
	}
	if r.ValidTo != "" {
		if t, err := time.Parse("2006-01-02", r.ValidTo); err == nil {
			in.ValidTo = &t
		}
	}
	return in
}

// ── Price List Items ────────────────────────────────────────────

type PriceListItemResponse struct {
	ID                uuid.UUID `json:"id"`
	PriceListID       uuid.UUID `json:"price_list_id"`
	ProductID         uuid.UUID `json:"product_id"`
	ProductCode       string    `json:"product_code"`
	ProductName       string    `json:"product_name"`
	BasePrice         string    `json:"base_price"`
	PricingMethod     string    `json:"pricing_method"`
	AbsolutePrice     *string   `json:"absolute_price"`
	FormulaMultiplier *string   `json:"formula_multiplier"`
	FormulaOffset     *string   `json:"formula_offset"`
	MinQuantity       string    `json:"min_quantity"`
	Notes             string    `json:"notes"`
	CreatedAt         time.Time `json:"created_at"`
}

func ToItemResponse(it *domain.PriceListItem) *PriceListItemResponse {
	r := &PriceListItemResponse{
		ID:            it.ID,
		PriceListID:   it.PriceListID,
		ProductID:     it.ProductID,
		ProductCode:   it.ProductCode,
		ProductName:   it.ProductName,
		BasePrice:     it.BasePrice.String(),
		PricingMethod: string(it.PricingMethod),
		MinQuantity:   it.MinQuantity.String(),
		Notes:         it.Notes,
		CreatedAt:     it.CreatedAt,
	}
	if it.AbsolutePrice != nil {
		s := it.AbsolutePrice.String()
		r.AbsolutePrice = &s
	}
	if it.FormulaMultiplier != nil {
		s := it.FormulaMultiplier.String()
		r.FormulaMultiplier = &s
	}
	if it.FormulaOffset != nil {
		s := it.FormulaOffset.String()
		r.FormulaOffset = &s
	}
	return r
}

type UpsertItemRequest struct {
	ProductID         uuid.UUID `json:"product_id"`
	PricingMethod     string    `json:"pricing_method"`
	AbsolutePrice     *string   `json:"absolute_price"`
	FormulaMultiplier *string   `json:"formula_multiplier"`
	FormulaOffset     *string   `json:"formula_offset"`
	MinQuantity       string    `json:"min_quantity"`
	Notes             string    `json:"notes"`
}

func (r *UpsertItemRequest) ToDomain(tenantID, priceListID uuid.UUID) *domain.UpsertPriceListItemInput {
	in := &domain.UpsertPriceListItemInput{
		TenantID:      tenantID,
		PriceListID:   priceListID,
		ProductID:     r.ProductID,
		PricingMethod: domain.PricingMethod(r.PricingMethod),
		Notes:         r.Notes,
	}
	if r.AbsolutePrice != nil {
		if v, err := decimal.NewFromString(*r.AbsolutePrice); err == nil {
			in.AbsolutePrice = &v
		}
	}
	if r.FormulaMultiplier != nil {
		if v, err := decimal.NewFromString(*r.FormulaMultiplier); err == nil {
			in.FormulaMultiplier = &v
		}
	}
	if r.FormulaOffset != nil {
		if v, err := decimal.NewFromString(*r.FormulaOffset); err == nil {
			in.FormulaOffset = &v
		}
	}
	if r.MinQuantity != "" {
		if v, err := decimal.NewFromString(r.MinQuantity); err == nil {
			in.MinQuantity = v
		}
	}
	return in
}

type BulkUpsertItemsRequest struct {
	Items []UpsertItemRequest `json:"items"`
}

// ── Resolve ─────────────────────────────────────────────────────

type ResolvePriceRequest struct {
	PriceListID *uuid.UUID `json:"price_list_id"`
	ProductID   uuid.UUID  `json:"product_id"`
	BasePrice   string     `json:"base_price"` // قیمت پایه برای فرمول‌ها
	Quantity    string     `json:"quantity"`
}

type ResolvePriceResponse struct {
	BasePrice     string `json:"base_price"`
	ResolvedPrice string `json:"resolved_price"`
	PriceListUsed bool   `json:"price_list_used"`
	Method        string `json:"method"`
}

func ToResolvePriceResponse(r *domain.ResolvedPrice) *ResolvePriceResponse {
	return &ResolvePriceResponse{
		BasePrice:     r.BasePrice.String(),
		ResolvedPrice: r.ResolvedPrice.String(),
		PriceListUsed: r.PriceListUsed,
		Method:        string(r.Method),
	}
}

// ── Set Customer Price List ─────────────────────────────────────

type SetCustomerPriceListRequest struct {
	PriceListID *uuid.UUID `json:"price_list_id"`
}

// ════════════════════════════════════════════════════════════════
// Coupon
// ════════════════════════════════════════════════════════════════

type CouponResponse struct {
	ID                  uuid.UUID `json:"id"`
	Code                string    `json:"code"`
	Name                string    `json:"name"`
	Description         string    `json:"description"`
	DiscountType        string    `json:"discount_type"`
	DiscountValue       string    `json:"discount_value"`
	MinInvoiceAmount    string    `json:"min_invoice_amount"`
	MaxDiscountAmount   *string   `json:"max_discount_amount"`
	ValidFrom           string    `json:"valid_from"`
	ValidTo             string    `json:"valid_to"`
	MaxUsageTotal       *int      `json:"max_usage_total"`
	MaxUsagePerCustomer int       `json:"max_usage_per_customer"`
	CurrentUsageCount   int       `json:"current_usage_count"`
	IsActive            bool      `json:"is_active"`
	CreatedAt           time.Time `json:"created_at"`
}

func ToCouponResponse(c *domain.Coupon) *CouponResponse {
	r := &CouponResponse{
		ID:                  c.ID,
		Code:                c.Code,
		Name:                c.Name,
		Description:         c.Description,
		DiscountType:        string(c.DiscountType),
		DiscountValue:       c.DiscountValue.String(),
		MinInvoiceAmount:    c.MinInvoiceAmount.String(),
		ValidFrom:           c.ValidFrom.Format("2006-01-02"),
		ValidTo:             c.ValidTo.Format("2006-01-02"),
		MaxUsageTotal:       c.MaxUsageTotal,
		MaxUsagePerCustomer: c.MaxUsagePerCustomer,
		CurrentUsageCount:   c.CurrentUsageCount,
		IsActive:            c.IsActive,
		CreatedAt:           c.CreatedAt,
	}
	if c.MaxDiscountAmount != nil {
		s := c.MaxDiscountAmount.String()
		r.MaxDiscountAmount = &s
	}
	return r
}

type CreateCouponRequest struct {
	Code                string  `json:"code"`
	Name                string  `json:"name"`
	Description         string  `json:"description"`
	DiscountType        string  `json:"discount_type"`
	DiscountValue       string  `json:"discount_value"`
	MinInvoiceAmount    string  `json:"min_invoice_amount"`
	MaxDiscountAmount   *string `json:"max_discount_amount"`
	ValidFrom           string  `json:"valid_from"`
	ValidTo             string  `json:"valid_to"`
	MaxUsageTotal       *int    `json:"max_usage_total"`
	MaxUsagePerCustomer int     `json:"max_usage_per_customer"`
	IsActive            bool    `json:"is_active"`
}

func (r *CreateCouponRequest) ToDomain(tenantID, userID uuid.UUID) (*domain.CreateCouponInput, error) {
	value, err := decimal.NewFromString(r.DiscountValue)
	if err != nil {
		return nil, err
	}
	minAmount := decimal.Zero
	if r.MinInvoiceAmount != "" {
		if v, err := decimal.NewFromString(r.MinInvoiceAmount); err == nil {
			minAmount = v
		}
	}
	from, err := time.Parse("2006-01-02", r.ValidFrom)
	if err != nil {
		return nil, err
	}
	to, err := time.Parse("2006-01-02", r.ValidTo)
	if err != nil {
		return nil, err
	}

	in := &domain.CreateCouponInput{
		TenantID:            tenantID,
		Code:                r.Code,
		Name:                r.Name,
		Description:         r.Description,
		DiscountType:        domain.DiscountType(r.DiscountType),
		DiscountValue:       value,
		MinInvoiceAmount:    minAmount,
		ValidFrom:           from,
		ValidTo:             to,
		MaxUsageTotal:       r.MaxUsageTotal,
		MaxUsagePerCustomer: r.MaxUsagePerCustomer,
		IsActive:            r.IsActive,
		CreatedBy:           userID,
	}
	if r.MaxDiscountAmount != nil {
		if v, err := decimal.NewFromString(*r.MaxDiscountAmount); err == nil {
			in.MaxDiscountAmount = &v
		}
	}
	return in, nil
}

type UpdateCouponRequest struct {
	Name                string  `json:"name"`
	Description         string  `json:"description"`
	DiscountValue       string  `json:"discount_value"`
	MinInvoiceAmount    string  `json:"min_invoice_amount"`
	MaxDiscountAmount   *string `json:"max_discount_amount"`
	ValidFrom           string  `json:"valid_from"`
	ValidTo             string  `json:"valid_to"`
	MaxUsageTotal       *int    `json:"max_usage_total"`
	MaxUsagePerCustomer int     `json:"max_usage_per_customer"`
	IsActive            bool    `json:"is_active"`
}

func (r *UpdateCouponRequest) ToDomain() (*domain.UpdateCouponInput, error) {
	value, err := decimal.NewFromString(r.DiscountValue)
	if err != nil {
		return nil, err
	}
	minAmount := decimal.Zero
	if r.MinInvoiceAmount != "" {
		if v, err := decimal.NewFromString(r.MinInvoiceAmount); err == nil {
			minAmount = v
		}
	}
	from, err := time.Parse("2006-01-02", r.ValidFrom)
	if err != nil {
		return nil, err
	}
	to, err := time.Parse("2006-01-02", r.ValidTo)
	if err != nil {
		return nil, err
	}

	in := &domain.UpdateCouponInput{
		Name:                r.Name,
		Description:         r.Description,
		DiscountValue:       value,
		MinInvoiceAmount:    minAmount,
		ValidFrom:           from,
		ValidTo:             to,
		MaxUsageTotal:       r.MaxUsageTotal,
		MaxUsagePerCustomer: r.MaxUsagePerCustomer,
		IsActive:            r.IsActive,
	}
	if r.MaxDiscountAmount != nil {
		if v, err := decimal.NewFromString(*r.MaxDiscountAmount); err == nil {
			in.MaxDiscountAmount = &v
		}
	}
	return in, nil
}

// ── Validate Coupon ─────────────────────────────────────────────

type ValidateCouponRequest struct {
	Code          string     `json:"code"`
	CustomerID    *uuid.UUID `json:"customer_id"`
	InvoiceAmount string     `json:"invoice_amount"`
}

type ValidateCouponResponse struct {
	Valid              bool            `json:"valid"`
	Coupon             *CouponResponse `json:"coupon"`
	CalculatedDiscount string          `json:"calculated_discount"`
	ErrorCode          string          `json:"error_code"`
	ErrorMessage       string          `json:"error_message"`
}

func ToValidationResponse(r *domain.CouponValidationResult) *ValidateCouponResponse {
	resp := &ValidateCouponResponse{
		Valid:              r.Valid,
		CalculatedDiscount: r.CalculatedDiscount.String(),
		ErrorCode:          r.ErrorCode,
		ErrorMessage:       r.ErrorMessage,
	}
	if r.Coupon != nil {
		resp.Coupon = ToCouponResponse(r.Coupon)
	}
	return resp
}
