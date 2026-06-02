package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/pos/domain"
	"github.com/saas-accounting/backend/internal/pos/usecase/transaction"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Device
// ════════════════════════════════════════════════════════════════

type DeviceResponse struct {
	ID                    uuid.UUID  `json:"id"`
	Name                  string     `json:"name"`
	TerminalID            string     `json:"terminal_id"`
	MerchantID            string     `json:"merchant_id"`
	BankName              string     `json:"bank_name"`
	BankAccountID         uuid.UUID  `json:"bank_account_id"`
	BankAccountName       string     `json:"bank_account_name"`
	ReceivableAccountID   *uuid.UUID `json:"receivable_account_id"`
	ReceivableAccountName string     `json:"receivable_account_name"`
	FloatingSubID         *uuid.UUID `json:"floating_sub_id"`
	FloatingSubName       string     `json:"floating_sub_name"`
	IsActive              bool       `json:"is_active"`
	Notes                 string     `json:"notes"`
	CreatedAt             time.Time  `json:"created_at"`
}

func ToDeviceResponse(d *domain.Device) *DeviceResponse {
	return &DeviceResponse{
		ID: d.ID, Name: d.Name, TerminalID: d.TerminalID, MerchantID: d.MerchantID,
		BankName: d.BankName, BankAccountID: d.BankAccountID,
		BankAccountName:       d.BankAccountName,
		ReceivableAccountID:   d.ReceivableAccountID,
		ReceivableAccountName: d.ReceivableAccountName,
		FloatingSubID:         d.FloatingSubID, FloatingSubName: d.FloatingSubName,
		IsActive: d.IsActive, Notes: d.Notes, CreatedAt: d.CreatedAt,
	}
}

type CreateDeviceRequest struct {
	Name                string     `json:"name"`
	TerminalID          string     `json:"terminal_id"`
	MerchantID          string     `json:"merchant_id"`
	BankName            string     `json:"bank_name"`
	BankAccountID       uuid.UUID  `json:"bank_account_id"`
	ReceivableAccountID *uuid.UUID `json:"receivable_account_id"`
	IsActive            bool       `json:"is_active"`
	Notes               string     `json:"notes"`
}

func (r *CreateDeviceRequest) ToDomain(tenantID, userID uuid.UUID) *domain.CreateDeviceInput {
	return &domain.CreateDeviceInput{
		TenantID: tenantID,
		Name:     r.Name, TerminalID: r.TerminalID, MerchantID: r.MerchantID,
		BankName: r.BankName, BankAccountID: r.BankAccountID,
		ReceivableAccountID: r.ReceivableAccountID,
		IsActive:            r.IsActive, Notes: r.Notes,
		CreatedBy: userID,
	}
}

type UpdateDeviceRequest struct {
	Name                string     `json:"name"`
	TerminalID          string     `json:"terminal_id"`
	MerchantID          string     `json:"merchant_id"`
	BankName            string     `json:"bank_name"`
	BankAccountID       uuid.UUID  `json:"bank_account_id"`
	ReceivableAccountID *uuid.UUID `json:"receivable_account_id"`
	IsActive            bool       `json:"is_active"`
	Notes               string     `json:"notes"`
}

func (r *UpdateDeviceRequest) ToDomain() *domain.UpdateDeviceInput {
	return &domain.UpdateDeviceInput{
		Name: r.Name, TerminalID: r.TerminalID, MerchantID: r.MerchantID,
		BankName: r.BankName, BankAccountID: r.BankAccountID,
		ReceivableAccountID: r.ReceivableAccountID,
		IsActive:            r.IsActive, Notes: r.Notes,
	}
}

// ════════════════════════════════════════════════════════════════
// Transaction
// ════════════════════════════════════════════════════════════════

type TransactionResponse struct {
	ID                     uuid.UUID  `json:"id"`
	FiscalYearID           uuid.UUID  `json:"fiscal_year_id"`
	DeviceID               uuid.UUID  `json:"device_id"`
	DeviceName             string     `json:"device_name"`
	TransactionDate        string     `json:"transaction_date"`
	TransactionTime        string     `json:"transaction_time"`
	Amount                 string     `json:"amount"`
	CurrencyCode           string     `json:"currency_code"`
	ReferenceNumber        string     `json:"reference_number"`
	TerminalRef            string     `json:"terminal_ref"`
	CardMask               string     `json:"card_mask"`
	Status                 string     `json:"status"`
	RelatedInvoiceID       *uuid.UUID `json:"related_invoice_id"`
	RelatedInvoiceType     string     `json:"related_invoice_type"`
	RelatedCustomerID      *uuid.UUID `json:"related_customer_id"`
	CustomerName           string     `json:"customer_name"`
	JournalEntryID         *uuid.UUID `json:"journal_entry_id"`
	ReversalJournalEntryID *uuid.UUID `json:"reversal_journal_entry_id"`
	SettlementID           *uuid.UUID `json:"settlement_id"`
	DocumentNumber         int        `json:"document_number"`
	ImportedFrom           string     `json:"imported_from"`
	Description            string     `json:"description"`
	Notes                  string     `json:"notes"`
	CreatedAt              time.Time  `json:"created_at"`
}

