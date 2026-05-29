package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ContractUseCase struct {
	repo      domain.ContractRepository
	employees domain.EmployeeRepository
}

func NewContractUseCase(repo domain.ContractRepository, employees domain.EmployeeRepository) *ContractUseCase {
	return &ContractUseCase{repo: repo, employees: employees}
}

func (uc *ContractUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateContractInput) (*domain.EmploymentContract, error) {
	if in.EmployeeID == uuid.Nil {
		return nil, apperror.New("INVALID_EMPLOYEE", "پرسنل الزامی است", 400)
	}
	// چک وجود پرسنل
	emp, err := uc.employees.GetByID(ctx, tenantID, in.EmployeeID)
	if err != nil {
		return nil, err
	}
	if emp.Status == domain.EmployeeTerminated {
		return nil, apperror.New("EMPLOYEE_TERMINATED",
			"نمی‌توان برای پرسنل با پایان همکاری حکم صادر کرد", 400)
	}
	if in.StartDate.IsZero() {
		return nil, apperror.New("INVALID_START_DATE", "تاریخ شروع حکم الزامی است", 400)
	}
	if in.EndDate != nil && in.EndDate.Before(in.StartDate) {
		return nil, apperror.New("INVALID_END_DATE",
			"تاریخ پایان نمی‌تواند قبل از تاریخ شروع باشد", 400)
	}
	if in.BaseSalary.IsNegative() {
		return nil, apperror.New("INVALID_SALARY", "حقوق پایه نمی‌تواند منفی باشد", 400)
	}
	if in.WorkingDaysPerMonth <= 0 || in.WorkingDaysPerMonth > 31 {
		return nil, apperror.New("INVALID_WORKING_DAYS", "روزهای کاری ماه باید بین ۱ تا ۳۱ باشد", 400)
	}
	if in.WorkingHoursPerDay.IsNegative() || in.WorkingHoursPerDay.IntPart() > 24 {
		return nil, apperror.New("INVALID_WORKING_HOURS", "ساعات کاری روزانه نامعتبر است", 400)
	}

	// شماره حکم
	contractNo := strings.TrimSpace(in.ContractNo)
	if contractNo == "" {
		contractNo, err = uc.repo.NextContractNo(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	} else {
		existing, err := uc.repo.GetByContractNo(ctx, tenantID, contractNo)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, apperror.New("CONTRACT_NO_TAKEN", "این شماره حکم قبلاً ثبت شده است", 409)
		}
	}

	if in.ContractType == "" {
		in.ContractType = domain.ContractPermanent
	}
	if in.OtherAllowances == nil {
		in.OtherAllowances = []domain.OtherAllowance{}
	}

	c := &domain.EmploymentContract{
		TenantID:                tenantID,
		EmployeeID:              in.EmployeeID,
		ContractNo:              contractNo,
		ContractType:            in.ContractType,
		PositionID:              in.PositionID,
		StartDate:               in.StartDate,
		EndDate:                 in.EndDate,
		WorkingDaysPerMonth:     in.WorkingDaysPerMonth,
		WorkingHoursPerDay:      in.WorkingHoursPerDay,
		BaseSalary:              in.BaseSalary,
		HousingAllowance:        in.HousingAllowance,
		FoodAllowance:           in.FoodAllowance,
		ChildAllowancePerChild:  in.ChildAllowancePerChild,
		TransportationAllowance: in.TransportationAllowance,
		OtherAllowances:         in.OtherAllowances,
		InsuranceIncludes:       in.InsuranceIncludes,
		TaxIncludes:             in.TaxIncludes,
		IsActive:                in.IsActive,
		Notes:                   in.Notes,
	}
	if err := uc.repo.Create(ctx, c); err != nil {
		return nil, err
	}

	// اگر فعال است، بقیه احکام پرسنل را غیرفعال کن
	if c.IsActive {
		if err := uc.repo.DeactivateOthers(ctx, tenantID, c.EmployeeID, c.ID); err != nil {
			return nil, err
		}
	}

	return uc.repo.GetByID(ctx, tenantID, c.ID)
}

