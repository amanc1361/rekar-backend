package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/payroll/domain"
)

// ── Department ────────────────────────────────────────────────────

type CreateDepartmentRequest struct {
	Code        string `json:"code"        validate:"required,max=50"`
	Name        string `json:"name"        validate:"required,max=200"`
	Description string `json:"description"`
	IsActive    bool   `json:"is_active"`
}

type UpdateDepartmentRequest struct {
	Name        string `json:"name"        validate:"required,max=200"`
	Description string `json:"description"`
	IsActive    bool   `json:"is_active"`
}

type DepartmentResponse struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsActive    bool   `json:"is_active"`
	CreatedAt   string `json:"created_at"`
}

func ToDepartmentResponse(d *domain.Department) DepartmentResponse {
	return DepartmentResponse{
		ID: d.ID.String(), Code: d.Code, Name: d.Name,
		Description: d.Description, IsActive: d.IsActive,
		CreatedAt: d.CreatedAt.Format(time.RFC3339),
	}
}

// ── Position ──────────────────────────────────────────────────────

type CreatePositionRequest struct {
	Code         string     `json:"code"          validate:"required,max=50"`
	Title        string     `json:"title"         validate:"required,max=200"`
	DepartmentID *uuid.UUID `json:"department_id"`
	Description  string     `json:"description"`
	IsActive     bool       `json:"is_active"`
}

type UpdatePositionRequest struct {
	Title        string     `json:"title"         validate:"required,max=200"`
	DepartmentID *uuid.UUID `json:"department_id"`
	Description  string     `json:"description"`
	IsActive     bool       `json:"is_active"`
}

type PositionResponse struct {
	ID             string  `json:"id"`
	Code           string  `json:"code"`
	Title          string  `json:"title"`
	DepartmentID   *string `json:"department_id"`
	DepartmentName string  `json:"department_name"`
	Description    string  `json:"description"`
	IsActive       bool   `json:"is_active"`
	CreatedAt      string `json:"created_at"`
}

func uuidPtrStr(u *uuid.UUID) *string {
	if u == nil {
		return nil
	}
	s := u.String()
	return &s
}

func ToPositionResponse(p *domain.Position) PositionResponse {
	return PositionResponse{
		ID: p.ID.String(), Code: p.Code, Title: p.Title,
		DepartmentID: uuidPtrStr(p.DepartmentID), DepartmentName: p.DepartmentName,
		Description: p.Description, IsActive: p.IsActive,
		CreatedAt: p.CreatedAt.Format(time.RFC3339),
	}
}

// ── Employee ──────────────────────────────────────────────────────

type CreateEmployeeRequest struct {
	PersonnelCode  string                 `json:"personnel_code"`
	NationalID     string                 `json:"national_id"   validate:"required,len=10"`
	FirstName      string                 `json:"first_name"    validate:"required,max=100"`
	LastName       string                 `json:"last_name"     validate:"required,max=100"`
	FatherName     string                 `json:"father_name"`
	BirthDate      *time.Time             `json:"birth_date"`
	Gender         *domain.EmployeeGender `json:"gender"`
	MaritalStatus  *domain.MaritalStatus  `json:"marital_status"`
	DependentCount int                    `json:"dependent_count"`
	ChildCount     int                    `json:"child_count"`
	Phone          string                 `json:"phone"`
	Email          string                 `json:"email"`
	Address        string                 `json:"address"`
	BankName       string                 `json:"bank_name"`
	BankAccountNo  string                 `json:"bank_account_no"`
	BankSheba      string                 `json:"bank_sheba"`
	InsuranceNo    string                 `json:"insurance_no"`
	TaxFileNo      string                 `json:"tax_file_no"`
	HireDate       time.Time              `json:"hire_date"     validate:"required"`
	DepartmentID   *uuid.UUID             `json:"department_id"`
	PositionID     *uuid.UUID             `json:"position_id"`
	Notes          string                 `json:"notes"`
}

type UpdateEmployeeRequest struct {
	FirstName      string                 `json:"first_name"    validate:"required,max=100"`
	LastName       string                 `json:"last_name"     validate:"required,max=100"`
	FatherName     string                 `json:"father_name"`
	BirthDate      *time.Time             `json:"birth_date"`
	Gender         *domain.EmployeeGender `json:"gender"`
	MaritalStatus  *domain.MaritalStatus  `json:"marital_status"`
	DependentCount int                    `json:"dependent_count"`
	ChildCount     int                    `json:"child_count"`
	Phone          string                 `json:"phone"`
	Email          string                 `json:"email"`
	Address        string                 `json:"address"`
	BankName       string                 `json:"bank_name"`
	BankAccountNo  string                 `json:"bank_account_no"`
	BankSheba      string                 `json:"bank_sheba"`
	InsuranceNo    string                 `json:"insurance_no"`
	TaxFileNo      string                 `json:"tax_file_no"`
	DepartmentID   *uuid.UUID             `json:"department_id"`
	PositionID     *uuid.UUID             `json:"position_id"`
	Notes          string                 `json:"notes"`
}

