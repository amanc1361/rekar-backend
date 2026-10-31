package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// JournalStatus وضعیت سند — چرخه: draft → temp → final
// final قابل برگشت نیست (فقط با reversal entry)
type JournalStatus string

const (
	StatusDraft  JournalStatus = "draft"
	StatusTemp   JournalStatus = "temp"
	StatusFinal  JournalStatus = "final"
	StatusVoided JournalStatus = "voided"
)

// JournalSource منبع ساخت سند
type JournalSource string

const (
	SourceManual     JournalSource = "manual"
	SourceAuto       JournalSource = "auto"
	SourceAggregated JournalSource = "aggregated"
	SourceCopy       JournalSource = "copy"
	SourceReversal   JournalSource = "reversal"
	SourceClosing    JournalSource = "closing"
	SourceOpening    JournalSource = "opening"
	SourceEvent      JournalSource = "event"
)

// SequenceType نوع شماره‌گذاری
type SequenceType string

const (
	SequenceDocument SequenceType = "document"
	SequenceJournal  SequenceType = "journal"
)

// JournalEntry سرسند حسابداری
type JournalEntry struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	DocumentNumber  int    // شماره سند (gap-free per fiscal year)
	JournalNumber   *int   // شماره روزنامه (فقط بعد از final)
	ReferenceNumber string // شماره عطف (اختیاری)
	EntryDate       time.Time
	Description     string
	Status          JournalStatus
	Source          JournalSource
	SourceRef       *uuid.UUID // اگر copy، id سند اصلی
	TotalDebit      decimal.Decimal
	TotalCredit     decimal.Decimal
	Lines           []*JournalLine
	// audit
	CreatedAt  time.Time
	CreatedBy  uuid.UUID
	UpdatedAt  time.Time
	UpdatedBy  *uuid.UUID
	PostedAt   *time.Time
	PostedBy   *uuid.UUID
	VoidedAt   *time.Time
	VoidedBy   *uuid.UUID
	VoidReason string
	Locked     bool
	// ── Soft Delete ──
	DeletedAt             *time.Time
	DeletedBy             *uuid.UUID
	DeleteReason          string
	MergedIntoEntryID     *uuid.UUID
	AggregationReversedAt *time.Time
	Metadata              map[string]any

	// مبدأ سند خودکار موتور ثبت سند (migration 103). PostingDocumentTypeID
	// غیر nil یعنی سند را موتور ساخته: اصلاحش فقط از مدرک مبدأ، نه فرم سند.
	PostingDocumentTypeID    *uuid.UUID
	PostingDocumentTypeTitle string
	SourceModule             string
	SourceDocumentType       string
	SourceDocumentID         string
	SourceDocumentNumber     string
	SourceRevision           int64
}

// JournalLine ردیف سند
type JournalLine struct {
	ID          uuid.UUID
	EntryID     uuid.UUID
	LineNo      int
	AccountID   uuid.UUID
	Description string
	Debit       decimal.Decimal // مبلغ ارز پایه
	Credit      decimal.Decimal
	// ارز خارجی (اختیاری)
	CurrencyCode string          // اگر خالی، یعنی ارز پایه
	FCAmount     decimal.Decimal // مبلغ ارز خارجی
	ExchangeRate decimal.Decimal // نرخ تبدیل
	// تفصیلی‌ها — اختیاری؛ بیش از یکی مجاز است (به ترتیب ثبت)
	Tafsilis []*LineTafsili
}

// HasForeignCurrency آیا این ردیف ارز خارجی دارد
func (l *JournalLine) HasForeignCurrency() bool {
	return l.CurrencyCode != "" && l.CurrencyCode != "IRR"
}

// IsBalanced آیا مجموع debit = credit (با دقت تا 4 رقم اعشار)
func (e *JournalEntry) IsBalanced() bool {
	return e.TotalDebit.Equal(e.TotalCredit)
}

