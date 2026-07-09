package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── ReportFilter — فیلتر مشترک همه گزارش‌ها ─────────────────────

type ReportFilter struct {
	TenantID     uuid.UUID
	FiscalYearID uuid.UUID
	FromDate     *time.Time // اختیاری
	ToDate       *time.Time // اختیاری
	// شامل draft و temp شدن یا فقط final ها
	IncludeNonFinal bool
	// سطح تجمیع تراز: ۰=تفصیلی (همه‌ی حساب‌های قابل‌ثبت، پیش‌فرض)،
	// ۱=کل، ۲=معین، ۳=تفصیلی. اگر >۰ باشد، مبالغ تا آن سطح تجمیع می‌شوند.
	Level int
}

// ── Account Browse — مرور حساب‌ها ─────────────────────────────────

// AccountBrowseRow یک سرفصل با مانده
type AccountBrowseRow struct {
	AccountID   uuid.UUID
	AccountCode string
	AccountName string
	AccountType AccountType
	Level       int
	ParentID    *uuid.UUID
	// مانده‌ها
	OpeningDebit  decimal.Decimal
	OpeningCredit decimal.Decimal
	PeriodDebit   decimal.Decimal
	PeriodCredit  decimal.Decimal
	ClosingDebit  decimal.Decimal
	ClosingCredit decimal.Decimal
	// مانده نهایی (بدهکار - بستانکار)
	NetBalance decimal.Decimal
}

// ── General Ledger — دفتر کل ──────────────────────────────────────

// GeneralLedgerRow یک ردیف از دفتر کل (یک خط سند)
type GeneralLedgerRow struct {
	EntryID          uuid.UUID
	DocumentNumber   int
	JournalNumber    *int
	EntryDate        time.Time
	EntryDescription string
	LineDescription  string
	Debit            decimal.Decimal
	Credit           decimal.Decimal
	// مانده تجمعی (running balance) — تا این ردیف
	RunningBalance decimal.Decimal
}

// GeneralLedgerReport گزارش دفتر کل برای یک سرفصل
type GeneralLedgerReport struct {
	AccountID      uuid.UUID
	AccountCode    string
	AccountName    string
	OpeningBalance decimal.Decimal
	Rows           []*GeneralLedgerRow
	TotalDebit     decimal.Decimal
	TotalCredit    decimal.Decimal
	ClosingBalance decimal.Decimal
}

// ── Subsidiary Ledger — دفتر معین (per dimension) ─────────────────

// SubsidiaryLedgerRow یک ردیف از دفتر معین (شامل dimension data)
type SubsidiaryLedgerRow struct {
	EntryID          uuid.UUID
	DocumentNumber   int
	JournalNumber    *int
	EntryDate        time.Time
	EntryDescription string
	LineDescription  string
	Debit            decimal.Decimal
	Credit           decimal.Decimal
	RunningBalance   decimal.Decimal
	// dimensions این ردیف برای drill
	Dimensions []*LineDimension
}

// SubsidiaryLedgerGroup گروه‌بندی بر اساس مقدار dimension
type SubsidiaryLedgerGroup struct {
	GroupKey       string // dimension_signature
	GroupLabel     string // 'customer: علی محمدی'
	OpeningBalance decimal.Decimal
	Rows           []*SubsidiaryLedgerRow
	TotalDebit     decimal.Decimal
	TotalCredit    decimal.Decimal
	ClosingBalance decimal.Decimal
}

// SubsidiaryLedgerReport گزارش دفتر معین
type SubsidiaryLedgerReport struct {
	AccountID   uuid.UUID
	AccountCode string
	AccountName string
	// گروه‌بندی شده بر اساس مقدار dimension انتخاب شده
	GroupBy string // 'customer'، 'cost_center'
	Groups  []*SubsidiaryLedgerGroup
}

// ── Journal Ledger — دفتر روزنامه ─────────────────────────────────

// JournalLedgerRow یک سند کامل با ردیف‌هایش
type JournalLedgerRow struct {
	EntryID        uuid.UUID
	DocumentNumber int
	JournalNumber  *int
	EntryDate      time.Time
	Description    string
	Status         JournalStatus
	TotalDebit     decimal.Decimal
	TotalCredit    decimal.Decimal
	Lines          []*JournalLedgerLine
}