func ToTransactionResponse(t *domain.Transaction) *TransactionResponse {
	timeStr := ""
	if t.TransactionTime != nil {
		timeStr = t.TransactionTime.Format("15:04:05")
	}
	return &TransactionResponse{
		ID: t.ID, FiscalYearID: t.FiscalYearID,
		DeviceID: t.DeviceID, DeviceName: t.DeviceName,
		TransactionDate: t.TransactionDate.Format("2006-01-02"),
		TransactionTime: timeStr,
		Amount:          t.Amount.String(), CurrencyCode: t.CurrencyCode,
		ReferenceNumber: t.ReferenceNumber, TerminalRef: t.TerminalRef,
		CardMask:           t.CardMask,
		Status:             string(t.Status),
		RelatedInvoiceID:   t.RelatedInvoiceID,
		RelatedInvoiceType: t.RelatedInvoiceType,
		RelatedCustomerID:  t.RelatedCustomerID, CustomerName: t.CustomerName,
		JournalEntryID:         t.JournalEntryID,
		ReversalJournalEntryID: t.ReversalJournalEntryID,
		SettlementID:           t.SettlementID,
		DocumentNumber:         t.DocumentNumber,
		ImportedFrom:           string(t.ImportedFrom),
		Description:            t.Description, Notes: t.Notes,
		CreatedAt: t.CreatedAt,
	}
}

type CreateTransactionRequest struct {
	DeviceID           uuid.UUID  `json:"device_id"`
	TransactionDate    string     `json:"transaction_date"`
	TransactionTime    string     `json:"transaction_time"`
	Amount             string     `json:"amount"`
	ReferenceNumber    string     `json:"reference_number"`
	TerminalRef        string     `json:"terminal_ref"`
	CardMask           string     `json:"card_mask"`
	RelatedInvoiceID   *uuid.UUID `json:"related_invoice_id"`
	RelatedInvoiceType string     `json:"related_invoice_type"`
	RelatedCustomerID  *uuid.UUID `json:"related_customer_id"`
	Description        string     `json:"description"`
	Notes              string     `json:"notes"`
}

func (r *CreateTransactionRequest) ToDomain(tenantID, userID uuid.UUID) (*domain.CreateTransactionInput, error) {
	amt, err := decimal.NewFromString(r.Amount)
	if err != nil {
		return nil, err
	}
	txDate, err := time.Parse("2006-01-02", r.TransactionDate)
	if err != nil {
		return nil, err
	}
	var txTime *time.Time
	if r.TransactionTime != "" {
		if t, err := time.Parse("15:04:05", r.TransactionTime); err == nil {
			txTime = &t
		} else if t, err := time.Parse("15:04", r.TransactionTime); err == nil {
			txTime = &t
		}
	}
	return &domain.CreateTransactionInput{
		TenantID:        tenantID,
		DeviceID:        r.DeviceID,
		TransactionDate: txDate, TransactionTime: txTime,
		Amount:          amt,
		ReferenceNumber: r.ReferenceNumber, TerminalRef: r.TerminalRef,
		CardMask:           r.CardMask,
		RelatedInvoiceID:   r.RelatedInvoiceID,
		RelatedInvoiceType: r.RelatedInvoiceType,
		RelatedCustomerID:  r.RelatedCustomerID,
		Description:        r.Description, Notes: r.Notes,
		ImportedFrom: domain.ImportManual,
		CreatedBy:    userID,
	}, nil
}

type UpdateTransactionRequest struct {
	TransactionDate    string     `json:"transaction_date"`
	TransactionTime    string     `json:"transaction_time"`
	Amount             string     `json:"amount"`
	ReferenceNumber    string     `json:"reference_number"`
	TerminalRef        string     `json:"terminal_ref"`
	CardMask           string     `json:"card_mask"`
	RelatedInvoiceID   *uuid.UUID `json:"related_invoice_id"`
	RelatedInvoiceType string     `json:"related_invoice_type"`
	RelatedCustomerID  *uuid.UUID `json:"related_customer_id"`
	Description        string     `json:"description"`
	Notes              string     `json:"notes"`
}

