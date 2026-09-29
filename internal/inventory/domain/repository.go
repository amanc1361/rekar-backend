package domain

import (
	"context"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── CategoryRepository ───────────────────────────────────────────

type CategoryRepository interface {
	Create(ctx context.Context, in *CreateCategoryInput) (*ProductCategory, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, code, name, description string) (*ProductCategory, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*ProductCategory, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]*ProductCategory, error)
	HasChildren(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	HasProducts(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
}

// ── ProductRepository ────────────────────────────────────────────

type ProductRepository interface {
	// IDsInCategoryTree — کالاهای یک دسته و همه‌ی زیرشاخه‌هایش
	IDsInCategoryTree(ctx context.Context, tenantID, categoryID uuid.UUID) ([]uuid.UUID, error)
	Create(ctx context.Context, in *CreateProductInput) (*Product, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in *UpdateProductInput) (*Product, error)
	UpdateImageURL(ctx context.Context, tenantID, id uuid.UUID, imageURL string) error // Phase 4.2
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Product, error)
	GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*Product, error)
	// NextCode — کد بعدی: prefix + شماره‌ی ترتیبی (prefix خالی = بزرگ‌ترین کد عددی + ۱)
	NextCode(ctx context.Context, tenantID uuid.UUID, prefix string) (string, error)
	List(ctx context.Context, tenantID uuid.UUID, opts ListProductOptions) ([]*Product, int64, error)
	Search(ctx context.Context, tenantID uuid.UUID, query string, limit int) ([]*Product, error)
	HasMovements(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	UpdatePricing(ctx context.Context, tenantID, id uuid.UUID, mode PricingMode, basePrice decimal.Decimal, unitLabel string) error
	// واریانت
	ListVariants(ctx context.Context, tenantID, parentID uuid.UUID) ([]*Product, error)
	CreateVariant(ctx context.Context, parent *Product, spec VariantSpec) (*Product, error)
	SetHasVariants(ctx context.Context, tenantID, id uuid.UUID, has bool) error
	UpdateVariant(ctx context.Context, tenantID, id uuid.UUID, barcode string, isActive bool) error
	UpdateProductionMode(ctx context.Context, tenantID, id uuid.UUID, mode ProductionMode, src MTOQuantitySource) error
}

// ProductOptionRepository — گزینه‌های محصول پارامتری
type ProductOptionRepository interface {
	ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*ProductOption, error)
	ReplaceForProduct(ctx context.Context, tenantID, productID uuid.UUID, options []ProductOptionInput) error
}

// ProductUnitRepository — مدیریت واحدهای فرعی کالا
type ProductUnitRepository interface {
	ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*ProductUnit, error)
	// ReplaceForProduct — همه‌ی واحدهای فرعی یک کالا را با لیست جدید جایگزین می‌کند (در یک تراکنش)
	ReplaceForProduct(ctx context.Context, tenantID, productID uuid.UUID, units []ProductUnitInput) error
	// GetConversion — ضریب تبدیل یک واحد فرعی را برمی‌گرداند (برای اعتبارسنجی سمت سرور)
	GetConversion(ctx context.Context, tenantID, productID uuid.UUID, unitName string) (decimal.Decimal, bool, error)
}

type ListProductOptions struct {
	CategoryID  *uuid.UUID
	ActiveOnly  bool
	ProductType *ProductType
	Search      string
	Limit       int
	Offset      int
	// واریانت: پیش‌فرض فرزندها در لیست اصلی نیستند (فقط مادرها و محصولات ساده)
	IncludeVariants bool
	ParentID        *uuid.UUID // فقط فرزندهای این مادر
}

// ── WarehouseRepository ──────────────────────────────────────────

type WarehouseRepository interface {
	Create(ctx context.Context, in *CreateWarehouseInput) (*Warehouse, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in *UpdateWarehouseInput) (*Warehouse, error)
	// NextCode — کد پیشنهادی انبار تازه: بزرگ‌ترین کد عددی + ۱
	NextCode(ctx context.Context, tenantID uuid.UUID) (string, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Warehouse, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]*Warehouse, error)
	SetDefault(ctx context.Context, tenantID, id uuid.UUID) error
	HasMovements(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
}

// ── StockRepository ──────────────────────────────────────────────

