package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// ── Response ─────────────────────────────────────────────────────

type AdjustingEntryResponse struct {
	ID                  uuid.UUID  `json:"id"`
	FiscalYearID        uuid.UUID  `json:"fiscal_year_id"`
	AdjustmentType      string     `json:"adjustment_type"`
	AdjustmentTypeLabel string     `json:"adjustment_type_label"`
	Title               string     `json:"title"`
	Description         string     `json:"description"`
	TotalAmount         string     `json:"total_amount"`
	DebitAccountID      uuid.UUID  `json:"debit_account_id"`
	CreditAccountID     uuid.UUID  `json:"credit_account_id"`
	AdjustmentDate      string     `json:"adjustment_date"`
	ReverseDate         *string    `json:"reverse_date,omitempty"`
	Status              string     `json:"status"`
	AdjustmentEntryID   *uuid.UUID `json:"adjustment_entry_id,omitempty"`
	ReversalEntryID     *uuid.UUID `json:"reversal_entry_id,omitempty"`
	IsRecurring         bool       `json:"is_recurring"`
	AutoReverse         bool       `json:"auto_reverse"`
	Notes               string     `json:"notes"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

func ToAdjustingResponse(a *domain.AdjustingEntry) *AdjustingEntryResponse {
	out := &AdjustingEntryResponse{
		ID: a.ID, FiscalYearID: a.FiscalYearID,
		AdjustmentType:      string(a.AdjustmentType),
		AdjustmentTypeLabel: domain.AdjustmentTypeLabel(a.AdjustmentType),
		Title:               a.Title,
		Description:         a.Description,
		TotalAmount:         a.TotalAmount.String(),
		DebitAccountID:      a.DebitAccountID,
		CreditAccountID:     a.CreditAccountID,
		AdjustmentDate:      a.AdjustmentDate.Format("2006-01-02"),
		Status:              string(a.Status),
		AdjustmentEntryID:   a.AdjustmentEntryID,
		ReversalEntryID:     a.ReversalEntryID,
		IsRecurring:         a.IsRecurring,
		AutoReverse:         a.AutoReverse,
		Notes:               a.Notes,
		CreatedAt:           a.CreatedAt,
		UpdatedAt:           a.UpdatedAt,
	}
	if a.ReverseDate != nil {
		s := a.ReverseDate.Format("2006-01-02")
		out.ReverseDate = &s
	}
	return out
}

type AdjustmentScheduleResponse struct {
	ID             uuid.UUID  `json:"id"`
	PeriodNo       int        `json:"period_no"`
	PeriodDate     string     `json:"period_date"`
	Amount         string     `json:"amount"`
	Status         string     `json:"status"`
	JournalEntryID *uuid.UUID `json:"journal_entry_id,omitempty"`
}

func ToAdjScheduleResponse(s *domain.AdjustmentSchedule) *AdjustmentScheduleResponse {
	return &AdjustmentScheduleResponse{
		ID:             s.ID,
		PeriodNo:       s.PeriodNo,
		PeriodDate:     s.PeriodDate.Format("2006-01-02"),
		Amount:         s.Amount.String(),
		Status:         s.Status,
		JournalEntryID: s.JournalEntryID,
	}
}

// ── Request ──────────────────────────────────────────────────────

type CreateAdjustingRequest struct {
	FiscalYearID    uuid.UUID `json:"fiscal_year_id"`
	AdjustmentType  string    `json:"adjustment_type"`
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	TotalAmount     string    `json:"total_amount"`
	DebitAccountID  uuid.UUID `json:"debit_account_id"`
	CreditAccountID uuid.UUID `json:"credit_account_id"`
	AdjustmentDate  string    `json:"adjustment_date"`
	ReverseDate     *string   `json:"reverse_date,omitempty"`
	IsRecurring     bool      `json:"is_recurring"`
	AutoReverse     bool      `json:"auto_reverse"`
	Notes           string    `json:"notes"`
	NumPeriods      int       `json:"num_periods"`
}

func (r *CreateAdjustingRequest) ToDomain(tenantID, userID uuid.UUID) (*domain.CreateAdjustingEntryInput, error) {
	amt, err := decimal.NewFromString(r.TotalAmount)
	if err != nil {
		return nil, err
	}
	adjDate, err := time.Parse("2006-01-02", r.AdjustmentDate)
	if err != nil {
		return nil, err
	}
	in := &domain.CreateAdjustingEntryInput{
		TenantID:        tenantID,
		FiscalYearID:    r.FiscalYearID,
		AdjustmentType:  domain.AdjustmentType(r.AdjustmentType),
		Title:           r.Title,
		Description:     r.Description,
		TotalAmount:     amt,
		DebitAccountID:  r.DebitAccountID,
		CreditAccountID: r.CreditAccountID,
		AdjustmentDate:  adjDate,
		IsRecurring:     r.IsRecurring,
		AutoReverse:     r.AutoReverse,
		Notes:           r.Notes,
		NumPeriods:      r.NumPeriods,
		CreatedBy:       userID,
	}
	if r.ReverseDate != nil && *r.ReverseDate != "" {
		t, err := time.Parse("2006-01-02", *r.ReverseDate)
		if err == nil {
			in.ReverseDate = &t
		}
	}
	return in, nil
}

type UpdateAdjustingRequest struct {
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	TotalAmount     string    `json:"total_amount"`
	DebitAccountID  uuid.UUID `json:"debit_account_id"`
	CreditAccountID uuid.UUID `json:"credit_account_id"`
	AdjustmentDate  string    `json:"adjustment_date"`
	ReverseDate     *string   `json:"reverse_date,omitempty"`
	IsRecurring     bool      `json:"is_recurring"`
	AutoReverse     bool      `json:"auto_reverse"`
	Notes           string    `json:"notes"`
}

func (r *UpdateAdjustingRequest) ToDomain() (*domain.UpdateAdjustingEntryInput, error) {
	amt, err := decimal.NewFromString(r.TotalAmount)
	if err != nil {
		return nil, err
	}
	adjDate, err := time.Parse("2006-01-02", r.AdjustmentDate)
	if err != nil {
		return nil, err
	}
	in := &domain.UpdateAdjustingEntryInput{
		Title:           r.Title,
		Description:     r.Description,
		TotalAmount:     amt,
		DebitAccountID:  r.DebitAccountID,
		CreditAccountID: r.CreditAccountID,
		AdjustmentDate:  adjDate,
		IsRecurring:     r.IsRecurring,
		AutoReverse:     r.AutoReverse,
		Notes:           r.Notes,
	}
	if r.ReverseDate != nil && *r.ReverseDate != "" {
		t, err := time.Parse("2006-01-02", *r.ReverseDate)
		if err == nil {
			in.ReverseDate = &t
		}
	}
	return in, nil
}