type TerminateEmployeeRequest struct {
	TerminationDate   time.Time `json:"termination_date" validate:"required"`
	TerminationReason string    `json:"termination_reason"`
}

type EmployeeResponse struct {
	ID                string  `json:"id"`
	PersonnelCode     string  `json:"personnel_code"`
	NationalID        string  `json:"national_id"`
	FirstName         string  `json:"first_name"`
	LastName          string  `json:"last_name"`
	FullName          string  `json:"full_name"`
	FatherName        string  `json:"father_name"`
	BirthDate         *string `json:"birth_date"`
	Gender            *string `json:"gender"`
	MaritalStatus     *string `json:"marital_status"`
	DependentCount    int     `json:"dependent_count"`
	ChildCount        int     `json:"child_count"`
	Phone             string  `json:"phone"`
	Email             string  `json:"email"`
	Address           string  `json:"address"`
	BankName          string  `json:"bank_name"`
	BankAccountNo     string  `json:"bank_account_no"`
	BankSheba         string  `json:"bank_sheba"`
	InsuranceNo       string  `json:"insurance_no"`
	TaxFileNo         string  `json:"tax_file_no"`
	HireDate          string  `json:"hire_date"`
	TerminationDate   *string `json:"termination_date"`
	TerminationReason string  `json:"termination_reason"`
	Status            string  `json:"status"`
	DepartmentID      *string `json:"department_id"`
	DepartmentName    string  `json:"department_name"`
	PositionID        *string `json:"position_id"`
	PositionTitle     string  `json:"position_title"`
	Notes             string  `json:"notes"`
	CreatedAt         string  `json:"created_at"`
}

func datePtrStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

func strPtrFromEnum[T ~string](v *T) *string {
	if v == nil {
		return nil
	}
	s := string(*v)
	return &s
}

func ToEmployeeResponse(e *domain.Employee) EmployeeResponse {
	return EmployeeResponse{
		ID:                e.ID.String(),
		PersonnelCode:     e.PersonnelCode,
		NationalID:        e.NationalID,
		FirstName:         e.FirstName,
		LastName:          e.LastName,
		FullName:          e.FullName,
		FatherName:        e.FatherName,
		BirthDate:         datePtrStr(e.BirthDate),
		Gender:            strPtrFromEnum(e.Gender),
		MaritalStatus:     strPtrFromEnum(e.MaritalStatus),
		DependentCount:    e.DependentCount,
		ChildCount:        e.ChildCount,
		Phone:             e.Phone,
		Email:             e.Email,
		Address:           e.Address,
		BankName:          e.BankName,
		BankAccountNo:     e.BankAccountNo,
		BankSheba:         e.BankSheba,
		InsuranceNo:       e.InsuranceNo,
		TaxFileNo:         e.TaxFileNo,
		HireDate:          e.HireDate.Format("2006-01-02"),
		TerminationDate:   datePtrStr(e.TerminationDate),
		TerminationReason: e.TerminationReason,
		Status:            string(e.Status),
		DepartmentID:      uuidPtrStr(e.DepartmentID),
		DepartmentName:    e.DepartmentName,
		PositionID:        uuidPtrStr(e.PositionID),
		PositionTitle:     e.PositionTitle,
		Notes:             e.Notes,
		CreatedAt:         e.CreatedAt.Format(time.RFC3339),
	}
}

// ── Settings ──────────────────────────────────────────────────────

type TaxBracketDTO struct {
	UpToAmount decimal.Decimal `json:"up_to_amount"`
	Rate       decimal.Decimal `json:"rate"`
}