type StockRepository interface {
	GetItem(ctx context.Context, tenantID, productID, warehouseID uuid.UUID) (*StockItem, error)
	ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*StockItem, error)
	ListByWarehouse(ctx context.Context, tenantID, warehouseID uuid.UUID) ([]*StockItem, error)
	ListAll(ctx context.Context, tenantID uuid.UUID, warehouseID *uuid.UUID) ([]*StockBalanceRow, error)
	// UpsertStock — به‌روزرسانی cached state؛ معمولاً از داخل use case‌ها صدا زده می‌شود
	UpsertStock(ctx context.Context, tenantID, productID, warehouseID uuid.UUID, qty, avgCost decimal.Decimal) error
}

// StockBalanceRow — موجودی با اطلاعات کالا و انبار برای گزارش‌ها
type StockBalanceRow struct {
	ProductID     uuid.UUID
	ProductCode   string
	ProductName   string
	BaseUnit      string
	WarehouseID   uuid.UUID
	WarehouseName string
	Quantity      decimal.Decimal
	AvgCost       decimal.Decimal
	TotalValue    decimal.Decimal
	ReorderPoint  *decimal.Decimal
}

// GoodsMovementRow — یک سطر گزارش گردش کالا (خلاصه‌ی حرکات یک کالا در یک بازه)
// شامل موجودی اول دوره، مجموع ورودی/خروجی، و موجودی پایان دوره (تعدادی و ریالی).
type GoodsMovementRow struct {
	ProductID    uuid.UUID
	ProductCode  string
	ProductName  string
	BaseUnit     string
	OpeningQty   decimal.Decimal // موجودی ابتدای دوره (قبل از from)
	OpeningValue decimal.Decimal
	InQty        decimal.Decimal // مجموع ورودی در بازه
	InValue      decimal.Decimal
	OutQty       decimal.Decimal // مجموع خروجی در بازه
	OutValue     decimal.Decimal
	ClosingQty   decimal.Decimal // موجودی پایان دوره
	ClosingValue decimal.Decimal
}

// GoodsMovementFilter — فیلترهای گزارش گردش کالا
type GoodsMovementFilter struct {
	From *time.Time
	To   *time.Time
	// WarehouseIDs — خالی = همه‌ی انبارها
	WarehouseIDs []uuid.UUID
	ProductIDs   []uuid.UUID // اگر خالی باشد، همه‌ی کالاها
}

// ── DocumentRepository ───────────────────────────────────────────

type DocumentRepository interface {
	Create(ctx context.Context, doc *InventoryDocument) (*InventoryDocument, error)
	Update(ctx context.Context, doc *InventoryDocument) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*InventoryDocument, error)
	List(ctx context.Context, tenantID uuid.UUID, opts ListDocumentOptions) ([]*InventoryDocument, error)

	// NextDocumentNumber — استفاده با SELECT FOR UPDATE برای atomic numbering
	NextDocumentNumber(ctx context.Context, tenantID, fiscalYearID uuid.UUID, docType InvDocType) (int, error)

	// Confirm — تغییر status به confirmed
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status InvDocStatus, byUser uuid.UUID) error
	SetJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error
	SetReversalJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error
}

type ListDocumentOptions struct {
	FiscalYearID *uuid.UUID
	DocumentType *InvDocType
	Status       *InvDocStatus
	WarehouseID  *uuid.UUID
	FromDate     *time.Time
	ToDate       *time.Time
	Limit        int
	Offset       int
}

// ── MovementRepository ──────────────────────────────────────────

type MovementRepository interface {
	Create(ctx context.Context, m *StockMovement) error
	// KardexMulti — حرکات چند کالا در چند انبار (کارت حسابداری)، به ترتیب
	// کالا و تاریخ؛ حداکثر limit ردیف (بیشتر ← خطای «بازه را کوچک‌تر کنید»)
	KardexMulti(ctx context.Context, tenantID uuid.UUID, productIDs, warehouseIDs []uuid.UUID, from, to *time.Time, limit int) ([]*StockMovement, error)
	UpdateBalance(ctx context.Context, movementID uuid.UUID, qty, value, avgCost decimal.Decimal) error
	ListByDocument(ctx context.Context, documentID uuid.UUID) ([]*StockMovement, error)
	// Kardex — همه حرکت‌های یک کالا در یک انبار به ترتیب تاریخ
	Kardex(ctx context.Context, tenantID, productID uuid.UUID, warehouseID *uuid.UUID, from, to *time.Time) ([]*StockMovement, error)
	// DeleteByDocument — حذف همه movement‌های یک سند (برای undo confirm یا حذف سند)
	DeleteByDocument(ctx context.Context, documentID uuid.UUID) error
	// LastPurchasePrice — آخرین قیمت واحد ورودی (in/opening) برای یک کالا.
	// اگر هیچ ورودی نباشد، (decimal.Zero, false, nil) برمی‌گرداند.
	LastPurchasePrice(ctx context.Context, tenantID, productID uuid.UUID) (decimal.Decimal, *time.Time, bool, error)
	// GoodsMovementReport — گزارش گردش کالا: خلاصه‌ی حرکات کالاها در یک بازه.
	GoodsMovementReport(ctx context.Context, tenantID uuid.UUID, filter GoodsMovementFilter) ([]*GoodsMovementRow, error)
}

