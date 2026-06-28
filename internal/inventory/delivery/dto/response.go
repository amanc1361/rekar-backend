package dto

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
)

// ── Category ────────────────────────────────────────────────────

type CategoryResponse struct {
	ID          uuid.UUID  `json:"id"`
	ParentID    *uuid.UUID `json:"parent_id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Path        string     `json:"path"`
	Level       int        `json:"level"`
	IsActive    bool       `json:"is_active"`
	CreatedAt   string     `json:"created_at"`
}

func ToCategoryResponse(c *domain.ProductCategory) *CategoryResponse {
	return &CategoryResponse{
		ID: c.ID, ParentID: c.ParentID, Name: c.Name, Description: c.Description,
		Path: c.Path, Level: c.Level, IsActive: c.IsActive,
		CreatedAt: c.CreatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

// ── Product ─────────────────────────────────────────────────────

type ProductResponse struct {
	ID                 uuid.UUID  `json:"id"`
	CategoryID         *uuid.UUID `json:"category_id"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	Description        string     `json:"description"`
	ProductType        string     `json:"product_type"`
	BaseUnit           string     `json:"base_unit"`
	ValuationMethod    string     `json:"valuation_method"`
	TrackStock         bool       `json:"track_stock"`
	TrackingMode       string     `json:"tracking_mode"`
	MinStockLevel      string     `json:"min_stock_level"`
	MaxStockLevel      *string    `json:"max_stock_level"`
	ReorderPoint       *string    `json:"reorder_point"`
	Barcode            string     `json:"barcode"`
	SKU                string     `json:"sku"`
	ImageURL           string     `json:"image_url"`
	TaxRate            string     `json:"tax_rate"`
	InventoryAccountID *uuid.UUID `json:"inventory_account_id"`
	COGSAccountID      *uuid.UUID `json:"cogs_account_id"`
	RevenueAccountID   *uuid.UUID `json:"revenue_account_id"`
	IsActive           bool       `json:"is_active"`
	CreatedAt          string     `json:"created_at"`
	Units              []ProductUnitResponse `json:"units"`
}

// ProductUnitResponse — واحد فرعی کالا
type ProductUnitResponse struct {
	ID               string `json:"id"`
	UnitName         string `json:"unit_name"`
	ConversionToBase string `json:"conversion_to_base"`
	Barcode          string `json:"barcode"`
	IsActive         bool   `json:"is_active"`
}

func ToProductUnitResponse(u *domain.ProductUnit) ProductUnitResponse {
	return ProductUnitResponse{
		ID:               u.ID.String(),
		UnitName:         u.UnitName,
		ConversionToBase: u.ConversionToBase.String(),
		Barcode:          u.Barcode,
		IsActive:         u.IsActive,
	}
}

func ToProductResponse(p *domain.Product) *ProductResponse {
	var maxStock, reorder *string
	if p.MaxStockLevel != nil {
		s := p.MaxStockLevel.String()
		maxStock = &s
	}
	if p.ReorderPoint != nil {
		s := p.ReorderPoint.String()
		reorder = &s
	}
	units := make([]ProductUnitResponse, 0, len(p.Units))
	for _, u := range p.Units {
		units = append(units, ToProductUnitResponse(u))
	}
	return &ProductResponse{
		ID: p.ID, CategoryID: p.CategoryID, Code: p.Code, Name: p.Name, Description: p.Description,
		ProductType: string(p.ProductType), BaseUnit: p.BaseUnit, ValuationMethod: string(p.ValuationMethod),
		TrackStock: p.TrackStock, TrackingMode: string(p.TrackingMode), MinStockLevel: p.MinStockLevel.String(),
		MaxStockLevel: maxStock, ReorderPoint: reorder,
		Barcode: p.Barcode, SKU: p.SKU, ImageURL: p.ImageURL, TaxRate: p.TaxRate.String(),
		InventoryAccountID: p.InventoryAccountID, COGSAccountID: p.COGSAccountID, RevenueAccountID: p.RevenueAccountID,
		IsActive:  p.IsActive,
		CreatedAt: p.CreatedAt.Format("2006-01-02T15:04:05Z"),
		Units:     units,
	}
}

// ── Warehouse ───────────────────────────────────────────────────

