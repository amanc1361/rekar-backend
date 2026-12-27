package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Bill of Materials ─────────────────────────────────────────────

type BillOfMaterials struct {
	MinutesPerUnit  decimal.Decimal `json:"minutes_per_unit"`
	Purpose         string          `json:"purpose"`
	OutputVariantID *uuid.UUID      `json:"output_variant_id"`
	PublishedAt     *time.Time      `json:"published_at"`
	PublishedBy     *uuid.UUID      `json:"published_by"`
	RevisionOfID    *uuid.UUID      `json:"revision_of_id"`
	ID              uuid.UUID       `json:"id"`
	TenantID        uuid.UUID       `json:"tenant_id"`
	ProductID       uuid.UUID       `json:"product_id"`
	Code            string          `json:"code"`
	Name            string          `json:"name"`
	Description     string          `json:"description"`
	Version         string          `json:"version"`
	OutputQuantity  decimal.Decimal `json:"output_quantity"`
	OutputUnit      string          `json:"output_unit"`
	IsDefault       bool            `json:"is_default"`
	IsActive        bool            `json:"is_active"`
	Notes           string          `json:"notes"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`

	// محاسبه‌ای — برای نمایش
	ProductCode string     `json:"product_code"`
	ProductName string     `json:"product_name"`
	Items       []*BOMItem `json:"items"`
}

type BOMItem struct {
	ComponentVariantID *uuid.UUID      `json:"component_variant_id"`
	ID                 uuid.UUID       `json:"id"`
	TenantID           uuid.UUID       `json:"tenant_id"`
	BOMID              uuid.UUID       `json:"bom_id"`
	ComponentProductID uuid.UUID       `json:"component_product_id"`
	Quantity           decimal.Decimal `json:"quantity"`
	Unit               string          `json:"unit"`
	// UnitID — واحد کالا از واحدهای تعریف‌شده‌ی خود کالا (خالی = واحد اصلی)؛ Factor = ضریب تبدیل به واحد اصلی
	UnitID         *uuid.UUID      `json:"unit_id"`
	Factor         decimal.Decimal `json:"factor"`
	BaseUnit       string          `json:"base_unit"`
	WastagePercent decimal.Decimal `json:"wastage_percent"`
	SortOrder      int             `json:"sort_order"`
	Notes          string          `json:"notes"`
	CreatedAt      time.Time       `json:"created_at"`

	// برای نمایش
	ComponentCode string `json:"component_code"`
	ComponentName string `json:"component_name"`
	ComponentType string `json:"component_type"` // نوع کالا (goods/raw_material/semi_finished/...)
}

// ── BOM چندسطحی (explosion) ──────────────────────────────────────

// ExplodedNode — یک گره در درخت explode شده‌ی BOM
type ExplodedNode struct {
	ProductID      uuid.UUID       `json:"product_id"`
	ProductCode    string          `json:"product_code"`
	ProductName    string          `json:"product_name"`
	ProductType    string          `json:"product_type"`
	Quantity       decimal.Decimal `json:"quantity"` // مقدار موردنیاز در این سطح (با احتساب ضرایب بالادست)
	Unit           string          `json:"unit"`
	WastagePercent decimal.Decimal `json:"wastage_percent"`
	Level          int             `json:"level"`           // عمق در درخت (۰ = ریشه)
	IsManufactured bool            `json:"is_manufactured"` // آیا خودش BOM دارد (نیمه‌ساخته)
	BOMID          *uuid.UUID      `json:"bom_id,omitempty"`
	Children       []*ExplodedNode `json:"children,omitempty"`
}

// FlatRequirement — یک ردیف از فهرست تجمیعی مواد خام موردنیاز
type FlatRequirement struct {
	ProductID     uuid.UUID       `json:"product_id"`
	ProductCode   string          `json:"product_code"`
	ProductName   string          `json:"product_name"`
	ProductType   string          `json:"product_type"`
	TotalQuantity decimal.Decimal `json:"total_quantity"` // مجموع موردنیاز در کل درخت — به واحد اصلی کالا (هم‌سنج با موجودی انبار)
	Unit          string          `json:"unit"`
}

