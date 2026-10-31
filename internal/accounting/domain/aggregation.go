package domain

import (
	"time"

	"github.com/google/uuid"
)

// AggregationPeriod نوع دوره ادغام
type AggregationPeriod string

const (
	AggDaily   AggregationPeriod = "daily"
	AggWeekly  AggregationPeriod = "weekly"
	AggMonthly AggregationPeriod = "monthly"
)

// AggregateEntriesInput
type AggregateEntriesInput struct {
	TenantID     uuid.UUID
	FiscalYearID uuid.UUID
	FromDate     time.Time
	ToDate       time.Time
	Period       AggregationPeriod
	Status       JournalStatus
	Description  string // مثلاً "ادغام فروش‌های روز ۱۴۰۳/۰۱/۱۵"
	// اگر مشخص شد، فقط اسناد این سرفصل خاص ادغام می‌شوند (مثلاً همه فروش‌ها)
	OnlyAccountID *uuid.UUID
	// سه حالت انتخاب اسناد (دقیقاً یکی): بازه‌ی تاریخ (FromDate/ToDate)،
	// بازه‌ی شماره (FromNumber/ToNumber)، یا فهرست دلخواه (EntryIDs).
	// در دو حالت اخیر FromDate/ToDate از اسناد انتخاب‌شده پر می‌شود.
	FromNumber *int
	ToNumber   *int
	EntryIDs   []uuid.UUID
}

// JournalAggregation مرجع سند ادغامی به سندهای اصلی
type JournalAggregation struct {
	ID               uuid.UUID
	AggregateEntryID uuid.UUID
	SourceEntryID    uuid.UUID
	PeriodType       string
	PeriodKey        string
}
