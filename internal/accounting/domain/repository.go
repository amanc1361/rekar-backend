package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// AccountRepository — مدیریت سرفصل‌ها
type AccountRepository interface {
	Create(ctx context.Context, in *CreateAccountInput) (*LedgerAccount, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*LedgerAccount, error)
	GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*LedgerAccount, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in *UpdateAccountInput) (*LedgerAccount, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	List(ctx context.Context, tenantID uuid.UUID, filter AccountFilter) ([]*LedgerAccount, error)
	GetTree(ctx context.Context, tenantID uuid.UUID) ([]*LedgerAccount, error)
	Search(ctx context.Context, tenantID uuid.UUID, query string, limit int) ([]*LedgerAccount, error)
	HasChildren(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	HasJournalLines(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	// NextChildCode — یک کد یکتا و sequential برای فرزند بعدی parent برمی‌گرداند
	// اگر parentID nil باشد، برای ریشه‌ها کار می‌کند (یک‌رقمی)
	NextChildCode(ctx context.Context, tenantID uuid.UUID, parentID *uuid.UUID) (string, error)
}

// AccountFilter فیلترهای جستجو
type AccountFilter struct {
	ParentID    *uuid.UUID
	AccountType *AccountType
	IsPostable  *bool
	IsActive    *bool
	Level       *int
	SearchQuery string
}

// DimensionTypeRepository
type DimensionTypeRepository interface {
	Create(ctx context.Context, in *CreateDimensionTypeInput) (*DimensionType, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*DimensionType, error)
	GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*DimensionType, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]*DimensionType, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, name string, sortOrder int) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	BulkCreateSystem(ctx context.Context, tenantID uuid.UUID) error
}

