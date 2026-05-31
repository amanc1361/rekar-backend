package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type DepreciationPeriodStatus string

const (
	DepPeriodOpen       DepreciationPeriodStatus = "open"
	DepPeriodCalculated DepreciationPeriodStatus = "calculated"
	DepPeriodFinalized  DepreciationPeriodStatus = "finalized"
)

type DepreciationPeriod struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	FiscalYearID   *uuid.UUID
	YearJalali     int
	MonthJalali    int
	PeriodNo       string // FA-1404-08
	EndDate        time.Time
	Status         DepreciationPeriodStatus
	JournalEntryID *uuid.UUID
	FinalizedAt    *time.Time
	FinalizedBy    *uuid.UUID
	Notes          string
	CreatedAt      time.Time
	UpdatedAt      time.Time

	// محاسبه‌شده
	LineCount         int
	TotalDepreciation decimal.Decimal
}

type CreateDepPeriodInput struct {
	YearJalali  int
	MonthJalali int
	EndDate     time.Time
	Notes       string
}

type DepPeriodListFilter struct {
	YearJalali *int
	Status     *DepreciationPeriodStatus
	Page       int
	PerPage    int
}

// DepreciationLine — یک سطر استهلاک یک دارایی در یک ماه
type DepreciationLine struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	PeriodID           uuid.UUID
	AssetID            uuid.UUID
	CategoryID         uuid.UUID
	OpeningBookValue   decimal.Decimal
	DepreciationAmount decimal.Decimal
	ClosingBookValue   decimal.Decimal
	MethodUsed         DepreciationMethod
	Notes              string
	CreatedAt          time.Time

	// joined
	AssetNo               string
	AssetName             string
	CategoryName          string
	CategoryDepExpAccCode string
	CategoryAccDepAccCode string
}

type CreateDepLineInput struct {
	PeriodID           uuid.UUID
	AssetID            uuid.UUID
	CategoryID         uuid.UUID
	OpeningBookValue   decimal.Decimal
	DepreciationAmount decimal.Decimal
	ClosingBookValue   decimal.Decimal
	MethodUsed         DepreciationMethod
	UnitsThisPeriod    decimal.Decimal // فقط برای روش units — هنگام calculate
}
