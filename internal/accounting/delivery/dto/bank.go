package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Bank Account
// ════════════════════════════════════════════════════════════════

type BankAccountResponse struct {
	ID                uuid.UUID `json:"id"`
	LedgerAccountID   uuid.UUID `json:"ledger_account_id"`
	LedgerAccountCode string    `json:"ledger_account_code"`
	LedgerAccountName string    `json:"ledger_account_name"`
	BankName          string    `json:"bank_name"`
	BranchName        string    `json:"branch_name"`
	AccountNumber     string    `json:"account_number"`
	IBAN              string    `json:"iban"`
	CardNumber        string    `json:"card_number"`
	CurrencyCode      string    `json:"currency_code"`
	IsActive          bool      `json:"is_active"`
	OpeningBalance    string    `json:"opening_balance"`
	OpeningDate       string    `json:"opening_date"`
	CurrentBalance    string    `json:"current_balance"`
	Notes             string    `json:"notes"`
	CreatedAt         time.Time `json:"created_at"`
}

func ToBankAccountResponse(a *domain.BankAccount) *BankAccountResponse {
	return &BankAccountResponse{
		ID: a.ID, LedgerAccountID: a.LedgerAccountID,
		LedgerAccountCode: a.LedgerAccountCode, LedgerAccountName: a.LedgerAccountName,
		BankName: a.BankName, BranchName: a.BranchName,
		AccountNumber: a.AccountNumber, IBAN: a.IBAN, CardNumber: a.CardNumber,
		CurrencyCode: a.CurrencyCode, IsActive: a.IsActive,
		OpeningBalance: a.OpeningBalance.String(),
		OpeningDate:    a.OpeningDate.Format("2006-01-02"),
		CurrentBalance: a.CurrentBalance.String(),
		Notes:          a.Notes,
		CreatedAt:      a.CreatedAt,
	}
}

type CreateBankAccountRequest struct {
	LedgerAccountID uuid.UUID `json:"ledger_account_id"`
	BankName        string    `json:"bank_name"`
	BranchName      string    `json:"branch_name"`
	AccountNumber   string    `json:"account_number"`
	IBAN            string    `json:"iban"`
	CardNumber      string    `json:"card_number"`
	CurrencyCode    string    `json:"currency_code"`
	OpeningBalance  string    `json:"opening_balance"`
	OpeningDate     string    `json:"opening_date"`
	Notes           string    `json:"notes"`
}

func (r *CreateBankAccountRequest) ToDomain(tenantID uuid.UUID) (*domain.CreateBankAccountInput, error) {
	in := &domain.CreateBankAccountInput{
		TenantID: tenantID, LedgerAccountID: r.LedgerAccountID,
		BankName: r.BankName, BranchName: r.BranchName,
		AccountNumber: r.AccountNumber, IBAN: r.IBAN, CardNumber: r.CardNumber,
		CurrencyCode: r.CurrencyCode, Notes: r.Notes,
	}
	if r.OpeningBalance != "" {
		b, err := decimal.NewFromString(r.OpeningBalance)
		if err == nil {
			in.OpeningBalance = b
		}
	}
	if r.OpeningDate != "" {
		t, err := time.Parse("2006-01-02", r.OpeningDate)
		if err == nil {
			in.OpeningDate = t
		}
	}
	return in, nil
}

type UpdateBankAccountRequest struct {
	BankName      string `json:"bank_name"`
	BranchName    string `json:"branch_name"`
	AccountNumber string `json:"account_number"`
	IBAN          string `json:"iban"`
	CardNumber    string `json:"card_number"`
	IsActive      bool   `json:"is_active"`
	Notes         string `json:"notes"`
}

func (r *UpdateBankAccountRequest) ToDomain() *domain.UpdateBankAccountInput {
	return &domain.UpdateBankAccountInput{
		BankName: r.BankName, BranchName: r.BranchName,
		AccountNumber: r.AccountNumber, IBAN: r.IBAN, CardNumber: r.CardNumber,
		IsActive: r.IsActive, Notes: r.Notes,
	}
}

// ════════════════════════════════════════════════════════════════
// Statement
// ════════════════════════════════════════════════════════════════

