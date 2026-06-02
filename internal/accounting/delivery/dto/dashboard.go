package dto

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// ────────────────────────────────────────────────────────────────
// KPIs
// ────────────────────────────────────────────────────────────────

type DashboardKPIsResponse struct {
	TotalRevenueYTD     string `json:"total_revenue_ytd"`
	TotalExpenseYTD     string `json:"total_expense_ytd"`
	NetProfitYTD        string `json:"net_profit_ytd"`
	ProfitMargin        string `json:"profit_margin"`
	RevenueGrowthPct    string `json:"revenue_growth_pct"`
	ExpenseGrowthPct    string `json:"expense_growth_pct"`
	CashAndBankBalance  string `json:"cash_and_bank_balance"`
	TotalReceivables    string `json:"total_receivables"`
	TotalPayables       string `json:"total_payables"`
	CurrentRatio        string `json:"current_ratio"`
	QuickRatio          string `json:"quick_ratio"`
	DebtToAssetRatio    string `json:"debt_to_asset_ratio"`
	TotalAccountsCount  int    `json:"total_accounts_count"`
	OpenEntriesCount    int    `json:"open_entries_count"`
	UnreconciledTxCount int    `json:"unreconciled_tx_count"`
}

// ────────────────────────────────────────────────────────────────
// Monthly Data Point
// ────────────────────────────────────────────────────────────────

type MonthlyDataPointResponse struct {
	MonthNo int    `json:"month_no"`
	Year    int    `json:"year"`
	Revenue string `json:"revenue"`
	Expense string `json:"expense"`
	NetFlow string `json:"net_flow"`
	Balance string `json:"balance"`
}

// ────────────────────────────────────────────────────────────────
// Distribution Item
// ────────────────────────────────────────────────────────────────

type DistributionItemResponse struct {
	AccountID   uuid.UUID `json:"account_id"`
	AccountCode string    `json:"account_code"`
	AccountName string    `json:"account_name"`
	Amount      string    `json:"amount"`
	Percentage  string    `json:"percentage"`
}

// ────────────────────────────────────────────────────────────────
// Entity Balance
// ────────────────────────────────────────────────────────────────

type EntityBalanceResponse struct {
	EntityID   uuid.UUID `json:"entity_id"`
	EntityName string    `json:"entity_name"`
	EntityType string    `json:"entity_type"`
	Balance    string    `json:"balance"`
}

// ────────────────────────────────────────────────────────────────
// Alert
// ────────────────────────────────────────────────────────────────

type DashboardAlertResponse struct {
	Type        string `json:"type"`
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Count       int    `json:"count"`
	ActionURL   string `json:"action_url"`
}

// ────────────────────────────────────────────────────────────────
// Snapshot
// ────────────────────────────────────────────────────────────────

type DashboardSnapshotResponse struct {
	FiscalYearID          uuid.UUID                  `json:"fiscal_year_id"`
	FiscalYearName        string                     `json:"fiscal_year_name"`
	AsOfDate              string                     `json:"as_of_date"`
	KPIs                  DashboardKPIsResponse      `json:"kpis"`
	MonthlyRevenueExpense []MonthlyDataPointResponse `json:"monthly_revenue_expense"`
	MonthlyCashBalance    []MonthlyDataPointResponse `json:"monthly_cash_balance"`
	ExpenseDistribution   []DistributionItemResponse `json:"expense_distribution"`
	RevenueDistribution   []DistributionItemResponse `json:"revenue_distribution"`
	TopReceivables        []EntityBalanceResponse    `json:"top_receivables"`
	TopPayables           []EntityBalanceResponse    `json:"top_payables"`
	Alerts                []DashboardAlertResponse   `json:"alerts"`
}

