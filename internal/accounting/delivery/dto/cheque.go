package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Cheque
// ════════════════════════════════════════════════════════════════

type ChequeResponse struct {
	ID               uuid.UUID  `json:"id"`
	Direction        string     `json:"direction"`
	ChequeNumber     string     `json:"cheque_number"`
	ChequeSerial     string     `json:"cheque_serial"`
	Amount           string     `json:"amount"`
	CurrencyCode     string     `json:"currency_code"`
	IssueDate        string     `json:"issue_date"`
	DueDate          string     `json:"due_date"`
	BankName         string     `json:"bank_name"`
	BranchName       string     `json:"branch_name"`
	BankAccountID    *uuid.UUID `json:"bank_account_id"`
	BankAccountName  string     `json:"bank_account_name"`
	CounterpartyID   *uuid.UUID `json:"counterparty_id"`
	CounterpartyName string     `json:"counterparty_name"`
	PayerName        string     `json:"payer_name"`
	Status           string     `json:"status"`
	NotesAccountID   *uuid.UUID `json:"notes_account_id"`
	Description      string     `json:"description"`
	Notes            string     `json:"notes"`
	DaysUntilDue     int        `json:"days_until_due"`
	Urgency          string     `json:"urgency"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func ToChequeResponse(c *domain.Cheque) *ChequeResponse {
	return &ChequeResponse{
		ID: c.ID, Direction: string(c.Direction),
		ChequeNumber: c.ChequeNumber, ChequeSerial: c.ChequeSerial,
		Amount: c.Amount.String(), CurrencyCode: c.CurrencyCode,
		IssueDate: c.IssueDate.Format("2006-01-02"),
		DueDate:   c.DueDate.Format("2006-01-02"),
		BankName:  c.BankName, BranchName: c.BranchName,
		BankAccountID: c.BankAccountID, BankAccountName: c.BankAccountName,
		CounterpartyID:   c.CounterpartyID,
		CounterpartyName: c.CounterpartyName,
		PayerName:        c.PayerName,
		Status:           string(c.Status),
		NotesAccountID:   c.NotesAccountID,
		Description:      c.Description, Notes: c.Notes,
		DaysUntilDue: c.DaysUntilDue, Urgency: c.Urgency,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// ── Create Request ──────────────────────────────────────────────

type CreateChequeRequest struct {
	Direction        string     `json:"direction"`
	ChequeNumber     string     `json:"cheque_number"`
	ChequeSerial     string     `json:"cheque_serial"`
	Amount           string     `json:"amount"`
	CurrencyCode     string     `json:"currency_code"`
	IssueDate        string     `json:"issue_date"`
	DueDate          string     `json:"due_date"`
	BankName         string     `json:"bank_name"`
	BranchName       string     `json:"branch_name"`
	BankAccountID    *uuid.UUID `json:"bank_account_id"`
	CounterpartyID   *uuid.UUID `json:"counterparty_id"`
	CounterpartyName string     `json:"counterparty_name"`
	PayerName        string     `json:"payer_name"`
	NotesAccountID   *uuid.UUID `json:"notes_account_id"`
	Description      string     `json:"description"`
	Notes            string     `json:"notes"`
}

func (r *CreateChequeRequest) ToDomain(tenantID, userID uuid.UUID) (*domain.CreateChequeInput, error) {
	amt, err := decimal.NewFromString(r.Amount)
	if err != nil {
		return nil, err
	}
	issue, err := time.Parse("2006-01-02", r.IssueDate)
	if err != nil {
		return nil, err
	}
	due, err := time.Parse("2006-01-02", r.DueDate)
	if err != nil {
		return nil, err
	}
	return &domain.CreateChequeInput{
		TenantID: tenantID, Direction: domain.ChequeDirection(r.Direction),
		ChequeNumber: r.ChequeNumber, ChequeSerial: r.ChequeSerial,
		Amount: amt, CurrencyCode: r.CurrencyCode,
		IssueDate: issue, DueDate: due,
		BankName: r.BankName, BranchName: r.BranchName,
		BankAccountID:    r.BankAccountID,
		CounterpartyID:   r.CounterpartyID,
		CounterpartyName: r.CounterpartyName, PayerName: r.PayerName,
		NotesAccountID: r.NotesAccountID,
		Description:    r.Description, Notes: r.Notes,
		CreatedBy: userID,
	}, nil
}

// ── Update Request ──────────────────────────────────────────────

type UpdateChequeRequest struct {
	ChequeNumber     string `json:"cheque_number"`
	ChequeSerial     string `json:"cheque_serial"`
	Amount           string `json:"amount"`
	IssueDate        string `json:"issue_date"`
	DueDate          string `json:"due_date"`
	BankName         string `json:"bank_name"`
	BranchName       string `json:"branch_name"`
	CounterpartyName string `json:"counterparty_name"`
	PayerName        string `json:"payer_name"`
	Description      string `json:"description"`
	Notes            string `json:"notes"`
}

func (r *UpdateChequeRequest) ToDomain() (*domain.UpdateChequeInput, error) {
	amt, err := decimal.NewFromString(r.Amount)
	if err != nil {
		return nil, err
	}
	issue, err := time.Parse("2006-01-02", r.IssueDate)
	if err != nil {
		return nil, err
	}
	due, err := time.Parse("2006-01-02", r.DueDate)
	if err != nil {
		return nil, err
	}
	return &domain.UpdateChequeInput{
		ChequeNumber: r.ChequeNumber, ChequeSerial: r.ChequeSerial,
		Amount: amt, IssueDate: issue, DueDate: due,
		BankName: r.BankName, BranchName: r.BranchName,
		CounterpartyName: r.CounterpartyName, PayerName: r.PayerName,
		Description: r.Description, Notes: r.Notes,
	}, nil
}

// ════════════════════════════════════════════════════════════════
// Event
// ════════════════════════════════════════════════════════════════

type ChequeEventResponse struct {
	ID                      uuid.UUID  `json:"id"`
	EventType               string     `json:"event_type"`
	EventDate               string     `json:"event_date"`
	RelatedBankAccountID    *uuid.UUID `json:"related_bank_account_id"`
	RelatedBankAccountName  string     `json:"related_bank_account_name"`
	RelatedCounterpartyID   *uuid.UUID `json:"related_counterparty_id"`
	RelatedCounterpartyName string     `json:"related_counterparty_name"`
	Reason                  string     `json:"reason"`
	JournalEntryID          *uuid.UUID `json:"journal_entry_id"`
	DocumentNumber          int        `json:"document_number"`
	FeeAmount               string     `json:"fee_amount"`
	Description             string     `json:"description"`
	CreatedAt               time.Time  `json:"created_at"`
}

func ToChequeEventResponse(e *domain.ChequeEvent) *ChequeEventResponse {
	return &ChequeEventResponse{
		ID:                      e.ID,
		EventType:               string(e.EventType),
		EventDate:               e.EventDate.Format("2006-01-02"),
		RelatedBankAccountID:    e.RelatedBankAccountID,
		RelatedBankAccountName:  e.RelatedBankAccountName,
		RelatedCounterpartyID:   e.RelatedCounterpartyID,
		RelatedCounterpartyName: e.RelatedCounterpartyName,
		Reason:                  e.Reason,
		JournalEntryID:          e.JournalEntryID,
		DocumentNumber:          e.DocumentNumber,
		FeeAmount:               e.FeeAmount.String(),
		Description:             e.Description,
		CreatedAt:               e.CreatedAt,
	}
}

// ════════════════════════════════════════════════════════════════
// Stats
// ════════════════════════════════════════════════════════════════

type ChequeStatsResponse struct {
	ReceivedInHand          int    `json:"received_in_hand"`
	ReceivedInHandAmount    string `json:"received_in_hand_amount"`
	ReceivedDeposited       int    `json:"received_deposited"`
	ReceivedDepositedAmount string `json:"received_deposited_amount"`
	IssuedActive            int    `json:"issued_active"`
	IssuedActiveAmount      string `json:"issued_active_amount"`
	OverdueReceived         int    `json:"overdue_received"`
	OverdueIssued           int    `json:"overdue_issued"`
	OverdueAmount           string `json:"overdue_amount"`
	UpcomingReceived        int    `json:"upcoming_received"`
	UpcomingIssued          int    `json:"upcoming_issued"`
	UpcomingAmount          string `json:"upcoming_amount"`
	BouncedCount            int    `json:"bounced_count"`
	BouncedAmount           string `json:"bounced_amount"`
}

func ToChequeStatsResponse(s *domain.ChequeStats) *ChequeStatsResponse {
	return &ChequeStatsResponse{
		ReceivedInHand: s.ReceivedInHand, ReceivedInHandAmount: s.ReceivedInHandAmount.String(),
		ReceivedDeposited: s.ReceivedDeposited, ReceivedDepositedAmount: s.ReceivedDepositedAmount.String(),
		IssuedActive: s.IssuedActive, IssuedActiveAmount: s.IssuedActiveAmount.String(),
		OverdueReceived: s.OverdueReceived, OverdueIssued: s.OverdueIssued, OverdueAmount: s.OverdueAmount.String(),
		UpcomingReceived: s.UpcomingReceived, UpcomingIssued: s.UpcomingIssued, UpcomingAmount: s.UpcomingAmount.String(),
		BouncedCount: s.BouncedCount, BouncedAmount: s.BouncedAmount.String(),
	}
}

// ════════════════════════════════════════════════════════════════
// Settings
// ════════════════════════════════════════════════════════════════

type ChequeSettingsResponse struct {
	NotesReceivableAccountID   *uuid.UUID `json:"notes_receivable_account_id"`
	NotesPayableAccountID      *uuid.UUID `json:"notes_payable_account_id"`
	NotesInCollectionAccountID *uuid.UUID `json:"notes_in_collection_account_id"`
}

func ToChequeSettingsResponse(s *domain.ChequeSettings) *ChequeSettingsResponse {
	return &ChequeSettingsResponse{
		NotesReceivableAccountID:   s.NotesReceivableAccountID,
		NotesPayableAccountID:      s.NotesPayableAccountID,
		NotesInCollectionAccountID: s.NotesInCollectionAccountID,
	}
}

type UpdateChequeSettingsRequest struct {
	NotesReceivableAccountID   *uuid.UUID `json:"notes_receivable_account_id"`
	NotesPayableAccountID      *uuid.UUID `json:"notes_payable_account_id"`
	NotesInCollectionAccountID *uuid.UUID `json:"notes_in_collection_account_id"`
}

// ════════════════════════════════════════════════════════════════
// Operation requests
// ════════════════════════════════════════════════════════════════

type DepositChequeRequest struct {
	BankAccountID uuid.UUID `json:"bank_account_id"`
	EventDate     string    `json:"event_date"`
}

type ClearChequeRequest struct {
	BankAccountID uuid.UUID `json:"bank_account_id"`
	EventDate     string    `json:"event_date"`
}

type BounceChequeRequest struct {
	Reason    string `json:"reason"`
	FeeAmount string `json:"fee_amount"`
	EventDate string `json:"event_date"`
}

type EndorseChequeRequest struct {
	CounterpartyID uuid.UUID `json:"counterparty_id"`
	EventDate      string    `json:"event_date"`
}

type CancelChequeRequest struct {
	Reason    string `json:"reason"`
	EventDate string `json:"event_date"`
}

type OperationResponse struct {
	Event          *ChequeEventResponse `json:"event"`
	JournalEntryID uuid.UUID            `json:"journal_entry_id"`
	DocumentNumber int                  `json:"document_number"`
}
