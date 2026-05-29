package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type LoanType string

const (
	LoanSalaryAdvance LoanType = "salary_advance"
	LoanPersonal      LoanType = "personal"
	LoanEmergency     LoanType = "emergency"
	LoanOther         LoanType = "other"
)

type LoanStatus string

const (
	LoanActive    LoanStatus = "active"
	LoanPaidOff   LoanStatus = "paid_off"
	LoanCancelled LoanStatus = "cancelled"
)

type Loan struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	EmployeeID        uuid.UUID
	LoanNo            string
	LoanType          LoanType
	PrincipalAmount   decimal.Decimal
	InstallmentAmount decimal.Decimal
	InstallmentCount  int
	PaidInstallments  int
	StartDate         time.Time
	Status            LoanStatus
	Notes             string
	CreatedAt         time.Time
	UpdatedAt         time.Time

	// joined
	EmployeeName          string
	EmployeePersonnelCode string
}

// RemainingAmount — مانده اقساط (محاسبه)
func (l *Loan) RemainingAmount() decimal.Decimal {
	remaining := l.InstallmentCount - l.PaidInstallments
	if remaining <= 0 {
		return decimal.Zero
	}
	return l.InstallmentAmount.Mul(decimal.NewFromInt(int64(remaining)))
}

// RemainingInstallments — تعداد اقساط مانده
func (l *Loan) RemainingInstallments() int {
	r := l.InstallmentCount - l.PaidInstallments
	if r < 0 {
		return 0
	}
	return r
}

type CreateLoanInput struct {
	EmployeeID        uuid.UUID
	LoanNo            string
	LoanType          LoanType
	PrincipalAmount   decimal.Decimal
	InstallmentAmount decimal.Decimal
	InstallmentCount  int
	StartDate         time.Time
	Notes             string
}

type UpdateLoanInput struct {
	LoanType          LoanType
	InstallmentAmount decimal.Decimal
	InstallmentCount  int
	StartDate         time.Time
	Notes             string
}

type LoanListFilter struct {
	EmployeeID *uuid.UUID
	Status     *LoanStatus
	Page       int
	PerPage    int
}