// JournalLedgerLine یک ردیف از سند در دفتر روزنامه
type JournalLedgerLine struct {
	LineNo          int
	AccountCode     string
	AccountName     string
	Description     string
	Debit           decimal.Decimal
	Credit          decimal.Decimal
	DimensionsLabel string // 'مشتری: علی، مرکز هزینه: تهران' (denormalized for display)
}

// ── Floating Sub Ledger — کارت حساب تفصیل شناور ───────────────────

// FloatingSubLedgerRow یک ردیف از کارت حساب یک تفصیل شناور (یک خط سند)
type FloatingSubLedgerRow struct {
	EntryID          uuid.UUID
	DocumentNumber   int
	JournalNumber    *int
	EntryDate        time.Time
	EntryDescription string
	LineDescription  string
	AccountCode      string
	AccountName      string
	Debit            decimal.Decimal
	Credit           decimal.Decimal
	// مانده تجمعی (running balance) — از مانده ابتدای دوره تا این ردیف
	RunningBalance decimal.Decimal
}

// FloatingSubLedgerReport گزارش ریز (کارت حساب) یک تفصیل شناور
type FloatingSubLedgerReport struct {
	FloatingSubID  uuid.UUID
	SubCode        string
	SubName        string
	DimensionType  string // نام نوع تفصیلی (مثل «مشتری»)
	OpeningBalance decimal.Decimal
	Rows           []*FloatingSubLedgerRow
	TotalDebit     decimal.Decimal
	TotalCredit    decimal.Decimal
	ClosingBalance decimal.Decimal
}

// ── Trial Balance — تراز آزمایشی ──────────────────────────────────

// TrialBalanceRow یک سرفصل قابل-ثبت در تراز آزمایشی
type TrialBalanceRow struct {
	AccountID     uuid.UUID
	AccountCode   string
	AccountName   string
	AccountType   AccountType
	AccountPath   string // مسیر سلسله‌مراتبی (materialized path) مثل 1/10/101/1011
	AccountLevel  int    // سطح حساب (۰=گروه، ۱=کل، ۲=معین، ۳=تفصیلی)
	OpeningDebit  decimal.Decimal
	OpeningCredit decimal.Decimal
	PeriodDebit   decimal.Decimal
	PeriodCredit  decimal.Decimal
	ClosingDebit  decimal.Decimal
	ClosingCredit decimal.Decimal
}

// TrialBalanceReport
type TrialBalanceReport struct {
	Rows               []*TrialBalanceRow
	TotalOpeningDebit  decimal.Decimal
	TotalOpeningCredit decimal.Decimal
	TotalPeriodDebit   decimal.Decimal
	TotalPeriodCredit  decimal.Decimal
	TotalClosingDebit  decimal.Decimal
	TotalClosingCredit decimal.Decimal
	IsBalanced         bool
}

// ── Balance Sheet — ترازنامه ──────────────────────────────────────

// BalanceSheetItem یک سرفصل/گروه در ترازنامه
type BalanceSheetItem struct {
	AccountCode string
	AccountName string
	Level       int
	Balance     decimal.Decimal // به ارز پایه
	Children    []*BalanceSheetItem
}

// BalanceSheetReport
type BalanceSheetReport struct {
	AsOfDate          time.Time
	Assets            []*BalanceSheetItem
	Liabilities       []*BalanceSheetItem
	Equity            []*BalanceSheetItem
	TotalAssets       decimal.Decimal
	TotalLiabilities  decimal.Decimal
	TotalEquity       decimal.Decimal
	NetIncomeOfPeriod decimal.Decimal // برای equity (سود/زیان دوره جاری)
	IsBalanced        bool            // assets == liabilities + equity + net_income
}

// ── Profit & Loss — سود و زیان ────────────────────────────────────

