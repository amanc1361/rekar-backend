package domain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/shopspring/decimal"
)

// ═══════════════════════════════════════════════════════════════════════
// رسید و حواله‌ی انبار — یک مدل مشترک (InventoryTransaction)
//
// انبار تعیین می‌کند «چه اتفاقی افتاد، کدام انبار، کدام قلم، چه مقدار، چه
// ارزشی، کدام طرف مقابل یا پروژه». حسابداری تعیین می‌کند «کدام حساب، بدهکار
// یا بستانکار، کدام قالب». انبار هیچ حسابی نمی‌شناسد.
// ═══════════════════════════════════════════════════════════════════════

type Direction string

const (
	DirectionReceipt Direction = "receipt"
	DirectionIssue   Direction = "issue"
)

type TxStatus string

const (
	TxDraft     TxStatus = "draft"
	TxFinalized TxStatus = "finalized"
	TxCancelled TxStatus = "cancelled"
)

// ValueSource — منبع مقدار یک فیلد قرارداد؛ فهرست بسته، نه قاعده‌ی پویا
type ValueSource string

const (
	SourceDocumentTotalCost     ValueSource = "DOCUMENT_TOTAL_COST"
	SourceDocumentTotalQuantity ValueSource = "DOCUMENT_TOTAL_QUANTITY"
	SourceCounterpartyDetail    ValueSource = "COUNTERPARTY_ACCOUNTING_DETAIL"
	SourceProjectDetail         ValueSource = "PROJECT_ACCOUNTING_DETAIL"
	SourceWarehouseDetail       ValueSource = "WAREHOUSE_ACCOUNTING_DETAIL"
	SourceCostCenterDetail      ValueSource = "COST_CENTER_ACCOUNTING_DETAIL"
)

func (v ValueSource) Valid() bool {
	switch v {
	case SourceDocumentTotalCost, SourceDocumentTotalQuantity, SourceCounterpartyDetail, SourceProjectDetail, SourceWarehouseDetail, SourceCostCenterDetail:
		return true
	}
	return false
}

// IsAmount — منبع مبلغ است (در غیر این صورت تفصیلی)
func (v ValueSource) IsAmount() bool {
	return v == SourceDocumentTotalCost || v == SourceDocumentTotalQuantity
}

// TransactionType — نوع عملیات (سراسری؛ پنل پلتفرم)
type TransactionType struct {
	ID                       uuid.UUID
	Code                     string // کلید کسب‌وکار؛ پس از استفاده تغییرناپذیر
	Title                    string
	Direction                Direction
	AccountingDocumentTypeID *uuid.UUID
	AccountingDocumentCode   string // خواندنی
	RequiresAccounting       bool
	RequiresCounterparty     bool
	RequiresProject          bool
	RequiresCostCenter       bool
	// انتقال: انبار مقصد الزامی و نوع رسید جفت (در همان تراکنش ساخته می‌شود)
	RequiresDestinationWarehouse bool
	PairedReceiptTypeID          *uuid.UUID
	IsSystem                     bool // فقط خود سیستم می‌سازد (رسید جفت انتقال)
	IsActive                     bool
	SortOrder                    int
	InUse                        bool // سندی با این نوع ثبت شده
}

// AccountingMapping — فیلد قرارداد ← منبع مقدار در سند انبار
type AccountingMapping struct {
	ID                uuid.UUID
	TransactionTypeID uuid.UUID
	PostingFieldID    uuid.UUID
	FieldKey          string // خواندنی: کلید قرارداد (INVENTORY_VALUE، …)
	FieldType         string // amount | detail
	ValueSource       ValueSource
	IsActive          bool
}

type Transaction struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	FiscalYearID  uuid.UUID
	TypeID        uuid.UUID
	TypeCode      string
	TypeTitle     string
	Direction     Direction
	Number        int
	Revision      int // هر ویرایش قطعی یکی بالا؛ موتور ثبت سند را با همین نسخه در جا به‌روز می‌کند
	WarehouseID   uuid.UUID
	WarehouseName string
	// انتقال: انبار مقصد (روی حواله) و سند جفت (حواله ↔ رسید)
	DestinationWarehouseID   *uuid.UUID
	DestinationWarehouseName string
	PairedTransactionID      *uuid.UUID
	DocumentDate             time.Time
	Status                   TxStatus
	Description              string
	// CounterpartyDetailID — طرف مقابل = تفصیلی حسابداری (Inventory → Accounting)؛ انبار موجودیت Store را نمی‌شناسد
	CounterpartyDetailID *uuid.UUID
	CounterpartyName     string
	ProjectDetailID      *uuid.UUID
	ProjectName          string
	CostCenterID         *uuid.UUID
	CostCenterName       string
	TotalQuantity        decimal.Decimal
	TotalCost            decimal.Decimal
	VoucherID            *uuid.UUID
	SourceModule         *string // nil = سند دستی؛ مقدار‌دار = ساخته‌ی ماژول مبدأ
	IsManual             bool
	FinalizedAt          *time.Time
	CancelledAt          *time.Time
	CancelReason         string
	CreatedAt            time.Time
	CreatedBy            uuid.UUID
	UpdatedAt            time.Time
	Lines                []*TransactionLine
}