// ExplodedBOM — نتیجه‌ی کامل explode یک BOM
type ExplodedBOM struct {
	BOMID          uuid.UUID          `json:"bom_id"`
	ProductID      uuid.UUID          `json:"product_id"`
	ProductName    string             `json:"product_name"`
	OutputQuantity decimal.Decimal    `json:"output_quantity"`
	MaxDepth       int                `json:"max_depth"`
	Tree           []*ExplodedNode    `json:"tree"`          // درخت چندسطحی
	RawMaterials   []*FlatRequirement `json:"raw_materials"` // فهرست تجمیعی برگ‌ها (مواد خام)
}

// ── تحلیل انحراف (planned vs actual) ──────────────────────────────

// MaterialVarianceRow — انحراف یک ماده‌ی مصرفی
type MaterialVarianceRow struct {
	ProductID    uuid.UUID       `json:"product_id"`
	ProductCode  string          `json:"product_code"`
	ProductName  string          `json:"product_name"`
	Unit         string          `json:"unit"`
	StandardQty  decimal.Decimal `json:"standard_qty"`  // مقدار استاندارد (BOM × تعداد برنامه)
	ActualQty    decimal.Decimal `json:"actual_qty"`    // مقدار واقعی مصرف‌شده
	QtyVariance  decimal.Decimal `json:"qty_variance"`  // واقعی − استاندارد (مثبت = مصرف بیشتر)
	StandardCost decimal.Decimal `json:"standard_cost"` // بهای استاندارد (مقدار استاندارد × نرخ واقعی)
	ActualCost   decimal.Decimal `json:"actual_cost"`   // بهای واقعی مصرف
	CostVariance decimal.Decimal `json:"cost_variance"` // واقعی − استاندارد
}

// ProductionVariance — تحلیل کامل انحراف یک سفارش تولید
type ProductionVariance struct {
	OrderID     uuid.UUID `json:"order_id"`
	OrderNo     string    `json:"order_no"`
	ProductName string    `json:"product_name"`
	Status      string    `json:"status"`

	// انحراف مقدار تولید
	PlannedQuantity  decimal.Decimal `json:"planned_quantity"`
	ProducedQuantity decimal.Decimal `json:"produced_quantity"`
	WastedQuantity   decimal.Decimal `json:"wasted_quantity"`
	QuantityVariance decimal.Decimal `json:"quantity_variance"` // تولیدشده − برنامه‌ریزی‌شده

	// انحراف مواد (به تفکیک ماده)
	Materials []*MaterialVarianceRow `json:"materials"`

	// جمع‌بندی هزینه
	StandardMaterialCost decimal.Decimal `json:"standard_material_cost"` // مجموع بهای استاندارد مواد
	ActualMaterialCost   decimal.Decimal `json:"actual_material_cost"`   // مجموع بهای واقعی مواد
	MaterialCostVariance decimal.Decimal `json:"material_cost_variance"`
	OverheadCost         decimal.Decimal `json:"overhead_cost"`
	LaborCost            decimal.Decimal `json:"labor_cost"`
	TotalActualCost      decimal.Decimal `json:"total_actual_cost"`
}

// ── Production Order ──────────────────────────────────────────────

type ProductionOrderStatus string

const (
	OrderStatusDraft      ProductionOrderStatus = "draft"
	OrderStatusApproved   ProductionOrderStatus = "approved"
	OrderStatusReleased   ProductionOrderStatus = "released"
	OrderStatusOnHold     ProductionOrderStatus = "on_hold"
	OrderStatusClosed     ProductionOrderStatus = "closed"
	OrderStatusInProgress ProductionOrderStatus = "in_progress"
	OrderStatusCompleted  ProductionOrderStatus = "completed"
	OrderStatusCancelled  ProductionOrderStatus = "cancelled"
)

// ── روش‌های بهای تمام‌شده ──────────────────────────────────────────

type CostAllocMethod string

const (
	// AllocByQuantity — تخصیص بر اساس نسبت تعداد تولیدشده به برنامه‌ریزی‌شده
	AllocByQuantity CostAllocMethod = "by_quantity"
	// AllocByActualMaterials — تخصیص بر اساس مواد واقعی مصرف‌شده + سربار + دستمزد
	AllocByActualMaterials CostAllocMethod = "by_actual_materials"
)

type ScrapCostMethod string

const (
	// ScrapAbsorb — هزینه‌ی ضایعات روی محصول سالم سرشکن می‌شود
	ScrapAbsorb ScrapCostMethod = "absorb"
	// ScrapSeparate — هزینه‌ی ضایعات به حساب ضایعات منتقل می‌شود
	ScrapSeparate ScrapCostMethod = "separate"
)

