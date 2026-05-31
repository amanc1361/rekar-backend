package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Disposal (واگذاری) ──────────────────────────────────────────

type DisposalType string

const (
	DisposalSale     DisposalType = "sale"       // فروش (با مبلغ)
	DisposalScrap    DisposalType = "scrap"      // اوراق (با مبلغ ناچیز)
	DisposalWriteOff DisposalType = "write_off"  // معدوم‌سازی (بدون مبلغ)
	DisposalTransfer DisposalType = "transfer"   // انتقال (انبار/شعبه دیگر)
)

type Disposal struct {
	ID                      uuid.UUID
	TenantID                uuid.UUID
	AssetID                 uuid.UUID
	DisposalNo              string
	DisposalType            DisposalType
	DisposalDate            time.Time
	AcquisitionCostSnapshot decimal.Decimal // عکس از cost در زمان واگذاری
	AccumulatedDepSnapshot  decimal.Decimal // عکس از accDep
	BookValueSnapshot       decimal.Decimal // cost - accDep
	SaleAmount              decimal.Decimal // مبلغ دریافتی
	GainLoss                decimal.Decimal // sale - book (+ سود، - زیان)
	BuyerName               string
	Reason                  string
	JournalEntryID          *uuid.UUID
	CreatedAt               time.Time

	// joined
	AssetNo                  string
	AssetName                string
	CategoryName             string
	CategoryCostAccountCode  string
	CategoryAccDepAccCode    string
}

type CreateDisposalInput struct {
	AssetID      uuid.UUID
	DisposalType DisposalType
	DisposalDate time.Time
	SaleAmount   decimal.Decimal
	BuyerName    string
	Reason       string
}

type DisposalListFilter struct {
	AssetID      *uuid.UUID
	DisposalType *DisposalType
	StartDate    *time.Time
	EndDate      *time.Time
	Page         int
	PerPage      int
}

// ── Maintenance (تعمیرات) ──────────────────────────────────────

type MaintenanceType string

const (
	MaintenanceRoutine    MaintenanceType = "routine"
	MaintenanceRepair     MaintenanceType = "repair"
	MaintenanceOverhaul   MaintenanceType = "overhaul"
	MaintenanceInspection MaintenanceType = "inspection"
)

type Maintenance struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	AssetID          uuid.UUID
	MaintenanceNo    string
	MaintenanceType  MaintenanceType
	MaintenanceDate  time.Time
	Description      string
	Cost             decimal.Decimal
	Vendor           string
	Capitalize       bool // true: به cost اضافه می‌شود؛ false: هزینه می‌شود
	PerformedBy      *uuid.UUID
	JournalEntryID   *uuid.UUID
	Notes            string
	CreatedAt        time.Time
	UpdatedAt        time.Time

	// joined
	AssetNo                string
	AssetName              string
	PerformedByName        string
	CategoryName           string
	CategoryCostAccountCode string
}

type CreateMaintenanceInput struct {
	AssetID         uuid.UUID
	MaintenanceType MaintenanceType
	MaintenanceDate time.Time
	Description     string
	Cost            decimal.Decimal
	Vendor          string
	Capitalize      bool
	PerformedBy     *uuid.UUID
	Notes           string
}

type MaintenanceListFilter struct {
	AssetID         *uuid.UUID
	MaintenanceType *MaintenanceType
	StartDate       *time.Time
	EndDate         *time.Time
	Page            int
	PerPage         int
}