type TransactionLine struct {
	ID                              uuid.UUID
	LineNo                          int
	VariantID                       uuid.UUID
	UnitID                          uuid.UUID
	ConversionFactor                decimal.Decimal
	Quantity                        decimal.Decimal // در واحد ورود
	BaseQuantity                    decimal.Decimal // در واحد اصلی
	UnitCost                        decimal.Decimal // بها برای یک واحد ورود
	TotalCost                       decimal.Decimal
	BatchNumber                     string
	ProductionDate                  *time.Time
	ExpirationDate                  *time.Time
	BatchID                         *uuid.UUID
	Serials                         []string
	Description                     string
	ReceiptSpecificationValues      json.RawMessage
	ReceiptSpecificationDefinitions json.RawMessage
	CostSourceLineID                *uuid.UUID
	// خواندنی
	ProductCode  string
	ProductName  string
	UnitName     string
	TrackingType TrackingType
}

// ── ورودی ساخت و ویرایش پیش‌نویس ─────────────────────────────────────────

type TransactionLineInput struct {
	VariantID                       uuid.UUID
	UnitID                          *uuid.UUID // nil = واحد اصلی
	Quantity                        decimal.Decimal
	UnitCost                        decimal.Decimal // رسید: بها برای یک واحد ورود؛ حواله: نادیده (از میانگین)
	BatchNumber                     string          // رسید
	ProductionDate                  *time.Time
	ExpirationDate                  *time.Time
	BatchID                         *uuid.UUID // حواله
	Serials                         []string
	Description                     string
	ReceiptSpecificationValues      json.RawMessage
	ReceiptSpecificationDefinitions json.RawMessage
	// CostSourceLineID — مرجع بها: ردیف سند انبار اصلی (برگشت از فروش ← حواله‌ی فروش؛ برگشت از خرید ← رسید خرید)؛
	// بهای این ردیف از حرکت همان ردیف گرفته می‌شود، نه بهای ورودی یا میانگین روز
	CostSourceLineID *uuid.UUID
}

type SaveTransactionInput struct {
	TypeID                 uuid.UUID
	WarehouseID            uuid.UUID
	DestinationWarehouseID *uuid.UUID // انتقال
	DocumentDate           time.Time
	Description            string
	// CounterpartyDetailID — طرف مقابل = تفصیلی حسابداری (Inventory → Accounting)؛ انبار موجودیت Store را نمی‌شناسد
	CounterpartyDetailID *uuid.UUID
	// FiscalYearID — دوره مالی فعال کاربر (فرم)؛ تاریخ برگه باید در آن باشد. خالی = سال مالیِ تاریخ (فراخوان‌های داخلی)
	FiscalYearID    uuid.UUID
	ProjectDetailID *uuid.UUID
	CostCenterID    *uuid.UUID
	Lines           []TransactionLineInput
}

type TransactionFilter struct {
	Direction   *Direction
	Status      *TxStatus
	WarehouseID *uuid.UUID
	From, To    *time.Time
	Limit       int
	Offset      int
}

// ── مرز با حسابداری ──────────────────────────────────────────────────────

// AccountingPoster — موتور ثبت سند حسابداری، از دید انبار. داخل تراکنش
// فراخوان کار می‌کند و commit نمی‌کند؛ سند را موقت می‌سازد.
type AccountingPoster interface {
	Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error)
	// Unpost — لغو ثبت هنگام ابطال مدرک؛ سند قطعی‌شده ← ErrVoucherFinal
	Unpost(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, module, documentType, documentID, reason string) error
	// Discard — حذف کامل سند حسابداری غیردائمِ مدرک مبدأ؛ سند دائم حذف نمی‌شود.
	Discard(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) error
}

// SourceModuleInventory — هویت ماژول در درخواست ثبت
const SourceModuleInventory = "INVENTORY"
