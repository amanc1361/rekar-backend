package domain

import (
	"time"

	"github.com/google/uuid"
)

// FiscalYearStatus
type FiscalYearStatus string

const (
	FYOpen     FiscalYearStatus = "open"
	FYClosing  FiscalYearStatus = "closing"
	FYClosed   FiscalYearStatus = "closed"
	FYArchived FiscalYearStatus = "archived"
)

// FiscalYear سال مالی
type FiscalYear struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Name      string
	StartDate time.Time
	EndDate   time.Time
	Status    FiscalYearStatus
	ClosedAt  *time.Time
	ClosedBy  *uuid.UUID

	// ── Closing workflow ──
	ClosingRevenueExpenseEntryID *uuid.UUID // سند بستن حساب‌های موقت (درآمد/هزینه)
	ClosingProfitLossEntryID     *uuid.UUID // سند انتقال سود/زیان به انباشته
	ClosingBalanceSheetEntryID   *uuid.UUID // سند اختتامیه
	OpeningEntryID               *uuid.UUID // سند افتتاحیه‌ی سال بعد
	RetainedEarningsAccountID    *uuid.UUID // حساب سود انباشته
	CurrentProfitLossAccountID   *uuid.UUID // حساب سود/زیان جاری
	OpeningBalanceAccountID      *uuid.UUID // حساب افتتاحیه
	ClosingBalanceAccountID      *uuid.UUID // حساب اختتامیه
	RevenueExpenseClosedAt       *time.Time
	ProfitLossTransferredAt      *time.Time
	BalanceSheetClosedAt         *time.Time
	OpeningEntryCreatedAt        *time.Time

	CreatedAt time.Time
	UpdatedAt time.Time

	// ── حفظ‌شده از مخزن ──
	Description *string
}

// IsOpen آیا سال هنوز باز است (می‌توان سند ثبت کرد)
func (fy *FiscalYear) IsOpen() bool {
	return fy.Status == FYOpen
}

// IsClosing آیا در حال بستن است
func (fy *FiscalYear) IsClosing() bool {
	return fy.Status == FYClosing
}

// IsRevenueExpenseClosed آیا حساب‌های درآمد/هزینه بسته شده‌اند
func (fy *FiscalYear) IsRevenueExpenseClosed() bool {
	return fy.RevenueExpenseClosedAt != nil
}

// IsProfitLossTransferred آیا سود/زیان منتقل شده
func (fy *FiscalYear) IsProfitLossTransferred() bool {
	return fy.ProfitLossTransferredAt != nil
}

// IsBalanceSheetClosed آیا اختتامیه صادر شده
func (fy *FiscalYear) IsBalanceSheetClosed() bool {
	return fy.BalanceSheetClosedAt != nil
}

// CreateFiscalYearInput
type CreateFiscalYearInput struct {
	TenantID  uuid.UUID
	Name      string
	StartDate time.Time
	EndDate   time.Time

	// ── حفظ‌شده از مخزن ──
	Description *string
}