type WarehouseResponse struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Address     string    `json:"address"`
	IsDefault   bool      `json:"is_default"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   string    `json:"created_at"`
}

func ToWarehouseResponse(w *domain.Warehouse) *WarehouseResponse {
	return &WarehouseResponse{
		ID: w.ID, Code: w.Code, Name: w.Name, Description: w.Description,
		Address: w.Address, IsDefault: w.IsDefault, IsActive: w.IsActive,
		CreatedAt: w.CreatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

// ── Document ────────────────────────────────────────────────────

type DocumentLineResponse struct {
	ID          uuid.UUID `json:"id"`
	LineNo      int       `json:"line_no"`
	ProductID   uuid.UUID `json:"product_id"`
	Quantity    string    `json:"quantity"`
	UnitCost    string    `json:"unit_cost"`
	TotalCost   string    `json:"total_cost"`
	Description string    `json:"description"`
}

type DocumentResponse struct {
	ID                     uuid.UUID               `json:"id"`
	FiscalYearID           uuid.UUID               `json:"fiscal_year_id"`
	DocumentType           string                  `json:"document_type"`
	DocumentNumber         int                     `json:"document_number"`
	Status                 string                  `json:"status"`
	DocumentDate           string                  `json:"document_date"`
	SourceWarehouseID      *uuid.UUID              `json:"source_warehouse_id"`
	DestinationWarehouseID *uuid.UUID              `json:"destination_warehouse_id"`
	Reference              string                  `json:"reference"`
	CounterpartyID         *uuid.UUID              `json:"counterparty_id"`
	CounterpartyAccountID  *uuid.UUID              `json:"counterparty_account_id"`
	ReversalJournalEntryID *uuid.UUID              `json:"reversal_journal_entry_id"`
	Description            string                  `json:"description"`
	JournalEntryID         *uuid.UUID              `json:"journal_entry_id"`
	ConfirmedAt            *string                 `json:"confirmed_at"`
	CreatedAt              string                  `json:"created_at"`
	CreatedBy              uuid.UUID               `json:"created_by"`
	Lines                  []*DocumentLineResponse `json:"lines"`
}

func ToDocumentResponse(d *domain.InventoryDocument) *DocumentResponse {
	var confirmedAt *string
	if d.ConfirmedAt != nil {
		s := d.ConfirmedAt.Format("2006-01-02T15:04:05Z")
		confirmedAt = &s
	}
	lines := make([]*DocumentLineResponse, 0, len(d.Lines))
	for _, l := range d.Lines {
		lines = append(lines, &DocumentLineResponse{
			ID: l.ID, LineNo: l.LineNo, ProductID: l.ProductID,
			Quantity: l.Quantity.String(), UnitCost: l.UnitCost.String(),
			TotalCost: l.TotalCost.String(), Description: l.Description,
		})
	}
	return &DocumentResponse{
		ID: d.ID, FiscalYearID: d.FiscalYearID, DocumentType: string(d.DocumentType),
		DocumentNumber: d.DocumentNumber, Status: string(d.Status),
		DocumentDate:      d.DocumentDate.Format("2006-01-02"),
		SourceWarehouseID: d.SourceWarehouseID, DestinationWarehouseID: d.DestinationWarehouseID,
		Reference: d.Reference, CounterpartyID: d.CounterpartyID, CounterpartyAccountID: d.CounterpartyAccountID,
		ReversalJournalEntryID: d.ReversalJournalEntryID, Description: d.Description,
		JournalEntryID: d.JournalEntryID, ConfirmedAt: confirmedAt,
		CreatedAt: d.CreatedAt.Format("2006-01-02T15:04:05Z"),
		CreatedBy: d.CreatedBy,
		Lines:     lines,
	}
}

// ── Stock & Movement ────────────────────────────────────────────

type StockBalanceResponse struct {
	ProductID     uuid.UUID `json:"product_id"`
	ProductCode   string    `json:"product_code"`
	ProductName   string    `json:"product_name"`
	BaseUnit      string    `json:"base_unit"`
	WarehouseID   uuid.UUID `json:"warehouse_id"`
	WarehouseName string    `json:"warehouse_name"`
	Quantity      string    `json:"quantity"`
	AvgCost       string    `json:"avg_cost"`
	TotalValue    string    `json:"total_value"`
	MinStockLevel string    `json:"min_stock_level"`
	ReorderPoint  *string   `json:"reorder_point"`
}

func ToStockBalanceResponse(r *domain.StockBalanceRow) *StockBalanceResponse {
	var reorder *string
	if r.ReorderPoint != nil {
		s := r.ReorderPoint.String()
		reorder = &s
	}
	return &StockBalanceResponse{
		ProductID: r.ProductID, ProductCode: r.ProductCode, ProductName: r.ProductName,
		BaseUnit:    r.BaseUnit,
		WarehouseID: r.WarehouseID, WarehouseName: r.WarehouseName,
		Quantity: r.Quantity.String(), AvgCost: r.AvgCost.String(), TotalValue: r.TotalValue.String(),
		MinStockLevel: r.MinStockLevel.String(), ReorderPoint: reorder,
	}
}

type StockMovementResponse struct {
	ID                uuid.UUID `json:"id"`
	DocumentID        uuid.UUID `json:"document_id"`
	MovementType      string    `json:"movement_type"`
	MovementDate      string    `json:"movement_date"`
	ProductID         uuid.UUID `json:"product_id"`
	WarehouseID       uuid.UUID `json:"warehouse_id"`
	Quantity          string    `json:"quantity"`
	UnitCost          string    `json:"unit_cost"`
	TotalCost         string    `json:"total_cost"`
	BalanceAfterQty   string    `json:"balance_after_qty"`
	BalanceAfterValue string    `json:"balance_after_value"`
	AvgCostAfter      string    `json:"avg_cost_after"`
	CreatedAt         string    `json:"created_at"`
}

func ToStockMovementResponse(m *domain.StockMovement) *StockMovementResponse {
	return &StockMovementResponse{
		ID: m.ID, DocumentID: m.DocumentID, MovementType: string(m.MovementType),
		MovementDate: m.MovementDate.Format("2006-01-02"),
		ProductID:    m.ProductID, WarehouseID: m.WarehouseID,
		Quantity: m.Quantity.String(), UnitCost: m.UnitCost.String(), TotalCost: m.TotalCost.String(),
		BalanceAfterQty:   m.BalanceAfterQty.String(),
		BalanceAfterValue: m.BalanceAfterValue.String(),
		AvgCostAfter:      m.AvgCostAfter.String(),
		CreatedAt:         m.CreatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

// ── Settings ────────────────────────────────────────────────────

type SettingsResponse struct {
	TenantID                        string  `json:"tenant_id"`
	DefaultInventoryAccountID       *string `json:"default_inventory_account_id"`
	DefaultCOGSAccountID            *string `json:"default_cogs_account_id"`
	DefaultRevenueAccountID         *string `json:"default_revenue_account_id"`
	DefaultPurchasePayableAccountID *string `json:"default_purchase_payable_account_id"`
	DefaultSalesReceivableAccountID *string `json:"default_sales_receivable_account_id"`
	DefaultCashAccountID            *string `json:"default_cash_account_id"`
	DefaultInventoryGainAccountID   *string `json:"default_inventory_gain_account_id"`
	DefaultInventoryLossAccountID   *string `json:"default_inventory_loss_account_id"`
	AutoPostJournal                 bool    `json:"auto_post_journal"`
	RequireCounterparty             bool    `json:"require_counterparty"`
	AllowNegativeStock              bool    `json:"allow_negative_stock"`
	UpdatedAt                       string  `json:"updated_at"`
}

func uuidToStr(u *uuid.UUID) *string {
	if u == nil {
		return nil
	}
	s := u.String()
	return &s
}

func ToSettingsResponse(s *domain.InventorySettings) *SettingsResponse {
	return &SettingsResponse{
		TenantID:                        s.TenantID.String(),
		DefaultInventoryAccountID:       uuidToStr(s.DefaultInventoryAccountID),
		DefaultCOGSAccountID:            uuidToStr(s.DefaultCOGSAccountID),
		DefaultRevenueAccountID:         uuidToStr(s.DefaultRevenueAccountID),
		DefaultPurchasePayableAccountID: uuidToStr(s.DefaultPurchasePayableAccountID),
		DefaultSalesReceivableAccountID: uuidToStr(s.DefaultSalesReceivableAccountID),
		DefaultCashAccountID:            uuidToStr(s.DefaultCashAccountID),
		DefaultInventoryGainAccountID:   uuidToStr(s.DefaultInventoryGainAccountID),
		DefaultInventoryLossAccountID:   uuidToStr(s.DefaultInventoryLossAccountID),
		AutoPostJournal:                 s.AutoPostJournal,
		RequireCounterparty:             s.RequireCounterparty,
		AllowNegativeStock:              s.AllowNegativeStock,
		UpdatedAt:                       s.UpdatedAt.Format("2006-01-02T15:04:05Z"),
	}
}