type UpdateSettingsRequest struct {
	MinimumWageMonthly    decimal.Decimal `json:"minimum_wage_monthly"`
	MinimumHousing        decimal.Decimal `json:"minimum_housing"`
	MinimumFood           decimal.Decimal `json:"minimum_food"`
	ChildAllowanceDefault decimal.Decimal `json:"child_allowance_default"`
	InsuranceEmployeeRate decimal.Decimal `json:"insurance_employee_rate"`
	InsuranceEmployerRate decimal.Decimal `json:"insurance_employer_rate"`
	UnemploymentRate      decimal.Decimal `json:"unemployment_rate"`
	TaxExemptionMonthly   decimal.Decimal `json:"tax_exemption_monthly"`
	TaxBrackets           []TaxBracketDTO `json:"tax_brackets"`
	OvertimeRateMultiplier decimal.Decimal `json:"overtime_rate_multiplier"`

	SalaryExpenseAccountID     *uuid.UUID `json:"salary_expense_account_id"`
	EmployerInsuranceAccountID *uuid.UUID `json:"employer_insurance_account_id"`
	SalaryPayableAccountID     *uuid.UUID `json:"salary_payable_account_id"`
	InsurancePayableAccountID  *uuid.UUID `json:"insurance_payable_account_id"`
	TaxPayableAccountID        *uuid.UUID `json:"tax_payable_account_id"`
	LoanReceivableAccountID    *uuid.UUID `json:"loan_receivable_account_id"`
}

type SettingsResponse struct {
	ID                    string          `json:"id"`
	YearJalali            int             `json:"year_jalali"`
	MinimumWageMonthly    decimal.Decimal `json:"minimum_wage_monthly"`
	MinimumHousing        decimal.Decimal `json:"minimum_housing"`
	MinimumFood           decimal.Decimal `json:"minimum_food"`
	ChildAllowanceDefault decimal.Decimal `json:"child_allowance_default"`
	InsuranceEmployeeRate decimal.Decimal `json:"insurance_employee_rate"`
	InsuranceEmployerRate decimal.Decimal `json:"insurance_employer_rate"`
	UnemploymentRate      decimal.Decimal `json:"unemployment_rate"`
	TaxExemptionMonthly   decimal.Decimal `json:"tax_exemption_monthly"`
	TaxBrackets           []TaxBracketDTO `json:"tax_brackets"`
	OvertimeRateMultiplier decimal.Decimal `json:"overtime_rate_multiplier"`

	SalaryExpenseAccountID     *string `json:"salary_expense_account_id"`
	EmployerInsuranceAccountID *string `json:"employer_insurance_account_id"`
	SalaryPayableAccountID     *string `json:"salary_payable_account_id"`
	InsurancePayableAccountID  *string `json:"insurance_payable_account_id"`
	TaxPayableAccountID        *string `json:"tax_payable_account_id"`
	LoanReceivableAccountID    *string `json:"loan_receivable_account_id"`
}

func ToSettingsResponse(s *domain.PayrollSettings) SettingsResponse {
	brackets := make([]TaxBracketDTO, 0, len(s.TaxBrackets))
	for _, b := range s.TaxBrackets {
		brackets = append(brackets, TaxBracketDTO{UpToAmount: b.UpToAmount, Rate: b.Rate})
	}
	idStr := ""
	if s.ID != uuid.Nil {
		idStr = s.ID.String()
	}
	return SettingsResponse{
		ID:                    idStr,
		YearJalali:            s.YearJalali,
		MinimumWageMonthly:    s.MinimumWageMonthly,
		MinimumHousing:        s.MinimumHousing,
		MinimumFood:           s.MinimumFood,
		ChildAllowanceDefault: s.ChildAllowanceDefault,
		InsuranceEmployeeRate: s.InsuranceEmployeeRate,
		InsuranceEmployerRate: s.InsuranceEmployerRate,
		UnemploymentRate:      s.UnemploymentRate,
		TaxExemptionMonthly:   s.TaxExemptionMonthly,
		TaxBrackets:           brackets,
		OvertimeRateMultiplier: s.OvertimeRateMultiplier,
		SalaryExpenseAccountID:     uuidPtrStr(s.SalaryExpenseAccountID),
		EmployerInsuranceAccountID: uuidPtrStr(s.EmployerInsuranceAccountID),
		SalaryPayableAccountID:     uuidPtrStr(s.SalaryPayableAccountID),
		InsurancePayableAccountID:  uuidPtrStr(s.InsurancePayableAccountID),
		TaxPayableAccountID:        uuidPtrStr(s.TaxPayableAccountID),
		LoanReceivableAccountID:    uuidPtrStr(s.LoanReceivableAccountID),
	}
}

// ── Contracts ────────────────────────────────────────────────────

type OtherAllowanceDTO struct {
	Title  string          `json:"title"`
	Amount decimal.Decimal `json:"amount"`
}

