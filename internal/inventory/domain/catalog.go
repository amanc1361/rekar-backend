package domain

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

// ═══════════════════════════════════════════════════════════════════════
// کاتالوگ کالا
//
//	Product         هویت کالا
//	ProductVariant  واحد واقعی قابل خرید، فروش و نگهداری. همه‌ی عملیات
//	                انبار (و در آینده فروش و خرید) با VariantID کار می‌کنند.
//	                کالای ساده دقیقاً یک گونه‌ی پیش‌فرض دارد؛ کالای متغیر چند
//	                گونه بر اساس ترکیب مقادیر ویژگی‌ها.
//
// قیمت فروش (PriceList + VariantPrice) از بهای تمام‌شده‌ی انبار جداست.
// حساب‌های حسابداری روی کالا نیستند: قالب‌های موتور ثبت تعیین می‌کنند.
// ═══════════════════════════════════════════════════════════════════════

type StructureType string

const (
	StructureSimple   StructureType = "simple"
	StructureVariable StructureType = "variable"
)

func (s StructureType) Valid() bool { return s == StructureSimple || s == StructureVariable }

type TrackingType string

const (
	TrackingNone   TrackingType = "none"
	TrackingBatch  TrackingType = "batch"
	TrackingSerial TrackingType = "serial"
)

func (t TrackingType) Valid() bool {
	return t == TrackingNone || t == TrackingBatch || t == TrackingSerial
}

type UnitGroup string

// Unit — واحد اندازه‌گیری در فهرست شرکت
type Unit struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Group    UnitGroup `json:"group"`
	IsActive bool      `json:"is_active"`
}

// Product — هویت کالا
type Product struct {
	ID                       uuid.UUID
	TenantID                 uuid.UUID
	Code                     string
	Name                     string
	Description              string
	CategoryID               *uuid.UUID
	ProductType              ProductType
	BaseUnitID               uuid.UUID
	StructureType            StructureType
	TrackingType             TrackingType
	ReorderPoint             decimal.Decimal
	TaxProfileID             *uuid.UUID
	IsActive                 bool
	SpecificationDefinitions json.RawMessage
	SpecificationValues      json.RawMessage
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

// ProductUnit — واحد کالا؛ واحد اصلی ضریب ۱ و IsBase دارد
type ProductUnit struct {
	ID               uuid.UUID
	ProductID        uuid.UUID
	UnitID           uuid.UUID
	UnitName         string
	ConversionFactor decimal.Decimal // ۱ واحد = چند واحد اصلی
	IsBase           bool
	IsActive         bool
}

// ToBase — مقدار در این واحد ← مقدار در واحد اصلی
func (u *ProductUnit) ToBase(qty decimal.Decimal) decimal.Decimal { return qty.Mul(u.ConversionFactor) }

type ProductAttribute struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	Code     string
	Name     string
	IsActive bool
	Values   []*ProductAttributeValue
}

type ProductAttributeValue struct {
	ID          uuid.UUID
	AttributeID uuid.UUID
	Code        string
	Value       string
	SortOrder   int
	IsActive    bool
}

// VariantValue — مقدار یک ویژگی برای یک گونه
type VariantValue struct {
	AttributeID uuid.UUID
	ValueID     uuid.UUID
}

type ProductVariant struct {
	ID                  uuid.UUID
	ProductID           uuid.UUID
	SKU                 *string
	IsDefault           bool
	IsActive            bool
	SortOrder           int
	SpecificationValues json.RawMessage
	Values              []VariantValue
	// Label — برچسب نمایشی («مشکی / M»)؛ برای گونه‌ی پیش‌فرض کالای ساده خالی
	Label string
	// HasTransactions — «استفاده‌شده»: در حرکت، سند انبار (حتی پیش‌نویس)، انبارگردانی یا موجودی آمده؛ حذف ممنوع، فقط غیرفعال‌سازی
	HasTransactions bool
}

// CombinationKey — کلید یکتای ترکیب مقادیر: شناسه‌های مرتب‌شده‌ی مقدارها.
// قطعی است (ترتیب ویژگی‌ها اثری ندارد) و در دیتابیس یکتا نگه داشته می‌شود.
func CombinationKey(values []VariantValue) string {
	ids := make([]string, 0, len(values))
	for _, v := range values {
		ids = append(ids, v.ValueID.String())
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

type ProductBarcode struct {
	ID            uuid.UUID
	VariantID     uuid.UUID
	ProductUnitID *uuid.UUID // nil = واحد اصلی
	Barcode       string
	IsPrimary     bool
	IsActive      bool
}

type TaxProfile struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Title     string
	Rate      decimal.Decimal
	IsDefault bool
	IsActive  bool
}

// PriceList — فهرست قیمت فروش. فهرست مشتق: قیمتی که در خود فهرست نیست =
// قیمت فهرست پایه × ضریب + افزوده.
type PriceList struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	Code            string
	Title           string
	CurrencyCode    string
	BasePriceListID *uuid.UUID
	Multiplier      *decimal.Decimal
	Offset          *decimal.Decimal
	IsDefault       bool
	IsActive        bool
}

