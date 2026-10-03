// Package postingcontract — قرارداد بین ماژول‌های کسب‌وکار و موتور ثبت سند
// حسابداری. عمداً سبک است و به داخل حسابداری (repository، زیرساخت) وابسته
// نیست؛ ماژول فروش و بقیه در آینده فقط به همین پکیج وابسته می‌شوند.
//
// اصل: ماژول فقط می‌گوید «چه اتفاقی افتاد و مقادیر نهایی چیست»؛ اینکه کدام
// حساب بدهکار یا بستانکار شود را قالب حسابداری تعیین می‌کند.
package postingcontract

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Request — درخواست ثبت سند خودکار.
//
// شرکت (tenant) از context احرازشده گرفته می‌شود، نه از درخواست.
type Request struct {
	// DocumentTypeCode — قرارداد پایدار، مثل SALE_INVOICE (نه شناسه‌ی عددی)
	DocumentTypeCode string
	// DocumentDate — تاریخ سند؛ الزامی. قالب مسئول تاریخ نیست.
	DocumentDate time.Time

	// هویت مدرک مبدأ — برای ردیابی و جلوگیری از سند تکراری (idempotency)
	SourceModule         string // مثلاً sales
	SourceDocumentType   string // مثلاً SALE_INVOICE
	SourceDocumentID     string // شناسه‌ی مدرک در ماژول مبدأ
	SourceDocumentNumber string // شماره‌ی قابل‌نمایش، مثل INV-1405-193
	// SourceRevision — نسخه‌ی مدرک؛ درخواست کهنه‌تر از نسخه‌ی ثبت‌شده رد می‌شود.
	// صفر = ماژول نسخه‌گذاری ندارد.
	SourceRevision int64

	ExtraDescription string

	// Amounts — مبالغ نهایی محاسبه‌شده در ماژول مبدأ، کلید = AmountKey.
	// همیشه ≥ ۰؛ جهت را قالب تعیین می‌کند. صفرِ صریح با «ارسال‌نشده» فرق دارد:
	// صفر قرارداد را برآورده می‌کند ولی ردیفش ساخته نمی‌شود.
	Amounts map[string]decimal.Decimal
	// Details — شناسه‌ی تفصیلی (tafsili_accounts.id)، کلید = DetailKey.
	// موجودیت‌هایی مثل مشتری شناسه‌ی تفصیلی خود را از قبل دارند.
	Details map[string]uuid.UUID
	// Splits — شکستن یک مبلغ به چند جزء با تفصیلی جدا (کلید = AmountKey)، برای عملیاتی که یک ردیف قالب
	// را به چند حساب هم‌نوع می‌برد (مثلاً دریافت ترکیبی: دو صندوق و دو حساب بانکی). برای هر جزء یک ردیف
	// ساخته می‌شود؛ تفصیلی جزء جای Details[DetailKey] همان ردیف را می‌گیرد. جمع اجزا مبلغ آن کلید است و
	// نباید هم‌زمان در Amounts هم بیاید. جزء صفر ردیف نمی‌سازد (همان قاعده‌ی ثابت موتور).
	Splits map[string][]Split
	// Metadata — فقط برای شرح و ردیابی؛ هرگز قاعده یا اسکریپت نیست.
	Metadata map[string]string
}

// Split — یک جزء از مبلغ تقسیم‌شده
type Split struct {
	Amount decimal.Decimal
	// Details — تفصیلی‌های این جزء (کلید = DetailKey)؛ کلید نیامده از Details درخواست گرفته می‌شود
	Details map[string]uuid.UUID
}

// Operation — نتیجه‌ی ثبت برای مدرک مبدأ
type Operation string

const (
	OperationCreated Operation = "created"
	OperationUpdated Operation = "updated"
	// OperationPreview — شبیه‌سازی؛ چیزی ذخیره نشد
	OperationPreview Operation = "preview"
)

// ProposedLine — ردیف سند ساخته‌شده (برای پیش‌نمایش و پاسخ)
type ProposedLine struct {
	TemplateLineID uuid.UUID       `json:"template_line_id"`
	Title          string          `json:"title"`
	MoenID         uuid.UUID       `json:"moen_id"`
	MoenCode       string          `json:"moen_code"`
	MoenName       string          `json:"moen_name"`
	TafsiliID      *uuid.UUID      `json:"tafsili_id,omitempty"`
	TafsiliCode    string          `json:"tafsili_code,omitempty"`
	TafsiliName    string          `json:"tafsili_name,omitempty"`
	Debit          decimal.Decimal `json:"debit"`
	Credit         decimal.Decimal `json:"credit"`
	Description    string          `json:"description"`
}

// Result — نتیجه‌ی ثبت یا پیش‌نمایش. خطاها ساخت‌یافته‌اند (کدهای زیر).
type Result struct {
	VoucherID        uuid.UUID       `json:"voucher_id,omitempty"`
	DocumentNumber   int             `json:"document_number,omitempty"`
	Operation        Operation       `json:"operation"`
	DocumentTypeCode string          `json:"document_type_code"`
	Description      string          `json:"description"`
	TotalDebit       decimal.Decimal `json:"total_debit"`
	TotalCredit      decimal.Decimal `json:"total_credit"`
	Lines            []ProposedLine  `json:"lines"`
	Warnings         []string        `json:"warnings"`
}

// کدهای خطای معنایی — پایدار؛ UI بر اساس آن‌ها پیام فارسی نشان می‌دهد.
const (
	ErrDocumentTypeNotFound      = "POSTING_DOCUMENT_TYPE_NOT_FOUND"
	ErrTemplateNotActive         = "POSTING_TEMPLATE_NOT_ACTIVE"
	ErrTemplateIncomplete        = "POSTING_TEMPLATE_INCOMPLETE"
	ErrRequiredAmountMissing     = "REQUIRED_AMOUNT_MISSING"
	ErrRequiredDetailMissing     = "REQUIRED_DETAIL_MISSING"
	ErrUnknownPostingField       = "UNKNOWN_POSTING_FIELD"
	ErrInvalidPostingAmount      = "INVALID_POSTING_AMOUNT"
	ErrAccountMappingNotFound    = "ACCOUNT_MAPPING_NOT_FOUND"
	ErrAccountNotFound           = "ACCOUNT_NOT_FOUND"
	ErrAccountInactive           = "ACCOUNT_INACTIVE"
	ErrAccountNotPostable        = "ACCOUNT_NOT_POSTABLE"
	ErrInvalidDetail             = "INVALID_DETAIL_ACCOUNT"
	ErrDetailRequiredForAccount  = "DETAIL_REQUIRED_FOR_ACCOUNT"
	ErrAccountingPeriodNotFound  = "ACCOUNTING_PERIOD_NOT_FOUND"
	ErrAccountingPeriodClosed    = "ACCOUNTING_PERIOD_CLOSED"
	ErrEmptyVoucher              = "EMPTY_VOUCHER"
	ErrUnbalancedVoucher         = "UNBALANCED_VOUCHER"
	ErrVoucherLockedNeedReversal = "VOUCHER_LOCKED_REQUIRES_REVERSAL"
	ErrStaleSourceRevision       = "STALE_SOURCE_REVISION"
	ErrInvalidSource             = "INVALID_POSTING_SOURCE"
	// ErrVoucherFinal — سند خودکار مدرک قطعی شده؛ لغو ثبت ممکن نیست (اصلاح با سند اصلاحی)
	ErrVoucherFinal = "ACCOUNTING_VOUCHER_FINAL"
)