type BankStatementResponse struct {
	ID               uuid.UUID `json:"id"`
	BankAccountID    uuid.UUID `json:"bank_account_id"`
	PeriodStart      string    `json:"period_start"`
	PeriodEnd        string    `json:"period_end"`
	OpeningBalance   string    `json:"opening_balance"`
	ClosingBalance   string    `json:"closing_balance"`
	Source           string    `json:"source"`
	SourceFileName   string    `json:"source_file_name"`
	Status           string    `json:"status"`
	Notes            string    `json:"notes"`
	TransactionCount int       `json:"transaction_count"`
	MatchedCount     int       `json:"matched_count"`
	UnmatchedCount   int       `json:"unmatched_count"`
	CreatedAt        time.Time `json:"created_at"`
}

func ToBankStatementResponse(s *domain.BankStatement) *BankStatementResponse {
	return &BankStatementResponse{
		ID: s.ID, BankAccountID: s.BankAccountID,
		PeriodStart:    s.PeriodStart.Format("2006-01-02"),
		PeriodEnd:      s.PeriodEnd.Format("2006-01-02"),
		OpeningBalance: s.OpeningBalance.String(),
		ClosingBalance: s.ClosingBalance.String(),
		Source:         string(s.Source), SourceFileName: s.SourceFileName,
		Status: string(s.Status), Notes: s.Notes,
		TransactionCount: s.TransactionCount,
		MatchedCount:     s.MatchedCount, UnmatchedCount: s.UnmatchedCount,
		CreatedAt: s.CreatedAt,
	}
}

type BankTransactionInput struct {
	TransactionDate string `json:"transaction_date"`
	ValueDate       string `json:"value_date,omitempty"`
	DebitAmount     string `json:"debit_amount"`
	CreditAmount    string `json:"credit_amount"`
	Description     string `json:"description"`
	ReferenceNumber string `json:"reference_number"`
	Counterparty    string `json:"counterparty"`
	RunningBalance  string `json:"running_balance,omitempty"`
}

func (t *BankTransactionInput) ToDomain() (*domain.CreateBankTransactionInput, error) {
	out := &domain.CreateBankTransactionInput{
		Description:     t.Description,
		ReferenceNumber: t.ReferenceNumber,
		Counterparty:    t.Counterparty,
	}
	td, err := time.Parse("2006-01-02", t.TransactionDate)
	if err != nil {
		return nil, err
	}
	out.TransactionDate = td
	if t.ValueDate != "" {
		vd, err := time.Parse("2006-01-02", t.ValueDate)
		if err == nil {
			out.ValueDate = &vd
		}
	}
	if t.DebitAmount != "" {
		d, _ := decimal.NewFromString(t.DebitAmount)
		out.DebitAmount = d
	}
	if t.CreditAmount != "" {
		c, _ := decimal.NewFromString(t.CreditAmount)
		out.CreditAmount = c
	}
	if t.RunningBalance != "" {
		rb, err := decimal.NewFromString(t.RunningBalance)
		if err == nil {
			out.RunningBalance = &rb
		}
	}
	return out, nil
}

type CreateStatementRequest struct {
	BankAccountID  uuid.UUID              `json:"bank_account_id"`
	PeriodStart    string                 `json:"period_start"`
	PeriodEnd      string                 `json:"period_end"`
	OpeningBalance string                 `json:"opening_balance"`
	ClosingBalance string                 `json:"closing_balance"`
	Source         string                 `json:"source"`
	SourceFileName string                 `json:"source_file_name"`
	Notes          string                 `json:"notes"`
	Transactions   []BankTransactionInput `json:"transactions"`
}