type VariantPrice struct {
	ID            uuid.UUID
	PriceListID   uuid.UUID
	VariantID     uuid.UUID
	ProductUnitID *uuid.UUID // nil = واحد اصلی
	Price         decimal.Decimal
	StartDate     *time.Time
	EndDate       *time.Time
	IsActive      bool
}

// ParametricPricing — قیمت‌گذاری پارامتری (قابلیت مستقل): الگوی محاسبه از
// ابعاد یا مقدار سفارش. قیمت پایه از سرویس حل قیمت می‌آید.
type ParametricPricing struct {
	Mode      PricingMode
	UnitLabel string
}

type InventoryBatch struct {
	ID             uuid.UUID
	VariantID      uuid.UUID
	BatchNumber    string
	ProductionDate *time.Time
	ExpirationDate *time.Time
}

type SerialStatus string

const (
	SerialAvailable SerialStatus = "available"
	SerialReserved  SerialStatus = "reserved"
	SerialIssued    SerialStatus = "issued"
	SerialReturned  SerialStatus = "returned"
	SerialScrapped  SerialStatus = "scrapped"
)

type InventorySerial struct {
	ID           uuid.UUID
	VariantID    uuid.UUID
	SerialNumber string
	Status       SerialStatus
}

// ProductDetail — کل کالا برای صفحه‌ی ویرایش (با تعداد ثابتی کوئری، بدون N+1)
type ProductDetail struct {
	Product      *Product
	BaseUnitName string
	Units        []*ProductUnit
	Attributes   []*ProductAttribute // ویژگی‌های تخصیص‌یافته به ترتیب، با مقادیرشان
	Variants     []*ProductVariant
	Barcodes     []*ProductBarcode
	Images       []*ProductImage
	Prices       []*VariantPrice
	Parametric   *ParametricPricing
	// HasTransactions — کالا حرکت انبار دارد (واحد اصلی و ساختار قفل می‌شوند)
	HasTransactions bool
}

// ProductListRow — ردیف سبک لیست کالاها (بدون گونه، قیمت و تصویر کامل)
type ProductListRow struct {
	ID            uuid.UUID
	Code          string
	Name          string
	Category      string
	ProductType   ProductType
	StructureType StructureType
	BaseUnit      string
	TrackingType  TrackingType
	ReorderPoint  decimal.Decimal
	VariantCount  int
	PrimaryImage  string // فقط آدرس بندانگشتی
	IsActive      bool
}

// ── ورودی ذخیره‌ی کالا: یک ساختار برای تعریف و ویرایش ─────────────────

type ProductUnitInput struct {
	UnitID           uuid.UUID
	ConversionFactor decimal.Decimal
	IsActive         bool
}

// VariantInput — گونه‌ی متغیر: ID خالی = گونه‌ی تازه
type VariantInput struct {
	ID                  *uuid.UUID
	SKU                 *string
	IsActive            bool
	Values              []VariantValue
	Barcodes            []BarcodeInput
	Prices              []PriceInput
	SpecificationValues json.RawMessage
}

type BarcodeInput struct {
	Barcode       string
	ProductUnitID *uuid.UUID // شناسه‌ی واحد کالا؛ در ورودی از UnitID پر می‌شود
	UnitID        *uuid.UUID // واحد (از فهرست شرکت)؛ nil = واحد اصلی
	IsPrimary     bool
}

type PriceInput struct {
	PriceListID uuid.UUID
	UnitID      *uuid.UUID // nil = واحد اصلی
	Price       decimal.Decimal
	StartDate   *time.Time
	EndDate     *time.Time
	IsActive    bool
}

type SaveProductInput struct {
	Code                     string
	Name                     string
	Description              string
	CategoryID               *uuid.UUID
	ProductType              ProductType
	BaseUnitID               uuid.UUID
	StructureType            StructureType
	TrackingType             TrackingType
	ReorderPoint             decimal.Decimal
	TaxProfileID             *uuid.UUID
	IsActive                 bool
	Units                    []ProductUnitInput // واحدهای فرعی (بدون واحد اصلی)
	Parametric               *ParametricPricing
	SpecificationDefinitions json.RawMessage
	SpecificationValues      json.RawMessage

	// کالای ساده: گونه‌ی پیش‌فرض
	SKU      *string
	Barcodes []BarcodeInput
	Prices   []PriceInput

	// کالای متغیر
	AttributeIDs []uuid.UUID // ترتیب = ترتیب نمایش
	Variants     []VariantInput
}

// ── repository ─────────────────────────────────────────────────────────

