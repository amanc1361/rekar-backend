package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type DepreciationMethod string

const (
	MethodStraightLine        DepreciationMethod = "straight_line"
	MethodDeclining           DepreciationMethod = "declining"
	MethodUnitsOfProduction   DepreciationMethod = "units_of_production"
)

type AssetCategory struct {
	ID                          uuid.UUID
	TenantID                    uuid.UUID
	Code                        string
	Name                        string
	CostAccountCode             string
	AccumulatedDepAccountCode   string
	DepExpenseAccountCode       string
	DefaultUsefulLifeYears      int
	DefaultDepMethod            DepreciationMethod
	DefaultSalvagePercent       decimal.Decimal
	IsActive                    bool
	Notes                       string
	CreatedAt                   time.Time
	UpdatedAt                   time.Time

	// محاسبه‌شده (در List)
	AssetCount int
}

type CreateCategoryInput struct {
	Code                        string
	Name                        string
	CostAccountCode             string
	AccumulatedDepAccountCode   string
	DepExpenseAccountCode       string
	DefaultUsefulLifeYears      int
	DefaultDepMethod            DepreciationMethod
	DefaultSalvagePercent       decimal.Decimal
	IsActive                    bool
	Notes                       string
}

type UpdateCategoryInput struct {
	Name                        string
	CostAccountCode             string
	AccumulatedDepAccountCode   string
	DepExpenseAccountCode       string
	DefaultUsefulLifeYears      int
	DefaultDepMethod            DepreciationMethod
	DefaultSalvagePercent       decimal.Decimal
	IsActive                    bool
	Notes                       string
}

type CategoryListFilter struct {
	OnlyActive bool
	Search     string
}
