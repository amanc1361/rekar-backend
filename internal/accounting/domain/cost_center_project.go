package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Cost Center ──────────────────────────────────────────────────
//
// مرکز هزینه یک موجودیت مستقل است (نه تفصیلی شناور) با سه نوع؛ هر مرکز یک
// تفصیلی نوع‌دار دارد که در accounting_detail_id نگه داشته می‌شود و در
// سند حسابداری با آن ثبت می‌شود.

// CostCenterType — نوع مرکز هزینه
type CostCenterType string

const (
	CostCenterNonProduction CostCenterType = "non_production" // مرکز هزینه غیرتولیدی — تفصیلی نوع ۳۱
	CostCenterProduction    CostCenterType = "production"     // مرکز هزینه تولیدی — تفصیلی نوع ۳۲
	CostCenterService       CostCenterType = "service"        // مرکز هزینه خدماتی — تفصیلی نوع ۳۳
)

// TafsiliType — نوع تفصیلی متناظر (همان تابع SQL cost_center_tafsili_type)
func (t CostCenterType) TafsiliType() (int16, bool) {
	switch t {
	case CostCenterNonProduction:
		return 31, true
	case CostCenterProduction:
		return 32, true
	case CostCenterService:
		return 33, true
	}
	return 0, false
}

// CostCenter — مرکز هزینه با تفصیلی‌اش
type CostCenter struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	Name               string
	CenterType         CostCenterType
	AccountingDetailID uuid.UUID
	DetailCode         string // کد تفصیلی (مثلاً ۳۲۰۰۰۰۱) — کد نمایشی مرکز
	Description        string
	IsActive           bool
	InUse              bool // تفصیلی‌اش در سند آمده؛ نوع قابل تغییر نیست و حذف نمی‌شود
	CreatedAt          time.Time
}

type CostCenterInput struct {
	Name        string
	CenterType  CostCenterType
	Description string
	IsActive    bool
}

// ── Dimension Budget ─────────────────────────────────────────────

// DimensionBudget بودجه برای یک حساب در یک مرکز هزینه/پروژه
type DimensionBudget struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	AccountID       uuid.UUID
	DimensionTypeID uuid.UUID
	FloatingSubID   uuid.UUID
	AnnualBudget    decimal.Decimal
	MonthlyBudget   []decimal.Decimal // ۱۲ ماه — اختیاری
	Notes           string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// CreateDimensionBudgetInput
type CreateDimensionBudgetInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	AccountID       uuid.UUID
	DimensionTypeID uuid.UUID
	FloatingSubID   uuid.UUID
	AnnualBudget    decimal.Decimal
	MonthlyBudget   []decimal.Decimal
	Notes           string
}
