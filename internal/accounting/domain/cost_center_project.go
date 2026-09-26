package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Cost Center ──────────────────────────────────────────────────

// CostCenterType
type CostCenterType string

const (
	CostCenterBranch      CostCenterType = "branch"       // شعبه
	CostCenterDepartment  CostCenterType = "department"   // بخش
	CostCenterTeam        CostCenterType = "team"         // تیم
	CostCenterMachine     CostCenterType = "machine"      // ماشین/تجهیز
	CostCenterProductLine CostCenterType = "product_line" // خط تولید
	CostCenterOther       CostCenterType = "other"
)

// CostCenterDetails اطلاعات تخصصی مرکز هزینه
type CostCenterDetails struct {
	FloatingSubID uuid.UUID
	TenantID      uuid.UUID
	CenterType    CostCenterType
	AnnualBudget  decimal.Decimal
	ManagerUserID *uuid.UUID
	Address       string
	Notes         string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// CostCenter — نمای کامل مرکز هزینه
type CostCenter struct {
	FloatingSub
	Details *CostCenterDetails
}

// CreateCostCenterInput
type CreateCostCenterInput struct {
	TenantID      uuid.UUID
	Code          string
	Name          string
	Description   string
	ParentID      *uuid.UUID
	CenterType    CostCenterType
	AnnualBudget  decimal.Decimal
	ManagerUserID *uuid.UUID
	Address       string
	Notes         string
}

// UpdateCostCenterInput
type UpdateCostCenterInput struct {
	Name          string
	Description   string
	ParentID      *uuid.UUID
	CenterType    CostCenterType
	AnnualBudget  decimal.Decimal
	ManagerUserID *uuid.UUID
	Address       string
	Notes         string
	IsActive      bool
}

// ── Dimension Budget ─────────────────────────────────────────────

// DimensionBudget بودجه برای یک حساب در یک مرکز هزینه/پروژه
type DimensionBudget struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	AccountID       uuid.UUID
	DimensionTypeID uuid.UUID
	FloatingSubID   uuid.UUID
	AnnualBudget    decimal.Decimal
	MonthlyBudget   []decimal.Decimal // ۱۲ ماه — اختیاری
	Notes           string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// CreateDimensionBudgetInput
type CreateDimensionBudgetInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	AccountID       uuid.UUID
	DimensionTypeID uuid.UUID
	FloatingSubID   uuid.UUID
	AnnualBudget    decimal.Decimal
	MonthlyBudget   []decimal.Decimal
	Notes           string
}
