package dto

import "github.com/google/uuid"

// ── Product DTOs ────────────────────────────────────────────────

type CreateProductRequest struct {
	CategoryID         *uuid.UUID `json:"category_id"`
	Code               string     `json:"code"             validate:"omitempty,max=50"` // خالی = خودکار
	Name               string     `json:"name"             validate:"required,min=1,max=200"`
	Description        string     `json:"description"`
	ProductType        string     `json:"product_type"     validate:"omitempty,oneof=goods service raw_material semi_finished finished_goods"`
	BaseUnit           string     `json:"base_unit"`
	TrackStock         bool       `json:"track_stock"`
	TrackingMode       string     `json:"tracking_mode"    validate:"omitempty,oneof=none batch serial"`
	MaxStockLevel      *string    `json:"max_stock_level"`
	ReorderPoint       *string    `json:"reorder_point"`
	Barcode            string     `json:"barcode"`
	ImageURL           string     `json:"image_url"`
	TaxRate            string     `json:"tax_rate"`
	InventoryAccountID *uuid.UUID `json:"inventory_account_id"`
	CogsAccountID      *uuid.UUID `json:"cogs_account_id"`
	RevenueAccountID   *uuid.UUID `json:"revenue_account_id"`
}

type UpdateProductRequest struct {
	CategoryID         *uuid.UUID `json:"category_id"`
	Code               string     `json:"code"             validate:"omitempty,max=50"` // خالی = بدون تغییر
	Name               string     `json:"name"             validate:"required,min=1,max=200"`
	Description        string     `json:"description"`
	BaseUnit           string     `json:"base_unit"`
	TrackStock         bool       `json:"track_stock"`
	TrackingMode       string     `json:"tracking_mode"    validate:"omitempty,oneof=none batch serial"`
	MaxStockLevel      *string    `json:"max_stock_level"`
	ReorderPoint       *string    `json:"reorder_point"`
	Barcode            string     `json:"barcode"`
	ImageURL           string     `json:"image_url"`
	TaxRate            string     `json:"tax_rate"`
	IsActive           bool       `json:"is_active"`
	InventoryAccountID *uuid.UUID `json:"inventory_account_id"`
	CogsAccountID      *uuid.UUID `json:"cogs_account_id"`
	RevenueAccountID   *uuid.UUID `json:"revenue_account_id"`
}

// ── Category DTOs ───────────────────────────────────────────────

type CreateCategoryRequest struct {
	ParentID    *uuid.UUID `json:"parent_id"`
	Code        string     `json:"code"        validate:"omitempty,max=20"`
	Name        string     `json:"name"        validate:"required,min=1,max=100"`
	Description string     `json:"description"`
}

type UpdateCategoryRequest struct {
	Code        string `json:"code"        validate:"omitempty,max=20"`
	Name        string `json:"name"        validate:"required,min=1,max=100"`
	Description string `json:"description"`
}

// ── Warehouse DTOs ──────────────────────────────────────────────

type CreateWarehouseRequest struct {
	Code        string `json:"code"        validate:"omitempty,max=50"` // خالی = خودکار
	Name        string `json:"name"        validate:"required,min=1,max=200"`
	Description string `json:"description"`
	Address     string `json:"address"`
	KeeperName  string `json:"keeper_name" validate:"omitempty,max=200"`
	Phone       string `json:"phone"       validate:"omitempty,max=30"`
	IsDefault   bool   `json:"is_default"`
}

type UpdateWarehouseRequest struct {
	Code        string `json:"code"        validate:"required,min=1,max=50"`
	Name        string `json:"name"        validate:"required,min=1,max=200"`
	Description string `json:"description"`
	Address     string `json:"address"`
	KeeperName  string `json:"keeper_name" validate:"omitempty,max=200"`
	Phone       string `json:"phone"       validate:"omitempty,max=30"`
	IsActive    bool   `json:"is_active"`
}

// ── Document DTOs ───────────────────────────────────────────────

type DocumentLineRequest struct {
	ProductID   string `json:"product_id"   validate:"required,uuid"`
	Quantity    string `json:"quantity"     validate:"required"`
	UnitCost    string `json:"unit_cost"`
	Description string `json:"description"`
}