type ProdCostType string

const (
	CostTypeOverhead ProdCostType = "overhead"
	CostTypeLabor    ProdCostType = "labor"
)

// ProductionOrderCost — ردیف هزینه‌ی اضافی (سربار یا دستمزد) روی سفارش
type ProductionOrderCost struct {
	ReceiptID        *uuid.UUID
	CostDate         time.Time
	CalculationBasis string
	BasisQuantity    decimal.Decimal
	UnitRate         decimal.Decimal
	WorkLabel        string

	OperationID         *uuid.UUID
	SourceJournalLineID *uuid.UUID
	RequestKey          string
	ID                  uuid.UUID
	TenantID            uuid.UUID
	ProductionOrderID   uuid.UUID
	CostType            ProdCostType
	Description         string
	Amount              decimal.Decimal
	SourceAccountID     *uuid.UUID
	CreatedAt           time.Time
}

// ManufacturingSettings — نرخ‌های پیش‌فرض و حساب‌های تولید
type ManufacturingSettings struct {
	TenantID               uuid.UUID
	DefaultOverheadPercent decimal.Decimal // درصدی از هزینه‌ی مواد
	DefaultLaborPerUnit    decimal.Decimal // مبلغ ثابت به ازای هر واحد
	OverheadAccountID      *uuid.UUID
	LaborAccountID         *uuid.UUID
	AutoApplyDefaults      bool
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

type ProductionOrder struct {
	RoutingID       *uuid.UUID
	RoutingSnapshot *Routing
	BOMSnapshot     *BillOfMaterials
	SnapshotOrigin  string
	CostStatus      string
	ID              uuid.UUID
	TenantID        uuid.UUID
	FiscalYearID    *uuid.UUID
	OrderNo         string
	ProductID       uuid.UUID
	BOMID           uuid.UUID
	// ردیابی MTO: از کدام فاکتور/ردیف فروش آمده
	SalesDocumentID        *uuid.UUID
	SalesLineID            *uuid.UUID
	PlannedQuantity        decimal.Decimal
	ProducedQuantity       decimal.Decimal
	WastedQuantity         decimal.Decimal
	SourceWarehouseID      *uuid.UUID
	DestinationWarehouseID *uuid.UUID
	CostCenterID           *uuid.UUID
	Status                 ProductionOrderStatus
	PlannedStartDate       *time.Time
	PlannedEndDate         *time.Time
	ActualStartDate        *time.Time
	ActualEndDate          *time.Time
	TotalMaterialCost      decimal.Decimal
	OverheadCost           decimal.Decimal
	LaborCost              decimal.Decimal
	TotalCost              decimal.Decimal
	CostAllocMethod        CostAllocMethod
	ScrapMethod            ScrapCostMethod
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
	OperationID       *uuid.UUID
	ID                uuid.UUID
	TenantID          uuid.UUID
	ProductionOrderID uuid.UUID
	IssueNo           string
	IssueDate         time.Time
	WarehouseID       *uuid.UUID
	Status            MaterialIssueStatus
	TotalCost         decimal.Decimal
	JournalEntryID    *uuid.UUID
	// IsLegacy — ثبت‌شده پیش از قواعد مالکیت بها (بهای دستی، بدون سند انبار)
	IsLegacy bool
	// InventoryTransactionID — سند انبار متناظر (بهای واقعی را Inventory تعیین کرده)
	InventoryTransactionID *uuid.UUID
	Notes                  string
	PostedAt               *time.Time
	CreatedAt              time.Time
	UpdatedAt              time.Time

	// برای نمایش
	OrderNo       string
	WarehouseName string
	Items         []*MaterialIssueItem
}

type MaterialIssueItem struct {
	VariantID *uuid.UUID
	BatchID   *uuid.UUID
	Serials   []string
	ID        uuid.UUID
	TenantID  uuid.UUID
	IssueID   uuid.UUID
	ProductID uuid.UUID
	Quantity  decimal.Decimal
	Unit      string
	UnitID    *uuid.UUID // واحد کالا (خالی = واحد اصلی)؛ انبار به واحد اصلی تبدیل می‌کند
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
	DefectiveQuantity               decimal.Decimal
	DefectiveWarehouseID            *uuid.UUID
	DefectiveInventoryTransactionID *uuid.UUID
	DefectiveInventoryValue         decimal.Decimal
	DefectiveBatchNumber            string
	DefectiveSerials                []string
	DefectiveProductionDate         *time.Time
	DefectiveExpirationDate         *time.Time
	ActualMinutes                   *decimal.Decimal
	PricingMode                     string
	ScrapValuationMethod            string
	ScrapVariantID                  *uuid.UUID
	ScrapWarehouseID                *uuid.UUID
	ScrapRecoveryValue              decimal.Decimal
	ScrapInventoryTransactionID     *uuid.UUID
	OrderOutputID                   *uuid.UUID
	AllocationSnapshot              json.RawMessage
	OutputKind                      string
	DefectType                      string
	DefectReason                    string
	DefectRecoveryValue             *decimal.Decimal
	DefectLoss                      decimal.Decimal

	VariantID            *uuid.UUID
	BatchNumber          string
	Serials              []string
	ProductionDate       *time.Time
	ExpirationDate       *time.Time
	OverproductionReason string
	ID                   uuid.UUID
	TenantID             uuid.UUID
	ProductionOrderID    uuid.UUID
	ReceiptNo            string
	ReceiptDate          time.Time
	WarehouseID          *uuid.UUID
	Quantity             decimal.Decimal
	WastedQuantity       decimal.Decimal
	UnitCost             decimal.Decimal
	TotalCost            decimal.Decimal
	Status               ProductionReceiptStatus
	JournalEntryID       *uuid.UUID
	// IsLegacy — ثبت‌شده پیش از قواعد مالکیت بها (بهای دستی، بدون سند انبار)
	IsLegacy bool
	// InventoryTransactionID — سند انبار متناظر (بهای واقعی را Inventory تعیین کرده)
	InventoryTransactionID *uuid.UUID
	Notes                  string
	PostedAt               *time.Time
	CreatedAt              time.Time
	UpdatedAt              time.Time

	// برای نمایش
	OrderNo       string
	WarehouseName string
	ProductCode   string
	ProductName   string
}

// ── Input types ───────────────────────────────────────────────────

type CreateBOMInput struct {
	MinutesPerUnit  decimal.Decimal
	Purpose         string
	OutputVariantID *uuid.UUID `json:"output_variant_id"`
	ProductID       uuid.UUID
	Code            string
	Name            string
	Description     string
	Version         string
	OutputQuantity  decimal.Decimal
	OutputUnit      string
	IsDefault       bool
	IsActive        bool
	Notes           string
	Items           []CreateBOMItemInput
}

type CreateBOMItemInput struct {
	ComponentVariantID *uuid.UUID `json:"component_variant_id"`
	ComponentProductID uuid.UUID
	Quantity           decimal.Decimal
	Unit               string
	UnitID             *uuid.UUID
	WastagePercent     decimal.Decimal
	SortOrder          int
	Notes              string
}

type UpdateBOMInput struct {
	MinutesPerUnit  decimal.Decimal
	Purpose         string
	OutputVariantID *uuid.UUID `json:"output_variant_id"`
	Name            string
	Description     string
	Version         string
	OutputQuantity  decimal.Decimal
	OutputUnit      string
	IsDefault       bool
	IsActive        bool
	Notes           string
	Items           []CreateBOMItemInput
}

type CreateProductionOrderInput struct {
	OrderNo                string
	ProductID              uuid.UUID
	BOMID                  uuid.UUID
	PlannedQuantity        decimal.Decimal
	SourceWarehouseID      *uuid.UUID
	DestinationWarehouseID *uuid.UUID
	CostCenterID           *uuid.UUID // مرکز هزینه‌ی تولیدی (تفصیلی جذب دستمزد/سربار)
	PlannedStartDate       *time.Time
	PlannedEndDate         *time.Time
	FiscalYearID           *uuid.UUID
	CostAllocMethod        CostAllocMethod
	ScrapMethod            ScrapCostMethod
	Notes                  string
	SalesDocumentID        *uuid.UUID
	SalesLineID            *uuid.UUID
}

type UpdateProductionOrderInput struct {
	PlannedQuantity        decimal.Decimal
	SourceWarehouseID      *uuid.UUID
	DestinationWarehouseID *uuid.UUID
	CostCenterID           *uuid.UUID
	PlannedStartDate       *time.Time
	PlannedEndDate         *time.Time
	CostAllocMethod        CostAllocMethod
	ScrapMethod            ScrapCostMethod
	Notes                  string
}

// AddProductionCostInput — افزودن ردیف هزینه‌ی سربار/دستمزد به سفارش
type AddProductionCostInput struct {
	ReceiptID        *uuid.UUID
	CostDate         *time.Time
	CalculationBasis string
	BasisQuantity    decimal.Decimal
	UnitRate         decimal.Decimal
	WorkLabel        string

	OperationID         *uuid.UUID
	SourceJournalLineID *uuid.UUID
	RequestKey          string
	ProductionOrderID   uuid.UUID
	CostType            ProdCostType
	Description         string
	Amount              decimal.Decimal
	SourceAccountID     *uuid.UUID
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

// ─── تحلیل کفایت مواد (Material Availability) ──────────────────────

// MaterialAvailabilityRow — وضعیت یک ماده‌ی خام در برابر موجودی انبار
type MaterialAvailabilityRow struct {
	ProductID   uuid.UUID       `json:"product_id"`
	ProductCode string          `json:"product_code"`
	ProductName string          `json:"product_name"`
	Unit        string          `json:"unit"`
	Required    decimal.Decimal `json:"required"`   // مقدار موردنیاز برای کل سفارش
	Available   decimal.Decimal `json:"available"`  // موجودی فعلی انبار
	Shortage    decimal.Decimal `json:"shortage"`   // کمبود (اگر موجودی < نیاز)
	Sufficient  bool            `json:"sufficient"` // آیا موجودی کافی است؟
}

// MaterialAvailability — نتیجه‌ی کامل تحلیل کفایت مواد برای یک BOM + مقدار
type MaterialAvailability struct {
	BOMID          uuid.UUID                  `json:"bom_id"`
	ProductID      uuid.UUID                  `json:"product_id"`
	ProductName    string                     `json:"product_name"`
	TargetQuantity decimal.Decimal            `json:"target_quantity"` // مقدار درخواستی برای تولید
	CanProduce     decimal.Decimal            `json:"can_produce"`     // حداکثر مقداری که با موجودی فعلی قابل تولید است
	AllSufficient  bool                       `json:"all_sufficient"`  // آیا همه‌ی مواد کافی است؟
	Rows           []*MaterialAvailabilityRow `json:"rows"`
	WarehouseID    *uuid.UUID                 `json:"warehouse_id"` // انبار مبدأ (در صورت تعیین)
}

// ─── داشبورد تولید ─────────────────────────────────────────────────

// ProductionDashboard — نمای کلی وضعیت تولید
type ProductionDashboard struct {
	ApprovedOrders int64 `json:"approved_orders"`
	ReleasedOrders int64 `json:"released_orders"`
	OnHoldOrders   int64 `json:"on_hold_orders"`
	ClosedOrders   int64 `json:"closed_orders"`
	// شمارش سفارش به تفکیک وضعیت
	DraftOrders      int64 `json:"draft_orders"`
	InProgressOrders int64 `json:"in_progress_orders"`
	CompletedOrders  int64 `json:"completed_orders"`
	CancelledOrders  int64 `json:"cancelled_orders"`
	TotalOrders      int64 `json:"total_orders"`

	// این ماه
	CompletedThisMonth int64           `json:"completed_this_month"`
	ProducedThisMonth  decimal.Decimal `json:"produced_this_month"`
	WastedThisMonth    decimal.Decimal `json:"wasted_this_month"`
	CostThisMonth      decimal.Decimal `json:"cost_this_month"`

	// کلی
	TotalBOMs     int64           `json:"total_boms"`
	TotalProduced decimal.Decimal `json:"total_produced"`
	TotalCost     decimal.Decimal `json:"total_cost"`

	// سفارش‌های در حال انجام (برای نمایش سریع)
	ActiveOrders []*DashboardOrderRow `json:"active_orders"`
}

// DashboardOrderRow — یک سفارش در حال انجام برای نمایش در داشبورد
type DashboardOrderRow struct {
	ID               uuid.UUID       `json:"id"`
	OrderNo          string          `json:"order_no"`
	ProductName      string          `json:"product_name"`
	PlannedQuantity  decimal.Decimal `json:"planned_quantity"`
	ProducedQuantity decimal.Decimal `json:"produced_quantity"`
	Status           string          `json:"status"`
	PlannedEndDate   *time.Time      `json:"planned_end_date"`
}