// DocumentLineRepository — مدیریت سطرهای سند انبار
type DocumentLineRepository interface {
	Create(ctx context.Context, line *DocumentLine) error
	UpdateCost(ctx context.Context, lineID uuid.UUID, unitCost, totalCost decimal.Decimal) error
	ListByDocument(ctx context.Context, documentID uuid.UUID) ([]*DocumentLine, error)
	DeleteByDocument(ctx context.Context, documentID uuid.UUID) error
}

// ── SettingsRepository ─────────────────────────────────────────────

type SettingsRepository interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*InventorySettings, error)
	Upsert(ctx context.Context, tenantID uuid.UUID, in *UpdateInventorySettingsInput) (*InventorySettings, error)
}

// ── BatchRepository — مدیریت بچ/سری ساخت ──────────────────────────

type BatchRepository interface {
	Create(ctx context.Context, in *CreateBatchInput) (*Batch, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Batch, error)
	// FindOrCreate — اگر بچ با این شماره در این انبار باشد برمی‌گرداند، وگرنه می‌سازد
	FindOrCreate(ctx context.Context, in *CreateBatchInput) (*Batch, error)
	ListByProduct(ctx context.Context, tenantID, productID uuid.UUID, warehouseID *uuid.UUID) ([]*Batch, error)
	// AdjustQuantity — مقدار بچ را تغییر می‌دهد (delta مثبت=ورود، منفی=خروج)
	AdjustQuantity(ctx context.Context, tenantID, batchID uuid.UUID, delta decimal.Decimal) error
	// ListExpiring — بچ‌های در حال انقضا تا تعداد روز مشخص
	ListExpiring(ctx context.Context, tenantID uuid.UUID, withinDays int) ([]*Batch, error)
}

// ── SerialRepository — مدیریت شماره سریال ─────────────────────────

type SerialRepository interface {
	Create(ctx context.Context, in *CreateSerialInput) (*Serial, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Serial, error)
	GetByNumber(ctx context.Context, tenantID, productID uuid.UUID, serialNumber string) (*Serial, error)
	List(ctx context.Context, tenantID, productID uuid.UUID, status *SerialStatus) ([]*Serial, error)
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status SerialStatus, warehouseID *uuid.UUID) error
}

// ProductStockRow — یک ردیف لیست کالاها: کالا × انبار
type ProductStockRow struct {
	ProductID   uuid.UUID
	Code        string
	Name        string
	Unit        string
	Category    string // مسیر کامل: «لبنیات / پنیر»
	Stock       decimal.Decimal
	SalePrice   decimal.Decimal
	Barcode     string
	WarehouseID *uuid.UUID // nil = کالا در هیچ انباری موجودی ندارد
	Warehouse   string
	Location    string
	IsActive    bool
}

// ProductListRepository — لیست کالاها با صفحه‌بندی و فیلتر سمت سرور
type ProductListRepository interface {
	// StockList — warehouseIDs خالی = همه‌ی انبارها
	StockList(ctx context.Context, tenantID uuid.UUID, warehouseIDs []uuid.UUID, q *listquery.Query) ([]*ProductStockRow, int64, error)
	// DistinctUnits — واحدهای استفاده‌شده در کالاهای شرکت
	DistinctUnits(ctx context.Context, tenantID uuid.UUID) ([]string, error)
}

// ProductLocationRepository — موقعیت کالا در انبار
type ProductLocationRepository interface {
	// Set — location خالی = حذف موقعیت
	Set(ctx context.Context, tenantID, warehouseID, productID uuid.UUID, location string, by uuid.UUID) error
	Get(ctx context.Context, tenantID, warehouseID, productID uuid.UUID) (string, error)
}
