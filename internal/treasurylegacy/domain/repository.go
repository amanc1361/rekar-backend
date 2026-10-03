package domain

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type CashBoxRepository interface {
	Create(ctx context.Context, in *CreateCashBoxInput) (*CashBox, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*CashBox, error)
	List(ctx context.Context, f *ListCashBoxesFilter) ([]*CashBox, error)
	Update(ctx context.Context, id, tenantID uuid.UUID, in *UpdateCashBoxInput) (*CashBox, error)
	Delete(ctx context.Context, id, tenantID uuid.UUID) error
	GetBalance(ctx context.Context, id, tenantID uuid.UUID) (decimal.Decimal, error)
	NextCode(ctx context.Context, tenantID uuid.UUID) (string, error)
	UnsetDefault(ctx context.Context, tenantID uuid.UUID) error
}

type BankAccountRepository interface {
	Create(ctx context.Context, in *CreateBankAccountInput) (*BankAccount, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*BankAccount, error)
	List(ctx context.Context, f *ListBankAccountsFilter) ([]*BankAccount, error)
	Update(ctx context.Context, id, tenantID uuid.UUID, in *UpdateBankAccountInput) (*BankAccount, error)
	Delete(ctx context.Context, id, tenantID uuid.UUID) error
	GetBalance(ctx context.Context, id, tenantID uuid.UUID) (decimal.Decimal, error)
	NextCode(ctx context.Context, tenantID uuid.UUID) (string, error)
	UnsetDefault(ctx context.Context, tenantID uuid.UUID) error
}

type ChequeBookRepository interface {
	Create(ctx context.Context, in *CreateChequeBookInput) (*ChequeBook, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*ChequeBook, error)
	ListByBank(ctx context.Context, tenantID, bankID uuid.UUID) ([]*ChequeBook, error)
	Delete(ctx context.Context, id, tenantID uuid.UUID) error
}

type TreasuryTransactionRepository interface {
	Create(ctx context.Context, tx *TreasuryTransaction) error
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*TreasuryTransaction, error)
	List(ctx context.Context, f *ListTreasuryTxFilter) ([]*TreasuryTransaction, int64, error)
	NextNumber(ctx context.Context, tenantID, fyID uuid.UUID) (int, error)
	MarkVoided(ctx context.Context, id uuid.UUID, by uuid.UUID, reason string, reversalJournalID *uuid.UUID) error
	MarkReconciled(ctx context.Context, id uuid.UUID, ref string) error
	UnmarkReconciled(ctx context.Context, id uuid.UUID) error
	SetJournalEntry(ctx context.Context, id, journalID uuid.UUID) error
	// MonthlyCashFlow — جمع ورودی/خروجی به‌تفکیک ماه (برای داشبورد)
	MonthlyCashFlow(ctx context.Context, tenantID, fiscalYearID uuid.UUID, months int) ([]MonthlyCashFlowPoint, error)
	// MethodBreakdown — جمع مبالغ به‌تفکیک روش پرداخت
	MethodBreakdown(ctx context.Context, tenantID, fiscalYearID uuid.UUID, direction TreasuryDirection) ([]MethodBreakdownPoint, error)
}

// MonthlyCashFlowPoint — یک نقطه‌ی جریان نقدی ماهانه
type MonthlyCashFlowPoint struct {
	Year    int             `json:"year"`
	Month   int             `json:"month"`
	Inflow  decimal.Decimal `json:"inflow"`
	Outflow decimal.Decimal `json:"outflow"`
}

// MethodBreakdownPoint — جمع به‌تفکیک روش
type MethodBreakdownPoint struct {
	Method TreasuryMethod  `json:"method"`
	Amount decimal.Decimal `json:"amount"`
	Count  int             `json:"count"`
}

type InternalTransferRepository interface {
	Create(ctx context.Context, t *InternalTransfer) error
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*InternalTransfer, error)
	List(ctx context.Context, f *ListTransfersFilter) ([]*InternalTransfer, int64, error)
	NextNumber(ctx context.Context, tenantID, fyID uuid.UUID) (int, error)
	MarkVoided(ctx context.Context, id uuid.UUID, by uuid.UUID, reason string) error
	SetTransactionIDs(ctx context.Context, id, outTxID, inTxID uuid.UUID) error
	SetJournalEntry(ctx context.Context, id, journalID uuid.UUID) error
}

type BankStatementRepository interface {
	Create(ctx context.Context, s *BankStatement) error
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*BankStatement, error)
	List(ctx context.Context, tenantID, bankID uuid.UUID) ([]*BankStatement, error)
	Delete(ctx context.Context, id, tenantID uuid.UUID) error
	MatchLine(ctx context.Context, lineID, txID uuid.UUID) error
	UnmatchLine(ctx context.Context, lineID uuid.UUID) error
}

type TreasurySettingsRepository interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*TreasurySettings, error)
	Upsert(ctx context.Context, s *TreasurySettings) error
}
