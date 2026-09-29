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
	Code        string // کد گروه — پیشوند کدگذاری خودکار کالاها (اختیاری)
	Name        string
	Description string
	Path        string // 'electronics/computers/laptops'
	Level       int    // 0-based depth
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ── Product ──────────────────────────────────────────────────────

type ProductType string

// ProductType — نوع کالا. نُه نوع موجودی انبار، و «خدمات» که به انبار ربطی
// ندارد (موجودی ندارد و در لیست و گزارش‌های انبار نمی‌آید).
const (
	ProductTypeGoods          ProductType = "goods"          // کالای آماده‌ی فروش
	ProductTypeFinishedGoods  ProductType = "finished_goods" // کالای ساخته‌شده
	ProductTypeSemiFinished   ProductType = "semi_finished"  // کالای نیمه‌ساخته
	ProductTypeRawMaterial    ProductType = "raw_material"   // مواد اولیه‌ی مستقیم
	ProductTypeSupplies       ProductType = "supplies"       // مواد کمکی و بسته‌بندی
	ProductTypeSpareParts     ProductType = "spare_parts"    // قطعات و لوازم یدکی
	ProductTypeConsignedOut   ProductType = "consigned_out"  // مواد و کالای امانی نزد دیگران
	ProductTypeConsignedIn    ProductType = "consigned_in"   // کالای امانی دیگران
	ProductTypeOtherInventory ProductType = "other_inventory" // سایر موجودی‌ها
	ProductTypeService        ProductType = "service"        // خدمات — بیرون از انبار
)

// IsInventory — نوع موجودی انبار (همه جز خدمات)
func (t ProductType) IsInventory() bool { return t != ProductTypeService && t != "" }

// ValidProductType — یکی از ده نوع تعریف‌شده
func ValidProductType(t ProductType) bool {
	switch t {
	case ProductTypeGoods, ProductTypeFinishedGoods, ProductTypeSemiFinished, ProductTypeRawMaterial,
		ProductTypeSupplies, ProductTypeSpareParts, ProductTypeConsignedOut, ProductTypeConsignedIn,
		ProductTypeOtherInventory, ProductTypeService:
		return true
	}
	return false
}


type Product struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	CategoryID         *uuid.UUID
	Code               string
	Name               string
	Description        string
	ProductType        ProductType
	BaseUnit           string
	TrackStock         bool
	TrackingMode       TrackingMode
	MaxStockLevel      *decimal.Decimal
	ReorderPoint       *decimal.Decimal
	Barcode            string
	ImageURL           string
	TaxRate            decimal.Decimal
	InventoryAccountID *uuid.UUID
	COGSAccountID      *uuid.UUID
	RevenueAccountID   *uuid.UUID
	IsActive           bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Units              []*ProductUnit // واحدهای فرعی (اختیاری — هنگام GetByID پر می‌شود)
	// محصول پارامتری (migration 070)
	PricingMode      PricingMode
	BasePrice        decimal.Decimal
	PricingUnitLabel string
	Options          []*ProductOption // گزینه‌ها (هنگام GetByID پر می‌شود)
	// واریانت (migration 071): واریانت = محصول فرزند با همان مدل موجودی
	ParentProductID *uuid.UUID
	HasVariants     bool
	VariantAttrs    map[string]string // {"رنگ":"قرمز","سایز":"L"}
	VariantLabel    string            // «قرمز / L»
	Variants        []*Product        // فرزندها (فقط وقتی HasVariants و GetByID)
	// ساخت بر اساس سفارش (migration 074)
	ProductionMode    ProductionMode
	MTOQuantitySource MTOQuantitySource
	// جمع موجودی همه‌ی انبارها (کالای واریانت‌دار: جمع فرزندها) — فقط در فهرست پر می‌شود
	StockQty *decimal.Decimal
}

// ProductionMode — رفتار کالا هنگام فروش
type ProductionMode string

const (
	ProductionNone    ProductionMode = "none"     // کالای معمولی — از موجودی
	ProductionOnOrder ProductionMode = "on_order" // با تأیید فاکتور، سفارش تولید خودکار
	ProductionManual  ProductionMode = "manual"   // تولیدی، ولی سفارش دستی
)

