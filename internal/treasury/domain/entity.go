package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Cash Box ────────────────────────────────────────────────────

type CashBox struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	Code            string
	Name            string
	Description     string
	CurrencyCode    string
	LedgerAccountID *uuid.UUID
	CustodianName   string
	Location        string
	IsActive        bool
	IsDefault       bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type CreateCashBoxInput struct {
	TenantID        uuid.UUID
	Code            string
	Name            string
	Description     string
	CurrencyCode    string
	LedgerAccountID *uuid.UUID
	CustodianName   string
	Location        string
	IsDefault       bool
}

type UpdateCashBoxInput struct {
	Name            string
	Description     string
	LedgerAccountID *uuid.UUID
	CustodianName   string
	Location        string
	IsActive        bool
	IsDefault       bool
}

// ── Bank Account ─────────────────────────────────────────────────

type BankAccountType string

const (
	BankAccountCurrent BankAccountType = "current"
	BankAccountSavings BankAccountType = "savings"
	BankAccountLoan    BankAccountType = "loan"
	BankAccountOther   BankAccountType = "other"
)

type BankAccount struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	Code            string
	Name            string
	Description     string
	BankName        string
	BranchName      string
	BranchCode      string
	AccountNumber   string
	IBAN            string
	CardNumber      string
	SwiftCode       string
	AccountType     BankAccountType
	CurrencyCode    string
	LedgerAccountID *uuid.UUID
	HolderName      string
	OpeningBalance  decimal.Decimal
	IsActive        bool
	IsDefault       bool
	Notes           string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type CreateBankAccountInput struct {
	TenantID        uuid.UUID
	Code            string
	Name            string
	Description     string
	BankName        string
	BranchName      string
	BranchCode      string
	AccountNumber   string
	IBAN            string
	CardNumber      string
	SwiftCode       string
	AccountType     BankAccountType
	CurrencyCode    string
	LedgerAccountID *uuid.UUID
	HolderName      string
	OpeningBalance  decimal.Decimal
	IsDefault       bool
	Notes           string
}

type UpdateBankAccountInput struct {
	Name            string
	Description     string
	BranchName      string
	BranchCode      string
	IBAN            string
	CardNumber      string
	SwiftCode       string
	AccountType     BankAccountType
	LedgerAccountID *uuid.UUID
	HolderName      string
	IsActive        bool
	IsDefault       bool
	Notes           string
}

// ── Cheque Book ─────────────────────────────────────────────────

type ChequeBook struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	BankAccountID uuid.UUID
	SeriesNumber  string
	StartNumber   int
	EndNumber     int
	ReceivedDate  time.Time
	Notes         string
	IsActive      bool
	CreatedAt     time.Time
}

type CreateChequeBookInput struct {
	TenantID      uuid.UUID
	BankAccountID uuid.UUID
	SeriesNumber  string
	StartNumber   int
	EndNumber     int
	ReceivedDate  time.Time
	Notes         string
}

// ── Treasury Transaction ─────────────────────────────────────────

type TreasuryAccountType string

const (
	AccountCashBox TreasuryAccountType = "cash_box"
	AccountBank    TreasuryAccountType = "bank_account"
)

type TreasuryDirection string

const (
	TreasuryIn  TreasuryDirection = "in"
	TreasuryOut TreasuryDirection = "out"
)

type TreasuryMethod string

const (
	MethodCash     TreasuryMethod = "cash"
	MethodTransfer TreasuryMethod = "transfer"
	MethodCard     TreasuryMethod = "card"
	MethodPOS      TreasuryMethod = "pos"
	MethodOnline   TreasuryMethod = "online"
	MethodCheque   TreasuryMethod = "cheque"
	MethodOther    TreasuryMethod = "other"
)

type TreasuryTransaction struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	FiscalYearID           uuid.UUID
	TransactionNumber      int
	TransactionDate        time.Time
	Direction              TreasuryDirection
	Method                 TreasuryMethod
	AccountType            TreasuryAccountType
	CashBoxID              *uuid.UUID
	BankAccountID          *uuid.UUID
	Amount                 decimal.Decimal
	CurrencyCode           string
	CounterpartyAccountID  *uuid.UUID
	// نام حساب طرف مقابل (در حافظه؛ persist نمی‌شود) — برای نمایش در فهرست
	CounterpartyName string
	// خطوط تفصیلی برای طرف مقابل (در حافظه؛ persist نمی‌شود) — برای posting
	CounterpartyDimensions []LineDimensionRef
	// خطوط تفصیلی برای صندوق/بانک (در حافظه؛ persist نمی‌شود) — برای posting
	TreasuryLineDimensions []LineDimensionRef
	Reference              string
	Description            string
	ChequeID               *uuid.UUID
	SalesPaymentID         *uuid.UUID
	PurchasePaymentID      *uuid.UUID
	TransferID             *uuid.UUID
	JournalEntryID         *uuid.UUID
	ReversalJournalEntryID *uuid.UUID
	IsReconciled           bool
	ReconciledAt           *time.Time
	BankStatementRef       string
	IsVoided               bool
	VoidedAt               *time.Time
	VoidedBy               *uuid.UUID
	VoidReason             string
	CreatedAt              time.Time
	CreatedBy              uuid.UUID
}