type CatalogRepository interface {
	// کالا
	CreateProduct(ctx context.Context, tenantID uuid.UUID, in *SaveProductInput) (uuid.UUID, error)
	CreateProductTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *SaveProductInput) (uuid.UUID, error)
	UpdateProduct(ctx context.Context, tenantID, productID uuid.UUID, in *SaveProductInput) error
	GetProductDetail(ctx context.Context, tenantID, productID uuid.UUID) (*ProductDetail, error)
	ListProducts(ctx context.Context, tenantID uuid.UUID, q *listquery.Query) ([]*ProductListRow, int64, error)
	DeleteProduct(ctx context.Context, tenantID, productID uuid.UUID) error
	ProductExists(ctx context.Context, tenantID, productID uuid.UUID) (bool, error)
	NextProductCode(ctx context.Context, tenantID uuid.UUID) (string, error)
	// SearchVariants — جست‌وجوی سبک برای انتخابگرها: کد، نام، SKU یا بارکد
	SearchVariants(ctx context.Context, tenantID uuid.UUID, q string, limit int) ([]*VariantInfo, error)
	// DefaultVariantID — گونه‌ی پیش‌فرض کالا (یا نخستین گونه‌ی فعال کالای متغیر)
	DefaultVariantID(ctx context.Context, tenantID, productID uuid.UUID) (uuid.UUID, error)

	// جست‌وجوی سریع
	FindByBarcode(ctx context.Context, tenantID uuid.UUID, barcode string) (variantID uuid.UUID, productUnitID *uuid.UUID, err error)

	// فهرست‌های پایه
	ListUnits(ctx context.Context, tenantID uuid.UUID) ([]*Unit, error)
	// UnitByName — واحد با نام (برای ورود از اکسل)؛ nil اگر نیست
	UnitByName(ctx context.Context, tenantID uuid.UUID, name string) (*Unit, error)
	// IDsInCategoryTree — کالاهای یک دسته و همه‌ی زیرشاخه‌هایش
	IDsInCategoryTree(ctx context.Context, tenantID, categoryID uuid.UUID) ([]uuid.UUID, error)
	CreateUnit(ctx context.Context, tenantID uuid.UUID, name string, group UnitGroup) (*Unit, error)
	ListTaxProfiles(ctx context.Context, tenantID uuid.UUID) ([]*TaxProfile, error)
	SaveTaxProfile(ctx context.Context, tenantID uuid.UUID, p *TaxProfile) (*TaxProfile, error)
	ListAttributes(ctx context.Context, tenantID uuid.UUID) ([]*ProductAttribute, error)
	SaveAttribute(ctx context.Context, tenantID uuid.UUID, a *ProductAttribute) (*ProductAttribute, error)
	ListPriceLists(ctx context.Context, tenantID uuid.UUID) ([]*PriceList, error)
	SavePriceList(ctx context.Context, tenantID uuid.UUID, p *PriceList) (*PriceList, error)

	// قیمت: داده‌ی خام برای سرویس حل قیمت (یک کوئری)
	PriceCandidates(ctx context.Context, tenantID, variantID uuid.UUID, priceListIDs []uuid.UUID, productUnitID *uuid.UUID, at time.Time) ([]*VariantPrice, error)
	GetPriceList(ctx context.Context, tenantID, id uuid.UUID) (*PriceList, error)
	DefaultPriceList(ctx context.Context, tenantID uuid.UUID) (*PriceList, error)
	GetProductUnitForVariant(ctx context.Context, tenantID, variantID, unitID uuid.UUID) (*ProductUnit, error)

	// ردیابی
	CreateBatch(ctx context.Context, tenantID uuid.UUID, b *InventoryBatch) (*InventoryBatch, error)
	RegisterSerials(ctx context.Context, tenantID, variantID uuid.UUID, serials []string) error
}

// ── اطلاعات گونه برای انبار ───────────────────────────────────────────

// VariantInfo — آنچه بخش‌های انبار از یک قلم لازم دارند (از view variant_catalog)
type VariantInfo struct {
	VariantID    uuid.UUID
	ProductID    uuid.UUID
	Code         string
	Name         string
	Label        string // «مشکی / M»؛ کالای ساده خالی
	DisplayName  string // «تی‌شرت (مشکی / M)» یا نام کالا
	BaseUnit     string
	ProductType  ProductType
	TrackingType TrackingType
	ReorderPoint decimal.Decimal
	IsActive     bool
}

// VariantLookup — خواندن اطلاعات گونه، مقید به شرکت
type VariantLookup interface {
	GetVariant(ctx context.Context, tenantID, variantID uuid.UUID) (*VariantInfo, error)
	// FindVariantByCode — کد کالای ساده ← گونه‌ی پیش‌فرض؛ یا SKU یک گونه
	FindVariantByCode(ctx context.Context, tenantID uuid.UUID, code string) (*VariantInfo, error)
}