type CreateContractRequest struct {
	EmployeeID              uuid.UUID            `json:"employee_id"              validate:"required"`
	ContractNo              string               `json:"contract_no"`
	ContractType            domain.ContractType  `json:"contract_type"`
	PositionID              *uuid.UUID           `json:"position_id"`
	StartDate               time.Time            `json:"start_date"               validate:"required"`
	EndDate                 *time.Time           `json:"end_date"`
	WorkingDaysPerMonth     int                  `json:"working_days_per_month"`
	WorkingHoursPerDay      decimal.Decimal      `json:"working_hours_per_day"`
	BaseSalary              decimal.Decimal      `json:"base_salary"`
	HousingAllowance        decimal.Decimal      `json:"housing_allowance"`
	FoodAllowance           decimal.Decimal      `json:"food_allowance"`
	ChildAllowancePerChild  decimal.Decimal      `json:"child_allowance_per_child"`
	TransportationAllowance decimal.Decimal      `json:"transportation_allowance"`
	OtherAllowances         []OtherAllowanceDTO  `json:"other_allowances"`
	InsuranceIncludes       bool                 `json:"insurance_includes"`
	TaxIncludes             bool                 `json:"tax_includes"`
	IsActive                bool                 `json:"is_active"`
	Notes                   string               `json:"notes"`
}

type UpdateContractRequest struct {
	ContractType            domain.ContractType  `json:"contract_type"`
	PositionID              *uuid.UUID           `json:"position_id"`
	StartDate               time.Time            `json:"start_date"               validate:"required"`
	EndDate                 *time.Time           `json:"end_date"`
	WorkingDaysPerMonth     int                  `json:"working_days_per_month"`
	WorkingHoursPerDay      decimal.Decimal      `json:"working_hours_per_day"`
	BaseSalary              decimal.Decimal      `json:"base_salary"`
	HousingAllowance        decimal.Decimal      `json:"housing_allowance"`
	FoodAllowance           decimal.Decimal      `json:"food_allowance"`
	ChildAllowancePerChild  decimal.Decimal      `json:"child_allowance_per_child"`
	TransportationAllowance decimal.Decimal      `json:"transportation_allowance"`
	OtherAllowances         []OtherAllowanceDTO  `json:"other_allowances"`
	InsuranceIncludes       bool                 `json:"insurance_includes"`
	TaxIncludes             bool                 `json:"tax_includes"`
	IsActive                bool                 `json:"is_active"`
	Notes                   string               `json:"notes"`
}

type ContractResponse struct {
	ID                      string              `json:"id"`
	EmployeeID              string              `json:"employee_id"`
	EmployeeName            string              `json:"employee_name"`
	EmployeePersonnelCode   string              `json:"employee_personnel_code"`
	ContractNo              string              `json:"contract_no"`
	ContractType            string              `json:"contract_type"`
	PositionID              *string             `json:"position_id"`
	PositionTitle           string              `json:"position_title"`
	StartDate               string              `json:"start_date"`
	EndDate                 *string             `json:"end_date"`
	WorkingDaysPerMonth     int                 `json:"working_days_per_month"`
	WorkingHoursPerDay      decimal.Decimal     `json:"working_hours_per_day"`
	BaseSalary              decimal.Decimal     `json:"base_salary"`
	HousingAllowance        decimal.Decimal     `json:"housing_allowance"`
	FoodAllowance           decimal.Decimal     `json:"food_allowance"`
	ChildAllowancePerChild  decimal.Decimal     `json:"child_allowance_per_child"`
	TransportationAllowance decimal.Decimal     `json:"transportation_allowance"`
	OtherAllowances         []OtherAllowanceDTO `json:"other_allowances"`
	TotalMonthlyAllowances  decimal.Decimal     `json:"total_monthly_allowances"`
	InsuranceIncludes       bool                `json:"insurance_includes"`
	TaxIncludes             bool                `json:"tax_includes"`
	IsActive                bool                `json:"is_active"`
	Notes                   string              `json:"notes"`
	CreatedAt               string              `json:"created_at"`
}

