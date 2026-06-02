package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Price List
// ════════════════════════════════════════════════════════════════

type PricingMethod string

const (
	MethodAbsolute PricingMethod = "absolute"
	MethodFormula  PricingMethod = "formula"
)

type PriceList struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	Name                   string
	Code                   string
	Description            string
	DefaultPricingMethod   PricingMethod
	CurrencyCode           string
	FallbackToProductPrice bool
	IsActive               bool
	IsDefault              bool
	ValidFrom              *time.Time
	ValidTo                *time.Time
	CreatedAt              time.Time
	CreatedBy              *uuid.UUID
	UpdatedAt              time.Time

	// computed
	ItemCount int
}

type CreatePriceListInput struct {
	TenantID               uuid.UUID
	Name                   string
	Code                   string
	Description            string
	DefaultPricingMethod   PricingMethod
	CurrencyCode           string
	FallbackToProductPrice bool
	IsActive               bool
	IsDefault              bool
	ValidFrom              *time.Time
	ValidTo                *time.Time
	CreatedBy              uuid.UUID
}

type UpdatePriceListInput struct {
	Name                   string
	Code                   string
	Description            string
	DefaultPricingMethod   PricingMethod
	FallbackToProductPrice bool
	IsActive               bool
	IsDefault              bool
	ValidFrom              *time.Time
	ValidTo                *time.Time
}

// ── Price List Items ────────────────────────────────────────────

type PriceListItem struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	PriceListID       uuid.UUID
	ProductID         uuid.UUID
	PricingMethod     PricingMethod
	AbsolutePrice     *decimal.Decimal
	FormulaMultiplier *decimal.Decimal
	FormulaOffset     *decimal.Decimal
	MinQuantity       decimal.Decimal
	Notes             string
	CreatedAt         time.Time

	// computed
	ProductCode string
	ProductName string
	BasePrice   decimal.Decimal // قیمت پایه محصول برای reference
}

type UpsertPriceListItemInput struct {
	TenantID          uuid.UUID
	PriceListID       uuid.UUID
	ProductID         uuid.UUID
	PricingMethod     PricingMethod
	AbsolutePrice     *decimal.Decimal
	FormulaMultiplier *decimal.Decimal
	FormulaOffset     *decimal.Decimal
	MinQuantity       decimal.Decimal
	Notes             string
}

// ResolvedPrice — نتیجه‌ی محاسبه قیمت
type ResolvedPrice struct {
	BasePrice     decimal.Decimal // قیمت پایه محصول
	ResolvedPrice decimal.Decimal // قیمت نهایی پس از price list
	PriceListUsed bool            // آیا از price list محاسبه شد یا fallback
	Method        PricingMethod
}

// ════════════════════════════════════════════════════════════════
// Discount Coupon
// ════════════════════════════════════════════════════════════════

type DiscountType string

const (
	DiscountPercentage DiscountType = "percentage"
	DiscountFixed      DiscountType = "fixed"
)

type Coupon struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	Code                string
	Name                string
	Description         string
	DiscountType        DiscountType
	DiscountValue       decimal.Decimal
	MinInvoiceAmount    decimal.Decimal
	MaxDiscountAmount   *decimal.Decimal
	ValidFrom           time.Time
	ValidTo             time.Time
	MaxUsageTotal       *int
	MaxUsagePerCustomer int
	CurrentUsageCount   int
	IsActive            bool
	CreatedAt           time.Time
	CreatedBy           *uuid.UUID
	UpdatedAt           time.Time
}

type CreateCouponInput struct {
	TenantID            uuid.UUID
	Code                string
	Name                string
	Description         string
	DiscountType        DiscountType
	DiscountValue       decimal.Decimal
	MinInvoiceAmount    decimal.Decimal
	MaxDiscountAmount   *decimal.Decimal
	ValidFrom           time.Time
	ValidTo             time.Time
	MaxUsageTotal       *int
	MaxUsagePerCustomer int
	IsActive            bool
	CreatedBy           uuid.UUID
}

