package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── PayrollPeriod (دوره حقوقی) ─────────────────────────────────────

type PayrollPeriodStatus string

const (
	PeriodOpen       PayrollPeriodStatus = "open"
	PeriodCalculated PayrollPeriodStatus = "calculated"
	PeriodFinalized  PayrollPeriodStatus = "finalized"
)

type PayrollPeriod struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	FiscalYearID   *uuid.UUID
	YearJalali     int
	MonthJalali    int
	PeriodNo       string // مثلاً 1404-08
	StartDate      time.Time
	EndDate        time.Time
	Status         PayrollPeriodStatus
	JournalEntryID *uuid.UUID
	FinalizedAt    *time.Time
	FinalizedBy    *uuid.UUID
	Notes          string
	CreatedAt      time.Time
	UpdatedAt      time.Time

	// آمارها (اختیاری در List)
	SlipCount        int
	TotalNetPayable  decimal.Decimal
	TotalEarnings    decimal.Decimal
	TotalDeductions  decimal.Decimal
}

type CreatePeriodInput struct {
	YearJalali  int
	MonthJalali int
	StartDate   time.Time
	EndDate     time.Time
	Notes       string
}

type UpdatePeriodInput struct {
	StartDate time.Time
	EndDate   time.Time
	Notes     string
}

type PeriodListFilter struct {
	YearJalali *int
	Status     *PayrollPeriodStatus
	Page       int
	PerPage    int
}

// ── PayrollSlip (فیش حقوقی) ────────────────────────────────────────

type PayrollSlipStatus string

const (
	SlipDraft     PayrollSlipStatus = "draft"
	SlipFinalized PayrollSlipStatus = "finalized"
	SlipPaid      PayrollSlipStatus = "paid"
	SlipCancelled PayrollSlipStatus = "cancelled"
)

type PayrollPaymentMethod string

const (
	PaymentBankTransfer PayrollPaymentMethod = "bank_transfer"
	PaymentCash         PayrollPaymentMethod = "cash"
	PaymentCheque       PayrollPaymentMethod = "cheque"
)

// OtherEarning / OtherDeduction — برای ذخیره ریز سایر مزایا/کسورات
type OtherEarning struct {
	Title  string          `json:"title"`
	Amount decimal.Decimal `json:"amount"`
}

type OtherDeductionEntry struct {
	Title  string          `json:"title"`
	Amount decimal.Decimal `json:"amount"`
}

type PayrollSlip struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	PeriodID   uuid.UUID
	EmployeeID uuid.UUID
	ContractID uuid.UUID
	SlipNo     string

	// روزها
	WorkingDays     decimal.Decimal
	VacationDays    decimal.Decimal
	SickDays        decimal.Decimal
	UnpaidLeaveDays decimal.Decimal
	OvertimeHours   decimal.Decimal

	// دریافتی
	BaseSalaryActual        decimal.Decimal
	HousingAllowance        decimal.Decimal
	FoodAllowance           decimal.Decimal
	ChildAllowance          decimal.Decimal
	TransportationAllowance decimal.Decimal
	OvertimeAmount          decimal.Decimal
	Bonus                   decimal.Decimal
	OtherEarnings           []OtherEarning
	TotalEarnings           decimal.Decimal

	// کسورات
	InsuranceEmployeeShare decimal.Decimal
	InsuranceEmployerShare decimal.Decimal
	UnemploymentInsurance  decimal.Decimal
	Tax                    decimal.Decimal
	LoanDeduction          decimal.Decimal
	AdvanceDeduction       decimal.Decimal
	OtherDeductions        []OtherDeductionEntry
	TotalDeductions        decimal.Decimal

	// خالص
	NetPayable decimal.Decimal

	// پرداخت
	Status        PayrollSlipStatus
	PaymentMethod *PayrollPaymentMethod
	PaymentDate   *time.Time
	PaymentRef    string
	PaidAt        *time.Time
	Notes         string
	CreatedAt     time.Time
	UpdatedAt     time.Time

	// joined fields
	EmployeeName          string
	EmployeePersonnelCode string
	EmployeeBankSheba     string
	ContractNo            string
	PeriodNo              string
	PeriodYearJalali      int
	PeriodMonthJalali     int
}

type CreateSlipInput struct {
	PeriodID         uuid.UUID
	EmployeeID       uuid.UUID
	ContractID       *uuid.UUID // اگر nil، حکم فعال
	WorkingDays      decimal.Decimal
	VacationDays     decimal.Decimal
	SickDays         decimal.Decimal
	UnpaidLeaveDays  decimal.Decimal
	OvertimeHours    decimal.Decimal
	Bonus            decimal.Decimal
	LoanDeduction    decimal.Decimal
	AdvanceDeduction decimal.Decimal
	OtherDeductions  []OtherDeductionEntry
	Notes            string
}

type UpdateSlipInput struct {
	WorkingDays      decimal.Decimal
	VacationDays     decimal.Decimal
	SickDays         decimal.Decimal
	UnpaidLeaveDays  decimal.Decimal
	OvertimeHours    decimal.Decimal
	Bonus            decimal.Decimal
	LoanDeduction    decimal.Decimal
	AdvanceDeduction decimal.Decimal
	OtherDeductions  []OtherDeductionEntry
	Notes            string
}

type PaySlipInput struct {
	PaymentMethod PayrollPaymentMethod
	PaymentDate   time.Time
	PaymentRef    string
}

type SlipListFilter struct {
	PeriodID   *uuid.UUID
	EmployeeID *uuid.UUID
	Status     *PayrollSlipStatus
	Search     string
	Page       int
	PerPage    int
}
