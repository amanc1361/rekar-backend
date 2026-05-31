package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
)

func uuidPtrStr(u *uuid.UUID) *string {
	if u == nil {
		return nil
	}
	s := u.String()
	return &s
}

// ── Categories ───────────────────────────────────────────────────

type CreateCategoryRequest struct {
	Code                        string                    `json:"code"                            validate:"required"`
	Name                        string                    `json:"name"                            validate:"required"`
	CostAccountCode             string                    `json:"cost_account_code"`
	AccumulatedDepAccountCode   string                    `json:"accumulated_dep_account_code"`
	DepExpenseAccountCode       string                    `json:"dep_expense_account_code"`
	DefaultUsefulLifeYears      int                       `json:"default_useful_life_years"        validate:"required"`
	DefaultDepMethod            domain.DepreciationMethod `json:"default_dep_method"`
	DefaultSalvagePercent       decimal.Decimal           `json:"default_salvage_percent"`
	IsActive                    bool                      `json:"is_active"`
	Notes                       string                    `json:"notes"`
}

type UpdateCategoryRequest struct {
	Name                        string                    `json:"name"                            validate:"required"`
	CostAccountCode             string                    `json:"cost_account_code"`
	AccumulatedDepAccountCode   string                    `json:"accumulated_dep_account_code"`
	DepExpenseAccountCode       string                    `json:"dep_expense_account_code"`
	DefaultUsefulLifeYears      int                       `json:"default_useful_life_years"        validate:"required"`
	DefaultDepMethod            domain.DepreciationMethod `json:"default_dep_method"`
	DefaultSalvagePercent       decimal.Decimal           `json:"default_salvage_percent"`
	IsActive                    bool                      `json:"is_active"`
	Notes                       string                    `json:"notes"`
}

type CategoryResponse struct {
	ID                          string          `json:"id"`
	Code                        string          `json:"code"`
	Name                        string          `json:"name"`
	CostAccountCode             string          `json:"cost_account_code"`
	AccumulatedDepAccountCode   string          `json:"accumulated_dep_account_code"`
	DepExpenseAccountCode       string          `json:"dep_expense_account_code"`
	DefaultUsefulLifeYears      int             `json:"default_useful_life_years"`
	DefaultDepMethod            string          `json:"default_dep_method"`
	DefaultSalvagePercent       decimal.Decimal `json:"default_salvage_percent"`
	IsActive                    bool            `json:"is_active"`
	Notes                       string          `json:"notes"`
	AssetCount                  int             `json:"asset_count"`
	CreatedAt                   string          `json:"created_at"`
}

func ToCategoryResponse(c *domain.AssetCategory) CategoryResponse {
	return CategoryResponse{
		ID:                          c.ID.String(),
		Code:                        c.Code,
		Name:                        c.Name,
		CostAccountCode:             c.CostAccountCode,
		AccumulatedDepAccountCode:   c.AccumulatedDepAccountCode,
		DepExpenseAccountCode:       c.DepExpenseAccountCode,
		DefaultUsefulLifeYears:      c.DefaultUsefulLifeYears,
		DefaultDepMethod:            string(c.DefaultDepMethod),
		DefaultSalvagePercent:       c.DefaultSalvagePercent,
		IsActive:                    c.IsActive,
		Notes:                       c.Notes,
		AssetCount:                  c.AssetCount,
		CreatedAt:                   c.CreatedAt.Format(time.RFC3339),
	}
}

// ── Assets ───────────────────────────────────────────────────────

type CreateAssetRequest struct {
	CategoryID          uuid.UUID                 `json:"category_id"          validate:"required"`
	AssetNo             string                    `json:"asset_no"`
	Name                string                    `json:"name"                  validate:"required"`
	Description         string                    `json:"description"`
	SerialNo            string                    `json:"serial_no"`
	PurchaseDate        time.Time                 `json:"purchase_date"        validate:"required"`
	InServiceDate       time.Time                 `json:"in_service_date"`
	AcquisitionCost     decimal.Decimal           `json:"acquisition_cost"     validate:"required"`
	SalvageValue        decimal.Decimal           `json:"salvage_value"`
	DepreciationMethod  domain.DepreciationMethod `json:"depreciation_method"`
	UsefulLifeMonths    int                       `json:"useful_life_months"`
	DecliningRate       decimal.Decimal           `json:"declining_rate"`
	TotalUnits          decimal.Decimal           `json:"total_units"`
	Location            string                    `json:"location"`
	CustodianEmployeeID *uuid.UUID                `json:"custodian_employee_id"`
}

