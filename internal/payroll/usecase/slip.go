package usecase

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/payroll/usecase/calculation"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type SlipUseCase struct {
	slips     domain.SlipRepository
	periods   domain.PeriodRepository
	contracts domain.ContractRepository
	employees domain.EmployeeRepository
	settings  domain.PayrollSettingsRepository
	loans     domain.LoanRepository // اختیاری — اگر nil، بدون مدیریت وام
}

func NewSlipUseCase(
	slips domain.SlipRepository,
	periods domain.PeriodRepository,
	contracts domain.ContractRepository,
	employees domain.EmployeeRepository,
	settings domain.PayrollSettingsRepository,
	loans domain.LoanRepository,
) *SlipUseCase {
	return &SlipUseCase{
		slips: slips, periods: periods,
		contracts: contracts, employees: employees, settings: settings,
		loans: loans,
	}
}

// Create — ایجاد فیش با محاسبه‌ی کامل
func (uc *SlipUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateSlipInput) (*domain.PayrollSlip, error) {
	period, err := uc.periods.GetByID(ctx, tenantID, in.PeriodID)
	if err != nil {
		return nil, err
	}
	if period.Status == domain.PeriodFinalized {
		return nil, apperror.New("PERIOD_FINALIZED",
			"دوره قطعی شده — افزودن فیش جدید ممکن نیست", 409)
	}

	emp, err := uc.employees.GetByID(ctx, tenantID, in.EmployeeID)
	if err != nil {
		return nil, err
	}

	// چک تکراری نبودن فیش
	existing, err := uc.slips.GetByPeriodEmployee(ctx, tenantID, in.PeriodID, in.EmployeeID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperror.New("SLIP_EXISTS",
			"برای این پرسنل در این دوره قبلاً فیش صادر شده است", 409)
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
				"این پرسنل حکم فعالی ندارد", 400)
		}
	}

	// settings سال دوره
	settings, err := uc.settings.GetByYear(ctx, tenantID, period.YearJalali)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		settings = domain.DefaultSettings1404()
		settings.YearJalali = period.YearJalali
		settings.TenantID = tenantID
	}

	// auto-apply active loans — اگر کاربر loan_deduction را خالی گذاشته
	if in.LoanDeduction.IsZero() && uc.loans != nil {
		loans, err := uc.loans.ListActiveByEmployee(ctx, tenantID, in.EmployeeID)
		if err == nil {
			autoLoanDed := decimal.Zero
			for _, l := range loans {
				autoLoanDed = autoLoanDed.Add(l.InstallmentAmount)
			}
			in.LoanDeduction = autoLoanDed
		}
	}

	// محاسبه
	otherDedTotal := decimal.Zero
	for _, d := range in.OtherDeductions {
		otherDedTotal = otherDedTotal.Add(d.Amount)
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
		OtherDeductions:  otherDedTotal,
	})

	// تولید شماره
	slipNo, err := uc.slips.NextSlipNo(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	if in.OtherDeductions == nil {
		in.OtherDeductions = []domain.OtherDeductionEntry{}
	}

	s := &domain.PayrollSlip{
		TenantID:                tenantID,
		PeriodID:                in.PeriodID,
		EmployeeID:              in.EmployeeID,
		ContractID:              contract.ID,
		SlipNo:                  slipNo,
		WorkingDays:             r.WorkingDays,
		VacationDays:            in.VacationDays,
		SickDays:                in.SickDays,
		UnpaidLeaveDays:         in.UnpaidLeaveDays,
		OvertimeHours:           r.OvertimeHours,
		BaseSalaryActual:        r.BaseSalaryActual,
		HousingAllowance:        r.HousingAllowance,
		FoodAllowance:           r.FoodAllowance,
		ChildAllowance:          r.ChildAllowance,
		TransportationAllowance: r.TransportationAllowance,
		OvertimeAmount:          r.OvertimeAmount,
		Bonus:                   r.Bonus,
		OtherEarnings:           []domain.OtherEarning{}, // در نسخه فعلی خالی
		TotalEarnings:           r.TotalEarnings,
		InsuranceEmployeeShare:  r.InsuranceEmployeeShare,
		InsuranceEmployerShare:  r.InsuranceEmployerShare,
		UnemploymentInsurance:   r.UnemploymentInsurance,
		Tax:                     r.Tax,
		LoanDeduction:           r.LoanDeduction,
		AdvanceDeduction:        r.AdvanceDeduction,
		OtherDeductions:         in.OtherDeductions,
		TotalDeductions:         r.TotalDeductions,
		NetPayable:              r.NetPayable,
		Status:                  domain.SlipDraft,
		Notes:                   in.Notes,
	}
	if err := uc.slips.Create(ctx, s); err != nil {
		return nil, err
	}

	// اگر دوره open بود به calculated تغییر می‌کنیم
	if period.Status == domain.PeriodOpen {
		_ = uc.periods.UpdateStatus(ctx, tenantID, period.ID, domain.PeriodCalculated)
	}

	return uc.slips.GetByID(ctx, tenantID, s.ID)
}