func (uc *ContractUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdateContractInput) (*domain.EmploymentContract, error) {
	c, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}

	if in.StartDate.IsZero() {
		return nil, apperror.New("INVALID_START_DATE", "تاریخ شروع حکم الزامی است", 400)
	}
	if in.EndDate != nil && in.EndDate.Before(in.StartDate) {
		return nil, apperror.New("INVALID_END_DATE",
			"تاریخ پایان نمی‌تواند قبل از تاریخ شروع باشد", 400)
	}
	if in.BaseSalary.IsNegative() {
		return nil, apperror.New("INVALID_SALARY", "حقوق پایه نمی‌تواند منفی باشد", 400)
	}
	if in.WorkingDaysPerMonth <= 0 || in.WorkingDaysPerMonth > 31 {
		return nil, apperror.New("INVALID_WORKING_DAYS", "روزهای کاری ماه باید بین ۱ تا ۳۱ باشد", 400)
	}

	c.ContractType = in.ContractType
	c.PositionID = in.PositionID
	c.StartDate = in.StartDate
	c.EndDate = in.EndDate
	c.WorkingDaysPerMonth = in.WorkingDaysPerMonth
	c.WorkingHoursPerDay = in.WorkingHoursPerDay
	c.BaseSalary = in.BaseSalary
	c.HousingAllowance = in.HousingAllowance
	c.FoodAllowance = in.FoodAllowance
	c.ChildAllowancePerChild = in.ChildAllowancePerChild
	c.TransportationAllowance = in.TransportationAllowance
	c.OtherAllowances = in.OtherAllowances
	if c.OtherAllowances == nil {
		c.OtherAllowances = []domain.OtherAllowance{}
	}
	c.InsuranceIncludes = in.InsuranceIncludes
	c.TaxIncludes = in.TaxIncludes

	wasActive := c.IsActive
	c.IsActive = in.IsActive
	c.Notes = in.Notes

	if err := uc.repo.Update(ctx, c); err != nil {
		return nil, err
	}

	// اگر تازه فعال شده، بقیه احکام پرسنل را غیرفعال کن
	if c.IsActive && !wasActive {
		if err := uc.repo.DeactivateOthers(ctx, tenantID, c.EmployeeID, c.ID); err != nil {
			return nil, err
		}
	}

	return uc.repo.GetByID(ctx, tenantID, id)
}

// Activate — فعال کردن این حکم + غیرفعال کردن بقیه احکام پرسنل
func (uc *ContractUseCase) Activate(ctx context.Context, tenantID, id uuid.UUID) error {
	c, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if c.IsActive {
		return nil
	}
	c.IsActive = true
	if err := uc.repo.Update(ctx, c); err != nil {
		return err
	}
	return uc.repo.DeactivateOthers(ctx, tenantID, c.EmployeeID, c.ID)
}

// Deactivate — غیرفعال کردن حکم
func (uc *ContractUseCase) Deactivate(ctx context.Context, tenantID, id uuid.UUID) error {
	c, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if !c.IsActive {
		return nil
	}
	c.IsActive = false
	return uc.repo.Update(ctx, c)
}

func (uc *ContractUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *ContractUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.EmploymentContract, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *ContractUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.ContractListFilter) ([]*domain.EmploymentContract, int64, error) {
	return uc.repo.List(ctx, tenantID, filter)
}

func (uc *ContractUseCase) ListByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID) ([]*domain.EmploymentContract, error) {
	return uc.repo.ListByEmployee(ctx, tenantID, employeeID)
}

func (uc *ContractUseCase) GetActiveByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID) (*domain.EmploymentContract, error) {
	return uc.repo.GetActiveByEmployee(ctx, tenantID, employeeID)
}
