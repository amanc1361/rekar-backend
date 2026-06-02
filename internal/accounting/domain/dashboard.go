package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Dashboard Snapshot ───────────────────────────────────────────

// DashboardSnapshot — تمام KPIs و چارت‌ها در یک ساختار
type DashboardSnapshot struct {
	TenantID       uuid.UUID
	FiscalYearID   uuid.UUID
	FiscalYearName string
	AsOfDate       time.Time

	// KPIs
	KPIs DashboardKPIs

	// Trend Charts
	MonthlyRevenueExpense []MonthlyDataPoint // ۱۲ ماه — درآمد و هزینه
	MonthlyCashBalance    []MonthlyDataPoint // ۱۲ ماه — مانده نقد و بانک

	// Distribution
	ExpenseDistribution []DistributionItem // توزیع هزینه per حساب
	RevenueDistribution []DistributionItem // توزیع درآمد per حساب

	// Top items
	TopReceivables []EntityBalance // مطالبات (طلب از مشتریان)
	TopPayables    []EntityBalance // پرداختنی‌ها (بدهی به تامین‌کنندگان)

	// Alerts
	Alerts []DashboardAlert
}

// ── KPIs ─────────────────────────────────────────────────────────

type DashboardKPIs struct {
	// درآمد و هزینه YTD
	TotalRevenueYTD decimal.Decimal
	TotalExpenseYTD decimal.Decimal
	NetProfitYTD    decimal.Decimal
	ProfitMargin    decimal.Decimal // درصد

	// مقایسه با دوره قبل (همان دوره در سال قبل اگر وجود دارد)
	RevenueGrowthPct decimal.Decimal // درصد رشد درآمد
	ExpenseGrowthPct decimal.Decimal

	// نقدینگی
	CashAndBankBalance decimal.Decimal // جمع نقد و بانک
	TotalReceivables   decimal.Decimal // جمع طلب
	TotalPayables      decimal.Decimal // جمع بدهی

	// نسبت‌های مالی
	CurrentRatio     decimal.Decimal // دارایی جاری / بدهی جاری
	QuickRatio       decimal.Decimal // (دارایی جاری - موجودی) / بدهی جاری
	DebtToAssetRatio decimal.Decimal // کل بدهی / کل دارایی

	// شمارش‌ها
	TotalAccountsCount  int
	OpenEntriesCount    int // اسناد در حال تنظیم
	UnreconciledTxCount int // تراکنش‌های بانک بدون تطبیق
}

// ── Monthly Data Point ───────────────────────────────────────────

type MonthlyDataPoint struct {
	MonthNo int // 1-12
	Year    int // سال میلادی
	Revenue decimal.Decimal
	Expense decimal.Decimal
	NetFlow decimal.Decimal // برای cash flow
	Balance decimal.Decimal // برای cash balance
}

// ── Distribution Item ────────────────────────────────────────────

type DistributionItem struct {
	AccountID   uuid.UUID
	AccountCode string
	AccountName string
	Amount      decimal.Decimal
	Percentage  decimal.Decimal // درصد از کل
}

// ── Entity Balance (مشتری/تامین‌کننده) ─────────────────────────

type EntityBalance struct {
	EntityID   uuid.UUID
	EntityName string
	EntityType string // customer | supplier
	Balance    decimal.Decimal
}

// ── Alert ────────────────────────────────────────────────────────

type DashboardAlertSeverity string

const (
	AlertInfo    DashboardAlertSeverity = "info"
	AlertWarning DashboardAlertSeverity = "warning"
	AlertDanger  DashboardAlertSeverity = "danger"
)

type DashboardAlertType string

const (
	AlertBudgetOverrun      DashboardAlertType = "budget_overrun"
	AlertUnreconciledBank   DashboardAlertType = "unreconciled_bank"
	AlertOpenEntries        DashboardAlertType = "open_entries"
	AlertOverdueReceivable  DashboardAlertType = "overdue_receivable"
	AlertNegativeCashFlow   DashboardAlertType = "negative_cash_flow"
	AlertPendingAdjustments DashboardAlertType = "pending_adjustments"
)

type DashboardAlert struct {
	Type        DashboardAlertType
	Severity    DashboardAlertSeverity
	Title       string
	Description string
	Count       int    // تعداد item های مرتبط
	ActionURL   string // آدرس فرانت‌اند برای اقدام
}