type UpdateCouponInput struct {
	Name                string
	Description         string
	DiscountValue       decimal.Decimal
	MinInvoiceAmount    decimal.Decimal
	MaxDiscountAmount   *decimal.Decimal
	ValidFrom           time.Time
	ValidTo             time.Time
	MaxUsageTotal       *int
	MaxUsagePerCustomer int
	IsActive            bool
}

// ValidationResult — نتیجه چک کوپن قبل از استفاده
type CouponValidationResult struct {
	Valid              bool
	Coupon             *Coupon
	CalculatedDiscount decimal.Decimal
	ErrorCode          string
	ErrorMessage       string
}

// ════════════════════════════════════════════════════════════════
// Filters
// ════════════════════════════════════════════════════════════════

type PriceListFilters struct {
	OnlyActive bool
	Search     string
}

type CouponFilters struct {
	OnlyActive bool
	OnlyValid  bool // valid_from <= today <= valid_to
	Search     string
}

// ════════════════════════════════════════════════════════════════
// Repository
// ════════════════════════════════════════════════════════════════

type Repository interface {
	// Price Lists
	CreatePriceList(ctx context.Context, in *CreatePriceListInput) (*PriceList, error)
	GetPriceList(ctx context.Context, tenantID, id uuid.UUID) (*PriceList, error)
	UpdatePriceList(ctx context.Context, tenantID, id uuid.UUID, in *UpdatePriceListInput) (*PriceList, error)
	DeletePriceList(ctx context.Context, tenantID, id uuid.UUID) error
	ListPriceLists(ctx context.Context, tenantID uuid.UUID, filters PriceListFilters) ([]*PriceList, error)
	GetDefaultPriceList(ctx context.Context, tenantID uuid.UUID) (*PriceList, error)
	UnsetOtherDefaults(ctx context.Context, tenantID, exceptID uuid.UUID) error

	// Price List Items
	UpsertItem(ctx context.Context, in *UpsertPriceListItemInput) (*PriceListItem, error)
	DeleteItem(ctx context.Context, tenantID, id uuid.UUID) error
	ListItems(ctx context.Context, tenantID, priceListID uuid.UUID, search string) ([]*PriceListItem, error)
	BulkUpsertItems(ctx context.Context, items []*UpsertPriceListItemInput) (int, error)

	// Resolve Price — caller قیمت پایه را پاس می‌دهد چون products جدول قیمت ندارد
	ResolvePrice(ctx context.Context, tenantID, priceListID, productID uuid.UUID,
		basePrice, quantity decimal.Decimal) (*ResolvedPrice, error)

	// Coupons
	CreateCoupon(ctx context.Context, in *CreateCouponInput) (*Coupon, error)
	GetCoupon(ctx context.Context, tenantID, id uuid.UUID) (*Coupon, error)
	GetCouponByCode(ctx context.Context, tenantID uuid.UUID, code string) (*Coupon, error)
	UpdateCoupon(ctx context.Context, tenantID, id uuid.UUID, in *UpdateCouponInput) (*Coupon, error)
	DeleteCoupon(ctx context.Context, tenantID, id uuid.UUID) error
	ListCoupons(ctx context.Context, tenantID uuid.UUID, filters CouponFilters) ([]*Coupon, error)
	IncrementCouponUsage(ctx context.Context, tenantID, couponID uuid.UUID) error
	CountCouponUsageByCustomer(ctx context.Context, tenantID, couponID, customerID uuid.UUID) (int, error)
	RecordCouponUsage(ctx context.Context, tenantID, couponID, salesDocID, customerID uuid.UUID,
		discountApplied decimal.Decimal) error
	RemoveCouponUsage(ctx context.Context, tenantID, salesDocID uuid.UUID) error

	// Customer
	SetCustomerPriceList(ctx context.Context, tenantID, customerID uuid.UUID, priceListID *uuid.UUID) error
	GetCustomerPriceListID(ctx context.Context, tenantID, customerID uuid.UUID) (*uuid.UUID, error)
}
