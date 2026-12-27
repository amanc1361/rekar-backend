package dto

import "github.com/google/uuid"

// ── Product DTOs ────────────────────────────────────────────────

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
	SaleBlocked bool   `json:"sale_blocked"`
	Code        string `json:"code"        validate:"omitempty,max=50"` // خالی = خودکار
	Name        string `json:"name"        validate:"required,min=1,max=200"`
	Description string `json:"description"`
	Address     string `json:"address"`
	KeeperName  string `json:"keeper_name" validate:"omitempty,max=200"`
	Phone       string `json:"phone"       validate:"omitempty,max=30"`
	IsDefault   bool   `json:"is_default"`
}

type UpdateWarehouseRequest struct {
	SaleBlocked bool   `json:"sale_blocked"`
	Code        string `json:"code"        validate:"required,min=1,max=50"`
	Name        string `json:"name"        validate:"required,min=1,max=200"`
	Description string `json:"description"`
	Address     string `json:"address"`
	KeeperName  string `json:"keeper_name" validate:"omitempty,max=200"`
	Phone       string `json:"phone"       validate:"omitempty,max=30"`
	IsActive    bool   `json:"is_active"`
}

// ── Document DTOs ───────────────────────────────────────────────

// ── Settings ────────────────────────────────────────────────────

type UpdateSettingsRequest struct {
	AllowNegativeStock bool `json:"allow_negative_stock"`
}

// ── Product Units (واحدهای فرعی) ────────────────────────────────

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

type OptionSelectionItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Num   string `json:"num"`
}

type PriceQuoteRequest struct {
	Selections []OptionSelectionItem `json:"selections"`
}

// ── واریانت ─────────────────────────────────────────────────────
