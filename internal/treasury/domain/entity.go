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

// ── Cheque ───────────────────────────────────────────────────────

type ChequeDirection string

const (
	ChequeReceived ChequeDirection = "received"
	ChequeIssued   ChequeDirection = "issued"
)

type ChequeStatus string

const (
	// Received cheques
	ChequeInHand          ChequeStatus = "in_hand"
	ChequeDeposited       ChequeStatus = "deposited"
	ChequeCleared         ChequeStatus = "cleared"
	ChequeBounced         ChequeStatus = "bounced"
	ChequeReturnedToPayer ChequeStatus = "returned_to_payer"
	// Issued cheques
	ChequeDrafted   ChequeStatus = "drafted"
	ChequeIssuedSt  ChequeStatus = "issued"
	ChequePaid      ChequeStatus = "paid"
	ChequeCancelled ChequeStatus = "cancelled"
)

type Cheque struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	Direction              ChequeDirection
	Status                 ChequeStatus
	ChequeNumber           string
	SerialNumber           string
	BankAccountID          *uuid.UUID
	ChequeBookID           *uuid.UUID
	BankName               string
	BranchName             string
	IssueDate              time.Time
	DueDate                time.Time
	ClearedDate            *time.Time
	Amount                 decimal.Decimal
	CurrencyCode           string
	PayerName              string
	PayerIDNo              string
	PayeeName              string
	CustomerID             *uuid.UUID
	SupplierID             *uuid.UUID
	SalesPaymentID         *uuid.UUID
	PurchasePaymentID      *uuid.UUID
	JournalEntryID         *uuid.UUID
	BounceJournalEntryID   *uuid.UUID
	DepositedToAccountID   *uuid.UUID
	DepositedAt            *time.Time
	ClearedAt              *time.Time
	BouncedAt              *time.Time
	BounceReason           string
	Description            string
	Notes                  string
	CreatedAt              time.Time
	CreatedBy              uuid.UUID
	UpdatedAt              time.Time
}

type CreateChequeInput struct {
	TenantID       uuid.UUID
	Direction      ChequeDirection
	ChequeNumber   string
	SerialNumber   string
	BankAccountID  *uuid.UUID
	ChequeBookID   *uuid.UUID
	BankName       string
	BranchName     string
	IssueDate      time.Time
	DueDate        time.Time
	Amount         decimal.Decimal
	CurrencyCode   string
	PayerName      string
	PayerIDNo      string
	PayeeName      string
	CustomerID     *uuid.UUID
	SupplierID     *uuid.UUID
	Description    string
	Notes          string
	CreatedBy      uuid.UUID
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
	ID                       uuid.UUID
	TenantID                 uuid.UUID
	FiscalYearID             uuid.UUID
	TransactionNumber        int
	TransactionDate          time.Time
	Direction                TreasuryDirection
	Method                   TreasuryMethod
	AccountType              TreasuryAccountType
	CashBoxID                *uuid.UUID
	BankAccountID            *uuid.UUID
	Amount                   decimal.Decimal
	CurrencyCode             string
	CounterpartyAccountID    *uuid.UUID
	Reference                string
	Description              string
	ChequeID                 *uuid.UUID
	SalesPaymentID           *uuid.UUID
	PurchasePaymentID        *uuid.UUID
	TransferID               *uuid.UUID
	JournalEntryID           *uuid.UUID
	ReversalJournalEntryID   *uuid.UUID
	IsReconciled             bool
	ReconciledAt             *time.Time
	BankStatementRef         string
	IsVoided                 bool
	VoidedAt                 *time.Time
	VoidedBy                 *uuid.UUID
	VoidReason               string
	CreatedAt                time.Time
	CreatedBy                uuid.UUID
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
	Reference             string
	Description           string
	ChequeID              *uuid.UUID
	CreatedBy             uuid.UUID
}

// ── Internal Transfer ────────────────────────────────────────────

type InternalTransfer struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	FiscalYearID      uuid.UUID
	TransferNumber    int
	TransferDate      time.Time
	FromType          TreasuryAccountType
	FromCashBoxID     *uuid.UUID
	FromBankID        *uuid.UUID
	ToType            TreasuryAccountType
	ToCashBoxID       *uuid.UUID
	ToBankID          *uuid.UUID
	Amount            decimal.Decimal
	Fee               decimal.Decimal
	FeeAccountID      *uuid.UUID
	Method            TreasuryMethod
	Reference         string
	Description       string
	OutTransactionID  *uuid.UUID
	InTransactionID   *uuid.UUID
	JournalEntryID    *uuid.UUID
	IsVoided          bool
	VoidedAt          *time.Time
	VoidReason        string
	CreatedAt         time.Time
	CreatedBy         uuid.UUID
}

type CreateInternalTransferInput struct {
	TenantID       uuid.UUID
	FiscalYearID   uuid.UUID
	TransferDate   time.Time
	FromType       TreasuryAccountType
	FromCashBoxID  *uuid.UUID
	FromBankID     *uuid.UUID
	ToType         TreasuryAccountType
	ToCashBoxID    *uuid.UUID
	ToBankID       *uuid.UUID
	Amount         decimal.Decimal
	Fee            decimal.Decimal
	FeeAccountID   *uuid.UUID
	Method         TreasuryMethod
	Reference      string
	Description    string
	CreatedBy      uuid.UUID
}

// ── Bank Statement ──────────────────────────────────────────────

type BankStatement struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	BankAccountID   uuid.UUID
	StatementDate   time.Time
	PeriodStart     time.Time
	PeriodEnd       time.Time
	OpeningBalance  decimal.Decimal
	ClosingBalance  decimal.Decimal
	Notes           string
	CreatedAt       time.Time
	CreatedBy       uuid.UUID
	Lines           []*BankStatementLine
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
	TenantID        uuid.UUID
	BankAccountID   uuid.UUID
	StatementDate   time.Time
	PeriodStart     time.Time
	PeriodEnd       time.Time
	OpeningBalance  decimal.Decimal
	ClosingBalance  decimal.Decimal
	Notes           string
	CreatedBy       uuid.UUID
	Lines           []CreateBankStatementLineInput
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
	TenantID                            uuid.UUID
	DefaultCashBoxID                    *uuid.UUID
	DefaultBankAccountID                *uuid.UUID
	DefaultChequeReceivableAccountID    *uuid.UUID
	DefaultChequePayableAccountID       *uuid.UUID
	DefaultBankFeeAccountID             *uuid.UUID
	UpdatedAt                           time.Time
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

type ListChequesFilter struct {
	TenantID   uuid.UUID
	Direction  *ChequeDirection
	Status     *ChequeStatus
	CustomerID *uuid.UUID
	SupplierID *uuid.UUID
	FromDate   *time.Time
	ToDate     *time.Time
	DueFrom    *time.Time // برای جستجو بر اساس تاریخ سررسید
	DueTo      *time.Time
	Search     string
	Page       int
	PerPage    int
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
