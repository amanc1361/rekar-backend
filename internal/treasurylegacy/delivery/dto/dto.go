package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
	"github.com/shopspring/decimal"
)

// ── Cash Box DTOs ─────────────────────────────────────────────

type CreateCashBoxRequest struct {
	Code            string     `json:"code"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	CurrencyCode    string     `json:"currency_code"`
	LedgerAccountID *uuid.UUID `json:"ledger_account_id"`
	CustodianName   string     `json:"custodian_name"`
	Location        string     `json:"location"`
	IsDefault       bool       `json:"is_default"`
}

type UpdateCashBoxRequest struct {
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	LedgerAccountID *uuid.UUID `json:"ledger_account_id"`
	CustodianName   string     `json:"custodian_name"`
	Location        string     `json:"location"`
	IsActive        bool       `json:"is_active"`
	IsDefault       bool       `json:"is_default"`
}

type CashBoxResponse struct {
	ID              string  `json:"id"`
	Code            string  `json:"code"`
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	CurrencyCode    string  `json:"currency_code"`
	LedgerAccountID *string `json:"ledger_account_id,omitempty"`
	CustodianName   string  `json:"custodian_name"`
	Location        string  `json:"location"`
	IsActive        bool    `json:"is_active"`
	IsDefault       bool    `json:"is_default"`
	Balance         string  `json:"balance,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

func CashBoxToResponse(c *domain.CashBox) *CashBoxResponse {
	r := &CashBoxResponse{
		ID: c.ID.String(), Code: c.Code, Name: c.Name, Description: c.Description,
		CurrencyCode: c.CurrencyCode, CustodianName: c.CustodianName, Location: c.Location,
		IsActive: c.IsActive, IsDefault: c.IsDefault,
		CreatedAt: c.CreatedAt.Format(time.RFC3339), UpdatedAt: c.UpdatedAt.Format(time.RFC3339),
	}
	if c.LedgerAccountID != nil {
		s := c.LedgerAccountID.String()
		r.LedgerAccountID = &s
	}
	return r
}

// ── Bank Account DTOs ─────────────────────────────────────────

type CreateBankAccountRequest struct {
	Code            string                 `json:"code"`
	Name            string                 `json:"name"`
	Description     string                 `json:"description"`
	BankName        string                 `json:"bank_name"`
	BranchName      string                 `json:"branch_name"`
	BranchCode      string                 `json:"branch_code"`
	AccountNumber   string                 `json:"account_number"`
	IBAN            string                 `json:"iban"`
	CardNumber      string                 `json:"card_number"`
	SwiftCode       string                 `json:"swift_code"`
	AccountType     domain.BankAccountType `json:"account_type"`
	CurrencyCode    string                 `json:"currency_code"`
	LedgerAccountID *uuid.UUID             `json:"ledger_account_id"`
	HolderName      string                 `json:"holder_name"`
	OpeningBalance  string                 `json:"opening_balance"`
	IsDefault       bool                   `json:"is_default"`
	Notes           string                 `json:"notes"`
}

type UpdateBankAccountRequest struct {
	Name            string                 `json:"name"`
	Description     string                 `json:"description"`
	BranchName      string                 `json:"branch_name"`
	BranchCode      string                 `json:"branch_code"`
	IBAN            string                 `json:"iban"`
	CardNumber      string                 `json:"card_number"`
	SwiftCode       string                 `json:"swift_code"`
	AccountType     domain.BankAccountType `json:"account_type"`
	LedgerAccountID *uuid.UUID             `json:"ledger_account_id"`
	HolderName      string                 `json:"holder_name"`
	IsActive        bool                   `json:"is_active"`
	IsDefault       bool                   `json:"is_default"`
	Notes           string                 `json:"notes"`
}

type BankAccountResponse struct {
	ID              string  `json:"id"`
	Code            string  `json:"code"`
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	BankName        string  `json:"bank_name"`
	BranchName      string  `json:"branch_name"`
	BranchCode      string  `json:"branch_code"`
	AccountNumber   string  `json:"account_number"`
	IBAN            string  `json:"iban"`
	CardNumber      string  `json:"card_number"`
	SwiftCode       string  `json:"swift_code"`
	AccountType     string  `json:"account_type"`
	CurrencyCode    string  `json:"currency_code"`
	LedgerAccountID *string `json:"ledger_account_id,omitempty"`
	HolderName      string  `json:"holder_name"`
	OpeningBalance  string  `json:"opening_balance"`
	IsActive        bool    `json:"is_active"`
	IsDefault       bool    `json:"is_default"`
	Notes           string  `json:"notes"`
	Balance         string  `json:"balance,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

func BankAccountToResponse(b *domain.BankAccount) *BankAccountResponse {
	r := &BankAccountResponse{
		ID: b.ID.String(), Code: b.Code, Name: b.Name, Description: b.Description,
		BankName: b.BankName, BranchName: b.BranchName, BranchCode: b.BranchCode,
		AccountNumber: b.AccountNumber, IBAN: b.IBAN, CardNumber: b.CardNumber, SwiftCode: b.SwiftCode,
		AccountType: string(b.AccountType), CurrencyCode: b.CurrencyCode,
		HolderName: b.HolderName, OpeningBalance: b.OpeningBalance.String(),
		IsActive: b.IsActive, IsDefault: b.IsDefault, Notes: b.Notes,
		CreatedAt: b.CreatedAt.Format(time.RFC3339), UpdatedAt: b.UpdatedAt.Format(time.RFC3339),
	}
	if b.LedgerAccountID != nil {
		s := b.LedgerAccountID.String()
		r.LedgerAccountID = &s
	}
	return r
}

// ── Cheque Book ────────────────────────────────────────────────

type CreateChequeBookRequest struct {
	BankAccountID uuid.UUID `json:"bank_account_id"`
	SeriesNumber  string    `json:"series_number"`
	StartNumber   int       `json:"start_number"`
	EndNumber     int       `json:"end_number"`
	ReceivedDate  string    `json:"received_date"`
	Notes         string    `json:"notes"`
}

type ChequeBookResponse struct {
	ID            string `json:"id"`
	BankAccountID string `json:"bank_account_id"`
	SeriesNumber  string `json:"series_number"`
	StartNumber   int    `json:"start_number"`
	EndNumber     int    `json:"end_number"`
	ReceivedDate  string `json:"received_date"`
	Notes         string `json:"notes"`
	IsActive      bool   `json:"is_active"`
	CreatedAt     string `json:"created_at"`
}

func ChequeBookToResponse(b *domain.ChequeBook) *ChequeBookResponse {
	return &ChequeBookResponse{
		ID: b.ID.String(), BankAccountID: b.BankAccountID.String(),
		SeriesNumber: b.SeriesNumber, StartNumber: b.StartNumber, EndNumber: b.EndNumber,
		ReceivedDate: b.ReceivedDate.Format("2006-01-02"), Notes: b.Notes,
		IsActive: b.IsActive, CreatedAt: b.CreatedAt.Format(time.RFC3339),
	}
}

// ── Treasury Transaction ────────────────────────────────────────

type CreateTreasuryTxRequest struct {
	FiscalYearID          uuid.UUID                  `json:"fiscal_year_id"`
	TransactionDate       string                     `json:"transaction_date"`
	Direction             domain.TreasuryDirection   `json:"direction"`
	Method                domain.TreasuryMethod      `json:"method"`
	AccountType           domain.TreasuryAccountType `json:"account_type"`
	CashBoxID             *uuid.UUID                 `json:"cash_box_id"`
	BankAccountID         *uuid.UUID                 `json:"bank_account_id"`
	Amount                string                     `json:"amount"`
	CurrencyCode          string                     `json:"currency_code"`
	CounterpartyAccountID *uuid.UUID                 `json:"counterparty_account_id"`
	Reference             string                     `json:"reference"`
	Description           string                     `json:"description"`
	ChequeID              *uuid.UUID                 `json:"cheque_id"`
}

type TreasuryTxResponse struct {
	ID                    string  `json:"id"`
	FiscalYearID          string  `json:"fiscal_year_id"`
	TransactionNumber     int     `json:"transaction_number"`
	TransactionDate       string  `json:"transaction_date"`
	Direction             string  `json:"direction"`
	Method                string  `json:"method"`
	AccountType           string  `json:"account_type"`
	CashBoxID             *string `json:"cash_box_id,omitempty"`
	BankAccountID         *string `json:"bank_account_id,omitempty"`
	Amount                string  `json:"amount"`
	CurrencyCode          string  `json:"currency_code"`
	CounterpartyAccountID *string `json:"counterparty_account_id,omitempty"`
	CounterpartyName      string  `json:"counterparty_name,omitempty"`
	Reference             string  `json:"reference"`
	Description           string  `json:"description"`
	ChequeID              *string `json:"cheque_id,omitempty"`
	JournalEntryID        *string `json:"journal_entry_id,omitempty"`
	IsReconciled          bool    `json:"is_reconciled"`
	IsVoided              bool    `json:"is_voided"`
	VoidReason            string  `json:"void_reason"`
	CreatedAt             string  `json:"created_at"`
}

func TreasuryTxToResponse(t *domain.TreasuryTransaction) *TreasuryTxResponse {
	r := &TreasuryTxResponse{
		ID: t.ID.String(), FiscalYearID: t.FiscalYearID.String(),
		TransactionNumber: t.TransactionNumber, TransactionDate: t.TransactionDate.Format("2006-01-02"),
		Direction: string(t.Direction), Method: string(t.Method),
		AccountType: string(t.AccountType), Amount: t.Amount.String(), CurrencyCode: t.CurrencyCode,
		Reference: t.Reference, Description: t.Description,
		CounterpartyName: t.CounterpartyName,
		IsReconciled:     t.IsReconciled, IsVoided: t.IsVoided, VoidReason: t.VoidReason,
		CreatedAt: t.CreatedAt.Format(time.RFC3339),
	}
	if t.CashBoxID != nil {
		s := t.CashBoxID.String()
		r.CashBoxID = &s
	}
	if t.BankAccountID != nil {
		s := t.BankAccountID.String()
		r.BankAccountID = &s
	}
	if t.CounterpartyAccountID != nil {
		s := t.CounterpartyAccountID.String()
		r.CounterpartyAccountID = &s
	}
	if t.ChequeID != nil {
		s := t.ChequeID.String()
		r.ChequeID = &s
	}
	if t.JournalEntryID != nil {
		s := t.JournalEntryID.String()
		r.JournalEntryID = &s
	}
	return r
}

// ── Internal Transfer ────────────────────────────────────────────

type CreateTransferRequest struct {
	FiscalYearID  uuid.UUID                  `json:"fiscal_year_id"`
	TransferDate  string                     `json:"transfer_date"`
	FromType      domain.TreasuryAccountType `json:"from_type"`
	FromCashBoxID *uuid.UUID                 `json:"from_cash_box_id"`
	FromBankID    *uuid.UUID                 `json:"from_bank_id"`
	ToType        domain.TreasuryAccountType `json:"to_type"`
	ToCashBoxID   *uuid.UUID                 `json:"to_cash_box_id"`
	ToBankID      *uuid.UUID                 `json:"to_bank_id"`
	Amount        string                     `json:"amount"`
	Fee           string                     `json:"fee"`
	FeeAccountID  *uuid.UUID                 `json:"fee_account_id"`
	Method        domain.TreasuryMethod      `json:"method"`
	Reference     string                     `json:"reference"`
	Description   string                     `json:"description"`
}

type InternalTransferResponse struct {
	ID               string  `json:"id"`
	FiscalYearID     string  `json:"fiscal_year_id"`
	TransferNumber   int     `json:"transfer_number"`
	TransferDate     string  `json:"transfer_date"`
	FromType         string  `json:"from_type"`
	FromCashBoxID    *string `json:"from_cash_box_id,omitempty"`
	FromBankID       *string `json:"from_bank_id,omitempty"`
	ToType           string  `json:"to_type"`
	ToCashBoxID      *string `json:"to_cash_box_id,omitempty"`
	ToBankID         *string `json:"to_bank_id,omitempty"`
	Amount           string  `json:"amount"`
	Fee              string  `json:"fee"`
	FeeAccountID     *string `json:"fee_account_id,omitempty"`
	Method           string  `json:"method"`
	Reference        string  `json:"reference"`
	Description      string  `json:"description"`
	OutTransactionID *string `json:"out_transaction_id,omitempty"`
	InTransactionID  *string `json:"in_transaction_id,omitempty"`
	JournalEntryID   *string `json:"journal_entry_id,omitempty"`
	IsVoided         bool    `json:"is_voided"`
	VoidReason       string  `json:"void_reason"`
	CreatedAt        string  `json:"created_at"`
}

func TransferToResponse(t *domain.InternalTransfer) *InternalTransferResponse {
	r := &InternalTransferResponse{
		ID: t.ID.String(), FiscalYearID: t.FiscalYearID.String(),
		TransferNumber: t.TransferNumber, TransferDate: t.TransferDate.Format("2006-01-02"),
		FromType: string(t.FromType), ToType: string(t.ToType),
		Amount: t.Amount.String(), Fee: t.Fee.String(),
		Method: string(t.Method), Reference: t.Reference, Description: t.Description,
		IsVoided: t.IsVoided, VoidReason: t.VoidReason,
		CreatedAt: t.CreatedAt.Format(time.RFC3339),
	}
	if t.FromCashBoxID != nil {
		s := t.FromCashBoxID.String()
		r.FromCashBoxID = &s
	}
	if t.FromBankID != nil {
		s := t.FromBankID.String()
		r.FromBankID = &s
	}
	if t.ToCashBoxID != nil {
		s := t.ToCashBoxID.String()
		r.ToCashBoxID = &s
	}
	if t.ToBankID != nil {
		s := t.ToBankID.String()
		r.ToBankID = &s
	}
	if t.FeeAccountID != nil {
		s := t.FeeAccountID.String()
		r.FeeAccountID = &s
	}
	if t.OutTransactionID != nil {
		s := t.OutTransactionID.String()
		r.OutTransactionID = &s
	}
	if t.InTransactionID != nil {
		s := t.InTransactionID.String()
		r.InTransactionID = &s
	}
	if t.JournalEntryID != nil {
		s := t.JournalEntryID.String()
		r.JournalEntryID = &s
	}
	return r
}

type VoidRequest struct {
	Reason string `json:"reason"`
}

type ReconcileRequest struct {
	Reference string `json:"reference"`
}

// ── Bank Statement ────────────────────────────────────────────

type CreateBankStatementRequest struct {
	BankAccountID  uuid.UUID                  `json:"bank_account_id"`
	StatementDate  string                     `json:"statement_date"`
	PeriodStart    string                     `json:"period_start"`
	PeriodEnd      string                     `json:"period_end"`
	OpeningBalance string                     `json:"opening_balance"`
	ClosingBalance string                     `json:"closing_balance"`
	Notes          string                     `json:"notes"`
	Lines          []BankStatementLineRequest `json:"lines"`
}

type BankStatementLineRequest struct {
	LineDate    string `json:"line_date"`
	Description string `json:"description"`
	Reference   string `json:"reference"`
	Debit       string `json:"debit"`
	Credit      string `json:"credit"`
}

type BankStatementResponse struct {
	ID             string                       `json:"id"`
	BankAccountID  string                       `json:"bank_account_id"`
	StatementDate  string                       `json:"statement_date"`
	PeriodStart    string                       `json:"period_start"`
	PeriodEnd      string                       `json:"period_end"`
	OpeningBalance string                       `json:"opening_balance"`
	ClosingBalance string                       `json:"closing_balance"`
	Notes          string                       `json:"notes"`
	Lines          []*BankStatementLineResponse `json:"lines"`
	CreatedAt      string                       `json:"created_at"`
}

type BankStatementLineResponse struct {
	ID                   string  `json:"id"`
	LineDate             string  `json:"line_date"`
	Description          string  `json:"description"`
	Reference            string  `json:"reference"`
	Debit                string  `json:"debit"`
	Credit               string  `json:"credit"`
	MatchedTransactionID *string `json:"matched_transaction_id,omitempty"`
	IsMatched            bool    `json:"is_matched"`
}

func StatementToResponse(s *domain.BankStatement) *BankStatementResponse {
	r := &BankStatementResponse{
		ID: s.ID.String(), BankAccountID: s.BankAccountID.String(),
		StatementDate:  s.StatementDate.Format("2006-01-02"),
		PeriodStart:    s.PeriodStart.Format("2006-01-02"),
		PeriodEnd:      s.PeriodEnd.Format("2006-01-02"),
		OpeningBalance: s.OpeningBalance.String(),
		ClosingBalance: s.ClosingBalance.String(),
		Notes:          s.Notes,
		Lines:          []*BankStatementLineResponse{},
		CreatedAt:      s.CreatedAt.Format(time.RFC3339),
	}
	for _, l := range s.Lines {
		lr := &BankStatementLineResponse{
			ID: l.ID.String(), LineDate: l.LineDate.Format("2006-01-02"),
			Description: l.Description, Reference: l.Reference,
			Debit: l.Debit.String(), Credit: l.Credit.String(),
			IsMatched: l.IsMatched,
		}
		if l.MatchedTransactionID != nil {
			id := l.MatchedTransactionID.String()
			lr.MatchedTransactionID = &id
		}
		r.Lines = append(r.Lines, lr)
	}
	return r
}

type MatchLineRequest struct {
	TransactionID uuid.UUID `json:"transaction_id"`
}

// ── Treasury Settings ──────────────────────────────────────────

type UpdateSettingsRequest struct {
	DefaultCashBoxID                 *uuid.UUID `json:"default_cash_box_id"`
	DefaultBankAccountID             *uuid.UUID `json:"default_bank_account_id"`
	DefaultChequeReceivableAccountID *uuid.UUID `json:"default_cheque_receivable_account_id"`
	DefaultChequePayableAccountID    *uuid.UUID `json:"default_cheque_payable_account_id"`
	DefaultBankFeeAccountID          *uuid.UUID `json:"default_bank_fee_account_id"`
}

type SettingsResponse struct {
	DefaultCashBoxID                 *string `json:"default_cash_box_id,omitempty"`
	DefaultBankAccountID             *string `json:"default_bank_account_id,omitempty"`
	DefaultChequeReceivableAccountID *string `json:"default_cheque_receivable_account_id,omitempty"`
	DefaultChequePayableAccountID    *string `json:"default_cheque_payable_account_id,omitempty"`
	DefaultBankFeeAccountID          *string `json:"default_bank_fee_account_id,omitempty"`
}

func SettingsToResponse(s *domain.TreasurySettings) *SettingsResponse {
	r := &SettingsResponse{}
	if s.DefaultCashBoxID != nil {
		v := s.DefaultCashBoxID.String()
		r.DefaultCashBoxID = &v
	}
	if s.DefaultBankAccountID != nil {
		v := s.DefaultBankAccountID.String()
		r.DefaultBankAccountID = &v
	}
	if s.DefaultChequeReceivableAccountID != nil {
		v := s.DefaultChequeReceivableAccountID.String()
		r.DefaultChequeReceivableAccountID = &v
	}
	if s.DefaultChequePayableAccountID != nil {
		v := s.DefaultChequePayableAccountID.String()
		r.DefaultChequePayableAccountID = &v
	}
	if s.DefaultBankFeeAccountID != nil {
		v := s.DefaultBankFeeAccountID.String()
		r.DefaultBankFeeAccountID = &v
	}
	return r
}

// ── Suggestion DTO ──────────────────────────────────────────────

type MatchSuggestion struct {
	LineID       string                `json:"line_id"`
	Transactions []*TreasuryTxResponse `json:"transactions"`
}

// Parse helpers
func ParseDecimal(s string) decimal.Decimal {
	if s == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func ParseDate(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse("2006-01-02", s)
}
