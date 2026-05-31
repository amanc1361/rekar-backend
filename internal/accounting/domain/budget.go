package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// BudgetType
type BudgetType string

const (
	BudgetTypeSoft BudgetType = "soft" // فقط راهنمایی
	BudgetTypeHard BudgetType = "hard" // اجباری
)

// AccountBudget — بودجه per (account, fiscal_year)
type AccountBudget struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	AccountID       uuid.UUID
	AnnualBudget    decimal.Decimal
	MonthlyBudget   []decimal.Decimal // ۱۲ ماه — می‌تواند خالی باشد
	BudgetType      BudgetType
	Notes           string
	CreatedAt       time.Time
	CreatedBy       *uuid.UUID
	UpdatedAt       time.Time
	// computed (در join با حساب)
	AccountCode     string
	AccountName     string
	AccountType     AccountType
}

// CreateAccountBudgetInput
type CreateAccountBudgetInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	AccountID       uuid.UUID
	AnnualBudget    decimal.Decimal
	MonthlyBudget   []decimal.Decimal
	BudgetType      BudgetType
	Notes           string
	CreatedBy       uuid.UUID
}

// VarianceLine — یک سطر گزارش انحراف
type VarianceLine struct {
	AccountID       uuid.UUID
	AccountCode     string
	AccountName     string
	AccountType     AccountType
	BudgetAmount    decimal.Decimal // بودجه سالانه
	ActualAmount    decimal.Decimal // واقعی YTD
	VarianceAmount  decimal.Decimal // actual - budget
	VariancePercent decimal.Decimal // اگر budget = 0، صفر
	// به تفکیک ماه (12 ماه)
	MonthlyBudgets  []decimal.Decimal
	MonthlyActuals  []decimal.Decimal
}

// VarianceReport
type VarianceReport struct {
	FiscalYearID    uuid.UUID
	AsOfDate        time.Time
	Lines           []*VarianceLine
	TotalBudget     decimal.Decimal
	TotalActual     decimal.Decimal
	TotalVariance   decimal.Decimal
}