// LineDimensionRef — ارجاع به یک بُعد تفصیلی برای خط سند (مستقل از accounting domain)
type LineDimensionRef struct {
	DimensionTypeID uuid.UUID
	FloatingSubID   uuid.UUID
}

type CreateTreasuryTxInput struct {
	TenantID              uuid.UUID
	FiscalYearID          uuid.UUID
	TransactionDate       time.Time
	Direction             TreasuryDirection
	Method                TreasuryMethod
	AccountType           TreasuryAccountType
	CashBoxID             *uuid.UUID
	BankAccountID         *uuid.UUID
	Amount                decimal.Decimal
	CurrencyCode          string
	CounterpartyAccountID *uuid.UUID
	// ابعاد تفصیلی برای خط طرف مقابل (مثلاً تفصیلی مشتری روی حساب مطالبات)
	CounterpartyDimensions []LineDimensionRef
	// ابعاد تفصیلی برای خط صندوق/بانک (مثلاً تفصیلی بانک روی حساب بانک)
	TreasuryLineDimensions []LineDimensionRef
	Reference             string
	Description           string
	ChequeID              *uuid.UUID
	CreatedBy             uuid.UUID
}

// ── Internal Transfer ────────────────────────────────────────────

type InternalTransfer struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	FiscalYearID     uuid.UUID
	TransferNumber   int
	TransferDate     time.Time
	FromType         TreasuryAccountType
	FromCashBoxID    *uuid.UUID
	FromBankID       *uuid.UUID
	ToType           TreasuryAccountType
	ToCashBoxID      *uuid.UUID
	ToBankID         *uuid.UUID
	Amount           decimal.Decimal
	Fee              decimal.Decimal
	FeeAccountID     *uuid.UUID
	Method           TreasuryMethod
	Reference        string
	Description      string
	OutTransactionID *uuid.UUID
	InTransactionID  *uuid.UUID
	JournalEntryID   *uuid.UUID
	IsVoided         bool
	VoidedAt         *time.Time
	VoidReason       string
	CreatedAt        time.Time
	CreatedBy        uuid.UUID
}

type CreateInternalTransferInput struct {
	TenantID      uuid.UUID
	FiscalYearID  uuid.UUID
	TransferDate  time.Time
	FromType      TreasuryAccountType
	FromCashBoxID *uuid.UUID
	FromBankID    *uuid.UUID
	ToType        TreasuryAccountType
	ToCashBoxID   *uuid.UUID
	ToBankID      *uuid.UUID
	Amount        decimal.Decimal
	Fee           decimal.Decimal
	FeeAccountID  *uuid.UUID
	Method        TreasuryMethod
	Reference     string
	Description   string
	CreatedBy     uuid.UUID
}

// ── Bank Statement ──────────────────────────────────────────────

type BankStatement struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	BankAccountID  uuid.UUID
	StatementDate  time.Time
	PeriodStart    time.Time
	PeriodEnd      time.Time
	OpeningBalance decimal.Decimal
	ClosingBalance decimal.Decimal
	Notes          string
	CreatedAt      time.Time
	CreatedBy      uuid.UUID
	Lines          []*BankStatementLine
}

type BankStatementLine struct {
	ID                   uuid.UUID
	StatementID          uuid.UUID
	LineDate             time.Time
	Description          string
	Reference            string
	Debit                decimal.Decimal
	Credit               decimal.Decimal
	MatchedTransactionID *uuid.UUID
	IsMatched            bool
}

type CreateBankStatementInput struct {
	TenantID       uuid.UUID
	BankAccountID  uuid.UUID
	StatementDate  time.Time
	PeriodStart    time.Time
	PeriodEnd      time.Time
	OpeningBalance decimal.Decimal
	ClosingBalance decimal.Decimal
	Notes          string
	CreatedBy      uuid.UUID
	Lines          []CreateBankStatementLineInput
}

type CreateBankStatementLineInput struct {
	LineDate    time.Time
	Description string
	Reference   string
	Debit       decimal.Decimal
	Credit      decimal.Decimal
}

// ── Treasury Settings ────────────────────────────────────────────

type TreasurySettings struct {
	TenantID                         uuid.UUID
	DefaultCashBoxID                 *uuid.UUID
	DefaultBankAccountID             *uuid.UUID
	DefaultChequeReceivableAccountID *uuid.UUID
	DefaultChequePayableAccountID    *uuid.UUID
	DefaultBankFeeAccountID          *uuid.UUID
	UpdatedAt                        time.Time
}

// ── Filters ─────────────────────────────────────────────────────

type ListCashBoxesFilter struct {
	TenantID uuid.UUID
	IsActive *bool
}

type ListBankAccountsFilter struct {
	TenantID uuid.UUID
	IsActive *bool
}

type ListTreasuryTxFilter struct {
	TenantID      uuid.UUID
	FiscalYearID  *uuid.UUID
	AccountType   *TreasuryAccountType
	CashBoxID     *uuid.UUID
	BankAccountID *uuid.UUID
	Direction     *TreasuryDirection
	Method        *TreasuryMethod
	FromDate      *time.Time
	ToDate        *time.Time
	IsReconciled  *bool
	IsVoided      *bool
	Search        string
	Page          int
	PerPage       int
}

type ListTransfersFilter struct {
	TenantID     uuid.UUID
	FiscalYearID *uuid.UUID
	FromDate     *time.Time
	ToDate       *time.Time
	Page         int
	PerPage      int
}
