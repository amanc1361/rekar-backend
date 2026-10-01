package dto

import (
	"github.com/shopspring/decimal"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
)

// ── Category ────────────────────────────────────────────────────

type CategoryResponse struct {
	ID          uuid.UUID  `json:"id"`
	ParentID    *uuid.UUID `json:"parent_id"`
	Code        string     `json:"code"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Path        string     `json:"path"`
	Level       int        `json:"level"`
	IsActive    bool       `json:"is_active"`
	CreatedAt   string     `json:"created_at"`
}

func ToCategoryResponse(c *domain.ProductCategory) *CategoryResponse {
	return &CategoryResponse{
		ID: c.ID, ParentID: c.ParentID, Code: c.Code, Name: c.Name, Description: c.Description,
		Path: c.Path, Level: c.Level, IsActive: c.IsActive,
		CreatedAt: c.CreatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

// ── Product ─────────────────────────────────────────────────────

// ── Warehouse ───────────────────────────────────────────────────

type WarehouseResponse struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Address     string    `json:"address"`
	KeeperName  string    `json:"keeper_name"`
	Phone       string    `json:"phone"`
	IsDefault   bool      `json:"is_default"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   string    `json:"created_at"`
}

func ToWarehouseResponse(w *domain.Warehouse) *WarehouseResponse {
	return &WarehouseResponse{
		ID: w.ID, Code: w.Code, Name: w.Name, Description: w.Description,
		Address: w.Address, KeeperName: w.KeeperName, Phone: w.Phone, IsDefault: w.IsDefault, IsActive: w.IsActive,
		CreatedAt: w.CreatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

// ── Document ────────────────────────────────────────────────────

type DocumentLineResponse struct {
	ID          uuid.UUID `json:"id"`
	LineNo      int       `json:"line_no"`
	VariantID   uuid.UUID `json:"variant_id"`
	ProductCode string    `json:"product_code"`
	ProductName string    `json:"product_name"`
	BaseUnit    string    `json:"base_unit"`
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
			ID: l.ID, LineNo: l.LineNo, VariantID: l.VariantID, ProductCode: l.ProductCode, ProductName: l.ProductName, BaseUnit: l.BaseUnit,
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
	VariantID     uuid.UUID `json:"variant_id"`
	ProductID     uuid.UUID `json:"product_id"`
	ProductCode   string    `json:"product_code"`
	ProductName   string    `json:"product_name"`
	VariantLabel  string    `json:"variant_label"`
	BaseUnit      string    `json:"base_unit"`
	WarehouseID   uuid.UUID `json:"warehouse_id"`
	WarehouseName string    `json:"warehouse_name"`
	Quantity      string    `json:"quantity"`
	// مبالغ فقط برای کاربر با مجوز حسابداری (خالی = پنهان)
	AvgCost       string    `json:"avg_cost,omitempty"`
	TotalValue    string    `json:"total_value,omitempty"`
	ReorderPoint  *string   `json:"reorder_point"`
}

func ToStockBalanceResponse(r *domain.StockBalanceRow) *StockBalanceResponse {
	var reorder *string
	if r.ReorderPoint != nil {
		s := r.ReorderPoint.String()
		reorder = &s
	}
	return &StockBalanceResponse{
		VariantID: r.VariantID, ProductID: r.ProductID, ProductCode: r.ProductCode, ProductName: r.ProductName, VariantLabel: r.VariantLabel,
		BaseUnit:    r.BaseUnit,
		WarehouseID: r.WarehouseID, WarehouseName: r.WarehouseName,
		Quantity: r.Quantity.String(), AvgCost: r.AvgCost.String(), TotalValue: r.TotalValue.String(),
		ReorderPoint: reorder,
	}
}

type StockMovementResponse struct {
	ID                uuid.UUID `json:"id"`
	DocumentID        uuid.UUID `json:"document_id"`
	MovementType      string    `json:"movement_type"`
	MovementDate      string    `json:"movement_date"`
	VariantID         uuid.UUID `json:"variant_id"`
	WarehouseID       uuid.UUID `json:"warehouse_id"`
	Quantity          string    `json:"quantity"`
	// مبالغ فقط برای کاربر با مجوز حسابداری (خالی = پنهان)
	UnitCost          string    `json:"unit_cost,omitempty"`
	TotalCost         string    `json:"total_cost,omitempty"`
	BalanceAfterQty   string    `json:"balance_after_qty"`
	BalanceAfterValue string    `json:"balance_after_value,omitempty"`
	AvgCostAfter      string    `json:"avg_cost_after,omitempty"`
	CreatedAt         string    `json:"created_at"`
}

func ToStockMovementResponse(m *domain.StockMovement) *StockMovementResponse {
	return &StockMovementResponse{
		ID: m.ID, DocumentID: m.DocumentID, MovementType: string(m.MovementType),
		MovementDate: m.MovementDate.Format("2006-01-02"),
		VariantID:    m.VariantID, WarehouseID: m.WarehouseID,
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

// ── محصول پارامتری ───────────────────────────────────────────────

type ProductOptionValueResponse struct {
	ID         string `json:"id"`
	Value      string `json:"value"`
	PriceDelta string `json:"price_delta"`
	DeltaMode  string `json:"delta_mode"`
	SortOrder  int    `json:"sort_order"`
	IsActive   bool   `json:"is_active"`
}

type ProductOptionResponse struct {
	ID             string                       `json:"id"`
	Key            string                       `json:"key"`
	Label          string                       `json:"label"`
	Kind           string                       `json:"kind"`
	Role           string                       `json:"role"`
	IsRequired     bool                         `json:"is_required"`
	SortOrder      int                          `json:"sort_order"`
	MinValue       *string                      `json:"min_value"`
	MaxValue       *string                      `json:"max_value"`
	StepValue      *string                      `json:"step_value"`
	DefaultValue   *string                      `json:"default_value"`
	UnitLabel      string                       `json:"unit_label"`
	AddonPrice     string                       `json:"addon_price"`
	AddonPriceMode string                       `json:"addon_price_mode"`
	Values         []ProductOptionValueResponse `json:"values"`
}

func decStrPtr(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	s := d.String()
	return &s
}

func ToProductOptionResponse(o *domain.ProductOption) ProductOptionResponse {
	vals := make([]ProductOptionValueResponse, 0, len(o.Values))
	for _, v := range o.Values {
		vals = append(vals, ProductOptionValueResponse{
			ID: v.ID.String(), Value: v.Value, PriceDelta: v.PriceDelta.String(),
			DeltaMode: string(v.DeltaMode), SortOrder: v.SortOrder, IsActive: v.IsActive,
		})
	}
	return ProductOptionResponse{
		ID: o.ID.String(), Key: o.Key, Label: o.Label, Kind: string(o.Kind), Role: string(o.Role),
		IsRequired: o.IsRequired, SortOrder: o.SortOrder,
		MinValue: decStrPtr(o.MinValue), MaxValue: decStrPtr(o.MaxValue),
		StepValue: decStrPtr(o.StepValue), DefaultValue: decStrPtr(o.DefaultValue),
		UnitLabel: o.UnitLabel, AddonPrice: o.AddonPrice.String(), AddonPriceMode: string(o.AddonPriceMode),
		Values: vals,
	}
}

type PriceAdjustmentResponse struct {
	Label  string `json:"label"`
	Amount string `json:"amount"`
}

type PriceQuoteResponse struct {
	Mode        string                    `json:"mode"`
	BaseUnits   string                    `json:"base_units"`
	BasePrice   string                    `json:"base_price"`
	BaseAmount  string                    `json:"base_amount"`
	Adjustments []PriceAdjustmentResponse `json:"adjustments"`
	UnitPrice   string                    `json:"unit_price"`
	Summary     string                    `json:"summary"`
}

func ToPriceQuoteResponse(b *domain.PriceBreakdown) PriceQuoteResponse {
	adj := make([]PriceAdjustmentResponse, 0, len(b.Adjustments))
	for _, a := range b.Adjustments {
		adj = append(adj, PriceAdjustmentResponse{Label: a.Label, Amount: a.Amount.String()})
	}
	return PriceQuoteResponse{
		Mode: string(b.Mode), BaseUnits: b.BaseUnits.String(), BasePrice: b.BasePrice.String(),
		BaseAmount: b.BaseAmount.String(), Adjustments: adj, UnitPrice: b.UnitPrice.String(), Summary: b.Summary,
	}
}

// HideMoney — پاک کردن مبالغ برای کاربر بدون مجوز حسابداری
func (r *StockBalanceResponse) HideMoney() { r.AvgCost, r.TotalValue = "", "" }

// HideMoney — پاک کردن مبالغ برای کاربر بدون مجوز حسابداری
func (r *StockMovementResponse) HideMoney() {
	r.UnitCost, r.TotalCost, r.BalanceAfterValue, r.AvgCostAfter = "", "", "", ""
}