func ToContractResponse(c *domain.EmploymentContract) ContractResponse {
	other := make([]OtherAllowanceDTO, 0, len(c.OtherAllowances))
	totalOther := decimal.Zero
	for _, o := range c.OtherAllowances {
		other = append(other, OtherAllowanceDTO{Title: o.Title, Amount: o.Amount})
		totalOther = totalOther.Add(o.Amount)
	}
	// مجموع تقریبی مزایای ماهانه (بدون حق اولاد چون به تعداد فرزند بستگی دارد)
	totalMonthly := c.BaseSalary.
		Add(c.HousingAllowance).
		Add(c.FoodAllowance).
		Add(c.TransportationAllowance).
		Add(totalOther)
	var endDate *string
	if c.EndDate != nil {
		s := c.EndDate.Format("2006-01-02")
		endDate = &s
	}
	return ContractResponse{
		ID:                      c.ID.String(),
		EmployeeID:              c.EmployeeID.String(),
		EmployeeName:            c.EmployeeName,
		EmployeePersonnelCode:   c.EmployeePersonnelCode,
		ContractNo:              c.ContractNo,
		ContractType:            string(c.ContractType),
		PositionID:              uuidPtrStr(c.PositionID),
		PositionTitle:           c.PositionTitle,
		StartDate:               c.StartDate.Format("2006-01-02"),
		EndDate:                 endDate,
		WorkingDaysPerMonth:     c.WorkingDaysPerMonth,
		WorkingHoursPerDay:      c.WorkingHoursPerDay,
		BaseSalary:              c.BaseSalary,
		HousingAllowance:        c.HousingAllowance,
		FoodAllowance:           c.FoodAllowance,
		ChildAllowancePerChild:  c.ChildAllowancePerChild,
		TransportationAllowance: c.TransportationAllowance,
		OtherAllowances:         other,
		TotalMonthlyAllowances:  totalMonthly,
		InsuranceIncludes:       c.InsuranceIncludes,
		TaxIncludes:             c.TaxIncludes,
		IsActive:                c.IsActive,
		Notes:                   c.Notes,
		CreatedAt:               c.CreatedAt.Format(time.RFC3339),
	}
}

// ── Calculator (Preview) ─────────────────────────────────────────

type CalculatorPreviewRequest struct {
	EmployeeID       uuid.UUID       `json:"employee_id"       validate:"required"`
	ContractID       *uuid.UUID      `json:"contract_id"`
	Year             int             `json:"year"`
	WorkingDays      decimal.Decimal `json:"working_days"`
	VacationDays     decimal.Decimal `json:"vacation_days"`
	SickDays         decimal.Decimal `json:"sick_days"`
	UnpaidLeaveDays  decimal.Decimal `json:"unpaid_leave_days"`
	OvertimeHours    decimal.Decimal `json:"overtime_hours"`
	Bonus            decimal.Decimal `json:"bonus"`
	LoanDeduction    decimal.Decimal `json:"loan_deduction"`
	AdvanceDeduction decimal.Decimal `json:"advance_deduction"`
	OtherDeductions  decimal.Decimal `json:"other_deductions"`
}

type CalculatorPreviewResponse struct {
	// Context
	EmployeeID            string `json:"employee_id"`
	EmployeeName          string `json:"employee_name"`
	EmployeePersonnelCode string `json:"employee_personnel_code"`
	ContractID            string `json:"contract_id"`
	ContractNo            string `json:"contract_no"`

	// روزها
	WorkingDays   decimal.Decimal `json:"working_days"`
	PayableDays   decimal.Decimal `json:"payable_days"`
	OvertimeHours decimal.Decimal `json:"overtime_hours"`

	// دریافتی‌ها
	BaseSalaryActual        decimal.Decimal `json:"base_salary_actual"`
	HousingAllowance        decimal.Decimal `json:"housing_allowance"`
	FoodAllowance           decimal.Decimal `json:"food_allowance"`
	ChildAllowance          decimal.Decimal `json:"child_allowance"`
	TransportationAllowance decimal.Decimal `json:"transportation_allowance"`
	OtherAllowancesTotal    decimal.Decimal `json:"other_allowances_total"`
	OvertimeAmount          decimal.Decimal `json:"overtime_amount"`
	Bonus                   decimal.Decimal `json:"bonus"`
	TotalEarnings           decimal.Decimal `json:"total_earnings"`

	// محاسبات میانی
	HourlyRate    decimal.Decimal `json:"hourly_rate"`
	InsuranceBase decimal.Decimal `json:"insurance_base"`
	TaxableIncome decimal.Decimal `json:"taxable_income"`

	// کسورات
	InsuranceEmployeeShare decimal.Decimal `json:"insurance_employee_share"`
	InsuranceEmployerShare decimal.Decimal `json:"insurance_employer_share"`
	UnemploymentInsurance  decimal.Decimal `json:"unemployment_insurance"`
	Tax                    decimal.Decimal `json:"tax"`
	LoanDeduction          decimal.Decimal `json:"loan_deduction"`
	AdvanceDeduction       decimal.Decimal `json:"advance_deduction"`
	OtherDeductions        decimal.Decimal `json:"other_deductions"`
	TotalDeductions        decimal.Decimal `json:"total_deductions"`

	// خالص
	NetPayable decimal.Decimal `json:"net_payable"`
}