type CreateDocumentRequest struct {
	FiscalYearID           string                `json:"fiscal_year_id"           validate:"required,uuid"`
	DocumentType           string                `json:"document_type"            validate:"required,oneof=receipt issue transfer adjustment_in adjustment_out return_in return_out opening"`
	DocumentDate           string                `json:"document_date"            validate:"required"`
	SourceWarehouseID      *string               `json:"source_warehouse_id"`
	DestinationWarehouseID *string               `json:"destination_warehouse_id"`
	Reference              string                `json:"reference"`
	CounterpartyID         *string               `json:"counterparty_id"`
	Description            string                `json:"description"`
	Lines                  []DocumentLineRequest `json:"lines"                    validate:"required,min=1,dive"`
}

type VoidDocumentRequest struct {
	Reason string `json:"reason" validate:"omitempty,max=500"`
}

// ── Settings ────────────────────────────────────────────────────

type UpdateSettingsRequest struct {
	DefaultInventoryAccountID       string `json:"default_inventory_account_id"        validate:"omitempty,uuid4"`
	DefaultCOGSAccountID            string `json:"default_cogs_account_id"             validate:"omitempty,uuid4"`
	DefaultRevenueAccountID         string `json:"default_revenue_account_id"          validate:"omitempty,uuid4"`
	DefaultPurchasePayableAccountID string `json:"default_purchase_payable_account_id" validate:"omitempty,uuid4"`
	DefaultSalesReceivableAccountID string `json:"default_sales_receivable_account_id" validate:"omitempty,uuid4"`
	DefaultCashAccountID            string `json:"default_cash_account_id"             validate:"omitempty,uuid4"`
	DefaultInventoryGainAccountID   string `json:"default_inventory_gain_account_id"   validate:"omitempty,uuid4"`
	DefaultInventoryLossAccountID   string `json:"default_inventory_loss_account_id"   validate:"omitempty,uuid4"`
	AutoPostJournal                 bool   `json:"auto_post_journal"`
	RequireCounterparty             bool   `json:"require_counterparty"`
	AllowNegativeStock              bool   `json:"allow_negative_stock"`
}

// ── Product Units (واحدهای فرعی) ────────────────────────────────

type ProductUnitItem struct {
	UnitName         string `json:"unit_name" validate:"required"`
	ConversionToBase string `json:"conversion_to_base" validate:"required"`
	Barcode          string `json:"barcode"`
}

type ReplaceProductUnitsRequest struct {
	Units []ProductUnitItem `json:"units"`
}

// ── محصول پارامتری ───────────────────────────────────────────────

type ProductOptionValueItem struct {
	Value      string `json:"value"`
	PriceDelta string `json:"price_delta"`
	DeltaMode  string `json:"delta_mode"` // fixed | per_base
}

type ProductOptionItem struct {
	Key            string                   `json:"key"   validate:"required,max=40"`
	Label          string                   `json:"label" validate:"required,max=80"`
	Kind           string                   `json:"kind"  validate:"required,oneof=select number addon"`
	Role           string                   `json:"role"  validate:"omitempty,oneof=width height length quantity"`
	IsRequired     bool                     `json:"is_required"`
	MinValue       *string                  `json:"min_value"`
	MaxValue       *string                  `json:"max_value"`
	StepValue      *string                  `json:"step_value"`
	DefaultValue   *string                  `json:"default_value"`
	UnitLabel      string                   `json:"unit_label"`
	AddonPrice     string                   `json:"addon_price"`
	AddonPriceMode string                   `json:"addon_price_mode"` // fixed | per_base
	Values         []ProductOptionValueItem `json:"values"`
}

type ReplaceProductOptionsRequest struct {
	Options []ProductOptionItem `json:"options"`
}

type UpdateProductPricingRequest struct {
	PricingMode      string `json:"pricing_mode" validate:"required,oneof=fixed per_unit per_area per_length"`
	BasePrice        string `json:"base_price"`
	PricingUnitLabel string `json:"pricing_unit_label"`
}

type OptionSelectionItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Num   string `json:"num"`
}

type PriceQuoteRequest struct {
	Selections []OptionSelectionItem `json:"selections"`
}


// ── واریانت ─────────────────────────────────────────────────────

type GenerateVariantsRequest struct {
	OptionKeys []string `json:"option_keys"` // خالی = همه‌ی گزینه‌های انتخابی
}

type UpdateVariantRequest struct {
	Barcode  string `json:"barcode"`
	IsActive bool   `json:"is_active"`
}
