package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Product Category ─────────────────────────────────────────────

type ProductCategory struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	ParentID    *uuid.UUID
	Name        string
	Description string
	Path        string  // 'electronics/computers/laptops'
	Level       int     // 0-based depth
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ── Product ──────────────────────────────────────────────────────

type ProductType string

const (
	ProductTypeGoods         ProductType = "goods"
	ProductTypeService       ProductType = "service"
	ProductTypeRawMaterial   ProductType = "raw_material"
	ProductTypeSemiFinished  ProductType = "semi_finished"
	ProductTypeFinishedGoods ProductType = "finished_goods"
)

type ValuationMethod string

const (
	ValuationFIFO          ValuationMethod = "fifo"
	ValuationWeightedAvg   ValuationMethod = "weighted_average"
	ValuationMovingAvg     ValuationMethod = "moving_average"
)

type Product struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	CategoryID         *uuid.UUID
	Code               string
	Name               string
	Description        string
	ProductType        ProductType
	BaseUnit           string
	ValuationMethod    ValuationMethod
	TrackStock         bool
	MinStockLevel      decimal.Decimal
	MaxStockLevel      *decimal.Decimal
	ReorderPoint       *decimal.Decimal
	Barcode            string
	SKU                string
	ImageURL           string
	TaxRate            decimal.Decimal
	InventoryAccountID *uuid.UUID
	COGSAccountID      *uuid.UUID
	RevenueAccountID   *uuid.UUID
	IsActive           bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// ── Warehouse ────────────────────────────────────────────────────

type Warehouse struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Code        string
	Name        string
	Description string
	Address     string
	ManagerID   *uuid.UUID
	IsDefault   bool
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ── Stock Item ───────────────────────────────────────────────────

// StockItem — موجودی یک کالا در یک انبار (cached state)
type StockItem struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	ProductID    uuid.UUID
	WarehouseID  uuid.UUID
	Quantity     decimal.Decimal
	AvgCost      decimal.Decimal
	TotalValue   decimal.Decimal
	UpdatedAt    time.Time
}

// ── Inventory Document ───────────────────────────────────────────

type InvDocType string

const (
	DocTypeReceipt       InvDocType = "receipt"
	DocTypeIssue         InvDocType = "issue"
	DocTypeTransfer      InvDocType = "transfer"
	DocTypeAdjustmentIn  InvDocType = "adjustment_in"
	DocTypeAdjustmentOut InvDocType = "adjustment_out"
	DocTypeReturnIn      InvDocType = "return_in"
	DocTypeReturnOut     InvDocType = "return_out"
	DocTypeOpening       InvDocType = "opening"
)

type InvDocStatus string

const (
	DocStatusDraft     InvDocStatus = "draft"
	DocStatusConfirmed InvDocStatus = "confirmed"
	DocStatusVoided    InvDocStatus = "voided"
)

type InventoryDocument struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	FiscalYearID           uuid.UUID
	DocumentType           InvDocType
	DocumentNumber         int
	Status                 InvDocStatus
	DocumentDate           time.Time
	SourceWarehouseID      *uuid.UUID
	DestinationWarehouseID *uuid.UUID
	Reference              string
	CounterpartyID         *uuid.UUID
	CounterpartyAccountID  *uuid.UUID
	Description            string
	JournalEntryID         *uuid.UUID
	ReversalJournalEntryID *uuid.UUID
	ConfirmedAt            *time.Time
	ConfirmedBy            *uuid.UUID
	VoidedAt               *time.Time
	VoidedBy               *uuid.UUID
	VoidReason             string
	CreatedAt              time.Time
	CreatedBy              uuid.UUID
	UpdatedAt              time.Time
	Lines                  []*DocumentLine
}

type DocumentLine struct {
	ID          uuid.UUID
	DocumentID  uuid.UUID
	LineNo      int
	ProductID   uuid.UUID
	Quantity    decimal.Decimal
	UnitCost    decimal.Decimal
	TotalCost   decimal.Decimal
	Description string
}

// ── Stock Movement ───────────────────────────────────────────────

type StockMovementType string

const (
	MoveIn             StockMovementType = "in"
	MoveOut            StockMovementType = "out"
	MoveTransferIn     StockMovementType = "transfer_in"
	MoveTransferOut    StockMovementType = "transfer_out"
	MoveAdjustmentIn   StockMovementType = "adjustment_in"
	MoveAdjustmentOut  StockMovementType = "adjustment_out"
	MoveOpening        StockMovementType = "opening"
)

// IsIncoming — آیا حرکت موجودی را افزایش می‌دهد
func (m StockMovementType) IsIncoming() bool {
	switch m {
	case MoveIn, MoveTransferIn, MoveAdjustmentIn, MoveOpening:
		return true
	}
	return false
}



// ── Backwards-compatible aliases ───────────────────────────────────
// Earlier code used InvDoc*/StockMov*/InvDocStatus* names; we keep them as aliases.
const (
	InvDocReceipt       = DocTypeReceipt
	InvDocIssue         = DocTypeIssue
	InvDocTransfer      = DocTypeTransfer
	InvDocAdjustmentIn  = DocTypeAdjustmentIn
	InvDocAdjustmentOut = DocTypeAdjustmentOut
	InvDocReturnIn      = DocTypeReturnIn
	InvDocReturnOut     = DocTypeReturnOut
	InvDocOpening       = DocTypeOpening

	InvDocStatusDraft     = DocStatusDraft
	InvDocStatusConfirmed = DocStatusConfirmed
	InvDocStatusVoided    = DocStatusVoided

	StockMovIn             = MoveIn
	StockMovOut            = MoveOut
	StockMovTransferIn     = MoveTransferIn
	StockMovTransferOut    = MoveTransferOut
	StockMovAdjustmentIn   = MoveAdjustmentIn
	StockMovAdjustmentOut  = MoveAdjustmentOut
	StockMovOpening        = MoveOpening
)

