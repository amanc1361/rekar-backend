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
	// SeedDefaultChart — کدینگ چهارسطحی پیش‌فرض (تابع SQL seed_default_chart_of_accounts).
	// بی‌اثر اگر شرکت سرفصل داشته باشد؛ تعداد ردیف ساخته‌شده را برمی‌گرداند.
	SeedDefaultChart(ctx context.Context, tenantID uuid.UUID) (int, error)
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
	// ListChildren — فرزندان مستقیم یک تفصیلی
	ListChildren(ctx context.Context, tenantID, parentID uuid.UUID) ([]*FloatingSub, error)
	// ListDescendants — همه فرزندان (شامل غیرمستقیم) برای aggregation
	ListDescendants(ctx context.Context, tenantID, parentID uuid.UUID) ([]*FloatingSub, error)
}

// ProjectRepository — مدیریت پروژه‌ها (extension روی FloatingSub)
type ProjectRepository interface {
	CreateDetails(ctx context.Context, details *ProjectDetails) error
	GetDetails(ctx context.Context, tenantID, subID uuid.UUID) (*ProjectDetails, error)
	UpdateDetails(ctx context.Context, tenantID, subID uuid.UUID, in *UpdateProjectInput) error
	DeleteDetails(ctx context.Context, tenantID, subID uuid.UUID) error
	// ListProjects همراه با FloatingSub data
	ListProjects(ctx context.Context, tenantID uuid.UUID, status *ProjectStatus, page, perPage int) ([]*Project, int64, error)
	GetProject(ctx context.Context, tenantID, subID uuid.UUID) (*Project, error)
}

// CostCenterRepository
type CostCenterRepository interface {
	CreateDetails(ctx context.Context, details *CostCenterDetails) error
	GetDetails(ctx context.Context, tenantID, subID uuid.UUID) (*CostCenterDetails, error)
	UpdateDetails(ctx context.Context, tenantID, subID uuid.UUID, in *UpdateCostCenterInput) error
	DeleteDetails(ctx context.Context, tenantID, subID uuid.UUID) error
	ListCostCenters(ctx context.Context, tenantID uuid.UUID, centerType *CostCenterType) ([]*CostCenter, error)
	GetCostCenter(ctx context.Context, tenantID, subID uuid.UUID) (*CostCenter, error)
}

