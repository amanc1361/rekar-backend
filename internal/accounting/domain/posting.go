package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// ═══ موتور ثبت سند: تعریف‌های سراسری (پلتفرم) ══════════════════════════
//
// نوع سند، فیلدهای ثبت، قرارداد و ردیف‌های قالب سراسری‌اند و فقط مدیر
// پلتفرم تعریفشان می‌کند. هر شرکت فقط override حساب ردیف‌ها را دارد.

type PostingFieldType string

const (
	PostingFieldAmount PostingFieldType = "amount"
	PostingFieldDetail PostingFieldType = "detail"
)

type PostingTemplateStatus string

const (
	PostingStatusDraft    PostingTemplateStatus = "draft"
	PostingStatusActive   PostingTemplateStatus = "active"
	PostingStatusInactive PostingTemplateStatus = "inactive"
)

type PostingSide string

const (
	PostingDebit  PostingSide = "debit"
	PostingCredit PostingSide = "credit"
)

// DetailSource — قاعده‌ی تفصیلی ردیف قالب؛ همیشه صریح
type DetailSource string

const (
	DetailSourceNone        DetailSource = "none"
	DetailSourceFixed       DetailSource = "fixed"        // تفصیلی ثابت از کدینگ پیش‌فرض
	DetailSourceFromRequest DetailSource = "from_request" // از درخواست ماژول، با DetailKey
)