type StockMovement struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	DocumentID        uuid.UUID
	DocumentLineID    *uuid.UUID
	MovementType      StockMovementType
	MovementDate      time.Time
	ProductID         uuid.UUID
	WarehouseID       uuid.UUID
	Quantity          decimal.Decimal // مقدار مطلق (همیشه مثبت)
	UnitCost          decimal.Decimal
	TotalCost         decimal.Decimal
	BalanceAfterQty   decimal.Decimal
	BalanceAfterValue decimal.Decimal
	AvgCostAfter      decimal.Decimal
	CreatedAt         time.Time
}

// ── Valuation Layer (برای FIFO) ──────────────────────────────────

type ValuationLayer struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	ProductID         uuid.UUID
	WarehouseID       uuid.UUID
	SourceMovementID  uuid.UUID
	OriginalQuantity  decimal.Decimal
	RemainingQuantity decimal.Decimal
	UnitCost          decimal.Decimal
	LayerDate         time.Time
	CreatedAt         time.Time
}

// ── Input types ──────────────────────────────────────────────────

type CreateCategoryInput struct {
	TenantID    uuid.UUID
	ParentID    *uuid.UUID
	Name        string
	Description string
}

type CreateProductInput struct {
	TenantID           uuid.UUID
	CategoryID         *uuid.UUID
	Code               string
	Name               string
	Description        string
	ProductType        ProductType
	BaseUnit           string
	ValuationMethod    ValuationMethod
	TrackStock         bool
	MinStockLevel      decimal.Decimal
	MaxStockLevel      *decimal.Decimal
	ReorderPoint       *decimal.Decimal
	Barcode            string
	SKU                string
	TaxRate            decimal.Decimal
	InventoryAccountID *uuid.UUID
	COGSAccountID      *uuid.UUID
	RevenueAccountID   *uuid.UUID
}

type UpdateProductInput struct {
	CategoryID         *uuid.UUID
	Name               string
	Description        string
	BaseUnit           string
	MinStockLevel      decimal.Decimal
	MaxStockLevel      *decimal.Decimal
	ReorderPoint       *decimal.Decimal
	Barcode            string
	SKU                string
	TaxRate            decimal.Decimal
	InventoryAccountID *uuid.UUID
	COGSAccountID      *uuid.UUID
	RevenueAccountID   *uuid.UUID
	IsActive           bool
}

type CreateWarehouseInput struct {
	TenantID    uuid.UUID
	Code        string
	Name        string
	Description string
	Address     string
	IsDefault   bool
}

type CreateDocumentInput struct {
	TenantID               uuid.UUID
	FiscalYearID           uuid.UUID
	DocumentType           InvDocType
	DocumentDate           time.Time
	SourceWarehouseID      *uuid.UUID
	DestinationWarehouseID *uuid.UUID
	Reference              string
	CounterpartyID         *uuid.UUID
	CounterpartyAccountID  *uuid.UUID
	Description            string
	Lines                  []DocumentLineInput
	CreatedBy              uuid.UUID
}

type DocumentLineInput struct {
	ProductID   uuid.UUID
	Quantity    decimal.Decimal
	UnitCost    decimal.Decimal
	Description string
}

// ── Inventory Settings ──────────────────────────────────────────

// InventorySettings — حساب‌های پیش‌فرض حسابداری مرتبط با ماژول انبار
type InventorySettings struct {
	TenantID uuid.UUID

	// Default ledger accounts (fallback if product has no specific account)
	DefaultInventoryAccountID *uuid.UUID
	DefaultCOGSAccountID      *uuid.UUID
	DefaultRevenueAccountID   *uuid.UUID

	// Counterparty defaults
	DefaultPurchasePayableAccountID *uuid.UUID
	DefaultSalesReceivableAccountID *uuid.UUID
	DefaultCashAccountID            *uuid.UUID

	// Adjustment accounts
	DefaultInventoryGainAccountID *uuid.UUID
	DefaultInventoryLossAccountID *uuid.UUID

	// Behavior
	AutoPostJournal     bool
	RequireCounterparty bool

	UpdatedAt time.Time
}

// UpdateInventorySettingsInput
type UpdateInventorySettingsInput struct {
	DefaultInventoryAccountID       *uuid.UUID
	DefaultCOGSAccountID            *uuid.UUID
	DefaultRevenueAccountID         *uuid.UUID
	DefaultPurchasePayableAccountID *uuid.UUID
	DefaultSalesReceivableAccountID *uuid.UUID
	DefaultCashAccountID            *uuid.UUID
	DefaultInventoryGainAccountID   *uuid.UUID
	DefaultInventoryLossAccountID   *uuid.UUID
	AutoPostJournal                 bool
	RequireCounterparty             bool
}

// String — implements Stringer for InvDocType
func (t InvDocType) String() string { return string(t) }
