package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// AdjustmentType — نوع تعدیل پایان دوره
type AdjustmentType string

const (
	AdjustmentPrepaidExpense     AdjustmentType = "prepaid_expense"      // پیش‌پرداخت هزینه
	AdjustmentUnearnedRevenue    AdjustmentType = "unearned_revenue"     // پیش‌دریافت درآمد
	AdjustmentAccruedExpense     AdjustmentType = "accrued_expense"      // هزینه معوق
	AdjustmentAccruedRevenue     AdjustmentType = "accrued_revenue"      // درآمد معوق
	AdjustmentDepreciation       AdjustmentType = "depreciation"         // استهلاک
	AdjustmentBadDebtProvision   AdjustmentType = "bad_debt_provision"   // ذخیره مطالبات مشکوک
	AdjustmentInventoryAdjust    AdjustmentType = "inventory_adjustment" // تعدیل موجودی
	AdjustmentCustom             AdjustmentType = "custom"               // سفارشی
)

// AdjustmentStatus
type AdjustmentStatus string

const (
	AdjStatusPending   AdjustmentStatus = "pending"   // در انتظار اجرا
	AdjStatusExecuted  AdjustmentStatus = "executed"  // اجرا شده
	AdjStatusReversed  AdjustmentStatus = "reversed"  // معکوس شده
	AdjStatusCancelled AdjustmentStatus = "cancelled" // لغو شده
)

// AdjustingEntry — یک تعدیل پایان دوره
type AdjustingEntry struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	FiscalYearID      uuid.UUID
	AdjustmentType    AdjustmentType
	Title             string
	Description       string
	TotalAmount       decimal.Decimal
	DebitAccountID    uuid.UUID
	CreditAccountID   uuid.UUID
	AdjustmentDate    time.Time
	ReverseDate       *time.Time
	Status            AdjustmentStatus
	AdjustmentEntryID *uuid.UUID // FK به journal_entries (سند تعدیل)
	ReversalEntryID   *uuid.UUID // FK به journal_entries (سند معکوس)
	IsRecurring       bool
	AutoReverse       bool
	Notes             string
	CreatedAt         time.Time
	CreatedBy         *uuid.UUID
	UpdatedAt         time.Time
}

// AdjustmentSchedule — برنامه دوره‌ای برای تعدیلات تقسیمی
type AdjustmentSchedule struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	AdjustingEntryID  uuid.UUID
	PeriodNo          int
	PeriodDate        time.Time
	Amount            decimal.Decimal
	Status            string // pending | executed | cancelled
	JournalEntryID    *uuid.UUID
	CreatedAt         time.Time
}

// ── Inputs ────────────────────────────────────────────────────────

type CreateAdjustingEntryInput struct {
	TenantID         uuid.UUID
	FiscalYearID     uuid.UUID
	AdjustmentType   AdjustmentType
	Title            string
	Description      string
	TotalAmount      decimal.Decimal
	DebitAccountID   uuid.UUID
	CreditAccountID  uuid.UUID
	AdjustmentDate   time.Time
	ReverseDate      *time.Time
	IsRecurring      bool
	AutoReverse      bool
	Notes            string
	CreatedBy        uuid.UUID
	// برای تعدیلات تقسیمی (مثل پیش‌پرداخت ۱۲ماهه)
	NumPeriods       int // اگر > 1، schedule ساخته می‌شود
}

type UpdateAdjustingEntryInput struct {
	Title            string
	Description      string
	TotalAmount      decimal.Decimal
	DebitAccountID   uuid.UUID
	CreditAccountID  uuid.UUID
	AdjustmentDate   time.Time
	ReverseDate      *time.Time
	IsRecurring      bool
	AutoReverse      bool
	Notes            string
}

// AdjustmentTypeLabels — برچسب فارسی برای هر نوع
func AdjustmentTypeLabel(t AdjustmentType) string {
	switch t {
	case AdjustmentPrepaidExpense:
		return "پیش‌پرداخت هزینه"
	case AdjustmentUnearnedRevenue:
		return "پیش‌دریافت درآمد"
	case AdjustmentAccruedExpense:
		return "هزینه معوق"
	case AdjustmentAccruedRevenue:
		return "درآمد معوق"
	case AdjustmentDepreciation:
		return "استهلاک"
	case AdjustmentBadDebtProvision:
		return "ذخیره مطالبات مشکوک‌الوصول"
	case AdjustmentInventoryAdjust:
		return "تعدیل موجودی انبار"
	case AdjustmentCustom:
		return "سفارشی"
	default:
		return string(t)
	}
}