// MTOQuantitySource — مقدار سفارش تولید از کجا می‌آید
type MTOQuantitySource string

const (
	MTOFromQuantity  MTOQuantitySource = "quantity"   // تعداد ردیف فاکتور
	MTOFromBaseUnits MTOQuantitySource = "base_units" // مبنای پارامتری (مساحت/طول) — بنر
)

// VariantSpec — یک ترکیب برای تولید واریانت
type VariantSpec struct {
	Attrs      map[string]string
	CodeSuffix string // مثلاً "RD-L"؛ خالی = خودکار
	Barcode    string
	IsActive   bool
}

// ── Product Unit (واحد فرعی) ─────────────────────────────────────

// ProductUnit — یک واحد فرعی برای کالا، با ضریب تبدیل به واحد پایه.
// مثال: واحد پایه «عدد»، واحد فرعی «کارتن» با ConversionToBase=12.
type ProductUnit struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	ProductID        uuid.UUID
	UnitName         string
	ConversionToBase decimal.Decimal
	Barcode          string
	IsActive         bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type ProductUnitInput struct {
	UnitName         string
	ConversionToBase decimal.Decimal
	Barcode          string
}

// ── Warehouse ────────────────────────────────────────────────────

type Warehouse struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Code        string
	Name        string
	Description string
	Address     string
	IsDefault   bool
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	KeeperName  string // انباردار — متن آزاد؛ لزوماً کاربر سیستم نیست
	Phone       string
}

// ── Stock Item ───────────────────────────────────────────────────

// StockItem — موجودی یک کالا در یک انبار (cached state)
type StockItem struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	ProductID   uuid.UUID
	WarehouseID uuid.UUID
	Quantity    decimal.Decimal
	AvgCost     decimal.Decimal
	TotalValue  decimal.Decimal
	UpdatedAt   time.Time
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
	MoveIn            StockMovementType = "in"
	MoveOut           StockMovementType = "out"
	MoveTransferIn    StockMovementType = "transfer_in"
	MoveTransferOut   StockMovementType = "transfer_out"
	MoveAdjustmentIn  StockMovementType = "adjustment_in"
	MoveAdjustmentOut StockMovementType = "adjustment_out"
	MoveOpening       StockMovementType = "opening"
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

	StockMovIn            = MoveIn
	StockMovOut           = MoveOut
	StockMovTransferIn    = MoveTransferIn
	StockMovTransferOut   = MoveTransferOut
	StockMovAdjustmentIn  = MoveAdjustmentIn
	StockMovAdjustmentOut = MoveAdjustmentOut
	StockMovOpening       = MoveOpening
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


// ── Tracking mode ────────────────────────────────────────────────

type TrackingMode string

const (
	TrackingNone   TrackingMode = "none"
	TrackingBatch  TrackingMode = "batch"
	TrackingSerial TrackingMode = "serial"
)

// ── Batch (بچ/سری ساخت با تاریخ انقضا) ────────────────────────────

type Batch struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	ProductID       uuid.UUID
	WarehouseID     uuid.UUID
	BatchNumber     string
	ManufactureDate *time.Time
	ExpiryDate      *time.Time
	Quantity        decimal.Decimal
	UnitCost        decimal.Decimal
	IsActive        bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type CreateBatchInput struct {
	TenantID        uuid.UUID
	ProductID       uuid.UUID
	WarehouseID     uuid.UUID
	BatchNumber     string
	ManufactureDate *time.Time
	ExpiryDate      *time.Time
	Quantity        decimal.Decimal
	UnitCost        decimal.Decimal
}

// ── Serial (شماره سریال یکتا) ─────────────────────────────────────

type SerialStatus string

const (
	SerialInStock   SerialStatus = "in_stock"
	SerialSold      SerialStatus = "sold"
	SerialReturned  SerialStatus = "returned"
	SerialDefective SerialStatus = "defective"
	SerialReserved  SerialStatus = "reserved"
)