// PostingField — AmountKey یا DetailKey در رجیستری مرکزی
type PostingField struct {
	ID          uuid.UUID
	Key         string
	FieldType   PostingFieldType
	Title       string
	Description string
	IsActive    bool
	// InUse — در قرارداد یا ردیف قالبی استفاده شده؛ کلید دیگر تغییر نمی‌کند
	InUse     bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type PostingDocumentType struct {
	ID                  uuid.UUID
	Code                string
	Title               string
	DescriptionTemplate string
	Status              PostingTemplateStatus
	Revision            int
	// گروه اسناد (انبار، فروشگاه، …)؛ بی‌گروه = رشته‌ی خالی
	GroupCode  string
	GroupTitle string
	GroupSort  int
	// InUse — سندی با این نوع ثبت شده؛ کد دیگر تغییر نمی‌کند
	InUse     bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type PostingContractField struct {
	ID               uuid.UUID
	DocumentTypeID   uuid.UUID
	FieldID          uuid.UUID
	FieldKey         string
	FieldType        PostingFieldType
	FieldTitle       string
	FieldDescription string
	FieldActive      bool
	IsRequired       bool
	Sequence         int
}

// PostingTemplateLine — ردیف قالب. فقط معین (کل از رابطه‌ی معین استخراج
// می‌شود) و یک تفصیلی. حساب‌ها به کاتالوگ کدینگ پیش‌فرض اشاره می‌کنند.
type PostingTemplateLine struct {
	ID             uuid.UUID
	DocumentTypeID uuid.UUID
	Sequence       int
	Title          string
	AmountFieldID  uuid.UUID
	AmountKey      string
	PostingSide    PostingSide

	DefaultMoenCode *string
	DefaultMoenName string
	DefaultKolCode  string
	DefaultKolName  string

	DetailSource           DetailSource
	DefaultTafsiliID       *uuid.UUID // DetailSourceFixed
	DefaultTafsiliCode     string
	DefaultTafsiliName     string
	DefaultTafsiliMoenCode string     // فقط تفصیلی وابسته
	DetailFieldID          *uuid.UUID // DetailSourceFromRequest
	DetailKey              string

	DescriptionTemplate string
	IsActive            bool
	InUse               bool
}

// ═══ override هر شرکت ═══════════════════════════════════════════════

type CompanyPostingOverride struct {
	TenantID       uuid.UUID
	TemplateLineID uuid.UUID
	MoenID         uuid.UUID
	TafsiliID      *uuid.UUID
	UpdatedAt      time.Time
	UpdatedBy      *uuid.UUID
}

// ResolvedLineAccount — حساب مؤثر یک ردیف قالب برای یک شرکت:
// override اگر هست، وگرنه پیش‌فرض سراسری که از روی کد resolve شده.
type ResolvedLineAccount struct {
	TemplateLineID uuid.UUID
	MoenID         *uuid.UUID // nil = پیش‌فرض در کدینگ این شرکت نیست و override هم ندارد
	MoenCode       string
	MoenName       string
	TafsiliID      *uuid.UUID // فقط برای DetailSourceFixed
	Overridden     bool
}

// PostingAccountInfo — وضعیت یک معین برای اعتبارسنجی دسته‌ای
type PostingAccountInfo struct {
	ID         uuid.UUID
	Code       string
	Name       string
	IsActive   bool
	IsPostable bool
	// TafsiliTypes — انواع تفصیلی مجاز این معین
	TafsiliTypes []int16
}

// PostingTafsiliInfo — وضعیت یک تفصیلی برای اعتبارسنجی دسته‌ای
type PostingTafsiliInfo struct {
	ID       uuid.UUID
	Code     string
	Name     string
	TypeID   int16
	MoenID   *uuid.UUID
	IsActive bool
}

// PostingPeriod — دوره‌ی مالی شامل تاریخ سند
type PostingPeriod struct {
	ID     uuid.UUID
	Status FiscalYearStatus
}

// PostingVoucherHeader — سند خودکار برای ذخیره
type PostingVoucherHeader struct {
	TenantID             uuid.UUID
	FiscalYearID         uuid.UUID
	EntryDate            time.Time
	Description          string
	DocumentTypeID       uuid.UUID
	SourceModule         string
	SourceDocumentType   string
	SourceDocumentID     string
	SourceDocumentNumber string
	SourceRevision       int64
	TotalDebit           decimal.Decimal
	TotalCredit          decimal.Decimal
	CreatedBy            uuid.UUID
}

type PostingVoucherLine struct {
	TemplateLineID uuid.UUID
	MoenID         uuid.UUID
	TafsiliID      *uuid.UUID
	Debit          decimal.Decimal
	Credit         decimal.Decimal
	Description    string
}

// PostingPersistResult — نتیجه‌ی ذخیره: سند تازه یا به‌روزشده
type PostingPersistResult struct {
	VoucherID      uuid.UUID
	DocumentNumber int
	Created        bool
}

// PostingRepository — دسترسی داده‌ی موتور. متدهای زمان اجرا با تعداد
// ثابت کوئری کار می‌کنند (بدون N+1)؛ ذخیره در تراکنش فراخوان انجام می‌شود.
type PostingRepository interface {
	// ── زمان اجرا ──
	// LoadTemplate — نوع سند + قرارداد + ردیف‌های فعال (دو کوئری)
	LoadTemplate(ctx context.Context, code string) (*PostingDocumentType, []*PostingContractField, []*PostingTemplateLine, error)
	// LoadCompanyMapping — حساب مؤثر هر ردیف برای یک شرکت (یک کوئری)
	LoadCompanyMapping(ctx context.Context, tenantID, documentTypeID uuid.UUID) (map[uuid.UUID]*ResolvedLineAccount, error)
	// LoadAccountsAndTafsilis — وضعیت معین‌ها و تفصیلی‌ها (دو کوئری، دسته‌ای)
	LoadAccountsAndTafsilis(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, moenIDs, tafsiliIDs []uuid.UUID) (map[uuid.UUID]*PostingAccountInfo, map[uuid.UUID]*PostingTafsiliInfo, error)
	// FindPeriod — دوره‌ی مالی شامل تاریخ (دوره‌ها هم‌پوشان نیستند)
	FindPeriod(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, date time.Time) (*PostingPeriod, error)
	// PersistVoucher — درج یا به‌روزرسانی سند مدرک مبدأ در تراکنش داده‌شده
	PersistVoucher(ctx context.Context, tx pgx.Tx, h *PostingVoucherHeader, lines []*PostingVoucherLine) (*PostingPersistResult, error)
	// Begin — تراکنش تازه وقتی فراخوان تراکنشی ندارد
	Begin(ctx context.Context) (pgx.Tx, error)
	// FindVoucherBySource — سند فعال یک مدرک مبدأ (nil اگر ندارد)
	FindVoucherBySource(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) (*PostingVoucherRef, error)
	// ExportConfig — تعریف‌های پلتفرم به JSON کلیدمحور (فقط‌خواندنی)
	ExportConfig(ctx context.Context) ([]byte, error)
	// VoidSourceVoucher — سند خودکار مدرک مبدأ (اگر هست و موقت است) باطل؛ قفل ردیفی در تراکنش فراخوان.
	// برگشتی: وضعیت سند پیش از ابطال (خالی = سندی نبود).
	VoidSourceVoucher(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, module, documentType, documentID, reason string) (status string, err error)
	// ReverseSourceVoucher — ابطال سند مدرک در تراکنش فراخوان: موقت ← باطل؛ قطعی ← سند معکوس. حالت: none | voided | reversed
	ReverseSourceVoucher(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, module, documentType, documentID string, date time.Time, reason string) (string, *uuid.UUID, error)
	// DiscardSourceVoucher — حذف کامل سند موقت/پیش‌نویس مدرک مبدأ (مدرک پیش از اثر ماندگار حذف یا
	// صفر شده)؛ سند قطعی دست نمی‌خورد و وضعیتش برمی‌گردد
	DiscardSourceVoucher(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) (string, error)

	// ── مدیریت پلتفرم ──
	ListFields(ctx context.Context) ([]*PostingField, error)
	GetField(ctx context.Context, id uuid.UUID) (*PostingField, error)
	CreateField(ctx context.Context, f *PostingField) (*PostingField, error)
	UpdateField(ctx context.Context, f *PostingField) (*PostingField, error)
	DeleteField(ctx context.Context, id uuid.UUID) error

	ListDocumentTypes(ctx context.Context) ([]*PostingDocumentType, error)
	GetDocumentType(ctx context.Context, id uuid.UUID) (*PostingDocumentType, error)
	CreateDocumentType(ctx context.Context, d *PostingDocumentType) (*PostingDocumentType, error)
	UpdateDocumentType(ctx context.Context, d *PostingDocumentType) (*PostingDocumentType, error)
	SetDocumentTypeStatus(ctx context.Context, id uuid.UUID, status PostingTemplateStatus) error
	DeleteDocumentType(ctx context.Context, id uuid.UUID) error

	ListContract(ctx context.Context, documentTypeID uuid.UUID) ([]*PostingContractField, error)
	ReplaceContract(ctx context.Context, documentTypeID uuid.UUID, fields []*PostingContractField) error

	ListTemplateLines(ctx context.Context, documentTypeID uuid.UUID, includeInactive bool) ([]*PostingTemplateLine, error)
	GetTemplateLine(ctx context.Context, id uuid.UUID) (*PostingTemplateLine, error)
	CreateTemplateLine(ctx context.Context, l *PostingTemplateLine) (*PostingTemplateLine, error)
	UpdateTemplateLine(ctx context.Context, l *PostingTemplateLine) (*PostingTemplateLine, error)
	DeleteTemplateLine(ctx context.Context, id uuid.UUID) error

	// ── کاتالوگ کدینگ پیش‌فرض (برای انتخاب در UI پلتفرم) ──
	ListDefaultChart(ctx context.Context) ([]*DefaultChartAccount, []*DefaultChartTafsili, error)

	// ── override شرکت ──
	ListOverrides(ctx context.Context, tenantID uuid.UUID) ([]*CompanyPostingOverride, error)
	UpsertOverride(ctx context.Context, o *CompanyPostingOverride) error
	DeleteOverride(ctx context.Context, tenantID, templateLineID uuid.UUID) error

	// LogAdmin — ممیزی اقدام مدیر پلتفرم (شکستش عملیات را برنمی‌گرداند)
	LogAdmin(ctx context.Context, adminID uuid.UUID, entityType string, entityID uuid.UUID, action string, detail map[string]any)
}

// DefaultChartAccount — سرفصل کاتالوگ سراسری کدینگ پیش‌فرض
type DefaultChartAccount struct {
	Code       string
	ParentCode *string
	Level      int
	Name       string
}

// DefaultChartTafsili — تفصیلی کاتالوگ سراسری
type DefaultChartTafsili struct {
	ID       uuid.UUID
	TypeID   int16
	MoenCode *string
	Code     string
	Name     string
}

// PostingVoucherRef — سند خودکار یک مدرک مبدأ
type PostingVoucherRef struct {
	VoucherID      uuid.UUID `json:"voucher_id"`
	DocumentNumber int       `json:"document_number"`
	Status         string    `json:"status"`
	EntryDate      time.Time `json:"entry_date"`
}
