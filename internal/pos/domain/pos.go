package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Device
// ════════════════════════════════════════════════════════════════

type Device struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	Name                string
	TerminalID          string
	MerchantID          string
	BankName            string
	BankAccountID       uuid.UUID
	ReceivableAccountID *uuid.UUID
	FloatingSubID       *uuid.UUID
	IsActive            bool
	Notes               string
	CreatedAt           time.Time
	CreatedBy           *uuid.UUID
	UpdatedAt           time.Time

	// computed
	BankAccountName       string
	ReceivableAccountName string
	FloatingSubName       string
}

type CreateDeviceInput struct {
	TenantID            uuid.UUID
	Name                string
	TerminalID          string
	MerchantID          string
	BankName            string
	BankAccountID       uuid.UUID
	ReceivableAccountID *uuid.UUID
	IsActive            bool
	Notes               string
	CreatedBy           uuid.UUID
}

type UpdateDeviceInput struct {
	Name                string
	TerminalID          string
	MerchantID          string
	BankName            string
	BankAccountID       uuid.UUID
	ReceivableAccountID *uuid.UUID
	IsActive            bool
	Notes               string
}

// ════════════════════════════════════════════════════════════════
// Transaction
// ════════════════════════════════════════════════════════════════

type TransactionStatus string

const (
	TxStatusPending   TransactionStatus = "pending"
	TxStatusSettled   TransactionStatus = "settled"
	TxStatusReversed  TransactionStatus = "reversed"
	TxStatusCancelled TransactionStatus = "cancelled"
)

type ImportSource string

const (
	ImportManual ImportSource = "manual"
	ImportFile   ImportSource = "file"
	ImportAPI    ImportSource = "api"
)

type InvoiceType string

const (
	InvoiceTypeSales    InvoiceType = "sales"
	InvoiceTypePurchase InvoiceType = "purchase"
)

type Transaction struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	FiscalYearID           uuid.UUID
	DeviceID               uuid.UUID
	TransactionDate        time.Time
	TransactionTime        *time.Time
	Amount                 decimal.Decimal
	CurrencyCode           string
	ReferenceNumber        string
	TerminalRef            string
	CardMask               string
	Status                 TransactionStatus
	RelatedInvoiceID       *uuid.UUID
	RelatedInvoiceType     string
	RelatedCustomerID      *uuid.UUID
	JournalEntryID         *uuid.UUID
	ReversalJournalEntryID *uuid.UUID
	SettlementID           *uuid.UUID
	ImportedFrom           ImportSource
	ImportBatchID          *uuid.UUID
	Description            string
	Notes                  string
	CreatedAt              time.Time
	CreatedBy              *uuid.UUID
	UpdatedAt              time.Time

	// computed
	DeviceName     string
	CustomerName   string
	DocumentNumber int // از journal entry
}

type CreateTransactionInput struct {
	TenantID           uuid.UUID
	FiscalYearID       uuid.UUID
	DeviceID           uuid.UUID
	TransactionDate    time.Time
	TransactionTime    *time.Time
	Amount             decimal.Decimal
	ReferenceNumber    string
	TerminalRef        string
	CardMask           string
	RelatedInvoiceID   *uuid.UUID
	RelatedInvoiceType string
	RelatedCustomerID  *uuid.UUID
	Description        string
	Notes              string
	ImportedFrom       ImportSource
	ImportBatchID      *uuid.UUID
	CreatedBy          uuid.UUID
}

type UpdateTransactionInput struct {
	TransactionDate    time.Time
	TransactionTime    *time.Time
	Amount             decimal.Decimal
	ReferenceNumber    string
	TerminalRef        string
	CardMask           string
	RelatedInvoiceID   *uuid.UUID
	RelatedInvoiceType string
	RelatedCustomerID  *uuid.UUID
	Description        string
	Notes              string
}

// ReverseTransactionInput — برگشت تراکنش
type ReverseTransactionInput struct {
	TenantID      uuid.UUID
	TransactionID uuid.UUID
	Reason        string
	EventDate     time.Time
	UserID        uuid.UUID
}

// ════════════════════════════════════════════════════════════════
// Settlement
// ════════════════════════════════════════════════════════════════

type SettlementStatus string

const (
	SettlementMatched  SettlementStatus = "matched"
	SettlementDisputed SettlementStatus = "disputed"
)

type Settlement struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	FiscalYearID      uuid.UUID
	SettlementDate    time.Time
	DeviceID          *uuid.UUID
	BankAccountID     uuid.UUID
	BankTransactionID *uuid.UUID
	GrossAmount       decimal.Decimal
	FeeAmount         decimal.Decimal
	NetAmount         decimal.Decimal
	JournalEntryID    *uuid.UUID
	Status            SettlementStatus
	Notes             string
	CreatedAt         time.Time
	CreatedBy         *uuid.UUID

	// computed
	DeviceName       string
	BankAccountName  string
	TransactionCount int
	DocumentNumber   int
}

type SettlementItem struct {
	SettlementID  uuid.UUID
	TransactionID uuid.UUID
	Amount        decimal.Decimal
}

// CreateSettlementInput
type CreateSettlementInput struct {
	TenantID          uuid.UUID
	FiscalYearID      uuid.UUID
	SettlementDate    time.Time
	DeviceID          *uuid.UUID
	BankAccountID     uuid.UUID
	BankTransactionID *uuid.UUID
	TransactionIDs    []uuid.UUID // POS transactions to be settled
	FeeAmount         decimal.Decimal
	NetAmount         decimal.Decimal // باید مطابق با bank_transaction.amount باشد
	Notes             string
	CreatedBy         uuid.UUID
}