// CanTransitionTo آیا می‌توان به وضعیت جدید رفت
// قواعد:
//
//	draft → temp ✓
//	draft → voided ✓ (در واقع delete، چون شماره می‌ماند)
//	temp → final ✓
//	temp → draft ✓ (downgrade برای ویرایش)
//	final → voided ✗ (فقط با reversal)
//	voided → * ✗ (نهایی)
func (e *JournalEntry) CanTransitionTo(newStatus JournalStatus) bool {
	switch e.Status {
	case StatusDraft:
		return newStatus == StatusTemp || newStatus == StatusVoided
	case StatusTemp:
		return newStatus == StatusFinal || newStatus == StatusDraft || newStatus == StatusVoided
	case StatusFinal, StatusVoided:
		return false
	}
	return false
}

// IsEditable آیا سند قابل ویرایش است
func (e *JournalEntry) IsEditable() bool {
	return e.DeletedAt == nil && e.MergedIntoEntryID == nil && e.AggregationReversedAt == nil && (e.Status == StatusDraft || e.Status == StatusTemp)
}

// ── Errors مخصوص دامنه ─────────────────────────────────────────

var (
	ErrJournalNotBalanced       = errors.New("سند حسابداری متوازن نیست")
	ErrJournalLocked            = errors.New("سند حسابداری قفل شده است")
	ErrJournalNotEditable       = errors.New("سند در وضعیت فعلی قابل ویرایش نیست")
	ErrInvalidStatusTransition  = errors.New("تغییر وضعیت نامعتبر است")
	ErrAccountNotPostable       = errors.New("این حساب قابل ثبت سند نیست (فقط حساب‌های انتهایی مجاز هستند)")
	ErrMissingRequiredDimension = errors.New("missing required dimension on line")
	ErrInvalidDimensionType     = errors.New("نوع تفصیلی برای این حساب مجاز نیست")
	ErrInvalidLine              = errors.New("ردیف سند نامعتبر است")
	ErrPeriodLocked             = errors.New("این دوره قفل شده است")
)

// ── Inputs ────────────────────────────────────────────────────────

// CreateJournalInput
type CreateJournalInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	EntryDate       time.Time
	Description     string
	ReferenceNumber string
	Source          JournalSource
	SourceRef       *uuid.UUID
	Lines           []CreateLineInput

	// ── حفظ‌شده از مخزن ──
	// ImportBatchID — اگر سند از طریق ایمپورت اکسل ساخته شده، شناسه‌ی دسته‌ی ایمپورت
	// (برای شناسایی و حذف گروهی یک ایمپورت نصفه/اشتباه)
	ImportBatchID *uuid.UUID
}

// CreateLineInput
type CreateLineInput struct {
	AccountID    uuid.UUID
	Description  string
	Debit        decimal.Decimal
	Credit       decimal.Decimal
	CurrencyCode string
	FCAmount     decimal.Decimal
	ExchangeRate decimal.Decimal
	// تفصیلی‌ها — اختیاری؛ هر کدام باید روی معین این ردیف مجاز باشد
	TafsiliIDs []uuid.UUID
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// ImportBatchSummary — خلاصه‌ی یک دسته‌ی ایمپورت اسناد (گروه‌بندی بر اساس import_batch_id)
type ImportBatchSummary struct {
	BatchID           uuid.UUID `json:"batch_id"`
	FiscalYearID      uuid.UUID `json:"fiscal_year_id"`
	CreatedAt         time.Time `json:"created_at"`
	Total             int       `json:"total"`
	Draft             int       `json:"draft"`
	Temp              int       `json:"temp"`
	Final             int       `json:"final"`
	Voided            int       `json:"voided"`
	MinDocumentNumber int       `json:"min_document_number"`
	MaxDocumentNumber int       `json:"max_document_number"`
}

// IsEngineGenerated — سند را موتور ثبت سند از یک مدرک مبدأ ساخته است
func (e *JournalEntry) IsEngineGenerated() bool { return e.PostingDocumentTypeID != nil }