// FloatingSubRepository
type FloatingSubRepository interface {
	Create(ctx context.Context, in *CreateFloatingSubInput) (*FloatingSub, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*FloatingSub, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in *UpdateFloatingSubInput) (*FloatingSub, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	List(ctx context.Context, tenantID, dimensionTypeID uuid.UUID, page, perPage int, search string) ([]*FloatingSub, int64, error)
	HasJournalUsage(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	// NextSubCode — کد ترتیبی بعدی برای dimension_type
	NextSubCode(ctx context.Context, tenantID, dimensionTypeID uuid.UUID) (string, error)
}

// JournalRepository — مدیریت اسناد
type JournalRepository interface {
	// Create یک سند draft می‌سازد، شماره document را allocate می‌کند
	Create(ctx context.Context, in *CreateJournalInput, createdBy uuid.UUID) (*JournalEntry, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*JournalEntry, error)
	GetByDocumentNumber(ctx context.Context, tenantID, fiscalYearID uuid.UUID, docNum int) (*JournalEntry, error)
	// Update فقط برای draft و temp
	Update(ctx context.Context, tenantID, id uuid.UUID, in *CreateJournalInput, updatedBy uuid.UUID) (*JournalEntry, error)
	// Delete فقط برای draft (در temp و final اجازه نیست)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	// PromoteToTemp تغییر draft → temp (همراه validate موازنه)
	PromoteToTemp(ctx context.Context, tenantID, id uuid.UUID, by uuid.UUID) error
	// PostFinal تغییر temp → final + allocate شماره روزنامه
	PostFinal(ctx context.Context, tenantID, id uuid.UUID, by uuid.UUID) error
	// DowngradeToTemp/Draft
	DowngradeToDraft(ctx context.Context, tenantID, id uuid.UUID, by uuid.UUID) error
	// Void علامت‌گذاری به عنوان باطل (شماره می‌ماند)
	Void(ctx context.Context, tenantID, id uuid.UUID, by uuid.UUID, reason string) error
	// List اسناد با فیلتر
	List(ctx context.Context, tenantID uuid.UUID, filter JournalFilter, page, perPage int) ([]*JournalEntry, int64, error)
	// AllocateNextNumber به‌صورت atomic شماره بعدی را می‌گیرد
	AllocateNextNumber(ctx context.Context, tx Tx, tenantID, fiscalYearID uuid.UUID, seqType SequenceType) (int, error)
}

// JournalFilter
type JournalFilter struct {
	FiscalYearID *uuid.UUID
	Status       *JournalStatus
	Source       *JournalSource
	FromDate     *time.Time
	ToDate       *time.Time
	AccountID    *uuid.UUID // اسنادی که این حساب در آنها استفاده شده
	SearchQuery  string     // در توضیحات + شماره عطف
}

// FiscalYearRepository
type FiscalYearRepository interface {
	Create(ctx context.Context, in *CreateFiscalYearInput) (*FiscalYear, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*FiscalYear, error)
	GetActive(ctx context.Context, tenantID uuid.UUID) (*FiscalYear, error) // اولین open
	List(ctx context.Context, tenantID uuid.UUID) ([]*FiscalYear, error)
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status FiscalYearStatus, by uuid.UUID) error
	Update(ctx context.Context, tenantID, id uuid.UUID, name string, startDate, endDate time.Time) (*FiscalYear, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	HasEntries(ctx context.Context, tenantID, id uuid.UUID) (bool, error)

	// Closing workflow
	SetClosingRevenueExpenseEntry(ctx context.Context, tenantID, fyID, entryID uuid.UUID) error
	SetClosingProfitLossEntry(ctx context.Context, tenantID, fyID, entryID uuid.UUID) error
	SetClosingBalanceSheetEntry(ctx context.Context, tenantID, fyID, entryID uuid.UUID) error
	SetOpeningEntry(ctx context.Context, tenantID, fyID, entryID uuid.UUID) error
	ClearClosingEntries(ctx context.Context, tenantID, fyID uuid.UUID) error
}

// CurrencyRepository
type CurrencyRepository interface {
	List(ctx context.Context) ([]*Currency, error)
	GetByCode(ctx context.Context, code string) (*Currency, error)
	GetExchangeRate(ctx context.Context, tenantID uuid.UUID, from, to string, asOf time.Time) (decimal.Decimal, error)
	UpsertRate(ctx context.Context, tenantID uuid.UUID, from, to string, rate decimal.Decimal, date time.Time) error
}

// AuditLogRepository
type AuditLogRepository interface {
	Log(ctx context.Context, entry *AuditLogEntry) error
}

// AuditLogEntry
type AuditLogEntry struct {
	TenantID   uuid.UUID
	EntityType string
	EntityID   uuid.UUID
	Action     string
	UserID     uuid.UUID
	Before     map[string]any
	After      map[string]any
	Note       string
	IPAddress  string
	UserAgent  string
}

// Tx — interface برای transaction (در repository پیاده‌سازی می‌شود)
// در use case ها برای نگه‌داری transaction در طول چندین عملیات استفاده می‌شود
type Tx interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// TxManager — برای شروع و مدیریت transaction
type TxManager interface {
	BeginTx(ctx context.Context) (Tx, error)
}

// TemplateRepository
type TemplateRepository interface {
	Create(ctx context.Context, in *CreateTemplateInput, createdBy uuid.UUID) (*EntryTemplate, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*EntryTemplate, error)
	List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*EntryTemplate, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in *CreateTemplateInput) (*EntryTemplate, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
}

// RecurringRepository
type RecurringRepository interface {
	Create(ctx context.Context, in *CreateRecurringInput, createdBy uuid.UUID) (*RecurringEntry, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*RecurringEntry, error)
	List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*RecurringEntry, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in *CreateRecurringInput) (*RecurringEntry, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	UpdateRunStatus(ctx context.Context, tenantID, id uuid.UUID, lastRun, nextRun *time.Time) error
	// GetDueRecurrings — اسناد دوره‌ای که next_run_date <= today
	GetDueRecurrings(ctx context.Context, tenantID uuid.UUID, asOf time.Time) ([]*RecurringEntry, error)
}

// AggregationRepository
type AggregationRepository interface {
	// CreateAggregation سند ادغامی + لینک‌ها به اسناد اصلی در یک transaction
	CreateAggregation(ctx context.Context, aggEntryID uuid.UUID, sourceIDs []uuid.UUID, periodType, periodKey string) error
	// GetSourceEntries اسنادی که در یک ادغام منبع هستند
	GetSourceEntries(ctx context.Context, aggEntryID uuid.UUID) ([]uuid.UUID, error)
	// IsAlreadyAggregated اگر سندی قبلاً ادغام شده، نباید دوباره ادغام شود
	IsAlreadyAggregated(ctx context.Context, sourceID uuid.UUID) (bool, error)
}

// ReportRepository — کوئری‌های aggregate برای گزارش‌ها
//
// همه‌ی این کوئری‌ها از journal_entries + journal_lines استفاده می‌کنند
// بهینه‌سازی بعدی: استفاده از account_balances cached
type ReportRepository interface {
	// AccountBalances — مانده هر سرفصل postable در بازه‌ی مشخص
	// nil برای account_id برمی‌گرداند مانده همه سرفصل‌ها
	// از opening (سندهای قبل از from_date) + period (در بازه) استفاده می‌کند
	AccountBalances(ctx context.Context, filter ReportFilter, accountID *uuid.UUID) ([]*TrialBalanceRow, error)

	// GeneralLedgerLines — همه ردیف‌های یک سرفصل به ترتیب تاریخ
	GeneralLedgerLines(ctx context.Context, filter ReportFilter, accountID uuid.UUID) ([]*GeneralLedgerRow, error)

	// SubsidiaryLedgerLines — ردیف‌های یک سرفصل گروه‌بندی شده بر اساس یک dimension type
	// نتیجه: per (sub_id) → ردیف‌ها
	SubsidiaryLedgerLines(ctx context.Context, filter ReportFilter, accountID, dimensionTypeID uuid.UUID) (map[string]*SubsidiaryLedgerGroup, error)

	// JournalLedgerEntries — همه اسناد در بازه با ردیف‌هایشان
	JournalLedgerEntries(ctx context.Context, filter ReportFilter) ([]*JournalLedgerRow, error)

	// OpeningBalance — مانده ابتدای دوره (مجموع تا قبل از from_date)
	// از opening_balances + sum(period) قبل از from_date
	OpeningBalance(ctx context.Context, tenantID, fiscalYearID, accountID uuid.UUID, beforeDate time.Time) (debit, credit decimal.Decimal, err error)
}