// DimensionBudgetRepository
type DimensionBudgetRepository interface {
	Upsert(ctx context.Context, in *CreateDimensionBudgetInput) (*DimensionBudget, error)
	Get(ctx context.Context, tenantID, fyID, accountID, subID uuid.UUID) (*DimensionBudget, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	ListByFy(ctx context.Context, tenantID, fyID uuid.UUID) ([]*DimensionBudget, error)
	ListBySub(ctx context.Context, tenantID, fyID, subID uuid.UUID) ([]*DimensionBudget, error)
}

// AdjustingEntryRepository — مدیریت تعدیلات پایان دوره
type AdjustingEntryRepository interface {
	Create(ctx context.Context, in *CreateAdjustingEntryInput) (*AdjustingEntry, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*AdjustingEntry, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in *UpdateAdjustingEntryInput) (*AdjustingEntry, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	ListByFy(ctx context.Context, tenantID, fyID uuid.UUID, status *AdjustmentStatus) ([]*AdjustingEntry, error)
	// SetStatus + journal entry IDs پس از execute
	SetExecuted(ctx context.Context, tenantID, id, journalID uuid.UUID) error
	SetReversed(ctx context.Context, tenantID, id, reversalID uuid.UUID) error
	SetCancelled(ctx context.Context, tenantID, id uuid.UUID) error
	// Schedules
	CreateSchedules(ctx context.Context, schedules []*AdjustmentSchedule) error
	ListSchedules(ctx context.Context, tenantID, adjID uuid.UUID) ([]*AdjustmentSchedule, error)
	SetScheduleExecuted(ctx context.Context, tenantID, schedID, journalID uuid.UUID) error
}

// BudgetRepository — مدیریت بودجه per (account, fy)
type BudgetRepository interface {
	Upsert(ctx context.Context, in *CreateAccountBudgetInput) (*AccountBudget, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*AccountBudget, error)
	Get(ctx context.Context, tenantID, fyID, accountID uuid.UUID) (*AccountBudget, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	// ListByFy تمام بودجه‌های یک سال مالی
	ListByFy(ctx context.Context, tenantID, fyID uuid.UUID) ([]*AccountBudget, error)
	// GetVarianceReport — گزارش انحراف بودجه
	GetVarianceReport(ctx context.Context, tenantID, fyID uuid.UUID, asOf time.Time, accountType *AccountType) (*VarianceReport, error)
}

// BankRepository — مدیریت حساب‌های بانکی، صورتحساب‌ها و تطبیق
type BankRepository interface {
	// ── Bank Accounts ──────────────────────────────────────────
	CreateAccount(ctx context.Context, in *CreateBankAccountInput) (*BankAccount, error)
	GetAccount(ctx context.Context, tenantID, id uuid.UUID) (*BankAccount, error)
	UpdateAccount(ctx context.Context, tenantID, id uuid.UUID, in *UpdateBankAccountInput) (*BankAccount, error)
	DeleteAccount(ctx context.Context, tenantID, id uuid.UUID) error
	ListAccounts(ctx context.Context, tenantID uuid.UUID) ([]*BankAccount, error)
	HasStatements(ctx context.Context, tenantID, id uuid.UUID) (bool, error)

	// ── Statements ─────────────────────────────────────────────
	CreateStatement(ctx context.Context, in *CreateBankStatementInput) (*BankStatement, error)
	GetStatement(ctx context.Context, tenantID, id uuid.UUID) (*BankStatement, error)
	ListStatements(ctx context.Context, tenantID, bankAccountID uuid.UUID) ([]*BankStatement, error)
	SetStatementStatus(ctx context.Context, tenantID, id uuid.UUID, status BankStatementStatus) error
	DeleteStatement(ctx context.Context, tenantID, id uuid.UUID) error

	// ── Transactions ───────────────────────────────────────────
	CreateTransactions(ctx context.Context, statementID, tenantID, bankAccountID uuid.UUID, txs []CreateBankTransactionInput) ([]*BankTransaction, error)
	ListTransactions(ctx context.Context, tenantID, statementID uuid.UUID, status *BankMatchStatus) ([]*BankTransaction, error)
	GetTransaction(ctx context.Context, tenantID, id uuid.UUID) (*BankTransaction, error)
	SetTransactionStatus(ctx context.Context, tenantID, id uuid.UUID, status BankMatchStatus) error
	DeleteTransaction(ctx context.Context, tenantID, id uuid.UUID) error

	// ── Match Links ────────────────────────────────────────────
	CreateMatch(ctx context.Context, link *BankMatchLink) (*BankMatchLink, error)
	DeleteMatch(ctx context.Context, tenantID, id uuid.UUID) error
	ListMatchesForTransaction(ctx context.Context, tenantID, txID uuid.UUID) ([]*BankMatchLink, error)
	ListMatchesForJournalLine(ctx context.Context, tenantID, lineID uuid.UUID) ([]*BankMatchLink, error)

	// ── Suggestions ────────────────────────────────────────────
	SuggestMatches(ctx context.Context, tenantID, txID uuid.UUID, dateRange int) ([]*MatchSuggestion, error)
	ListUnmatchedJournalLines(ctx context.Context, tenantID, bankAccountID uuid.UUID, fromDate, toDate time.Time) ([]*UnmatchedJournalLine, error)

	// ── Reconciliations ────────────────────────────────────────
	CreateReconciliation(ctx context.Context, rec *BankReconciliation) error
	GetReconciliation(ctx context.Context, tenantID, id uuid.UUID) (*BankReconciliation, error)
	ListReconciliations(ctx context.Context, tenantID, bankAccountID uuid.UUID) ([]*BankReconciliation, error)
	GetLedgerBalance(ctx context.Context, tenantID, bankAccountID uuid.UUID, asOf time.Time) (decimal.Decimal, error)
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

	// ── Soft Delete ──────────────────────────────────────────────
	// SoftDelete سند را به‌صورت نرم حذف می‌کند (deleted_at = NOW())
	// روی سند draft, temp, final, voided قابل اعمال است
	SoftDelete(ctx context.Context, tenantID, id, by uuid.UUID, reason string) error
	// Restore سند نرم‌حذف‌شده را بازیابی می‌کند
	Restore(ctx context.Context, tenantID, id, by uuid.UUID) error
	// ListDeleted سندهای نرم‌حذف‌شده را برمی‌گرداند
	ListDeleted(ctx context.Context, tenantID uuid.UUID, fyID *uuid.UUID, page, perPage int) ([]*JournalEntry, int64, error)
	// ListDocumentNumbers بازگرداندن شماره سندهای موجود در FY (برای detect gaps)
	ListDocumentNumbers(ctx context.Context, tenantID, fyID uuid.UUID) ([]int, error)
	// RenumberDocuments جابه‌جایی شماره document_number یک سند به مقدار جدید
	// فقط برای drafts و در یک transaction
	RenumberDocument(ctx context.Context, tx Tx, tenantID, id uuid.UUID, newNumber int) error
	// ResetSequence به‌روزرسانی sequence به مقدار خاص (پس از فشرده‌سازی)
	ResetSequence(ctx context.Context, tx Tx, tenantID, fyID uuid.UUID, seqType SequenceType, newNext int) error

	// ── حفظ‌شده از مخزن ──
	// ── Bulk Import ──────────────────────────────────────────────
	// BulkCreateVouchers چند سند را در یک transaction می‌سازد: یک بلوکِ پیوسته‌ی
	// شماره سند را با یک قفل رزرو می‌کند و همه‌ی سرسندها/ردیف‌ها را با pgx.Batch
	// درج می‌کند. اگر targetStatus برابر temp/final باشد، وضعیت هم در همان
	// transaction ارتقا می‌یابد (برای final یک بلوک شماره‌ی روزنامه هم رزرو می‌شود).
	// همه‌ی سندها با import_batch_id مشخص‌شده برچسب می‌خورند.
	// خروجی: idهای ساخته‌شده به همان ترتیب ورودی.
	BulkCreateVouchers(ctx context.Context, tenantID, fiscalYearID, batchID uuid.UUID, entries []*CreateJournalInput, targetStatus JournalStatus, createdBy uuid.UUID) ([]uuid.UUID, error)
	// ListImportBatches خلاصه‌ی دسته‌های ایمپورت (گروه‌بندی import_batch_id) را برمی‌گرداند
	ListImportBatches(ctx context.Context, tenantID uuid.UUID, fyID *uuid.UUID) ([]ImportBatchSummary, error)

	// ── حفظ‌شده از مخزن ──
	// SoftDeleteBatch سندهای draft/temp یک دسته‌ی ایمپورت را نرم‌حذف می‌کند.
	// سندهای final دست‌نخورده می‌مانند (باید void شوند) و در skippedFinal گزارش می‌شوند.
	SoftDeleteBatch(ctx context.Context, tenantID, batchID, by uuid.UUID, reason string) (deleted int, skippedFinal int, err error)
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
	SortBy       string     // "document_number" یا "entry_date" (پیش‌فرض: document_number)
	SortDir      string     // "asc" یا "desc" (پیش‌فرض: asc)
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
	// MarkRevenueExpenseClosedEmpty وقتی هیچ حساب درآمد/هزینه‌ای برای بستن نیست،
	// فقط timestamp را ست می‌کند (بدون لینک سند)
	MarkRevenueExpenseClosedEmpty(ctx context.Context, tenantID, fyID uuid.UUID) error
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
	// ListRates لیست همه نرخ‌های ثبت‌شده (با فیلتر اختیاری)
	ListRates(ctx context.Context, tenantID uuid.UUID, fromCur, toCur *string, fromDate, toDate *time.Time) ([]*ExchangeRate, error)
	// DeleteRate حذف یک نرخ
	DeleteRate(ctx context.Context, tenantID, id uuid.UUID) error
	// ListTenantCurrencies — ارزهای فعال این tenant
	ListTenantCurrencies(ctx context.Context, tenantID uuid.UUID) ([]*Currency, error)
}

// FxRepository — تجدید ارزیابی ارز
type FxRepository interface {
	// GetSettings دریافت تنظیمات FX
	GetSettings(ctx context.Context, tenantID uuid.UUID) (*FxSettings, error)
	UpdateSettings(ctx context.Context, tenantID uuid.UUID, settings *FxSettings) error
	// مانده‌های ارزی — برای محاسبه FC balance هر حساب
	GetForeignCurrencyBalances(ctx context.Context, tenantID, fyID uuid.UUID, asOf time.Time) ([]*CurrencyBalance, error)
	// CRUD revaluation
	CreateRevaluation(ctx context.Context, rev *FxRevaluation) error
	GetRevaluation(ctx context.Context, tenantID, id uuid.UUID) (*FxRevaluation, error)
	ListRevaluations(ctx context.Context, tenantID, fyID uuid.UUID) ([]*FxRevaluation, error)
	SetRevaluationExecuted(ctx context.Context, tenantID, id, journalID, userID uuid.UUID) error
	SetRevaluationCancelled(ctx context.Context, tenantID, id uuid.UUID) error
	// Lines
	CreateRevaluationLines(ctx context.Context, lines []*FxRevaluationLine) error
	ListRevaluationLines(ctx context.Context, tenantID, revID uuid.UUID) ([]*FxRevaluationLine, error)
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

	// AccountsMeta — اطلاعات همه‌ی حساب‌ها (برای تجمیع تراز در سطح کل/معین)
	// نگاشت code → (name, account_type) برمی‌گرداند
	AccountsMeta(ctx context.Context, tenantID uuid.UUID) (map[string]AccountMeta, error)
	// FloatingTrialBalance — تراز تفصیلی شناور: مانده‌ی هر تفصیلی یک نوع بُعد
	// (اختیاراً محدود به یک معین). فیلتر شماره سند فقط روی گردش دوره.
	FloatingTrialBalance(ctx context.Context, filter ReportFilter, dimensionTypeID uuid.UUID, accountID *uuid.UUID) ([]*FloatingTrialBalanceRow, error)
	// AgingItems — همه‌ی ردیف‌های یک معین به تفکیک تفصیلی تا تاریخ as_of (برای سن مطالبات).
	// مرتب بر اساس تفصیلی سپس تاریخ.
	AgingItems(ctx context.Context, tenantID, fiscalYearID, accountID, dimensionTypeID uuid.UUID, asOf time.Time, includeNonFinal bool) ([]*AgingOpenItem, error)

	// ── حفظ‌شده از مخزن ──
	// JournalLedgerStream — پیمایش استریمی دفتر روزنامه؛ برای هر سند کامل yield صدا زده می‌شود.
	// حافظه ثابت می‌ماند (فقط یک سند در حافظه) — مناسب چاپ حجم بالا.
	JournalLedgerStream(ctx context.Context, filter ReportFilter, yield func(*JournalLedgerRow) error) error
	// FloatingSubLedgerLines — کارت حساب یک تفصیل شناور (همه آرتیکل‌های آن تفصیل با مانده در گردش)
	// گزارش را با Rows/Opening/Totals/Closing برمی‌گرداند؛ متادیتای تفصیل در usecase پر می‌شود.
	FloatingSubLedgerLines(ctx context.Context, filter ReportFilter, floatingSubID uuid.UUID) (*FloatingSubLedgerReport, error)
}

// AccountMeta — اطلاعات پایه‌ی یک حساب برای تجمیع گزارش‌ها
type AccountMeta struct {
	Code        string
	Name        string
	AccountType AccountType
	Level       int
}

// DashboardRepository — کوئری‌های جمع‌بندی برای داشبورد مدیریتی
type DashboardRepository interface {
	// GetKPIs محاسبه همه KPIs در یک کوئری بهینه
	GetKPIs(ctx context.Context, tenantID, fiscalYearID uuid.UUID, asOf time.Time) (*DashboardKPIs, error)

	// GetMonthlyRevenueExpense — ۱۲ ماه درآمد و هزینه
	GetMonthlyRevenueExpense(ctx context.Context, tenantID, fiscalYearID uuid.UUID) ([]MonthlyDataPoint, error)

	// GetMonthlyCashBalance — ۱۲ ماه مانده نقد و بانک (در پایان هر ماه)
	GetMonthlyCashBalance(ctx context.Context, tenantID, fiscalYearID uuid.UUID) ([]MonthlyDataPoint, error)

	// GetExpenseDistribution — توزیع per حساب
	GetExpenseDistribution(ctx context.Context, tenantID, fiscalYearID uuid.UUID, limit int) ([]DistributionItem, error)
	GetRevenueDistribution(ctx context.Context, tenantID, fiscalYearID uuid.UUID, limit int) ([]DistributionItem, error)

	// GetTopReceivables — مشتریان با بیشترین طلب (debit balance روی floating_subs مشتری)
	GetTopReceivables(ctx context.Context, tenantID uuid.UUID, limit int) ([]EntityBalance, error)
	GetTopPayables(ctx context.Context, tenantID uuid.UUID, limit int) ([]EntityBalance, error)

	// CountOpenJournalEntries
	CountOpenJournalEntries(ctx context.Context, tenantID, fiscalYearID uuid.UUID) (int, error)

	// CountUnreconciledBankTx — تراکنش‌های بانک بدون تطبیق
	CountUnreconciledBankTx(ctx context.Context, tenantID uuid.UUID) (int, error)

	// CountBudgetOverruns — حساب‌هایی که actual > budget
	CountBudgetOverruns(ctx context.Context, tenantID, fiscalYearID uuid.UUID) (int, error)

	// CountPendingAdjustments
	CountPendingAdjustments(ctx context.Context, tenantID, fiscalYearID uuid.UUID) (int, error)
}

// ChequeRepository — مدیریت چک‌ها
type ChequeRepository interface {
	// CRUD
	Create(ctx context.Context, in *CreateChequeInput) (*Cheque, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Cheque, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in *UpdateChequeInput) (*Cheque, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status ChequeStatus) error
	UpdateBankAccount(ctx context.Context, tenantID, id uuid.UUID, bankAccountID *uuid.UUID) error
	UpdateCounterparty(ctx context.Context, tenantID, id uuid.UUID, counterpartyID *uuid.UUID, name string) error

	// List with filters
	List(ctx context.Context, tenantID uuid.UUID, filters ChequeListFilters) ([]*Cheque, error)

	// Events
	CreateEvent(ctx context.Context, evt *ChequeEvent) error
	ListEvents(ctx context.Context, tenantID, chequeID uuid.UUID) ([]*ChequeEvent, error)

	// Stats + Calendar
	GetStats(ctx context.Context, tenantID uuid.UUID) (*ChequeStats, error)
	GetCalendar(ctx context.Context, tenantID uuid.UUID, fromDate, toDate time.Time) ([]*Cheque, error)

	// Cheque settings
	GetSettings(ctx context.Context, tenantID uuid.UUID) (*ChequeSettings, error)
	UpdateSettings(ctx context.Context, tenantID uuid.UUID, settings *ChequeSettings) error

	// FindLastAccountForSub — حساب ledger آخرین journal_line که این sub در آن استفاده شده
	FindLastAccountForSub(ctx context.Context, tenantID, subID uuid.UUID) (uuid.UUID, error)
}

type ChequeListFilters struct {
	Direction    *ChequeDirection
	Status       *ChequeStatus
	FromDate     *time.Time // due_date >=
	ToDate       *time.Time // due_date <=
	Counterparty *uuid.UUID
	BankAccount  *uuid.UUID
	OnlyActive   bool   // فقط در حال کار (نه cleared / cancelled)
	Search       string // در cheque_number / counterparty_name
}