func (r *UpdateTransactionRequest) ToDomain() (*domain.UpdateTransactionInput, error) {
	amt, err := decimal.NewFromString(r.Amount)
	if err != nil {
		return nil, err
	}
	txDate, err := time.Parse("2006-01-02", r.TransactionDate)
	if err != nil {
		return nil, err
	}
	var txTime *time.Time
	if r.TransactionTime != "" {
		if t, err := time.Parse("15:04:05", r.TransactionTime); err == nil {
			txTime = &t
		}
	}
	return &domain.UpdateTransactionInput{
		TransactionDate: txDate, TransactionTime: txTime,
		Amount:          amt,
		ReferenceNumber: r.ReferenceNumber, TerminalRef: r.TerminalRef,
		CardMask:           r.CardMask,
		RelatedInvoiceID:   r.RelatedInvoiceID,
		RelatedInvoiceType: r.RelatedInvoiceType,
		RelatedCustomerID:  r.RelatedCustomerID,
		Description:        r.Description, Notes: r.Notes,
	}, nil
}

type ReverseTransactionRequest struct {
	Reason    string `json:"reason"`
	EventDate string `json:"event_date"`
}

// ────────────────────────────────────────────────
// CSV Import
// ────────────────────────────────────────────────

type CSVImportResponse struct {
	BatchID   string   `json:"batch_id"`
	TotalRows int      `json:"total_rows"`
	Imported  int      `json:"imported"`
	Skipped   int      `json:"skipped"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors"`
}

func ToCSVImportResponse(r *transaction.CSVImportResult) *CSVImportResponse {
	return &CSVImportResponse{
		BatchID:   r.BatchID.String(),
		TotalRows: r.TotalRows, Imported: r.Imported,
		Skipped: r.Skipped, Failed: r.Failed,
		Errors: r.Errors,
	}
}

// ════════════════════════════════════════════════════════════════
// Settlement
// ════════════════════════════════════════════════════════════════

type SettlementResponse struct {
	ID                uuid.UUID  `json:"id"`
	FiscalYearID      uuid.UUID  `json:"fiscal_year_id"`
	SettlementDate    string     `json:"settlement_date"`
	DeviceID          *uuid.UUID `json:"device_id"`
	DeviceName        string     `json:"device_name"`
	BankAccountID     uuid.UUID  `json:"bank_account_id"`
	BankAccountName   string     `json:"bank_account_name"`
	BankTransactionID *uuid.UUID `json:"bank_transaction_id"`
	GrossAmount       string     `json:"gross_amount"`
	FeeAmount         string     `json:"fee_amount"`
	NetAmount         string     `json:"net_amount"`
	JournalEntryID    *uuid.UUID `json:"journal_entry_id"`
	DocumentNumber    int        `json:"document_number"`
	Status            string     `json:"status"`
	TransactionCount  int        `json:"transaction_count"`
	Notes             string     `json:"notes"`
	CreatedAt         time.Time  `json:"created_at"`
}

func ToSettlementResponse(s *domain.Settlement) *SettlementResponse {
	return &SettlementResponse{
		ID: s.ID, FiscalYearID: s.FiscalYearID,
		SettlementDate: s.SettlementDate.Format("2006-01-02"),
		DeviceID:       s.DeviceID, DeviceName: s.DeviceName,
		BankAccountID: s.BankAccountID, BankAccountName: s.BankAccountName,
		BankTransactionID: s.BankTransactionID,
		GrossAmount:       s.GrossAmount.String(),
		FeeAmount:         s.FeeAmount.String(),
		NetAmount:         s.NetAmount.String(),
		JournalEntryID:    s.JournalEntryID,
		DocumentNumber:    s.DocumentNumber,
		Status:            string(s.Status), TransactionCount: s.TransactionCount,
		Notes: s.Notes, CreatedAt: s.CreatedAt,
	}
}

type CreateSettlementRequest struct {
	SettlementDate    string      `json:"settlement_date"`
	DeviceID          *uuid.UUID  `json:"device_id"`
	BankAccountID     uuid.UUID   `json:"bank_account_id"`
	BankTransactionID *uuid.UUID  `json:"bank_transaction_id"`
	TransactionIDs    []uuid.UUID `json:"transaction_ids"`
	FeeAmount         string      `json:"fee_amount"`
	NetAmount         string      `json:"net_amount"`
	Notes             string      `json:"notes"`
}