// ── Periods ──────────────────────────────────────────────────────

type CreatePeriodRequest struct {
	YearJalali  int       `json:"year_jalali"  validate:"required"`
	MonthJalali int       `json:"month_jalali" validate:"required"`
	StartDate   time.Time `json:"start_date"   validate:"required"`
	EndDate     time.Time `json:"end_date"     validate:"required"`
	Notes       string    `json:"notes"`
}

type UpdatePeriodRequest struct {
	StartDate time.Time `json:"start_date" validate:"required"`
	EndDate   time.Time `json:"end_date"   validate:"required"`
	Notes     string    `json:"notes"`
}

type PeriodResponse struct {
	ID              string          `json:"id"`
	YearJalali      int             `json:"year_jalali"`
	MonthJalali     int             `json:"month_jalali"`
	PeriodNo        string          `json:"period_no"`
	StartDate       string          `json:"start_date"`
	EndDate         string          `json:"end_date"`
	Status          string          `json:"status"`
	JournalEntryID  *string         `json:"journal_entry_id"`
	FinalizedAt     *string         `json:"finalized_at"`
	Notes           string          `json:"notes"`
	SlipCount       int             `json:"slip_count"`
	TotalNetPayable decimal.Decimal `json:"total_net_payable"`
	TotalEarnings   decimal.Decimal `json:"total_earnings"`
	TotalDeductions decimal.Decimal `json:"total_deductions"`
	CreatedAt       string          `json:"created_at"`
}

func ToPeriodResponse(p *domain.PayrollPeriod) PeriodResponse {
	var finalizedAt *string
	if p.FinalizedAt != nil {
		s := p.FinalizedAt.Format(time.RFC3339)
		finalizedAt = &s
	}
	return PeriodResponse{
		ID:              p.ID.String(),
		YearJalali:      p.YearJalali,
		MonthJalali:     p.MonthJalali,
		PeriodNo:        p.PeriodNo,
		StartDate:       p.StartDate.Format("2006-01-02"),
		EndDate:         p.EndDate.Format("2006-01-02"),
		Status:          string(p.Status),
		JournalEntryID:  uuidPtrStr(p.JournalEntryID),
		FinalizedAt:     finalizedAt,
		Notes:           p.Notes,
		SlipCount:       p.SlipCount,
		TotalNetPayable: p.TotalNetPayable,
		TotalEarnings:   p.TotalEarnings,
		TotalDeductions: p.TotalDeductions,
		CreatedAt:       p.CreatedAt.Format(time.RFC3339),
	}
}

// ── Slips ────────────────────────────────────────────────────────

type OtherDeductionDTO struct {
	Title  string          `json:"title"`
	Amount decimal.Decimal `json:"amount"`
}

type CreateSlipRequest struct {
	PeriodID         uuid.UUID           `json:"period_id"         validate:"required"`
	EmployeeID       uuid.UUID           `json:"employee_id"       validate:"required"`
	ContractID       *uuid.UUID          `json:"contract_id"`
	WorkingDays      decimal.Decimal     `json:"working_days"`
	VacationDays     decimal.Decimal     `json:"vacation_days"`
	SickDays         decimal.Decimal     `json:"sick_days"`
	UnpaidLeaveDays  decimal.Decimal     `json:"unpaid_leave_days"`
	OvertimeHours    decimal.Decimal     `json:"overtime_hours"`
	Bonus            decimal.Decimal     `json:"bonus"`
	LoanDeduction    decimal.Decimal     `json:"loan_deduction"`
	AdvanceDeduction decimal.Decimal     `json:"advance_deduction"`
	OtherDeductions  []OtherDeductionDTO `json:"other_deductions"`
	Notes            string              `json:"notes"`
}

type UpdateSlipRequest struct {
	WorkingDays      decimal.Decimal     `json:"working_days"`
	VacationDays     decimal.Decimal     `json:"vacation_days"`
	SickDays         decimal.Decimal     `json:"sick_days"`
	UnpaidLeaveDays  decimal.Decimal     `json:"unpaid_leave_days"`
	OvertimeHours    decimal.Decimal     `json:"overtime_hours"`
	Bonus            decimal.Decimal     `json:"bonus"`
	LoanDeduction    decimal.Decimal     `json:"loan_deduction"`
	AdvanceDeduction decimal.Decimal     `json:"advance_deduction"`
	OtherDeductions  []OtherDeductionDTO `json:"other_deductions"`
	Notes            string              `json:"notes"`
}

