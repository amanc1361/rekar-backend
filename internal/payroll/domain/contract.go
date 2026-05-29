package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Contract Types ────────────────────────────────────────────────

type ContractType string

const (
	ContractPermanent ContractType = "permanent"
	ContractTemporary ContractType = "temporary"
	ContractProject   ContractType = "project"
	ContractHourly    ContractType = "hourly"
)

// ── OtherAllowance (مزایای متفرقه ثابت) ──────────────────────────

type OtherAllowance struct {
	Title  string          `json:"title"`
	Amount decimal.Decimal `json:"amount"`
}

// ── EmploymentContract (حکم استخدام) ──────────────────────────────

type EmploymentContract struct {
	ID                       uuid.UUID
	TenantID                 uuid.UUID
	EmployeeID               uuid.UUID
	ContractNo               string
	ContractType             ContractType
	PositionID               *uuid.UUID
	StartDate                time.Time
	EndDate                  *time.Time
	WorkingDaysPerMonth      int
	WorkingHoursPerDay       decimal.Decimal

	// مزایا ماهانه (ریال)
	BaseSalary               decimal.Decimal
	HousingAllowance         decimal.Decimal
	FoodAllowance            decimal.Decimal
	ChildAllowancePerChild   decimal.Decimal
	TransportationAllowance  decimal.Decimal
	OtherAllowances          []OtherAllowance

	// پرچم‌ها
	InsuranceIncludes        bool
	TaxIncludes              bool
	IsActive                 bool
	Notes                    string

	CreatedAt time.Time
	UpdatedAt time.Time

	// نمایش (join)
	EmployeeName       string
	EmployeePersonnelCode string
	PositionTitle      string
}

type CreateContractInput struct {
	EmployeeID              uuid.UUID
	ContractNo              string
	ContractType            ContractType
	PositionID              *uuid.UUID
	StartDate               time.Time
	EndDate                 *time.Time
	WorkingDaysPerMonth     int
	WorkingHoursPerDay      decimal.Decimal
	BaseSalary              decimal.Decimal
	HousingAllowance        decimal.Decimal
	FoodAllowance           decimal.Decimal
	ChildAllowancePerChild  decimal.Decimal
	TransportationAllowance decimal.Decimal
	OtherAllowances         []OtherAllowance
	InsuranceIncludes       bool
	TaxIncludes             bool
	IsActive                bool
	Notes                   string
}

type UpdateContractInput struct {
	ContractType            ContractType
	PositionID              *uuid.UUID
	StartDate               time.Time
	EndDate                 *time.Time
	WorkingDaysPerMonth     int
	WorkingHoursPerDay      decimal.Decimal
	BaseSalary              decimal.Decimal
	HousingAllowance        decimal.Decimal
	FoodAllowance           decimal.Decimal
	ChildAllowancePerChild  decimal.Decimal
	TransportationAllowance decimal.Decimal
	OtherAllowances         []OtherAllowance
	InsuranceIncludes       bool
	TaxIncludes             bool
	IsActive                bool
	Notes                   string
}

type ContractListFilter struct {
	EmployeeID  *uuid.UUID
	Type        *ContractType
	OnlyActive  bool
	Search      string
	Page        int
	PerPage     int
}
