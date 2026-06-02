package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Cheque Direction ─────────────────────────────────────────────

type ChequeDirection string

const (
	ChequeReceived ChequeDirection = "received" // دریافتی (از مشتری)
	ChequeIssued   ChequeDirection = "issued"   // پرداختی (به تامین‌کننده)
)

// ── Cheque Status ────────────────────────────────────────────────

type ChequeStatus string

const (
	// مشترک
	ChequeStatusBounced ChequeStatus = "bounced" // برگشتی
	ChequeStatusCleared ChequeStatus = "cleared" // وصول/پرداخت شده

	// received only
	ChequeStatusInHand          ChequeStatus = "in_hand"           // در دست
	ChequeStatusDeposited       ChequeStatus = "deposited"         // نزد بانک (در جریان وصول)
	ChequeStatusEndorsed        ChequeStatus = "endorsed"          // ظهرنویسی شده
	ChequeStatusReturnedToPayer ChequeStatus = "returned_to_payer" // عودت به صادرکننده

	// issued only
	ChequeStatusIssued    ChequeStatus = "issued"    // صادر شده
	ChequeStatusCancelled ChequeStatus = "cancelled" // ابطال شده
)

// ── Cheque Event Type ────────────────────────────────────────────

type ChequeEventType string

const (
	// received
	ChequeEventReceive        ChequeEventType = "receive"         // دریافت از مشتری
	ChequeEventDeposit        ChequeEventType = "deposit"         // واگذاری به بانک
	ChequeEventClearReceived  ChequeEventType = "clear_received"  // وصول
	ChequeEventBounceReceived ChequeEventType = "bounce_received" // برگشت
	ChequeEventEndorse        ChequeEventType = "endorse"         // ظهرنویسی
	ChequeEventReturnToPayer  ChequeEventType = "return_to_payer" // عودت

	// issued
	ChequeEventIssue        ChequeEventType = "issue"         // صدور
	ChequeEventClearIssued  ChequeEventType = "clear_issued"  // پرداخت/وصول از حساب ما
	ChequeEventBounceIssued ChequeEventType = "bounce_issued" // برگشت
	ChequeEventCancel       ChequeEventType = "cancel"        // ابطال
)

// ── Cheque ──────────────────────────────────────────────────────

type Cheque struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	Direction        ChequeDirection
	ChequeNumber     string
	ChequeSerial     string
	Amount           decimal.Decimal
	CurrencyCode     string
	IssueDate        time.Time
	DueDate          time.Time
	BankName         string
	BranchName       string
	BankAccountID    *uuid.UUID
	CounterpartyID   *uuid.UUID
	CounterpartyName string
	PayerName        string
	Status           ChequeStatus
	NotesAccountID   *uuid.UUID
	Description      string
	Notes            string
	CreatedAt        time.Time
	CreatedBy        *uuid.UUID
	UpdatedAt        time.Time

	// computed
	BankAccountName   string
	CounterpartyName2 string // در صورت join با floating_subs
	DaysUntilDue      int    // محاسبه‌شده
	Urgency           string // overdue | urgent | soon | upcoming | future
}

// CreateChequeInput
type CreateChequeInput struct {
	TenantID         uuid.UUID
	Direction        ChequeDirection
	ChequeNumber     string
	ChequeSerial     string
	Amount           decimal.Decimal
	CurrencyCode     string
	IssueDate        time.Time
	DueDate          time.Time
	BankName         string
	BranchName       string
	BankAccountID    *uuid.UUID
	CounterpartyID   *uuid.UUID
	CounterpartyName string
	PayerName        string
	NotesAccountID   *uuid.UUID
	Description      string
	Notes            string
	CreatedBy        uuid.UUID
}

// UpdateChequeInput
type UpdateChequeInput struct {
	ChequeNumber     string
	ChequeSerial     string
	Amount           decimal.Decimal
	IssueDate        time.Time
	DueDate          time.Time
	BankName         string
	BranchName       string
	CounterpartyName string
	PayerName        string
	Description      string
	Notes            string
}

// ── Cheque Event ────────────────────────────────────────────────

type ChequeEvent struct {
	ID                    uuid.UUID
	TenantID              uuid.UUID
	ChequeID              uuid.UUID
	EventType             ChequeEventType
	EventDate             time.Time
	RelatedBankAccountID  *uuid.UUID
	RelatedCounterpartyID *uuid.UUID
	Reason                string
	JournalEntryID        *uuid.UUID
	FeeAmount             decimal.Decimal
	Description           string
	CreatedAt             time.Time
	CreatedBy             *uuid.UUID

	// computed
	RelatedBankAccountName  string
	RelatedCounterpartyName string
	DocumentNumber          int // در صورت وجود journal
}

// ── Cheque Settings ─────────────────────────────────────────────

type ChequeSettings struct {
	NotesReceivableAccountID   *uuid.UUID
	NotesPayableAccountID      *uuid.UUID
	NotesInCollectionAccountID *uuid.UUID
}

// ── Cheque Stats (برای داشبورد چک) ──────────────────────────────

type ChequeStats struct {
	// Received
	ReceivedInHand          int
	ReceivedInHandAmount    decimal.Decimal
	ReceivedDeposited       int
	ReceivedDepositedAmount decimal.Decimal

	// Issued
	IssuedActive       int // status = issued
	IssuedActiveAmount decimal.Decimal

	// Overdue (سررسید گذشته اما هنوز clear نشده)
	OverdueReceived int
	OverdueIssued   int
	OverdueAmount   decimal.Decimal

	// Upcoming (تا ۷ روز آینده)
	UpcomingReceived int
	UpcomingIssued   int
	UpcomingAmount   decimal.Decimal

	// Bounced YTD
	BouncedCount  int
	BouncedAmount decimal.Decimal
}

// ── Operation Inputs (برای هر event) ────────────────────────────

// DepositChequeInput — واگذاری چک دریافتی به بانک
type DepositChequeInput struct {
	TenantID      uuid.UUID
	ChequeID      uuid.UUID
	BankAccountID uuid.UUID // به کدام حساب بانکی سپرده می‌شود
	EventDate     time.Time
	UserID        uuid.UUID
}

// ClearChequeInput — وصول/پرداخت چک
type ClearChequeInput struct {
	TenantID      uuid.UUID
	ChequeID      uuid.UUID
	BankAccountID uuid.UUID // برای issued: همان حساب چک. برای received: حساب مقصد
	EventDate     time.Time
	UserID        uuid.UUID
}

// BounceChequeInput — برگشت چک
type BounceChequeInput struct {
	TenantID  uuid.UUID
	ChequeID  uuid.UUID
	Reason    string
	FeeAmount decimal.Decimal // کارمزد برگشت (اختیاری)
	EventDate time.Time
	UserID    uuid.UUID
}

// EndorseChequeInput — ظهرنویسی به دیگری
type EndorseChequeInput struct {
	TenantID       uuid.UUID
	ChequeID       uuid.UUID
	CounterpartyID uuid.UUID // به کدام تامین‌کننده داده می‌شود
	EventDate      time.Time
	UserID         uuid.UUID
}

// CancelChequeInput — ابطال چک صادره
type CancelChequeInput struct {
	TenantID  uuid.UUID
	ChequeID  uuid.UUID
	Reason    string
	EventDate time.Time
	UserID    uuid.UUID
}
