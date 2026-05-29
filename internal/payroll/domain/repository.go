package domain

import (
	"context"

	"github.com/google/uuid"
)

type DepartmentRepository interface {
	Create(ctx context.Context, d *Department) error
	Update(ctx context.Context, d *Department) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Department, error)
	GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*Department, error)
	List(ctx context.Context, tenantID uuid.UUID, includeInactive bool) ([]*Department, error)
}

type PositionRepository interface {
	Create(ctx context.Context, p *Position) error
	Update(ctx context.Context, p *Position) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Position, error)
	GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*Position, error)
	List(ctx context.Context, tenantID uuid.UUID, includeInactive bool) ([]*Position, error)
}

type EmployeeRepository interface {
	Create(ctx context.Context, e *Employee) error
	Update(ctx context.Context, e *Employee) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status EmployeeStatus) error
	Terminate(ctx context.Context, tenantID, id uuid.UUID, in TerminateEmployeeInput) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Employee, error)
	GetByPersonnelCode(ctx context.Context, tenantID uuid.UUID, code string) (*Employee, error)
	GetByNationalID(ctx context.Context, tenantID uuid.UUID, nationalID string) (*Employee, error)
	List(ctx context.Context, tenantID uuid.UUID, filter EmployeeListFilter) ([]*Employee, int64, error)
	NextPersonnelCode(ctx context.Context, tenantID uuid.UUID) (string, error)
}

type PayrollSettingsRepository interface {
	GetByYear(ctx context.Context, tenantID uuid.UUID, year int) (*PayrollSettings, error)
	Upsert(ctx context.Context, s *PayrollSettings) error
	List(ctx context.Context, tenantID uuid.UUID) ([]*PayrollSettings, error)
}

type ContractRepository interface {
	Create(ctx context.Context, c *EmploymentContract) error
	Update(ctx context.Context, c *EmploymentContract) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*EmploymentContract, error)
	GetByContractNo(ctx context.Context, tenantID uuid.UUID, contractNo string) (*EmploymentContract, error)
	List(ctx context.Context, tenantID uuid.UUID, filter ContractListFilter) ([]*EmploymentContract, int64, error)
	ListByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID) ([]*EmploymentContract, error)
	GetActiveByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID) (*EmploymentContract, error)
	DeactivateOthers(ctx context.Context, tenantID, employeeID, exceptContractID uuid.UUID) error
	NextContractNo(ctx context.Context, tenantID uuid.UUID) (string, error)
}

type PeriodRepository interface {
	Create(ctx context.Context, p *PayrollPeriod) error
	Update(ctx context.Context, p *PayrollPeriod) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*PayrollPeriod, error)
	GetByYearMonth(ctx context.Context, tenantID uuid.UUID, year, month int) (*PayrollPeriod, error)
	List(ctx context.Context, tenantID uuid.UUID, filter PeriodListFilter) ([]*PayrollPeriod, int64, error)
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status PayrollPeriodStatus) error
	SetJournalEntry(ctx context.Context, tenantID, id uuid.UUID, journalEntryID *uuid.UUID) error
}

type SlipRepository interface {
	Create(ctx context.Context, s *PayrollSlip) error
	Update(ctx context.Context, s *PayrollSlip) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*PayrollSlip, error)
	GetByPeriodEmployee(ctx context.Context, tenantID, periodID, employeeID uuid.UUID) (*PayrollSlip, error)
	List(ctx context.Context, tenantID uuid.UUID, filter SlipListFilter) ([]*PayrollSlip, int64, error)
	ListByPeriod(ctx context.Context, tenantID, periodID uuid.UUID) ([]*PayrollSlip, error)
	DeleteByPeriod(ctx context.Context, tenantID, periodID uuid.UUID) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status PayrollSlipStatus) error
	MarkPaid(ctx context.Context, tenantID, id uuid.UUID, in PaySlipInput) error
	NextSlipNo(ctx context.Context, tenantID uuid.UUID) (string, error)
}

type LoanRepository interface {
	Create(ctx context.Context, l *Loan) error
	Update(ctx context.Context, l *Loan) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Loan, error)
	GetByLoanNo(ctx context.Context, tenantID uuid.UUID, loanNo string) (*Loan, error)
	List(ctx context.Context, tenantID uuid.UUID, filter LoanListFilter) ([]*Loan, int64, error)
	ListActiveByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID) ([]*Loan, error)
	IncrementPaidInstallments(ctx context.Context, tenantID, id uuid.UUID) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status LoanStatus) error
	NextLoanNo(ctx context.Context, tenantID uuid.UUID) (string, error)
}
