package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type LoanUseCase struct {
	repo      domain.LoanRepository
	employees domain.EmployeeRepository
}

func NewLoanUseCase(repo domain.LoanRepository, employees domain.EmployeeRepository) *LoanUseCase {
	return &LoanUseCase{repo: repo, employees: employees}
}

func (uc *LoanUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateLoanInput) (*domain.Loan, error) {
	if in.EmployeeID == uuid.Nil {
		return nil, apperror.New("INVALID_EMPLOYEE", "پرسنل الزامی است", 400)
	}
	if in.PrincipalAmount.IsZero() || in.PrincipalAmount.IsNegative() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ اصل وام باید مثبت باشد", 400)
	}
	if in.InstallmentAmount.IsZero() || in.InstallmentAmount.IsNegative() {
		return nil, apperror.New("INVALID_INSTALLMENT",
			"مبلغ هر قسط باید مثبت باشد", 400)
	}
	if in.InstallmentCount < 1 {
		return nil, apperror.New("INVALID_COUNT", "تعداد اقساط باید حداقل ۱ باشد", 400)
	}
	if in.StartDate.IsZero() {
		return nil, apperror.New("INVALID_DATE", "تاریخ شروع وام الزامی است", 400)
	}

	// چک: تعداد × مبلغ قسط ≈ اصل (با ۵٪ تلرانس)
	totalInstallments := in.InstallmentAmount.Mul(decimalFromInt(in.InstallmentCount))
	diff := totalInstallments.Sub(in.PrincipalAmount).Abs()
	tolerance := in.PrincipalAmount.Mul(decimalFromFloat(0.05))
	if diff.GreaterThan(tolerance) {
		return nil, apperror.New("INSTALLMENT_MISMATCH",
			"مجموع اقساط (تعداد × مبلغ قسط) باید نزدیک به اصل وام باشد", 400)
	}

	// چک وجود پرسنل
	if _, err := uc.employees.GetByID(ctx, tenantID, in.EmployeeID); err != nil {
		return nil, err
	}

	loanNo := strings.TrimSpace(in.LoanNo)
	if loanNo == "" {
		var err error
		loanNo, err = uc.repo.NextLoanNo(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	} else {
		existing, err := uc.repo.GetByLoanNo(ctx, tenantID, loanNo)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, apperror.New("LOAN_NO_TAKEN",
				"این شماره وام قبلاً ثبت شده است", 409)
		}
	}

	if in.LoanType == "" {
		in.LoanType = domain.LoanPersonal
	}

	l := &domain.Loan{
		TenantID:          tenantID,
		EmployeeID:        in.EmployeeID,
		LoanNo:            loanNo,
		LoanType:          in.LoanType,
		PrincipalAmount:   in.PrincipalAmount,
		InstallmentAmount: in.InstallmentAmount,
		InstallmentCount:  in.InstallmentCount,
		PaidInstallments:  0,
		StartDate:         in.StartDate,
		Status:            domain.LoanActive,
		Notes:             in.Notes,
	}
	if err := uc.repo.Create(ctx, l); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, l.ID)
}

func (uc *LoanUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdateLoanInput) (*domain.Loan, error) {
	l, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if l.Status != domain.LoanActive {
		return nil, apperror.New("LOAN_NOT_ACTIVE",
			"فقط وام‌های فعال قابل ویرایش هستند", 400)
	}
	if in.InstallmentAmount.IsZero() || in.InstallmentAmount.IsNegative() {
		return nil, apperror.New("INVALID_INSTALLMENT", "مبلغ هر قسط باید مثبت باشد", 400)
	}
	if in.InstallmentCount < l.PaidInstallments {
		return nil, apperror.New("INVALID_COUNT",
			"تعداد اقساط نمی‌تواند کمتر از تعداد قسط‌های پرداخت‌شده باشد", 400)
	}
	l.LoanType = in.LoanType
	l.InstallmentAmount = in.InstallmentAmount
	l.InstallmentCount = in.InstallmentCount
	l.StartDate = in.StartDate
	l.Notes = in.Notes
	if err := uc.repo.Update(ctx, l); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *LoanUseCase) Cancel(ctx context.Context, tenantID, id uuid.UUID) error {
	l, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if l.Status != domain.LoanActive {
		return apperror.New("LOAN_NOT_ACTIVE", "فقط وام‌های فعال قابل لغو هستند", 400)
	}
	return uc.repo.UpdateStatus(ctx, tenantID, id, domain.LoanCancelled)
}

func (uc *LoanUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *LoanUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Loan, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *LoanUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.LoanListFilter) ([]*domain.Loan, int64, error) {
	return uc.repo.List(ctx, tenantID, filter)
}

func (uc *LoanUseCase) ListActiveByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID) ([]*domain.Loan, error) {
	return uc.repo.ListActiveByEmployee(ctx, tenantID, employeeID)
}
