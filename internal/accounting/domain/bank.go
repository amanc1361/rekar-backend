package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Bank Account ─────────────────────────────────────────────────

type BankAccount struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	LedgerAccountID uuid.UUID
	BankName        string
	BranchName      string
	AccountNumber   string
	IBAN            string
	CardNumber      string
	CurrencyCode    string
	IsActive        bool
	OpeningBalance  decimal.Decimal
	OpeningDate     time.Time
	Notes           string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	// computed
	LedgerAccountCode string
	LedgerAccountName string
	CurrentBalance    decimal.Decimal // مانده فعلی در دفتر
}

type CreateBankAccountInput struct {
	TenantID        uuid.UUID
	LedgerAccountID uuid.UUID
	BankName        string
	BranchName      string
	AccountNumber   string
	IBAN            string
	CardNumber      string
	CurrencyCode    string
	OpeningBalance  decimal.Decimal
	OpeningDate     time.Time
	Notes           string
}

type UpdateBankAccountInput struct {
	BankName      string
	BranchName    string
	AccountNumber string
	IBAN          string
	CardNumber    string
	IsActive      bool
	Notes         string
}

// ── Bank Statement ───────────────────────────────────────────────

type BankStatementSource string

const (
	BankStatementSourceManual    BankStatementSource = "manual"
	BankStatementSourceCSVImport BankStatementSource = "csv_import"
	BankStatementSourceAPI       BankStatementSource = "api"
)

type BankStatementStatus string

const (
	BankStatementOpen       BankStatementStatus = "open"
	BankStatementReconciled BankStatementStatus = "reconciled"
	BankStatementCancelled  BankStatementStatus = "cancelled"
)

type BankStatement struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	BankAccountID  uuid.UUID
	PeriodStart    time.Time
	PeriodEnd      time.Time
	OpeningBalance decimal.Decimal
	ClosingBalance decimal.Decimal
	Source         BankStatementSource
	SourceFileName string
	Status         BankStatementStatus
	Notes          string
	CreatedAt      time.Time
	CreatedBy      *uuid.UUID
	// computed
	TransactionCount int
	MatchedCount     int
	UnmatchedCount   int
}

type CreateBankStatementInput struct {
	TenantID       uuid.UUID
	BankAccountID  uuid.UUID
	PeriodStart    time.Time
	PeriodEnd      time.Time
	OpeningBalance decimal.Decimal
	ClosingBalance decimal.Decimal
	Source         BankStatementSource
	SourceFileName string
	Notes          string
	CreatedBy      uuid.UUID
	// تراکنش‌های همراه (می‌توان همزمان آپلود کرد)
	Transactions []CreateBankTransactionInput
}

// ── Bank Transaction ─────────────────────────────────────────────

type BankMatchStatus string

const (
	BankMatchUnmatched BankMatchStatus = "unmatched"
	BankMatchMatched   BankMatchStatus = "matched"
	BankMatchIgnored   BankMatchStatus = "ignored"
	BankMatchPartial   BankMatchStatus = "partial"
)

type BankTransaction struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	StatementID     uuid.UUID
	BankAccountID   uuid.UUID
	TransactionDate time.Time
	ValueDate       *time.Time
	DebitAmount     decimal.Decimal // برداشت
	CreditAmount    decimal.Decimal // واریز
	Description     string
	ReferenceNumber string
	Counterparty    string
	MatchStatus     BankMatchStatus
	RunningBalance  *decimal.Decimal
	Notes           string
	CreatedAt       time.Time
	// computed
	MatchedAmount decimal.Decimal // مجموع matched از links
}

type CreateBankTransactionInput struct {
	TransactionDate time.Time
	ValueDate       *time.Time
	DebitAmount     decimal.Decimal
	CreditAmount    decimal.Decimal
	Description     string
	ReferenceNumber string
	Counterparty    string
	RunningBalance  *decimal.Decimal
}

// Amount مبلغ خالص: credit مثبت، debit منفی
func (t *BankTransaction) NetAmount() decimal.Decimal {
	return t.CreditAmount.Sub(t.DebitAmount)
}

// ── Match Link ───────────────────────────────────────────────────

type BankMatchType string

const (
	BankMatchAuto      BankMatchType = "auto"
	BankMatchManual    BankMatchType = "manual"
	BankMatchSuggested BankMatchType = "suggested"
)

type BankMatchLink struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	BankTransactionID uuid.UUID
	JournalLineID     uuid.UUID
	MatchedAmount     decimal.Decimal
	MatchType         BankMatchType
	ConfidenceScore   int
	MatchedAt         time.Time
	MatchedBy         *uuid.UUID
	// computed (در view)
	JournalEntryID  uuid.UUID
	DocumentNumber  int
	EntryDate       time.Time
	LineDescription string
	LineDebit       decimal.Decimal
	LineCredit      decimal.Decimal
}

// ── Reconciliation ───────────────────────────────────────────────

type BankReconciliation struct {
	ID                   uuid.UUID
	TenantID             uuid.UUID
	BankAccountID        uuid.UUID
	StatementID          uuid.UUID
	ReconciliationDate   time.Time
	BankClosingBalance   decimal.Decimal
	LedgerClosingBalance decimal.Decimal
	Difference           decimal.Decimal
	TotalMatched         decimal.Decimal
	TotalUnmatched       decimal.Decimal
	Notes                string
	Status               string // completed | cancelled
	CreatedAt            time.Time
	CreatedBy            *uuid.UUID
}

// ── Match Suggestion ─────────────────────────────────────────────

// MatchSuggestion پیشنهاد سیستم برای تطبیق
type MatchSuggestion struct {
	BankTransactionID uuid.UUID
	JournalLineID     uuid.UUID
	JournalEntryID    uuid.UUID
	DocumentNumber    int
	EntryDate         time.Time
	LineDescription   string
	LineDebit         decimal.Decimal
	LineCredit        decimal.Decimal
	Confidence        int      // 0-100
	Reasons           []string // ["مبلغ یکسان", "تاریخ مطابق"]
}

// ── Unmatched Ledger Line ────────────────────────────────────────

// UnmatchedJournalLine — یک خط دفتر برای حساب بانک که هنوز با هیچ tx تطبیق نشده
type UnmatchedJournalLine struct {
	JournalLineID  uuid.UUID
	JournalEntryID uuid.UUID
	DocumentNumber int
	EntryDate      time.Time
	Description    string
	Debit          decimal.Decimal
	Credit         decimal.Decimal
	NetAmount      decimal.Decimal // credit - debit از منظر حساب بانک
}