type UpdateAssetRequest struct {
	Name                string     `json:"name"      validate:"required"`
	Description         string     `json:"description"`
	SerialNo            string     `json:"serial_no"`
	Location            string     `json:"location"`
	CustodianEmployeeID *uuid.UUID `json:"custodian_employee_id"`
}

type ChangeStatusRequest struct {
	Status domain.AssetStatus `json:"status" validate:"required"`
}

type AssetResponse struct {
	ID                       string          `json:"id"`
	CategoryID               string          `json:"category_id"`
	CategoryName             string          `json:"category_name"`
	CategoryCode             string          `json:"category_code"`
	AssetNo                  string          `json:"asset_no"`
	Name                     string          `json:"name"`
	Description              string          `json:"description"`
	SerialNo                 string          `json:"serial_no"`
	PurchaseDate             string          `json:"purchase_date"`
	InServiceDate            string          `json:"in_service_date"`
	AcquisitionCost          decimal.Decimal `json:"acquisition_cost"`
	SalvageValue             decimal.Decimal `json:"salvage_value"`
	DepreciationMethod       string          `json:"depreciation_method"`
	UsefulLifeMonths         int             `json:"useful_life_months"`
	DecliningRate            decimal.Decimal `json:"declining_rate"`
	TotalUnits               decimal.Decimal `json:"total_units"`
	UnitsProducedToDate      decimal.Decimal `json:"units_produced_to_date"`
	Status                   string          `json:"status"`
	Location                 string          `json:"location"`
	CustodianEmployeeID      *string         `json:"custodian_employee_id"`
	CustodianEmployeeName    string          `json:"custodian_employee_name"`
	AccumulatedDepreciation  decimal.Decimal `json:"accumulated_depreciation"`
	BookValue                decimal.Decimal `json:"book_value"`
	LastDepreciatedDate      *string         `json:"last_depreciated_date"`
	DisposalDate             *string         `json:"disposal_date"`
	DisposalAmount           decimal.Decimal `json:"disposal_amount"`
	CreatedAt                string          `json:"created_at"`
}

func ToAssetResponse(a *domain.Asset) AssetResponse {
	var lastDep, dispDate *string
	if a.LastDepreciatedDate != nil {
		s := a.LastDepreciatedDate.Format("2006-01-02")
		lastDep = &s
	}
	if a.DisposalDate != nil {
		s := a.DisposalDate.Format("2006-01-02")
		dispDate = &s
	}
	dispAmount := decimal.Zero
	if a.DisposalAmount != nil {
		dispAmount = *a.DisposalAmount
	}
	return AssetResponse{
		ID:                      a.ID.String(),
		CategoryID:              a.CategoryID.String(),
		CategoryName:            a.CategoryName,
		CategoryCode:            a.CategoryCode,
		AssetNo:                 a.AssetNo,
		Name:                    a.Name,
		Description:             a.Description,
		SerialNo:                a.SerialNo,
		PurchaseDate:            a.PurchaseDate.Format("2006-01-02"),
		InServiceDate:           a.InServiceDate.Format("2006-01-02"),
		AcquisitionCost:         a.AcquisitionCost,
		SalvageValue:            a.SalvageValue,
		DepreciationMethod:      string(a.DepreciationMethod),
		UsefulLifeMonths:        a.UsefulLifeMonths,
		DecliningRate:           a.DecliningRate,
		TotalUnits:              a.TotalUnits,
		UnitsProducedToDate:     a.UnitsProducedToDate,
		Status:                  string(a.Status),
		Location:                a.Location,
		CustodianEmployeeID:     uuidPtrStr(a.CustodianEmployeeID),
		CustodianEmployeeName:   a.CustodianEmployeeName,
		AccumulatedDepreciation: a.AccumulatedDepreciation,
		BookValue:               a.BookValue(),
		LastDepreciatedDate:     lastDep,
		DisposalDate:            dispDate,
		DisposalAmount:          dispAmount,
		CreatedAt:               a.CreatedAt.Format(time.RFC3339),
	}
}

// ── Depreciation Periods ─────────────────────────────────────────

type CreateDepPeriodRequest struct {
	YearJalali  int       `json:"year_jalali"  validate:"required"`
	MonthJalali int       `json:"month_jalali" validate:"required"`
	EndDate     time.Time `json:"end_date"     validate:"required"`
	Notes       string    `json:"notes"`
}