type PaySlipRequest struct {
	PaymentMethod domain.PayrollPaymentMethod `json:"payment_method" validate:"required"`
	PaymentDate   time.Time                   `json:"payment_date"   validate:"required"`
	PaymentRef    string                      `json:"payment_ref"`
}

type SlipResponse struct {
	ID                      string                `json:"id"`
	PeriodID                string                `json:"period_id"`
	PeriodNo                string                `json:"period_no"`
	PeriodYearJalali        int                   `json:"period_year_jalali"`
	PeriodMonthJalali       int                   `json:"period_month_jalali"`
	EmployeeID              string                `json:"employee_id"`
	EmployeeName            string                `json:"employee_name"`
	EmployeePersonnelCode   string                `json:"employee_personnel_code"`
	EmployeeBankSheba       string                `json:"employee_bank_sheba"`
	ContractID              string                `json:"contract_id"`
	ContractNo              string                `json:"contract_no"`
	SlipNo                  string                `json:"slip_no"`
	WorkingDays             decimal.Decimal       `json:"working_days"`
	VacationDays            decimal.Decimal       `json:"vacation_days"`
	SickDays                decimal.Decimal       `json:"sick_days"`
	UnpaidLeaveDays         decimal.Decimal       `json:"unpaid_leave_days"`
	OvertimeHours           decimal.Decimal       `json:"overtime_hours"`
	BaseSalaryActual        decimal.Decimal       `json:"base_salary_actual"`
	HousingAllowance        decimal.Decimal       `json:"housing_allowance"`
	FoodAllowance           decimal.Decimal       `json:"food_allowance"`
	ChildAllowance          decimal.Decimal       `json:"child_allowance"`
	TransportationAllowance decimal.Decimal       `json:"transportation_allowance"`
	OvertimeAmount          decimal.Decimal       `json:"overtime_amount"`
	Bonus                   decimal.Decimal       `json:"bonus"`
	TotalEarnings           decimal.Decimal       `json:"total_earnings"`
	InsuranceEmployeeShare  decimal.Decimal       `json:"insurance_employee_share"`
	InsuranceEmployerShare  decimal.Decimal       `json:"insurance_employer_share"`
	UnemploymentInsurance   decimal.Decimal       `json:"unemployment_insurance"`
	Tax                     decimal.Decimal       `json:"tax"`
	LoanDeduction           decimal.Decimal       `json:"loan_deduction"`
	AdvanceDeduction        decimal.Decimal       `json:"advance_deduction"`
	OtherDeductions         []OtherDeductionDTO   `json:"other_deductions"`
	TotalDeductions         decimal.Decimal       `json:"total_deductions"`
	NetPayable              decimal.Decimal       `json:"net_payable"`
	Status                  string                `json:"status"`
	PaymentMethod           *string               `json:"payment_method"`
	PaymentDate             *string               `json:"payment_date"`
	PaymentRef              string                `json:"payment_ref"`
	PaidAt                  *string               `json:"paid_at"`
	Notes                   string                `json:"notes"`
	CreatedAt               string                `json:"created_at"`
}