func ToDashboardSnapshotResponse(s *domain.DashboardSnapshot) *DashboardSnapshotResponse {
	resp := &DashboardSnapshotResponse{
		FiscalYearID:   s.FiscalYearID,
		FiscalYearName: s.FiscalYearName,
		AsOfDate:       s.AsOfDate.Format("2006-01-02"),
		KPIs: DashboardKPIsResponse{
			TotalRevenueYTD:     s.KPIs.TotalRevenueYTD.String(),
			TotalExpenseYTD:     s.KPIs.TotalExpenseYTD.String(),
			NetProfitYTD:        s.KPIs.NetProfitYTD.String(),
			ProfitMargin:        s.KPIs.ProfitMargin.String(),
			RevenueGrowthPct:    s.KPIs.RevenueGrowthPct.String(),
			ExpenseGrowthPct:    s.KPIs.ExpenseGrowthPct.String(),
			CashAndBankBalance:  s.KPIs.CashAndBankBalance.String(),
			TotalReceivables:    s.KPIs.TotalReceivables.String(),
			TotalPayables:       s.KPIs.TotalPayables.String(),
			CurrentRatio:        s.KPIs.CurrentRatio.String(),
			QuickRatio:          s.KPIs.QuickRatio.String(),
			DebtToAssetRatio:    s.KPIs.DebtToAssetRatio.String(),
			TotalAccountsCount:  s.KPIs.TotalAccountsCount,
			OpenEntriesCount:    s.KPIs.OpenEntriesCount,
			UnreconciledTxCount: s.KPIs.UnreconciledTxCount,
		},
		// initialize all slices to empty — تا در JSON `null` نشوند و frontend crash نکند
		MonthlyRevenueExpense: []MonthlyDataPointResponse{},
		MonthlyCashBalance:    []MonthlyDataPointResponse{},
		ExpenseDistribution:   []DistributionItemResponse{},
		RevenueDistribution:   []DistributionItemResponse{},
		TopReceivables:        []EntityBalanceResponse{},
		TopPayables:           []EntityBalanceResponse{},
		Alerts:                []DashboardAlertResponse{},
	}
	for _, p := range s.MonthlyRevenueExpense {
		resp.MonthlyRevenueExpense = append(resp.MonthlyRevenueExpense, MonthlyDataPointResponse{
			MonthNo: p.MonthNo, Year: p.Year,
			Revenue: p.Revenue.String(),
			Expense: p.Expense.String(),
			NetFlow: p.NetFlow.String(),
			Balance: p.Balance.String(),
		})
	}
	for _, p := range s.MonthlyCashBalance {
		resp.MonthlyCashBalance = append(resp.MonthlyCashBalance, MonthlyDataPointResponse{
			MonthNo: p.MonthNo, Year: p.Year,
			NetFlow: p.NetFlow.String(),
			Balance: p.Balance.String(),
		})
	}
	for _, d := range s.ExpenseDistribution {
		resp.ExpenseDistribution = append(resp.ExpenseDistribution, DistributionItemResponse{
			AccountID: d.AccountID, AccountCode: d.AccountCode, AccountName: d.AccountName,
			Amount: d.Amount.String(), Percentage: d.Percentage.String(),
		})
	}
	for _, d := range s.RevenueDistribution {
		resp.RevenueDistribution = append(resp.RevenueDistribution, DistributionItemResponse{
			AccountID: d.AccountID, AccountCode: d.AccountCode, AccountName: d.AccountName,
			Amount: d.Amount.String(), Percentage: d.Percentage.String(),
		})
	}
	for _, e := range s.TopReceivables {
		resp.TopReceivables = append(resp.TopReceivables, EntityBalanceResponse{
			EntityID: e.EntityID, EntityName: e.EntityName,
			EntityType: e.EntityType, Balance: e.Balance.String(),
		})
	}
	for _, e := range s.TopPayables {
		resp.TopPayables = append(resp.TopPayables, EntityBalanceResponse{
			EntityID: e.EntityID, EntityName: e.EntityName,
			EntityType: e.EntityType, Balance: e.Balance.String(),
		})
	}
	for _, a := range s.Alerts {
		resp.Alerts = append(resp.Alerts, DashboardAlertResponse{
			Type: string(a.Type), Severity: string(a.Severity),
			Title: a.Title, Description: a.Description,
			Count: a.Count, ActionURL: a.ActionURL,
		})
	}
	return resp
}