// ════════════════════════════════════════════════════════════════
// Settings
// ════════════════════════════════════════════════════════════════

type POSSettings struct {
	ReceivableAccountID *uuid.UUID
	FeeAccountID        *uuid.UUID
	RevenueAccountID    *uuid.UUID
}

// ════════════════════════════════════════════════════════════════
// Stats
// ════════════════════════════════════════════════════════════════

type DailySummary struct {
	DeviceID         uuid.UUID
	DeviceName       string
	TransactionDate  time.Time
	TransactionCount int
	TotalAmount      decimal.Decimal
	PendingAmount    decimal.Decimal
	SettledAmount    decimal.Decimal
	ReversedAmount   decimal.Decimal
	CancelledAmount  decimal.Decimal
}

type POSStats struct {
	TotalDevices        int
	ActiveDevices       int
	PendingTransactions int
	PendingAmount       decimal.Decimal
	TodaysTransactions  int
	TodaysAmount        decimal.Decimal
	MonthTransactions   int
	MonthAmount         decimal.Decimal
	OldestPendingDays   int
}

// ════════════════════════════════════════════════════════════════
// Filters
// ════════════════════════════════════════════════════════════════

type TransactionListFilters struct {
	DeviceID    *uuid.UUID
	Status      *TransactionStatus
	FromDate    *time.Time
	ToDate      *time.Time
	OnlyPending bool
	Search      string // در reference_number یا card_mask
	Limit       int
	Offset      int
}

type SettlementListFilters struct {
	DeviceID      *uuid.UUID
	BankAccountID *uuid.UUID
	FromDate      *time.Time
	ToDate        *time.Time
	Limit         int
	Offset        int
}

// ════════════════════════════════════════════════════════════════
// Repository
// ════════════════════════════════════════════════════════════════

type Repository interface {
	// Devices
	CreateDevice(ctx context.Context, in *CreateDeviceInput) (*Device, error)
	GetDevice(ctx context.Context, tenantID, id uuid.UUID) (*Device, error)
	UpdateDevice(ctx context.Context, tenantID, id uuid.UUID, in *UpdateDeviceInput) (*Device, error)
	DeleteDevice(ctx context.Context, tenantID, id uuid.UUID) error
	ListDevices(ctx context.Context, tenantID uuid.UUID, onlyActive bool) ([]*Device, error)
	UpdateDeviceFloatingSub(ctx context.Context, tenantID, id, subID uuid.UUID) error

	// Transactions
	CreateTransaction(ctx context.Context, in *CreateTransactionInput) (*Transaction, error)
	GetTransaction(ctx context.Context, tenantID, id uuid.UUID) (*Transaction, error)
	UpdateTransaction(ctx context.Context, tenantID, id uuid.UUID, in *UpdateTransactionInput) (*Transaction, error)
	DeleteTransaction(ctx context.Context, tenantID, id uuid.UUID) error
	ListTransactions(ctx context.Context, tenantID uuid.UUID, filters TransactionListFilters) ([]*Transaction, int, error)
	UpdateTransactionStatus(ctx context.Context, tenantID, id uuid.UUID, status TransactionStatus) error
	UpdateTransactionJournal(ctx context.Context, tenantID, id uuid.UUID, journalID *uuid.UUID) error
	UpdateTransactionReversalJournal(ctx context.Context, tenantID, id uuid.UUID, journalID *uuid.UUID) error
	UpdateTransactionSettlement(ctx context.Context, tenantID, txID uuid.UUID, settlementID *uuid.UUID) error
	BulkUpdateSettlement(ctx context.Context, tenantID uuid.UUID, txIDs []uuid.UUID, settlementID *uuid.UUID) error
	BulkUpdateStatus(ctx context.Context, tenantID uuid.UUID, txIDs []uuid.UUID, status TransactionStatus) error

	// Settlements
	CreateSettlement(ctx context.Context, in *CreateSettlementInput) (*Settlement, error)
	GetSettlement(ctx context.Context, tenantID, id uuid.UUID) (*Settlement, error)
	DeleteSettlement(ctx context.Context, tenantID, id uuid.UUID) error
	ListSettlements(ctx context.Context, tenantID uuid.UUID, filters SettlementListFilters) ([]*Settlement, int, error)
	UpdateSettlementJournal(ctx context.Context, tenantID, id uuid.UUID, journalID *uuid.UUID) error
	ListSettlementItems(ctx context.Context, settlementID uuid.UUID) ([]*SettlementItem, error)

	// Stats
	GetStats(ctx context.Context, tenantID uuid.UUID) (*POSStats, error)
	GetDailySummary(ctx context.Context, tenantID uuid.UUID, fromDate, toDate time.Time) ([]*DailySummary, error)

	// Settings
	GetSettings(ctx context.Context, tenantID uuid.UUID) (*POSSettings, error)
	UpdateSettings(ctx context.Context, tenantID uuid.UUID, s *POSSettings) error

	// Validation helpers
	BankTransactionAvailable(ctx context.Context, tenantID, bankTxID uuid.UUID) (bool, error)
}

// BankAccountRef — حساب بانکی تسویه (سیستم قدیمی POS: جدول bank_accounts)
type BankAccountRef struct {
	BankName        string
	LedgerAccountID uuid.UUID
}

// BankTxRef — تراکنش بانکی پیوندشده به تسویه (جدول bank_transactions)
type BankTxRef struct {
	BankAccountID uuid.UUID
	CreditAmount  decimal.Decimal
}