func ToSlipResponse(s *domain.PayrollSlip) SlipResponse {
	ods := make([]OtherDeductionDTO, 0, len(s.OtherDeductions))
	for _, d := range s.OtherDeductions {
		ods = append(ods, OtherDeductionDTO{Title: d.Title, Amount: d.Amount})
	}
	var paymentDate, paidAt *string
	if s.PaymentDate != nil {
		x := s.PaymentDate.Format("2006-01-02")
		paymentDate = &x
	}
	if s.PaidAt != nil {
		x := s.PaidAt.Format(time.RFC3339)
		paidAt = &x
	}
	return SlipResponse{
		ID:                      s.ID.String(),
		PeriodID:                s.PeriodID.String(),
		PeriodNo:                s.PeriodNo,
		PeriodYearJalali:        s.PeriodYearJalali,
		PeriodMonthJalali:       s.PeriodMonthJalali,
		EmployeeID:              s.EmployeeID.String(),
		EmployeeName:            s.EmployeeName,
		EmployeePersonnelCode:   s.EmployeePersonnelCode,
		EmployeeBankSheba:       s.EmployeeBankSheba,
		ContractID:              s.ContractID.String(),
		ContractNo:              s.ContractNo,
		SlipNo:                  s.SlipNo,
		WorkingDays:             s.WorkingDays,
		VacationDays:            s.VacationDays,
		SickDays:                s.SickDays,
		UnpaidLeaveDays:         s.UnpaidLeaveDays,
		OvertimeHours:           s.OvertimeHours,
		BaseSalaryActual:        s.BaseSalaryActual,
		HousingAllowance:        s.HousingAllowance,
		FoodAllowance:           s.FoodAllowance,
		ChildAllowance:          s.ChildAllowance,
		TransportationAllowance: s.TransportationAllowance,
		OvertimeAmount:          s.OvertimeAmount,
		Bonus:                   s.Bonus,
		TotalEarnings:           s.TotalEarnings,
		InsuranceEmployeeShare:  s.InsuranceEmployeeShare,
		InsuranceEmployerShare:  s.InsuranceEmployerShare,
		UnemploymentInsurance:   s.UnemploymentInsurance,
		Tax:                     s.Tax,
		LoanDeduction:           s.LoanDeduction,
		AdvanceDeduction:        s.AdvanceDeduction,
		OtherDeductions:         ods,
		TotalDeductions:         s.TotalDeductions,
		NetPayable:              s.NetPayable,
		Status:                  string(s.Status),
		PaymentMethod:           strPtrFromEnum(s.PaymentMethod),
		PaymentDate:             paymentDate,
		PaymentRef:              s.PaymentRef,
		PaidAt:                  paidAt,
		Notes:                   s.Notes,
		CreatedAt:               s.CreatedAt.Format(time.RFC3339),
	}
}

type BatchCalculateResponse struct {
	PeriodID string   `json:"period_id"`
	Created  int      `json:"created"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors"`
}

// ── Loans ────────────────────────────────────────────────────────

type CreateLoanRequest struct {
	EmployeeID        uuid.UUID         `json:"employee_id"        validate:"required"`
	LoanNo            string            `json:"loan_no"`
	LoanType          domain.LoanType   `json:"loan_type"`
	PrincipalAmount   decimal.Decimal   `json:"principal_amount"   validate:"required"`
	InstallmentAmount decimal.Decimal   `json:"installment_amount" validate:"required"`
	InstallmentCount  int               `json:"installment_count"  validate:"required"`
	StartDate         time.Time         `json:"start_date"         validate:"required"`
	Notes             string            `json:"notes"`
}

type UpdateLoanRequest struct {
	LoanType          domain.LoanType `json:"loan_type"`
	InstallmentAmount decimal.Decimal `json:"installment_amount" validate:"required"`
	InstallmentCount  int             `json:"installment_count"  validate:"required"`
	StartDate         time.Time       `json:"start_date"         validate:"required"`
	Notes             string          `json:"notes"`
}

type LoanResponse struct {
	ID                    string          `json:"id"`
	EmployeeID            string          `json:"employee_id"`
	EmployeeName          string          `json:"employee_name"`
	EmployeePersonnelCode string          `json:"employee_personnel_code"`
	LoanNo                string          `json:"loan_no"`
	LoanType              string          `json:"loan_type"`
	PrincipalAmount       decimal.Decimal `json:"principal_amount"`
	InstallmentAmount     decimal.Decimal `json:"installment_amount"`
	InstallmentCount      int             `json:"installment_count"`
	PaidInstallments      int             `json:"paid_installments"`
	RemainingInstallments int             `json:"remaining_installments"`
	RemainingAmount       decimal.Decimal `json:"remaining_amount"`
	StartDate             string          `json:"start_date"`
	Status                string          `json:"status"`
	Notes                 string          `json:"notes"`
	CreatedAt             string          `json:"created_at"`
}

func ToLoanResponse(l *domain.Loan) LoanResponse {
	return LoanResponse{
		ID:                    l.ID.String(),
		EmployeeID:            l.EmployeeID.String(),
		EmployeeName:          l.EmployeeName,
		EmployeePersonnelCode: l.EmployeePersonnelCode,
		LoanNo:                l.LoanNo,
		LoanType:              string(l.LoanType),
		PrincipalAmount:       l.PrincipalAmount,
		InstallmentAmount:     l.InstallmentAmount,
		InstallmentCount:      l.InstallmentCount,
		PaidInstallments:      l.PaidInstallments,
		RemainingInstallments: l.RemainingInstallments(),
		RemainingAmount:       l.RemainingAmount(),
		StartDate:             l.StartDate.Format("2006-01-02"),
		Status:                string(l.Status),
		Notes:                 l.Notes,
		CreatedAt:             l.CreatedAt.Format(time.RFC3339),
	}
}