func (r *CreateStatementRequest) ToDomain(tenantID, userID uuid.UUID) (*domain.CreateBankStatementInput, error) {
	in := &domain.CreateBankStatementInput{
		TenantID: tenantID, BankAccountID: r.BankAccountID,
		Source:         domain.BankStatementSource(r.Source),
		SourceFileName: r.SourceFileName, Notes: r.Notes,
		CreatedBy: userID,
	}
	ps, err := time.Parse("2006-01-02", r.PeriodStart)
	if err != nil {
		return nil, err
	}
	in.PeriodStart = ps
	pe, err := time.Parse("2006-01-02", r.PeriodEnd)
	if err != nil {
		return nil, err
	}
	in.PeriodEnd = pe
	if r.OpeningBalance != "" {
		b, _ := decimal.NewFromString(r.OpeningBalance)
		in.OpeningBalance = b
	}
	if r.ClosingBalance != "" {
		b, _ := decimal.NewFromString(r.ClosingBalance)
		in.ClosingBalance = b
	}
	for _, tx := range r.Transactions {
		t, err := tx.ToDomain()
		if err != nil {
			return nil, err
		}
		in.Transactions = append(in.Transactions, *t)
	}
	return in, nil
}

// ════════════════════════════════════════════════════════════════
// Transaction
// ════════════════════════════════════════════════════════════════

type BankTransactionResponse struct {
	ID              uuid.UUID `json:"id"`
	StatementID     uuid.UUID `json:"statement_id"`
	BankAccountID   uuid.UUID `json:"bank_account_id"`
	TransactionDate string    `json:"transaction_date"`
	ValueDate       *string   `json:"value_date,omitempty"`
	DebitAmount     string    `json:"debit_amount"`
	CreditAmount    string    `json:"credit_amount"`
	Description     string    `json:"description"`
	ReferenceNumber string    `json:"reference_number"`
	Counterparty    string    `json:"counterparty"`
	MatchStatus     string    `json:"match_status"`
	RunningBalance  *string   `json:"running_balance,omitempty"`
	Notes           string    `json:"notes"`
	CreatedAt       time.Time `json:"created_at"`
}

func ToBankTxResponse(t *domain.BankTransaction) *BankTransactionResponse {
	out := &BankTransactionResponse{
		ID: t.ID, StatementID: t.StatementID, BankAccountID: t.BankAccountID,
		TransactionDate: t.TransactionDate.Format("2006-01-02"),
		DebitAmount:     t.DebitAmount.String(),
		CreditAmount:    t.CreditAmount.String(),
		Description:     t.Description, ReferenceNumber: t.ReferenceNumber, Counterparty: t.Counterparty,
		MatchStatus: string(t.MatchStatus),
		Notes:       t.Notes, CreatedAt: t.CreatedAt,
	}
	if t.ValueDate != nil {
		s := t.ValueDate.Format("2006-01-02")
		out.ValueDate = &s
	}
	if t.RunningBalance != nil {
		s := t.RunningBalance.String()
		out.RunningBalance = &s
	}
	return out
}

// ════════════════════════════════════════════════════════════════
// Match
// ════════════════════════════════════════════════════════════════

type BankMatchResponse struct {
	ID                uuid.UUID `json:"id"`
	BankTransactionID uuid.UUID `json:"bank_transaction_id"`
	JournalLineID     uuid.UUID `json:"journal_line_id"`
	JournalEntryID    uuid.UUID `json:"journal_entry_id"`
	DocumentNumber    int       `json:"document_number"`
	EntryDate         string    `json:"entry_date"`
	LineDescription   string    `json:"line_description"`
	LineDebit         string    `json:"line_debit"`
	LineCredit        string    `json:"line_credit"`
	MatchedAmount     string    `json:"matched_amount"`
	MatchType         string    `json:"match_type"`
	ConfidenceScore   int       `json:"confidence_score"`
	MatchedAt         time.Time `json:"matched_at"`
}

func ToMatchResponse(m *domain.BankMatchLink) *BankMatchResponse {
	return &BankMatchResponse{
		ID: m.ID, BankTransactionID: m.BankTransactionID, JournalLineID: m.JournalLineID,
		JournalEntryID: m.JournalEntryID, DocumentNumber: m.DocumentNumber,
		EntryDate:       m.EntryDate.Format("2006-01-02"),
		LineDescription: m.LineDescription,
		LineDebit:       m.LineDebit.String(), LineCredit: m.LineCredit.String(),
		MatchedAmount: m.MatchedAmount.String(),
		MatchType:     string(m.MatchType), ConfidenceScore: m.ConfidenceScore,
		MatchedAt: m.MatchedAt,
	}
}