type DepPeriodResponse struct {
	ID                string          `json:"id"`
	YearJalali        int             `json:"year_jalali"`
	MonthJalali       int             `json:"month_jalali"`
	PeriodNo          string          `json:"period_no"`
	EndDate           string          `json:"end_date"`
	Status            string          `json:"status"`
	JournalEntryID    *string         `json:"journal_entry_id"`
	FinalizedAt       *string         `json:"finalized_at"`
	Notes             string          `json:"notes"`
	LineCount         int             `json:"line_count"`
	TotalDepreciation decimal.Decimal `json:"total_depreciation"`
	CreatedAt         string          `json:"created_at"`
}

func ToDepPeriodResponse(p *domain.DepreciationPeriod) DepPeriodResponse {
	var finalizedAt *string
	if p.FinalizedAt != nil {
		s := p.FinalizedAt.Format(time.RFC3339)
		finalizedAt = &s
	}
	return DepPeriodResponse{
		ID:                p.ID.String(),
		YearJalali:        p.YearJalali,
		MonthJalali:       p.MonthJalali,
		PeriodNo:          p.PeriodNo,
		EndDate:           p.EndDate.Format("2006-01-02"),
		Status:            string(p.Status),
		JournalEntryID:    uuidPtrStr(p.JournalEntryID),
		FinalizedAt:       finalizedAt,
		Notes:             p.Notes,
		LineCount:         p.LineCount,
		TotalDepreciation: p.TotalDepreciation,
		CreatedAt:         p.CreatedAt.Format(time.RFC3339),
	}
}

// ── Depreciation Lines ───────────────────────────────────────────

type DepLineResponse struct {
	ID                 string          `json:"id"`
	PeriodID           string          `json:"period_id"`
	AssetID            string          `json:"asset_id"`
	AssetNo            string          `json:"asset_no"`
	AssetName          string          `json:"asset_name"`
	CategoryName       string          `json:"category_name"`
	OpeningBookValue   decimal.Decimal `json:"opening_book_value"`
	DepreciationAmount decimal.Decimal `json:"depreciation_amount"`
	ClosingBookValue   decimal.Decimal `json:"closing_book_value"`
	MethodUsed         string          `json:"method_used"`
	CreatedAt          string          `json:"created_at"`
}

func ToDepLineResponse(l *domain.DepreciationLine) DepLineResponse {
	return DepLineResponse{
		ID:                 l.ID.String(),
		PeriodID:           l.PeriodID.String(),
		AssetID:            l.AssetID.String(),
		AssetNo:            l.AssetNo,
		AssetName:          l.AssetName,
		CategoryName:       l.CategoryName,
		OpeningBookValue:   l.OpeningBookValue,
		DepreciationAmount: l.DepreciationAmount,
		ClosingBookValue:   l.ClosingBookValue,
		MethodUsed:         string(l.MethodUsed),
		CreatedAt:          l.CreatedAt.Format(time.RFC3339),
	}
}

// ── Batch Calculate response ─────────────────────────────────────

type BatchCalcResponse struct {
	PeriodID    string          `json:"period_id"`
	Calculated  int             `json:"calculated"`
	Skipped     int             `json:"skipped"`
	TotalDep    decimal.Decimal `json:"total_dep"`
	Errors      []string        `json:"errors"`
}

// ── Schedule ──────────────────────────────────────────────────────

type MonthlyForecastDTO struct {
	MonthOffset    int             `json:"month_offset"`
	DepAmount      decimal.Decimal `json:"dep_amount"`
	AccumulatedDep decimal.Decimal `json:"accumulated_dep"`
	BookValue      decimal.Decimal `json:"book_value"`
}

type AssetScheduleDTO struct {
	AssetID  string               `json:"asset_id"`
	AssetNo  string               `json:"asset_no"`
	Forecast []MonthlyForecastDTO `json:"forecast"`
}

// ── Disposal ─────────────────────────────────────────────────────

type CreateDisposalRequest struct {
	AssetID      uuid.UUID            `json:"asset_id"      validate:"required"`
	DisposalType domain.DisposalType  `json:"disposal_type" validate:"required"`
	DisposalDate time.Time            `json:"disposal_date" validate:"required"`
	SaleAmount   decimal.Decimal      `json:"sale_amount"`
	BuyerName    string               `json:"buyer_name"`
	Reason       string               `json:"reason"`
}

