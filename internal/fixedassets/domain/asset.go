package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type AssetStatus string

const (
	AssetActive      AssetStatus = "active"
	AssetUnderRepair AssetStatus = "under_repair"
	AssetIdle        AssetStatus = "idle"
	AssetDisposed    AssetStatus = "disposed"
	AssetWrittenOff  AssetStatus = "written_off"
)

type Asset struct {
	ID                       uuid.UUID
	TenantID                 uuid.UUID
	CategoryID               uuid.UUID
	AssetNo                  string
	Name                     string
	Description              string
	SerialNo                 string

	// مالی
	PurchaseDate     time.Time
	InServiceDate    time.Time
	AcquisitionCost  decimal.Decimal
	SalvageValue     decimal.Decimal

	// استهلاک
	DepreciationMethod   DepreciationMethod
	UsefulLifeMonths     int
	DecliningRate        decimal.Decimal // برای روش declining
	TotalUnits           decimal.Decimal // برای روش units
	UnitsProducedToDate  decimal.Decimal

	// وضعیت
	Status                AssetStatus
	Location              string
	CustodianEmployeeID   *uuid.UUID

	// تجمیعی
	AccumulatedDepreciation decimal.Decimal
	LastDepreciatedDate     *time.Time

	// واگذاری
	DisposalDate   *time.Time
	DisposalAmount *decimal.Decimal

	CreatedAt time.Time
	UpdatedAt time.Time

	// نمایش (join)
	CategoryName             string
	CategoryCode             string
	CustodianEmployeeName    string
	CategoryCostAccountCode  string
	CategoryAccDepAccCode    string
	CategoryDepExpAccCode    string
}

// BookValue — ارزش دفتری = بهای تمام‌شده − استهلاک انباشته
func (a *Asset) BookValue() decimal.Decimal {
	return a.AcquisitionCost.Sub(a.AccumulatedDepreciation)
}

// DepreciableBase — مبنای استهلاک = بهای تمام‌شده − ارزش اسقاط
func (a *Asset) DepreciableBase() decimal.Decimal {
	return a.AcquisitionCost.Sub(a.SalvageValue)
}

// MonthsSinceInService — تعداد ماه‌های گذشته از تاریخ بهره‌برداری
func (a *Asset) MonthsSinceInService(asOf time.Time) int {
	if asOf.Before(a.InServiceDate) {
		return 0
	}
	years := asOf.Year() - a.InServiceDate.Year()
	months := int(asOf.Month()) - int(a.InServiceDate.Month())
	return years*12 + months
}

// IsFullyDepreciated — آیا کاملاً مستهلک شده
func (a *Asset) IsFullyDepreciated() bool {
	return a.AccumulatedDepreciation.GreaterThanOrEqual(a.DepreciableBase())
}

type CreateAssetInput struct {
	CategoryID          uuid.UUID
	AssetNo             string
	Name                string
	Description         string
	SerialNo            string
	PurchaseDate        time.Time
	InServiceDate       time.Time
	AcquisitionCost     decimal.Decimal
	SalvageValue        decimal.Decimal
	DepreciationMethod  DepreciationMethod
	UsefulLifeMonths    int
	DecliningRate       decimal.Decimal
	TotalUnits          decimal.Decimal
	Location            string
	CustodianEmployeeID *uuid.UUID
	Notes               string
}

type UpdateAssetInput struct {
	Name                string
	Description         string
	SerialNo            string
	Location            string
	CustodianEmployeeID *uuid.UUID
}

type AssetListFilter struct {
	CategoryID *uuid.UUID
	Status     *AssetStatus
	Search     string
	Page       int
	PerPage    int
}