type CreateMatchRequest struct {
	BankTransactionID uuid.UUID `json:"bank_transaction_id"`
	JournalLineID     uuid.UUID `json:"journal_line_id"`
	MatchedAmount     string    `json:"matched_amount"`
	MatchType         string    `json:"match_type"`
}

// ════════════════════════════════════════════════════════════════
// Suggestions
// ════════════════════════════════════════════════════════════════

type MatchSuggestionResponse struct {
	JournalLineID   uuid.UUID `json:"journal_line_id"`
	JournalEntryID  uuid.UUID `json:"journal_entry_id"`
	DocumentNumber  int       `json:"document_number"`
	EntryDate       string    `json:"entry_date"`
	LineDescription string    `json:"line_description"`
	LineDebit       string    `json:"line_debit"`
	LineCredit      string    `json:"line_credit"`
	Confidence      int       `json:"confidence"`
	Reasons         []string  `json:"reasons"`
}

func ToSuggestionResponse(s *domain.MatchSuggestion) *MatchSuggestionResponse {
	return &MatchSuggestionResponse{
		JournalLineID: s.JournalLineID, JournalEntryID: s.JournalEntryID,
		DocumentNumber:  s.DocumentNumber,
		EntryDate:       s.EntryDate.Format("2006-01-02"),
		LineDescription: s.LineDescription,
		LineDebit:       s.LineDebit.String(), LineCredit: s.LineCredit.String(),
		Confidence: s.Confidence, Reasons: s.Reasons,
	}
}

type UnmatchedLineResponse struct {
	JournalLineID  uuid.UUID `json:"journal_line_id"`
	JournalEntryID uuid.UUID `json:"journal_entry_id"`
	DocumentNumber int       `json:"document_number"`
	EntryDate      string    `json:"entry_date"`
	Description    string    `json:"description"`
	Debit          string    `json:"debit"`
	Credit         string    `json:"credit"`
	NetAmount      string    `json:"net_amount"`
}

func ToUnmatchedLineResponse(u *domain.UnmatchedJournalLine) *UnmatchedLineResponse {
	return &UnmatchedLineResponse{
		JournalLineID: u.JournalLineID, JournalEntryID: u.JournalEntryID,
		DocumentNumber: u.DocumentNumber,
		EntryDate:      u.EntryDate.Format("2006-01-02"),
		Description:    u.Description,
		Debit:          u.Debit.String(), Credit: u.Credit.String(),
		NetAmount: u.NetAmount.String(),
	}
}

// ════════════════════════════════════════════════════════════════
// Reconciliation
// ════════════════════════════════════════════════════════════════

type ReconciliationResponse struct {
	ID                   uuid.UUID `json:"id"`
	BankAccountID        uuid.UUID `json:"bank_account_id"`
	StatementID          uuid.UUID `json:"statement_id"`
	ReconciliationDate   string    `json:"reconciliation_date"`
	BankClosingBalance   string    `json:"bank_closing_balance"`
	LedgerClosingBalance string    `json:"ledger_closing_balance"`
	Difference           string    `json:"difference"`
	TotalMatched         string    `json:"total_matched"`
	TotalUnmatched       string    `json:"total_unmatched"`
	Notes                string    `json:"notes"`
	Status               string    `json:"status"`
	CreatedAt            time.Time `json:"created_at"`
}

func ToReconciliationResponse(r *domain.BankReconciliation) *ReconciliationResponse {
	return &ReconciliationResponse{
		ID: r.ID, BankAccountID: r.BankAccountID, StatementID: r.StatementID,
		ReconciliationDate:   r.ReconciliationDate.Format("2006-01-02"),
		BankClosingBalance:   r.BankClosingBalance.String(),
		LedgerClosingBalance: r.LedgerClosingBalance.String(),
		Difference:           r.Difference.String(),
		TotalMatched:         r.TotalMatched.String(),
		TotalUnmatched:       r.TotalUnmatched.String(),
		Notes:                r.Notes, Status: r.Status,
		CreatedAt: r.CreatedAt,
	}
}

type ReconcileRequest struct {
	StatementID uuid.UUID `json:"statement_id"`
	Notes       string    `json:"notes"`
}