type Serial struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	ProductID    uuid.UUID
	WarehouseID  *uuid.UUID
	SerialNumber string
	Status       SerialStatus
	BatchID      *uuid.UUID
	UnitCost     decimal.Decimal
	ReceivedAt   time.Time
	SoldAt       *time.Time
	Note         string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type CreateSerialInput struct {
	TenantID     uuid.UUID
	ProductID    uuid.UUID
	WarehouseID  *uuid.UUID
	SerialNumber string
	BatchID      *uuid.UUID
	UnitCost     decimal.Decimal
	Note         string
}

// ── Input types ──────────────────────────────────────────────────

type CreateCategoryInput struct {
	TenantID    uuid.UUID
	ParentID    *uuid.UUID
	Code        string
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
	TrackStock         bool
	TrackingMode       TrackingMode
	MaxStockLevel      *decimal.Decimal
	ReorderPoint       *decimal.Decimal
	Barcode            string
	TaxRate            decimal.Decimal
	InventoryAccountID *uuid.UUID
	COGSAccountID      *uuid.UUID
	RevenueAccountID   *uuid.UUID
}

type UpdateProductInput struct {
	CategoryID         *uuid.UUID
	Code               string // خالی = بدون تغییر
	Name               string
	Description        string
	BaseUnit           string
	TrackingMode       TrackingMode
	MaxStockLevel      *decimal.Decimal
	ReorderPoint       *decimal.Decimal
	Barcode            string
	TaxRate            decimal.Decimal
	InventoryAccountID *uuid.UUID
	COGSAccountID      *uuid.UUID
	RevenueAccountID   *uuid.UUID
	IsActive           bool
}

type CreateWarehouseInput struct {
	TenantID    uuid.UUID
	Code        string // خالی = کد خودکار
	Name        string
	Description string
	Address     string
	KeeperName  string
	Phone       string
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
	AllowNegativeStock  bool // اگر true، خروج بیش از موجودی مجاز است (موجودی منفی)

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
	AllowNegativeStock              bool
}

// String — implements Stringer for InvDocType
func (t InvDocType) String() string { return string(t) }

// ── Stock Count (انبارگردانی) ─────────────────────────────────────

type StockCountStatus string

const (
	CountDraft     StockCountStatus = "draft"
	CountCounting  StockCountStatus = "counting"
	CountCompleted StockCountStatus = "completed"
	CountCancelled StockCountStatus = "cancelled"
)

type StockCount struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	WarehouseID        uuid.UUID
	CountNumber        string
	CountDate          time.Time
	Status             StockCountStatus
	Description        string
	AdjustmentInDocID  *uuid.UUID
	AdjustmentOutDocID *uuid.UUID
	CreatedBy          *uuid.UUID
	CompletedAt        *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	Lines              []*StockCountLine // اختیاری — هنگام GetByID پر می‌شود
}

type StockCountLine struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	CountID          uuid.UUID
	ProductID        uuid.UUID
	ProductName      string // join — فقط برای خروجی
	ProductCode      string // join — فقط برای خروجی
	SystemQuantity   decimal.Decimal
	CountedQuantity  *decimal.Decimal
	UnitCost         decimal.Decimal
	Note             string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Variance — اختلاف موجودی شمارش‌شده با سیستم (مثبت = اضافی، منفی = کسری)
func (l *StockCountLine) Variance() decimal.Decimal {
	if l.CountedQuantity == nil {
		return decimal.Zero
	}
	return l.CountedQuantity.Sub(l.SystemQuantity)
}

type CreateStockCountInput struct {
	TenantID    uuid.UUID
	WarehouseID uuid.UUID
	Description string
	CreatedBy   *uuid.UUID
}

type CountLineInput struct {
	ProductID       uuid.UUID
	CountedQuantity decimal.Decimal
	Note            string
}

// UpdateWarehouseInput — ویرایش انبار؛ کد هم قابل تغییر است
type UpdateWarehouseInput struct {
	Code        string
	Name        string
	Description string
	Address     string
	KeeperName  string
	Phone       string
	IsActive    bool
}