// PnLItem
type PnLItem struct {
	AccountCode string
	AccountName string
	Level       int
	Amount      decimal.Decimal
	Children    []*PnLItem
	// مقایسه‌ای (در صورت فعال‌بودن مقایسه‌ی دوره‌به‌دوره)
	CompareAmount   decimal.Decimal // مبلغ دوره‌ی مقایسه
	Variance        decimal.Decimal // تفاوت = Amount - CompareAmount
	VariancePercent decimal.Decimal // درصد تغییر نسبت به دوره‌ی مقایسه
}

// PnLReport
type PnLReport struct {
	FromDate     time.Time
	ToDate       time.Time
	Revenues     []*PnLItem
	Expenses     []*PnLItem
	TotalRevenue decimal.Decimal
	TotalExpense decimal.Decimal
	NetIncome    decimal.Decimal // revenue - expense
	// مقایسه‌ای (در صورت فعال‌بودن)
	IsComparative       bool
	CompareFromDate     time.Time
	CompareToDate       time.Time
	CompareTotalRevenue decimal.Decimal
	CompareTotalExpense decimal.Decimal
	CompareNetIncome    decimal.Decimal
}

// ════════════════════════════════════════════════════════════════════
// Cash Flow Statement — صورت جریان وجوه نقد
// ════════════════════════════════════════════════════════════════════

// CashFlowCategory دسته‌بندی فعالیت‌ها
type CashFlowCategory string

const (
	CFOperating CashFlowCategory = "operating" // عملیاتی
	CFInvesting CashFlowCategory = "investing" // سرمایه‌گذاری
	CFFinancing CashFlowCategory = "financing" // تأمین مالی
	CFNone      CashFlowCategory = "none"      // محاسبه نمی‌شود
)

// CashFlowMethod روش تهیه
type CashFlowMethod string

const (
	CashFlowMethodDirect   CashFlowMethod = "direct"   // مستقیم
	CashFlowMethodIndirect CashFlowMethod = "indirect" // غیرمستقیم
)

// CashFlowLine یک سطر در صورت جریان وجوه نقد
type CashFlowLine struct {
	Label       string          `json:"label"`
	Amount      decimal.Decimal `json:"amount"`
	IsSubtotal  bool            `json:"is_subtotal"`
	IsNegative  bool            `json:"is_negative"`            // برای نمایش با پرانتز
	AccountCode string          `json:"account_code,omitempty"` // اگر مرتبط با حساب خاص
}

// CashFlowSection یک بخش (عملیاتی/سرمایه‌گذاری/تأمین مالی)
type CashFlowSection struct {
	Category CashFlowCategory `json:"category"`
	Title    string           `json:"title"`
	Lines    []*CashFlowLine  `json:"lines"`
	Subtotal decimal.Decimal  `json:"subtotal"`
}

// CashFlowReport گزارش کامل
type CashFlowReport struct {
	Method   CashFlowMethod `json:"method"`
	FromDate time.Time      `json:"from_date"`
	ToDate   time.Time      `json:"to_date"`
	// ۳ بخش اصلی
	Operating *CashFlowSection `json:"operating"`
	Investing *CashFlowSection `json:"investing"`
	Financing *CashFlowSection `json:"financing"`
	// محاسبات اصلی
	NetCashChange   decimal.Decimal `json:"net_cash_change"`   // تغییر خالص وجه نقد
	CashAtBeginning decimal.Decimal `json:"cash_at_beginning"` // موجودی ابتدای دوره
	CashAtEnd       decimal.Decimal `json:"cash_at_end"`       // موجودی پایان دوره
	// اعتبارسنجی: NetCashChange باید برابر CashAtEnd - CashAtBeginning باشد
	CalculatedNetChange decimal.Decimal `json:"calculated_net_change"` // (CashAtEnd - CashAtBeginning)
	IsBalanced          bool            `json:"is_balanced"`           // آیا cross-check درست است
	Difference          decimal.Decimal `json:"difference"`            // اختلاف برای debug
}

// CashAccountBalance — مانده یک حساب نقد در یک تاریخ
type CashAccountBalance struct {
	AccountID   uuid.UUID
	AccountCode string
	AccountName string
	Balance     decimal.Decimal
}
