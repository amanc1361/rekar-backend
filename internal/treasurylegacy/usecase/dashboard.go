package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
)

// DashboardUseCase — خلاصه و آمار خزانه‌داری برای داشبورد
type DashboardUseCase struct {
	tx      domain.TreasuryTransactionRepository
	cashBox domain.CashBoxRepository
	bank    domain.BankAccountRepository
}

func NewDashboardUseCase(
	tx domain.TreasuryTransactionRepository,
	cashBox domain.CashBoxRepository,
	bank domain.BankAccountRepository,
) *DashboardUseCase {
	return &DashboardUseCase{tx: tx, cashBox: cashBox, bank: bank}
}

// AccountBalance — مانده‌ی یک صندوق یا حساب بانکی
type AccountBalance struct {
	ID      uuid.UUID       `json:"id"`
	Name    string          `json:"name"`
	Type    string          `json:"type"` // cash_box | bank_account
	Balance decimal.Decimal `json:"balance"`
}

// DashboardSnapshot — تصویر کامل وضعیت خزانه
type DashboardSnapshot struct {
	TotalCash       decimal.Decimal               `json:"total_cash"`
	TotalBank       decimal.Decimal               `json:"total_bank"`
	TotalLiquidity  decimal.Decimal               `json:"total_liquidity"`
	CashBoxes       []AccountBalance              `json:"cash_boxes"`
	BankAccounts    []AccountBalance              `json:"bank_accounts"`
	MonthlyCashFlow []domain.MonthlyCashFlowPoint `json:"monthly_cash_flow"`
	InflowByMethod  []domain.MethodBreakdownPoint `json:"inflow_by_method"`
	OutflowByMethod []domain.MethodBreakdownPoint `json:"outflow_by_method"`
}

func (uc *DashboardUseCase) Snapshot(
	ctx context.Context, tenantID, fiscalYearID uuid.UUID,
) (*DashboardSnapshot, error) {
	snap := &DashboardSnapshot{
		CashBoxes:    []AccountBalance{},
		BankAccounts: []AccountBalance{},
	}

	// صندوق‌ها + مانده
	boxes, err := uc.cashBox.List(ctx, &domain.ListCashBoxesFilter{TenantID: tenantID})
	if err != nil {
		return nil, err
	}
	for _, b := range boxes {
		bal, _ := uc.cashBox.GetBalance(ctx, b.ID, tenantID)
		snap.CashBoxes = append(snap.CashBoxes, AccountBalance{
			ID: b.ID, Name: b.Name, Type: "cash_box", Balance: bal,
		})
		snap.TotalCash = snap.TotalCash.Add(bal)
	}

	// حساب‌های بانکی + مانده
	banks, err := uc.bank.List(ctx, &domain.ListBankAccountsFilter{TenantID: tenantID})
	if err != nil {
		return nil, err
	}
	for _, b := range banks {
		bal, _ := uc.bank.GetBalance(ctx, b.ID, tenantID)
		snap.BankAccounts = append(snap.BankAccounts, AccountBalance{
			ID: b.ID, Name: b.Name, Type: "bank_account", Balance: bal,
		})
		snap.TotalBank = snap.TotalBank.Add(bal)
	}

	snap.TotalLiquidity = snap.TotalCash.Add(snap.TotalBank)

	// جریان نقدی ماهانه
	flow, err := uc.tx.MonthlyCashFlow(ctx, tenantID, fiscalYearID, 6)
	if err != nil {
		return nil, err
	}
	snap.MonthlyCashFlow = flow

	// تفکیک روش‌ها
	if inflow, err := uc.tx.MethodBreakdown(ctx, tenantID, fiscalYearID, domain.TreasuryIn); err == nil {
		snap.InflowByMethod = inflow
	}
	if outflow, err := uc.tx.MethodBreakdown(ctx, tenantID, fiscalYearID, domain.TreasuryOut); err == nil {
		snap.OutflowByMethod = outflow
	}

	return snap, nil
}
