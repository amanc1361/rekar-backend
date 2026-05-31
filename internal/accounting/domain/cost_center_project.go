package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ProjectStatus وضعیت پروژه
type ProjectStatus string

const (
	ProjectStatusPlanning   ProjectStatus = "planning"
	ProjectStatusInProgress ProjectStatus = "in_progress"
	ProjectStatusOnHold     ProjectStatus = "on_hold"
	ProjectStatusCompleted  ProjectStatus = "completed"
	ProjectStatusCancelled  ProjectStatus = "cancelled"
)

// ProjectDetails اطلاعات تخصصی پروژه
// extension روی FloatingSub با dimension_type = project
type ProjectDetails struct {
	FloatingSubID    uuid.UUID
	TenantID         uuid.UUID
	StartDate        *time.Time
	EndDate          *time.Time
	ActualEndDate    *time.Time
	Status           ProjectStatus
	BudgetAmount     decimal.Decimal
	ContractAmount   decimal.Decimal
	ManagerUserID    *uuid.UUID
	CustomerSubID    *uuid.UUID
	ProgressPercent  int
	Notes            string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Project — نمای کامل پروژه (FloatingSub + ProjectDetails)
type Project struct {
	FloatingSub
	Details *ProjectDetails
}

// CreateProjectInput
type CreateProjectInput struct {
	TenantID        uuid.UUID
	Code            string // اگر خالی، خودکار
	Name            string
	Description     string
	ParentID        *uuid.UUID
	// Project-specific
	StartDate       *time.Time
	EndDate         *time.Time
	Status          ProjectStatus
	BudgetAmount    decimal.Decimal
	ContractAmount  decimal.Decimal
	ManagerUserID   *uuid.UUID
	CustomerSubID   *uuid.UUID
	Notes           string
}

// UpdateProjectInput
type UpdateProjectInput struct {
	Name             string
	Description      string
	ParentID         *uuid.UUID
	StartDate        *time.Time
	EndDate          *time.Time
	ActualEndDate    *time.Time
	Status           ProjectStatus
	BudgetAmount     decimal.Decimal
	ContractAmount   decimal.Decimal
	ManagerUserID    *uuid.UUID
	CustomerSubID    *uuid.UUID
	ProgressPercent  int
	Notes            string
	IsActive         bool
}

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
	FloatingSubID  uuid.UUID
	TenantID       uuid.UUID
	CenterType     CostCenterType
	AnnualBudget   decimal.Decimal
	ManagerUserID  *uuid.UUID
	Address        string
	Notes          string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CostCenter — نمای کامل مرکز هزینه
type CostCenter struct {
	FloatingSub
	Details *CostCenterDetails
}

// CreateCostCenterInput
type CreateCostCenterInput struct {
	TenantID       uuid.UUID
	Code           string
	Name           string
	Description    string
	ParentID       *uuid.UUID
	CenterType     CostCenterType
	AnnualBudget   decimal.Decimal
	ManagerUserID  *uuid.UUID
	Address        string
	Notes          string
}

// UpdateCostCenterInput
type UpdateCostCenterInput struct {
	Name           string
	Description    string
	ParentID       *uuid.UUID
	CenterType     CostCenterType
	AnnualBudget   decimal.Decimal
	ManagerUserID  *uuid.UUID
	Address        string
	Notes          string
	IsActive       bool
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