// Update — ویرایش فیش (روزها/کسورات) با محاسبه مجدد
func (uc *SlipUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdateSlipInput) (*domain.PayrollSlip, error) {
	s, err := uc.slips.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if s.Status == domain.SlipPaid {
		return nil, apperror.New("SLIP_PAID", "فیش پرداخت‌شده قابل ویرایش نیست", 409)
	}
	period, err := uc.periods.GetByID(ctx, tenantID, s.PeriodID)
	if err != nil {
		return nil, err
	}
	if period.Status == domain.PeriodFinalized {
		return nil, apperror.New("PERIOD_FINALIZED",
			"دوره قطعی شده — ویرایش فیش ممکن نیست", 409)
	}

	contract, err := uc.contracts.GetByID(ctx, tenantID, s.ContractID)
	if err != nil {
		return nil, err
	}
	emp, err := uc.employees.GetByID(ctx, tenantID, s.EmployeeID)
	if err != nil {
		return nil, err
	}
	settings, err := uc.settings.GetByYear(ctx, tenantID, period.YearJalali)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		settings = domain.DefaultSettings1404()
		settings.YearJalali = period.YearJalali
		settings.TenantID = tenantID
	}

	otherDedTotal := decimal.Zero
	for _, d := range in.OtherDeductions {
		otherDedTotal = otherDedTotal.Add(d.Amount)
	}
	if in.OtherDeductions == nil {
		in.OtherDeductions = []domain.OtherDeductionEntry{}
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
		OtherDeductions:  otherDedTotal,
	})

	s.WorkingDays = r.WorkingDays
	s.VacationDays = in.VacationDays
	s.SickDays = in.SickDays
	s.UnpaidLeaveDays = in.UnpaidLeaveDays
	s.OvertimeHours = r.OvertimeHours
	s.BaseSalaryActual = r.BaseSalaryActual
	s.HousingAllowance = r.HousingAllowance
	s.FoodAllowance = r.FoodAllowance
	s.ChildAllowance = r.ChildAllowance
	s.TransportationAllowance = r.TransportationAllowance
	s.OvertimeAmount = r.OvertimeAmount
	s.Bonus = r.Bonus
	s.TotalEarnings = r.TotalEarnings
	s.InsuranceEmployeeShare = r.InsuranceEmployeeShare
	s.InsuranceEmployerShare = r.InsuranceEmployerShare
	s.UnemploymentInsurance = r.UnemploymentInsurance
	s.Tax = r.Tax
	s.LoanDeduction = r.LoanDeduction
	s.AdvanceDeduction = r.AdvanceDeduction
	s.OtherDeductions = in.OtherDeductions
	s.TotalDeductions = r.TotalDeductions
	s.NetPayable = r.NetPayable
	s.Notes = in.Notes

	if err := uc.slips.Update(ctx, s); err != nil {
		return nil, err
	}
	return uc.slips.GetByID(ctx, tenantID, id)
}

func (uc *SlipUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.slips.Delete(ctx, tenantID, id)
}

func (uc *SlipUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.PayrollSlip, error) {
	return uc.slips.GetByID(ctx, tenantID, id)
}

func (uc *SlipUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.SlipListFilter) ([]*domain.PayrollSlip, int64, error) {
	return uc.slips.List(ctx, tenantID, filter)
}

func (uc *SlipUseCase) ListByPeriod(ctx context.Context, tenantID, periodID uuid.UUID) ([]*domain.PayrollSlip, error) {
	return uc.slips.ListByPeriod(ctx, tenantID, periodID)
}

