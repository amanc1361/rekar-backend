package domain

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// ── Severity ────────────────────────────────────────────────────

type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityDanger  Severity = "danger"
	SeveritySuccess Severity = "success"
)

// ── Category ─────────────────────────────────────────────────────

type Category string

const (
	CategoryCheque     Category = "cheque"
	CategoryBudget     Category = "budget"
	CategoryBank       Category = "bank"
	CategoryAdjustment Category = "adjustment"
	CategoryFiscal     Category = "fiscal"
	CategorySystem     Category = "system"
	CategorySales      Category = "sales"
	CategoryInventory  Category = "inventory"
	CategoryTicket     Category = "ticket"
)

// ── Notification ────────────────────────────────────────────────

type Notification struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	UserID      *uuid.UUID // nil = tenant-wide
	Category    Category
	Type        string
	Severity    Severity
	Title       string
	Message     string
	RelatedType string
	RelatedID   *uuid.UUID
	ActionURL   string
	ActionLabel string
	Metadata    json.RawMessage
	Source      string
	DedupKey    string
	CreatedAt   time.Time
	// computed
	IsRead bool // for current user
	ReadAt *time.Time
}

type CreateNotificationInput struct {
	TenantID    uuid.UUID
	UserID      *uuid.UUID
	Category    Category
	Type        string
	Severity    Severity
	Title       string
	Message     string
	RelatedType string
	RelatedID   *uuid.UUID
	ActionURL   string
	ActionLabel string
	Metadata    json.RawMessage
	Source      string
	DedupKey    string
}

// ── Alert Rule ──────────────────────────────────────────────────

type RuleType string

const (
	RuleChequeDueSoon      RuleType = "cheque_due_soon"
	RuleChequeOverdue      RuleType = "cheque_overdue"
	RuleBudgetOverrun      RuleType = "budget_overrun"
	RuleUnreconciledBank   RuleType = "unreconciled_bank"
	RuleOpenEntriesAged    RuleType = "open_entries_aged"
	RulePendingAdjustments RuleType = "pending_adjustments"
	RuleInvoiceOverdue     RuleType = "invoice_overdue"
	RuleLowStock           RuleType = "low_stock"
)

type Schedule string

const (
	ScheduleDaily   Schedule = "daily"
	ScheduleWeekly  Schedule = "weekly"
	ScheduleOnEvent Schedule = "on_event"
)

type AlertRule struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Name        string
	Description string
	RuleType    RuleType
	Params      json.RawMessage // depends on rule_type
	Schedule    Schedule
	LastRunAt   *time.Time
	NextRunAt   *time.Time
	IsActive    bool
	Severity    Severity
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CreatedBy   *uuid.UUID
}

type CreateAlertRuleInput struct {
	TenantID    uuid.UUID
	Name        string
	Description string
	RuleType    RuleType
	Params      json.RawMessage
	Schedule    Schedule
	IsActive    bool
	Severity    Severity
	CreatedBy   uuid.UUID
}

type UpdateAlertRuleInput struct {
	Name        string
	Description string
	Params      json.RawMessage
	Schedule    Schedule
	IsActive    bool
	Severity    Severity
}

// ── Filters ─────────────────────────────────────────────────────

type NotificationListFilters struct {
	UserID     uuid.UUID
	OnlyUnread bool
	Category   *Category
	Limit      int
	Before     *time.Time
}

// ── Repository ──────────────────────────────────────────────────

type Repository interface {
	// Notifications
	Create(ctx context.Context, in *CreateNotificationInput) (*Notification, error)
	// CreateIfNotDeduped — اگر dedup_key در ۲۴ ساعت اخیر وجود ندارد، می‌سازد
	CreateIfNotDeduped(ctx context.Context, in *CreateNotificationInput, dedupWindow time.Duration) (*Notification, bool, error)
	List(ctx context.Context, tenantID uuid.UUID, filters NotificationListFilters) ([]*Notification, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Notification, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	CountUnread(ctx context.Context, tenantID, userID uuid.UUID) (int, error)

	// Read state
	MarkRead(ctx context.Context, notificationID, userID uuid.UUID) error
	MarkAllRead(ctx context.Context, tenantID, userID uuid.UUID) error

	// Alert Rules
	CreateRule(ctx context.Context, in *CreateAlertRuleInput) (*AlertRule, error)
	GetRule(ctx context.Context, tenantID, id uuid.UUID) (*AlertRule, error)
	UpdateRule(ctx context.Context, tenantID, id uuid.UUID, in *UpdateAlertRuleInput) (*AlertRule, error)
	DeleteRule(ctx context.Context, tenantID, id uuid.UUID) error
	ListRules(ctx context.Context, tenantID uuid.UUID) ([]*AlertRule, error)

	// Scheduler — قوانینی که باید الان اجرا شوند
	ListDueRules(ctx context.Context, now time.Time) ([]*AlertRule, error)
	MarkRuleRun(ctx context.Context, id uuid.UUID, lastRun, nextRun time.Time) error
}

// ── Rule Param Types (typed wrappers) ────────────────────────────

type ChequeDueSoonParams struct {
	DaysAhead int `json:"days_ahead"`
}

type BudgetOverrunParams struct {
	ThresholdPct int `json:"threshold_pct"`
}

type OpenEntriesAgedParams struct {
	AgedDays int `json:"aged_days"`
}

// InvoiceOverdueParams — فاکتورهای فروش که سررسید آن‌ها گذشته و کامل پرداخت نشده‌اند
type InvoiceOverdueParams struct {
	GraceDays int `json:"grace_days"` // مهلت پس از سررسید (پیش‌فرض ۰)
}

// LowStockParams — کالاهایی که موجودی آن‌ها به نقطه‌ی سفارش رسیده است
type LowStockParams struct {
	// آستانه از روی reorder_point خود کالا خوانده می‌شود؛ این فقط سقف تعداد اعلان است
	MaxItems int `json:"max_items"`
}