type DisposalResponse struct {
	ID                      string          `json:"id"`
	AssetID                 string          `json:"asset_id"`
	AssetNo                 string          `json:"asset_no"`
	AssetName               string          `json:"asset_name"`
	CategoryName            string          `json:"category_name"`
	DisposalNo              string          `json:"disposal_no"`
	DisposalType            string          `json:"disposal_type"`
	DisposalDate            string          `json:"disposal_date"`
	AcquisitionCostSnapshot decimal.Decimal `json:"acquisition_cost_snapshot"`
	AccumulatedDepSnapshot  decimal.Decimal `json:"accumulated_dep_snapshot"`
	BookValueSnapshot       decimal.Decimal `json:"book_value_snapshot"`
	SaleAmount              decimal.Decimal `json:"sale_amount"`
	GainLoss                decimal.Decimal `json:"gain_loss"`
	BuyerName               string          `json:"buyer_name"`
	Reason                  string          `json:"reason"`
	JournalEntryID          *string         `json:"journal_entry_id"`
	CreatedAt               string          `json:"created_at"`
}

func ToDisposalResponse(d *domain.Disposal) DisposalResponse {
	return DisposalResponse{
		ID:                      d.ID.String(),
		AssetID:                 d.AssetID.String(),
		AssetNo:                 d.AssetNo,
		AssetName:               d.AssetName,
		CategoryName:            d.CategoryName,
		DisposalNo:              d.DisposalNo,
		DisposalType:            string(d.DisposalType),
		DisposalDate:            d.DisposalDate.Format("2006-01-02"),
		AcquisitionCostSnapshot: d.AcquisitionCostSnapshot,
		AccumulatedDepSnapshot:  d.AccumulatedDepSnapshot,
		BookValueSnapshot:       d.BookValueSnapshot,
		SaleAmount:              d.SaleAmount,
		GainLoss:                d.GainLoss,
		BuyerName:               d.BuyerName,
		Reason:                  d.Reason,
		JournalEntryID:          uuidPtrStr(d.JournalEntryID),
		CreatedAt:               d.CreatedAt.Format(time.RFC3339),
	}
}

// ── Maintenance ──────────────────────────────────────────────────

type CreateMaintenanceRequest struct {
	AssetID         uuid.UUID                `json:"asset_id"          validate:"required"`
	MaintenanceType domain.MaintenanceType   `json:"maintenance_type"`
	MaintenanceDate time.Time                `json:"maintenance_date"  validate:"required"`
	Description     string                   `json:"description"       validate:"required"`
	Cost            decimal.Decimal          `json:"cost"`
	Vendor          string                   `json:"vendor"`
	Capitalize      bool                     `json:"capitalize"`
	PerformedBy     *uuid.UUID               `json:"performed_by"`
	Notes           string                   `json:"notes"`
}

type MaintenanceResponse struct {
	ID              string          `json:"id"`
	AssetID         string          `json:"asset_id"`
	AssetNo         string          `json:"asset_no"`
	AssetName       string          `json:"asset_name"`
	MaintenanceNo   string          `json:"maintenance_no"`
	MaintenanceType string          `json:"maintenance_type"`
	MaintenanceDate string          `json:"maintenance_date"`
	Description     string          `json:"description"`
	Cost            decimal.Decimal `json:"cost"`
	Vendor          string          `json:"vendor"`
	Capitalize      bool            `json:"capitalize"`
	PerformedBy     *string         `json:"performed_by"`
	PerformedByName string          `json:"performed_by_name"`
	JournalEntryID  *string         `json:"journal_entry_id"`
	Notes           string          `json:"notes"`
	CreatedAt       string          `json:"created_at"`
}

func ToMaintenanceResponse(m *domain.Maintenance) MaintenanceResponse {
	return MaintenanceResponse{
		ID:              m.ID.String(),
		AssetID:         m.AssetID.String(),
		AssetNo:         m.AssetNo,
		AssetName:       m.AssetName,
		MaintenanceNo:   m.MaintenanceNo,
		MaintenanceType: string(m.MaintenanceType),
		MaintenanceDate: m.MaintenanceDate.Format("2006-01-02"),
		Description:     m.Description,
		Cost:            m.Cost,
		Vendor:          m.Vendor,
		Capitalize:      m.Capitalize,
		PerformedBy:     uuidPtrStr(m.PerformedBy),
		PerformedByName: m.PerformedByName,
		JournalEntryID:  uuidPtrStr(m.JournalEntryID),
		Notes:           m.Notes,
		CreatedAt:       m.CreatedAt.Format(time.RFC3339),
	}
}