func (r *CreateSettlementRequest) ToDomain(tenantID, userID uuid.UUID) (*domain.CreateSettlementInput, error) {
	settleDate, err := time.Parse("2006-01-02", r.SettlementDate)
	if err != nil {
		return nil, err
	}
	fee := decimal.Zero
	if r.FeeAmount != "" {
		fee, _ = decimal.NewFromString(r.FeeAmount)
	}
	net, err := decimal.NewFromString(r.NetAmount)
	if err != nil {
		return nil, err
	}
	return &domain.CreateSettlementInput{
		TenantID:          tenantID,
		SettlementDate:    settleDate,
		DeviceID:          r.DeviceID,
		BankAccountID:     r.BankAccountID,
		BankTransactionID: r.BankTransactionID,
		TransactionIDs:    r.TransactionIDs,
		FeeAmount:         fee,
		NetAmount:         net,
		Notes:             r.Notes,
		CreatedBy:         userID,
	}, nil
}

type SettlementItemResponse struct {
	SettlementID  uuid.UUID `json:"settlement_id"`
	TransactionID uuid.UUID `json:"transaction_id"`
	Amount        string    `json:"amount"`
}

func ToSettlementItemResponse(it *domain.SettlementItem) *SettlementItemResponse {
	return &SettlementItemResponse{
		SettlementID:  it.SettlementID,
		TransactionID: it.TransactionID,
		Amount:        it.Amount.String(),
	}
}

// ════════════════════════════════════════════════════════════════
// Settings
// ════════════════════════════════════════════════════════════════

type POSSettingsResponse struct {
	ReceivableAccountID *uuid.UUID `json:"receivable_account_id"`
	FeeAccountID        *uuid.UUID `json:"fee_account_id"`
	RevenueAccountID    *uuid.UUID `json:"revenue_account_id"`
}

func ToPOSSettingsResponse(s *domain.POSSettings) *POSSettingsResponse {
	return &POSSettingsResponse{
		ReceivableAccountID: s.ReceivableAccountID,
		FeeAccountID:        s.FeeAccountID,
		RevenueAccountID:    s.RevenueAccountID,
	}
}

type UpdateSettingsRequest struct {
	ReceivableAccountID *uuid.UUID `json:"receivable_account_id"`
	FeeAccountID        *uuid.UUID `json:"fee_account_id"`
	RevenueAccountID    *uuid.UUID `json:"revenue_account_id"`
}

// ════════════════════════════════════════════════════════════════
// Stats
// ════════════════════════════════════════════════════════════════

type POSStatsResponse struct {
	TotalDevices        int    `json:"total_devices"`
	ActiveDevices       int    `json:"active_devices"`
	PendingTransactions int    `json:"pending_transactions"`
	PendingAmount       string `json:"pending_amount"`
	TodaysTransactions  int    `json:"todays_transactions"`
	TodaysAmount        string `json:"todays_amount"`
	MonthTransactions   int    `json:"month_transactions"`
	MonthAmount         string `json:"month_amount"`
	OldestPendingDays   int    `json:"oldest_pending_days"`
}

func ToStatsResponse(s *domain.POSStats) *POSStatsResponse {
	return &POSStatsResponse{
		TotalDevices: s.TotalDevices, ActiveDevices: s.ActiveDevices,
		PendingTransactions: s.PendingTransactions,
		PendingAmount:       s.PendingAmount.String(),
		TodaysTransactions:  s.TodaysTransactions,
		TodaysAmount:        s.TodaysAmount.String(),
		MonthTransactions:   s.MonthTransactions,
		MonthAmount:         s.MonthAmount.String(),
		OldestPendingDays:   s.OldestPendingDays,
	}
}

type DailySummaryResponse struct {
	DeviceID         uuid.UUID `json:"device_id"`
	DeviceName       string    `json:"device_name"`
	TransactionDate  string    `json:"transaction_date"`
	TransactionCount int       `json:"transaction_count"`
	TotalAmount      string    `json:"total_amount"`
	PendingAmount    string    `json:"pending_amount"`
	SettledAmount    string    `json:"settled_amount"`
	ReversedAmount   string    `json:"reversed_amount"`
	CancelledAmount  string    `json:"cancelled_amount"`
}

func ToDailySummaryResponse(s *domain.DailySummary) *DailySummaryResponse {
	return &DailySummaryResponse{
		DeviceID: s.DeviceID, DeviceName: s.DeviceName,
		TransactionDate:  s.TransactionDate.Format("2006-01-02"),
		TransactionCount: s.TransactionCount,
		TotalAmount:      s.TotalAmount.String(),
		PendingAmount:    s.PendingAmount.String(),
		SettledAmount:    s.SettledAmount.String(),
		ReversedAmount:   s.ReversedAmount.String(),
		CancelledAmount:  s.CancelledAmount.String(),
	}
}
