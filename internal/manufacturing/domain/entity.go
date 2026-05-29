package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Bill of Materials ─────────────────────────────────────────────

type BillOfMaterials struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	ProductID      uuid.UUID
	Code           string
	Name           string
	Description    string
	Version        string
	OutputQuantity decimal.Decimal
	OutputUnit     string
	IsDefault      bool
	IsActive       bool
	Notes          string
	CreatedAt      time.Time
	UpdatedAt      time.Time

	// محاسبه‌ای — برای نمایش
	ProductCode string
	ProductName string
	Items       []*BOMItem
}

type BOMItem struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	BOMID              uuid.UUID
	ComponentProductID uuid.UUID
	Quantity           decimal.Decimal
	Unit               string
	WastagePercent     decimal.Decimal
	SortOrder          int
	Notes              string
	CreatedAt          time.Time

	// برای نمایش
	ComponentCode string
	ComponentName string
}

// ── Production Order ──────────────────────────────────────────────

type ProductionOrderStatus string

const (
	OrderStatusDraft      ProductionOrderStatus = "draft"
	OrderStatusInProgress ProductionOrderStatus = "in_progress"
	OrderStatusCompleted  ProductionOrderStatus = "completed"
	OrderStatusCancelled  ProductionOrderStatus = "cancelled"
)

type ProductionOrder struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	FiscalYearID           *uuid.UUID
	OrderNo                string
	ProductID              uuid.UUID
	BOMID                  uuid.UUID
	PlannedQuantity        decimal.Decimal
	ProducedQuantity       decimal.Decimal
	WastedQuantity         decimal.Decimal
	SourceWarehouseID      *uuid.UUID
	DestinationWarehouseID *uuid.UUID
	Status                 ProductionOrderStatus
	PlannedStartDate       *time.Time
	PlannedEndDate         *time.Time
	ActualStartDate        *time.Time
	ActualEndDate          *time.Time
	TotalMaterialCost      decimal.Decimal
	UnitCost               decimal.Decimal
	Notes                  string
	CreatedAt              time.Time
	UpdatedAt              time.Time

	// برای نمایش
	ProductCode         string
	ProductName         string
	BOMCode             string
	SourceWarehouseName string
	DestWarehouseName   string
}

// ── Material Issue ────────────────────────────────────────────────

type MaterialIssueStatus string

const (
	IssueStatusDraft     MaterialIssueStatus = "draft"
	IssueStatusPosted    MaterialIssueStatus = "posted"
	IssueStatusCancelled MaterialIssueStatus = "cancelled"
)

type MaterialIssue struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	ProductionOrderID uuid.UUID
	IssueNo           string
	IssueDate         time.Time
	WarehouseID       *uuid.UUID
	Status            MaterialIssueStatus
	TotalCost         decimal.Decimal
	JournalEntryID    *uuid.UUID
	Notes             string
	PostedAt          *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time

	// برای نمایش
	OrderNo       string
	WarehouseName string
	Items         []*MaterialIssueItem
}

type MaterialIssueItem struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	IssueID   uuid.UUID
	ProductID uuid.UUID
	Quantity  decimal.Decimal
	Unit      string
	UnitCost  decimal.Decimal
	TotalCost decimal.Decimal
	SortOrder int
	Notes     string
	CreatedAt time.Time

	// برای نمایش
	ProductCode string
	ProductName string
}

// ── Production Receipt ────────────────────────────────────────────

type ProductionReceiptStatus string

const (
	ReceiptStatusDraft     ProductionReceiptStatus = "draft"
	ReceiptStatusPosted    ProductionReceiptStatus = "posted"
	ReceiptStatusCancelled ProductionReceiptStatus = "cancelled"
)

type ProductionReceipt struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	ProductionOrderID uuid.UUID
	ReceiptNo         string
	ReceiptDate       time.Time
	WarehouseID       *uuid.UUID
	Quantity          decimal.Decimal
	WastedQuantity    decimal.Decimal
	UnitCost          decimal.Decimal
	TotalCost         decimal.Decimal
	Status            ProductionReceiptStatus
	JournalEntryID    *uuid.UUID
	Notes             string
	PostedAt          *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time

	// برای نمایش
	OrderNo       string
	WarehouseName string
	ProductCode   string
	ProductName   string
}

// ── Input types ───────────────────────────────────────────────────

type CreateBOMInput struct {
	ProductID      uuid.UUID
	Code           string
	Name           string
	Description    string
	Version        string
	OutputQuantity decimal.Decimal
	OutputUnit     string
	IsDefault      bool
	IsActive       bool
	Notes          string
	Items          []CreateBOMItemInput
}

type CreateBOMItemInput struct {
	ComponentProductID uuid.UUID
	Quantity           decimal.Decimal
	Unit               string
	WastagePercent     decimal.Decimal
	SortOrder          int
	Notes              string
}

type UpdateBOMInput struct {
	Name           string
	Description    string
	Version        string
	OutputQuantity decimal.Decimal
	OutputUnit     string
	IsDefault      bool
	IsActive       bool
	Notes          string
	Items          []CreateBOMItemInput
}

type CreateProductionOrderInput struct {
	OrderNo                string
	ProductID              uuid.UUID
	BOMID                  uuid.UUID
	PlannedQuantity        decimal.Decimal
	SourceWarehouseID      *uuid.UUID
	DestinationWarehouseID *uuid.UUID
	PlannedStartDate       *time.Time
	PlannedEndDate         *time.Time
	FiscalYearID           *uuid.UUID
	Notes                  string
}

type UpdateProductionOrderInput struct {
	PlannedQuantity        decimal.Decimal
	SourceWarehouseID      *uuid.UUID
	DestinationWarehouseID *uuid.UUID
	PlannedStartDate       *time.Time
	PlannedEndDate         *time.Time
	Notes                  string
}

// ListFilters
type BOMListFilter struct {
	ProductID *uuid.UUID
	IsActive  *bool
	Search    string
	Page      int
	PerPage   int
}

type ProductionOrderListFilter struct {
	Status    *ProductionOrderStatus
	ProductID *uuid.UUID
	Search    string
	Page      int
	PerPage   int
}

type MaterialIssueListFilter struct {
	Status  *MaterialIssueStatus
	Search  string
	Page    int
	PerPage int
}

type ProductionReceiptListFilter struct {
	Status  *ProductionReceiptStatus
	Search  string
	Page    int
	PerPage int
}