// MarkPaid — ثبت پرداخت
func (uc *SlipUseCase) MarkPaid(ctx context.Context, tenantID, id uuid.UUID, in domain.PaySlipInput) error {
	s, err := uc.slips.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if s.Status == domain.SlipPaid {
		return apperror.New("ALREADY_PAID", "این فیش قبلاً پرداخت شده است", 400)
	}
	if s.Status == domain.SlipDraft {
		return apperror.New("DRAFT_SLIP",
			"ابتدا دوره را قطعی کنید سپس فیش را پرداخت کنید", 400)
	}
	if in.PaymentDate.IsZero() {
		in.PaymentDate = time.Now()
	}

	if err := uc.slips.MarkPaid(ctx, tenantID, id, in); err != nil {
		return err
	}

	// افزایش paid_installments برای وام‌های فعال پرسنل
	// (در نسخه ساده، یک قسط برای هر وام فعال در نظر گرفته می‌شود؛
	//  ادغام دقیق‌تر در آینده با ذخیره loan_id در slip امکان‌پذیر است)
	if uc.loans != nil && s.LoanDeduction.IsPositive() {
		loans, err := uc.loans.ListActiveByEmployee(ctx, tenantID, s.EmployeeID)
		if err == nil {
			for _, l := range loans {
				_ = uc.loans.IncrementPaidInstallments(ctx, tenantID, l.ID)
			}
		}
	}

	return nil
}

// ── BatchCalculate — مهم‌ترین قسمت Session D ─────────────────────
//
// برای هر پرسنل فعالی که حکم فعال دارد، یک فیش با روزهای پیش‌فرض می‌سازد.
// قبل از اجرا، اگر دوره قبلاً محاسبه شده، فیش‌های draft را پاک می‌کند.

type BatchCalculateResult struct {
	Created   int
	Skipped   int
	Errors    []string
	PeriodID  uuid.UUID
}

func (uc *SlipUseCase) BatchCalculate(ctx context.Context, tenantID, periodID uuid.UUID) (*BatchCalculateResult, error) {
	period, err := uc.periods.GetByID(ctx, tenantID, periodID)
	if err != nil {
		return nil, err
	}
	if period.Status == domain.PeriodFinalized {
		return nil, apperror.New("PERIOD_FINALIZED",
			"دوره قطعی شده — محاسبه مجدد ممکن نیست", 409)
	}

	// پاک کردن فیش‌های draft قبلی (فقط آنها — finalized/paid حفظ می‌شوند)
	if err := uc.slips.DeleteByPeriod(ctx, tenantID, periodID); err != nil {
		return nil, err
	}

	// لیست پرسنل فعال
	activeStatus := domain.EmployeeActive
	emps, _, err := uc.employees.List(ctx, tenantID, domain.EmployeeListFilter{
		Status:  &activeStatus,
		PerPage: 1000,
	})
	if err != nil {
		return nil, err
	}

	result := &BatchCalculateResult{PeriodID: periodID, Errors: []string{}}

	for _, e := range emps {
		// فیش از قبل برای این پرسنل وجود دارد (finalized/paid)؟
		existing, err := uc.slips.GetByPeriodEmployee(ctx, tenantID, periodID, e.ID)
		if err != nil {
			result.Errors = append(result.Errors, e.FullName+": "+err.Error())
			continue
		}
		if existing != nil {
			result.Skipped++
			continue
		}

		// حکم فعال
		contract, err := uc.contracts.GetActiveByEmployee(ctx, tenantID, e.ID)
		if err != nil {
			result.Errors = append(result.Errors, e.FullName+": "+err.Error())
			continue
		}
		if contract == nil {
			result.Skipped++
			result.Errors = append(result.Errors, e.FullName+": فاقد حکم فعال")
			continue
		}

		// روزهای کاری از حکم
		workingDays := decimal.NewFromInt(int64(contract.WorkingDaysPerMonth))
		if workingDays.IsZero() {
			workingDays = decimal.NewFromInt(30)
		}

		_, err = uc.Create(ctx, tenantID, domain.CreateSlipInput{
			PeriodID:    periodID,
			EmployeeID:  e.ID,
			ContractID:  &contract.ID,
			WorkingDays: workingDays,
		})
		if err != nil {
			result.Errors = append(result.Errors, e.FullName+": "+err.Error())
			continue
		}
		result.Created++
	}

	return result, nil
}
