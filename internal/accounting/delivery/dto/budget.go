package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// ── Budget Response ──────────────────────────────────────────────

type AccountBudgetResponse struct {
	ID            uuid.UUID `json:"id"`
	FiscalYearID  uuid.UUID `json:"fiscal_year_id"`
	AccountID     uuid.UUID `json:"account_id"`
	AccountCode   string    `json:"account_code"`
	AccountName   string    `json:"account_name"`
	AccountType   string    `json:"account_type"`
	AnnualBudget  string    `json:"annual_budget"`
	MonthlyBudget []string  `json:"monthly_budget"`
	BudgetType    string    `json:"budget_type"`
	Notes         string    `json:"notes"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func ToBudgetResponse(b *domain.AccountBudget) *AccountBudgetResponse {
	monthly := make([]string, len(b.MonthlyBudget))
	for i, d := range b.MonthlyBudget {
		monthly[i] = d.String()
	}
	return &AccountBudgetResponse{
		ID: b.ID, FiscalYearID: b.FiscalYearID, AccountID: b.AccountID,
		AccountCode: b.AccountCode, AccountName: b.AccountName,
		AccountType:   string(b.AccountType),
		AnnualBudget:  b.AnnualBudget.String(),
		MonthlyBudget: monthly,
		BudgetType:    string(b.BudgetType),
		Notes:         b.Notes,
		CreatedAt:     b.CreatedAt, UpdatedAt: b.UpdatedAt,
	}
}

// ── Upsert Request ───────────────────────────────────────────────

type UpsertBudgetRequest struct {
	FiscalYearID  uuid.UUID `json:"fiscal_year_id"`
	AccountID     uuid.UUID `json:"account_id"`
	AnnualBudget  string    `json:"annual_budget"`
	MonthlyBudget []string  `json:"monthly_budget,omitempty"`
	BudgetType    string    `json:"budget_type,omitempty"`
	Notes         string    `json:"notes,omitempty"`
}

func (r *UpsertBudgetRequest) ToDomain(tenantID, userID uuid.UUID) (*domain.CreateAccountBudgetInput, error) {
	annual, err := decimal.NewFromString(r.AnnualBudget)
	if err != nil {
		return nil, err
	}
	monthly := []decimal.Decimal{}
	for _, s := range r.MonthlyBudget {
		d, err := decimal.NewFromString(s)
		if err != nil {
			return nil, err
		}
		monthly = append(monthly, d)
	}
	return &domain.CreateAccountBudgetInput{
		TenantID:      tenantID,
		FiscalYearID:  r.FiscalYearID,
		AccountID:     r.AccountID,
		AnnualBudget:  annual,
		MonthlyBudget: monthly,
		BudgetType:    domain.BudgetType(r.BudgetType),
		Notes:         r.Notes,
		CreatedBy:     userID,
	}, nil
}

// ── Variance Report ──────────────────────────────────────────────

type VarianceLineResponse struct {
	AccountID       uuid.UUID `json:"account_id"`
	AccountCode     string    `json:"account_code"`
	AccountName     string    `json:"account_name"`
	AccountType     string    `json:"account_type"`
	BudgetAmount    string    `json:"budget_amount"`
	ActualAmount    string    `json:"actual_amount"`
	VarianceAmount  string    `json:"variance_amount"`
	VariancePercent string    `json:"variance_percent"`
	MonthlyBudgets  []string  `json:"monthly_budgets"`
	MonthlyActuals  []string  `json:"monthly_actuals"`
}

func ToVarianceLineResponse(l *domain.VarianceLine) *VarianceLineResponse {
	mb := make([]string, len(l.MonthlyBudgets))
	for i, d := range l.MonthlyBudgets {
		mb[i] = d.String()
	}
	ma := make([]string, len(l.MonthlyActuals))
	for i, d := range l.MonthlyActuals {
		ma[i] = d.String()
	}
	return &VarianceLineResponse{
		AccountID:   l.AccountID,
		AccountCode: l.AccountCode, AccountName: l.AccountName,
		AccountType:     string(l.AccountType),
		BudgetAmount:    l.BudgetAmount.String(),
		ActualAmount:    l.ActualAmount.String(),
		VarianceAmount:  l.VarianceAmount.String(),
		VariancePercent: l.VariancePercent.String(),
		MonthlyBudgets:  mb,
		MonthlyActuals:  ma,
	}
}

type VarianceReportResponse struct {
	FiscalYearID  uuid.UUID               `json:"fiscal_year_id"`
	AsOfDate      string                  `json:"as_of_date"`
	Lines         []*VarianceLineResponse `json:"lines"`
	TotalBudget   string                  `json:"total_budget"`
	TotalActual   string                  `json:"total_actual"`
	TotalVariance string                  `json:"total_variance"`
}

func ToVarianceReportResponse(r *domain.VarianceReport) *VarianceReportResponse {
	lines := make([]*VarianceLineResponse, len(r.Lines))
	for i, l := range r.Lines {
		lines[i] = ToVarianceLineResponse(l)
	}
	return &VarianceReportResponse{
		FiscalYearID:  r.FiscalYearID,
		AsOfDate:      r.AsOfDate.Format("2006-01-02"),
		Lines:         lines,
		TotalBudget:   r.TotalBudget.String(),
		TotalActual:   r.TotalActual.String(),
		TotalVariance: r.TotalVariance.String(),
	}
}
