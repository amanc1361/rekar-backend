package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/payroll/usecase/calculation"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CalculatorUseCase — محاسبه‌ی نمونه فیش حقوقی (preview)
type CalculatorUseCase struct {
	contracts domain.ContractRepository
	employees domain.EmployeeRepository
	settings  domain.PayrollSettingsRepository
}

func NewCalculatorUseCase(
	contracts domain.ContractRepository,
	employees domain.EmployeeRepository,
	settings domain.PayrollSettingsRepository,
) *CalculatorUseCase {
	return &CalculatorUseCase{contracts: contracts, employees: employees, settings: settings}
}

// PreviewInput — ورودی preview
type PreviewInput struct {
	EmployeeID       uuid.UUID
	ContractID       *uuid.UUID // اگر nil، حکم فعال پرسنل استفاده می‌شود
	Year             int        // سال جلالی برای settings (پیش‌فرض ۱۴۰۴)
	WorkingDays      decimal.Decimal
	VacationDays     decimal.Decimal
	SickDays         decimal.Decimal
	UnpaidLeaveDays  decimal.Decimal
	OvertimeHours    decimal.Decimal
	Bonus            decimal.Decimal
	LoanDeduction    decimal.Decimal
	AdvanceDeduction decimal.Decimal
	OtherDeductions  decimal.Decimal
}

// PreviewOutput — خروجی preview + اطلاعات context
type PreviewOutput struct {
	Result   calculation.Result
	Employee *domain.Employee
	Contract *domain.EmploymentContract
	Settings *domain.PayrollSettings
}

func (uc *CalculatorUseCase) Preview(ctx context.Context, tenantID uuid.UUID, in PreviewInput) (*PreviewOutput, error) {
	if in.EmployeeID == uuid.Nil {
		return nil, apperror.New("INVALID_EMPLOYEE", "پرسنل الزامی است", 400)
	}

	emp, err := uc.employees.GetByID(ctx, tenantID, in.EmployeeID)
	if err != nil {
		return nil, err
	}

	// انتخاب حکم
	var contract *domain.EmploymentContract
	if in.ContractID != nil {
		contract, err = uc.contracts.GetByID(ctx, tenantID, *in.ContractID)
		if err != nil {
			return nil, err
		}
	} else {
		contract, err = uc.contracts.GetActiveByEmployee(ctx, tenantID, in.EmployeeID)
		if err != nil {
			return nil, err
		}
		if contract == nil {
			return nil, apperror.New("NO_ACTIVE_CONTRACT",
				"این پرسنل حکم فعالی ندارد — ابتدا یک حکم برای او صادر کنید", 400)
		}
	}

	// settings
	year := in.Year
	if year == 0 {
		year = 1404
	}
	settings, err := uc.settings.GetByYear(ctx, tenantID, year)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		// fallback به defaults — تا کاربر بتواند preview ببیند حتی اگر settings ذخیره نکرده باشد
		settings = domain.DefaultSettings1404()
		settings.YearJalali = year
		settings.TenantID = tenantID
	}

	// چک: روزهای کار + مرخصی نباید بیشتر از روزهای ماه باشد
	workingDaysPerMonth := decimal.NewFromInt(int64(contract.WorkingDaysPerMonth))
	if workingDaysPerMonth.IsZero() {
		workingDaysPerMonth = decimal.NewFromInt(30)
	}
	totalDays := in.WorkingDays.Add(in.VacationDays).Add(in.SickDays).Add(in.UnpaidLeaveDays)
	if totalDays.GreaterThan(workingDaysPerMonth) {
		return nil, apperror.New("DAYS_EXCEED_MONTH",
			"مجموع روزهای کار + مرخصی نمی‌تواند از روزهای ماه بیشتر باشد", 400)
	}
	if in.WorkingDays.IsNegative() || in.VacationDays.IsNegative() ||
		in.SickDays.IsNegative() || in.UnpaidLeaveDays.IsNegative() {
		return nil, apperror.New("INVALID_DAYS", "روزها نمی‌تواند منفی باشد", 400)
	}
	if in.OvertimeHours.IsNegative() {
		return nil, apperror.New("INVALID_OVERTIME", "ساعات اضافه‌کار نمی‌تواند منفی باشد", 400)
	}

	r := calculation.Calculate(calculation.Input{
		Contract:         contract,
		Settings:         settings,
		Employee:         emp,
		WorkingDays:      in.WorkingDays,
		VacationDays:     in.VacationDays,
		SickDays:         in.SickDays,
		UnpaidLeaveDays:  in.UnpaidLeaveDays,
		OvertimeHours:    in.OvertimeHours,
		Bonus:            in.Bonus,
		LoanDeduction:    in.LoanDeduction,
		AdvanceDeduction: in.AdvanceDeduction,
		OtherDeductions:  in.OtherDeductions,
	})

	return &PreviewOutput{
		Result:   r,
		Employee: emp,
		Contract: contract,
		Settings: settings,
	}, nil
}
