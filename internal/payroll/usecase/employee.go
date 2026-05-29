package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type EmployeeUseCase struct {
	repo domain.EmployeeRepository
}

func NewEmployeeUseCase(repo domain.EmployeeRepository) *EmployeeUseCase {
	return &EmployeeUseCase{repo: repo}
}

func validateNationalID(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 10 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	// چک ساده — همه‌ی ارقام یکسان نباشد
	allSame := true
	for i := 1; i < 10; i++ {
		if s[i] != s[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return false
	}
	// محاسبه‌ی رقم کنترل (الگوریتم کد ملی ایران)
	sum := 0
	for i := 0; i < 9; i++ {
		sum += int(s[i]-'0') * (10 - i)
	}
	rem := sum % 11
	check := int(s[9] - '0')
	if rem < 2 {
		return check == rem
	}
	return check == 11-rem
}

func (uc *EmployeeUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateEmployeeInput) (*domain.Employee, error) {
	if strings.TrimSpace(in.FirstName) == "" {
		return nil, apperror.New("INVALID_FIRST_NAME", "نام الزامی است", 400)
	}
	if strings.TrimSpace(in.LastName) == "" {
		return nil, apperror.New("INVALID_LAST_NAME", "نام خانوادگی الزامی است", 400)
	}
	if strings.TrimSpace(in.NationalID) == "" {
		return nil, apperror.New("INVALID_NATIONAL_ID", "کد ملی الزامی است", 400)
	}
	if !validateNationalID(in.NationalID) {
		return nil, apperror.New("INVALID_NATIONAL_ID", "کد ملی نامعتبر است", 400)
	}
	if in.HireDate.IsZero() {
		return nil, apperror.New("INVALID_HIRE_DATE", "تاریخ استخدام الزامی است", 400)
	}

	// چک یکتایی کد ملی
	existingByNID, err := uc.repo.GetByNationalID(ctx, tenantID, in.NationalID)
	if err != nil {
		return nil, err
	}
	if existingByNID != nil {
		return nil, apperror.New("NATIONAL_ID_TAKEN", "این کد ملی قبلاً ثبت شده است", 409)
	}

	// تولید کد پرسنلی اگر خالی است
	code := strings.TrimSpace(in.PersonnelCode)
	if code == "" {
		code, err = uc.repo.NextPersonnelCode(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	} else {
		existing, err := uc.repo.GetByPersonnelCode(ctx, tenantID, code)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, apperror.New("CODE_TAKEN", "این کد پرسنلی قبلاً وجود دارد", 409)
		}
	}

	e := &domain.Employee{
		TenantID:       tenantID,
		PersonnelCode:  code,
		NationalID:     strings.TrimSpace(in.NationalID),
		FirstName:      strings.TrimSpace(in.FirstName),
		LastName:       strings.TrimSpace(in.LastName),
		FatherName:     in.FatherName,
		BirthDate:      in.BirthDate,
		Gender:         in.Gender,
		MaritalStatus:  in.MaritalStatus,
		DependentCount: in.DependentCount,
		ChildCount:     in.ChildCount,
		Phone:          in.Phone,
		Email:          in.Email,
		Address:        in.Address,
		BankName:       in.BankName,
		BankAccountNo:  in.BankAccountNo,
		BankSheba:      in.BankSheba,
		InsuranceNo:    in.InsuranceNo,
		TaxFileNo:      in.TaxFileNo,
		HireDate:       in.HireDate,
		Status:         domain.EmployeeActive,
		DepartmentID:   in.DepartmentID,
		PositionID:     in.PositionID,
		Notes:          in.Notes,
	}
	if err := uc.repo.Create(ctx, e); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, e.ID)
}

func (uc *EmployeeUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdateEmployeeInput) (*domain.Employee, error) {
	e, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.FirstName) == "" {
		return nil, apperror.New("INVALID_FIRST_NAME", "نام الزامی است", 400)
	}
	if strings.TrimSpace(in.LastName) == "" {
		return nil, apperror.New("INVALID_LAST_NAME", "نام خانوادگی الزامی است", 400)
	}
	e.FirstName = strings.TrimSpace(in.FirstName)
	e.LastName = strings.TrimSpace(in.LastName)
	e.FatherName = in.FatherName
	e.BirthDate = in.BirthDate
	e.Gender = in.Gender
	e.MaritalStatus = in.MaritalStatus
	e.DependentCount = in.DependentCount
	e.ChildCount = in.ChildCount
	e.Phone = in.Phone
	e.Email = in.Email
	e.Address = in.Address
	e.BankName = in.BankName
	e.BankAccountNo = in.BankAccountNo
	e.BankSheba = in.BankSheba
	e.InsuranceNo = in.InsuranceNo
	e.TaxFileNo = in.TaxFileNo
	e.DepartmentID = in.DepartmentID
	e.PositionID = in.PositionID
	e.Notes = in.Notes
	if err := uc.repo.Update(ctx, e); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *EmployeeUseCase) Terminate(ctx context.Context, tenantID, id uuid.UUID, in domain.TerminateEmployeeInput) error {
	e, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if e.Status == domain.EmployeeTerminated {
		return apperror.New("ALREADY_TERMINATED", "این پرسنل قبلاً اخراج/پایان همکاری ثبت شده است", 400)
	}
	if in.TerminationDate.IsZero() {
		return apperror.New("INVALID_DATE", "تاریخ پایان همکاری الزامی است", 400)
	}
	return uc.repo.Terminate(ctx, tenantID, id, in)
}

func (uc *EmployeeUseCase) Activate(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.UpdateStatus(ctx, tenantID, id, domain.EmployeeActive)
}

func (uc *EmployeeUseCase) Deactivate(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.UpdateStatus(ctx, tenantID, id, domain.EmployeeInactive)
}

func (uc *EmployeeUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *EmployeeUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Employee, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *EmployeeUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.EmployeeListFilter) ([]*domain.Employee, int64, error) {
	return uc.repo.List(ctx, tenantID, filter)
}
