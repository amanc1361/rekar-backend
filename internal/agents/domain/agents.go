package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Sales Agent
// ════════════════════════════════════════════════════════════════

type AgentType string

const (
	AgentSalesRep AgentType = "sales_rep"
	AgentVisitor  AgentType = "visitor"
	AgentMarketer AgentType = "marketer"
)

type AgentStatus string

const (
	AgentActive   AgentStatus = "active"
	AgentInactive AgentStatus = "inactive"
)

type CommissionType string

const (
	CommissionPercentage CommissionType = "percentage"
	CommissionFixed      CommissionType = "fixed"
	CommissionMixed      CommissionType = "mixed"
)

type CommissionBase string

const (
	BaseGross     CommissionBase = "gross"     // قبل از تخفیف
	BaseNet       CommissionBase = "net"       // پس از تخفیف، قبل از مالیات
	BaseCollected CommissionBase = "collected" // پس از وصول
)

type SalesAgent struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	UserID       *uuid.UUID
	Code         string
	FullName     string
	NationalCode string
	Phone        string
	Email        string
	Address      string

	AgentType            AgentType
	Territory            string
	CanIssueInvoices     bool
	VisitAllowancePerDay *decimal.Decimal

	DefaultCommissionType  CommissionType
	DefaultCommissionRate  *decimal.Decimal
	DefaultFixedPerInvoice *decimal.Decimal
	DefaultCommissionBase  CommissionBase

	MarketerValidityMonths *int

	Status   AgentStatus
	HireDate *time.Time
	Notes    string

	CreatedAt time.Time
	CreatedBy *uuid.UUID
	UpdatedAt time.Time
}

type CreateAgentInput struct {
	TenantID     uuid.UUID
	UserID       *uuid.UUID
	Code         string
	FullName     string
	NationalCode string
	Phone        string
	Email        string
	Address      string

	AgentType            AgentType
	Territory            string
	CanIssueInvoices     bool
	VisitAllowancePerDay *decimal.Decimal

	DefaultCommissionType  CommissionType
	DefaultCommissionRate  *decimal.Decimal
	DefaultFixedPerInvoice *decimal.Decimal
	DefaultCommissionBase  CommissionBase

	MarketerValidityMonths *int

	Status    AgentStatus
	HireDate  *time.Time
	Notes     string
	CreatedBy uuid.UUID
}

type UpdateAgentInput struct {
	UserID       *uuid.UUID
	FullName     string
	NationalCode string
	Phone        string
	Email        string
	Address      string

	Territory            string
	CanIssueInvoices     bool
	VisitAllowancePerDay *decimal.Decimal

	DefaultCommissionType  CommissionType
	DefaultCommissionRate  *decimal.Decimal
	DefaultFixedPerInvoice *decimal.Decimal
	DefaultCommissionBase  CommissionBase

	MarketerValidityMonths *int

	Status   AgentStatus
	HireDate *time.Time
	Notes    string
}

type AgentFilters struct {
	AgentType  *AgentType
	OnlyActive bool
	Search     string
}

// ════════════════════════════════════════════════════════════════
// Commission Rule
// ════════════════════════════════════════════════════════════════

type RuleScope string

const (
	ScopeAll      RuleScope = "all"
	ScopeCategory RuleScope = "category"
	ScopeProduct  RuleScope = "product"
	ScopeCustomer RuleScope = "customer"
)

type CommissionRule struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	AgentID        uuid.UUID
	Scope          RuleScope
	ScopeID        *uuid.UUID
	CommissionType CommissionType
	Rate           *decimal.Decimal
	FixedAmount    *decimal.Decimal
	Base           CommissionBase
	Priority       int
	IsActive       bool
	Notes          string
	CreatedAt      time.Time
}

type UpsertRuleInput struct {
	TenantID       uuid.UUID
	AgentID        uuid.UUID
	Scope          RuleScope
	ScopeID        *uuid.UUID
	CommissionType CommissionType
	Rate           *decimal.Decimal
	FixedAmount    *decimal.Decimal
	Base           CommissionBase
	Priority       int
	IsActive       bool
	Notes          string
}

// ════════════════════════════════════════════════════════════════
// Commission
// ════════════════════════════════════════════════════════════════

type CommissionStatus string

const (
	CommissionPending   CommissionStatus = "pending"
	CommissionApproved  CommissionStatus = "approved"
	CommissionPaid      CommissionStatus = "paid"
	CommissionCancelled CommissionStatus = "cancelled"
)

type Commission struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	AgentID         uuid.UUID
	SalesDocumentID uuid.UUID

	AgentTypeSnapshot string
	AgentCodeSnapshot string
	AgentNameSnapshot string

	BaseAmount       decimal.Decimal
	SharePercent     decimal.Decimal
	CommissionType   CommissionType
	Rate             *decimal.Decimal
	FixedAmount      *decimal.Decimal
	Base             CommissionBase // Phase 3.2: snapshot از پایه‌ی محاسبه
	CalculatedAmount decimal.Decimal

	Status           CommissionStatus
	ApprovedAt       *time.Time
	ApprovedBy       *uuid.UUID
	PaidAt           *time.Time
	PaidBy           *uuid.UUID
	PaymentJournalID *uuid.UUID
	Notes            string

	CreatedAt time.Time
	UpdatedAt time.Time
}

// AgentShare — برای split commission روی یک فاکتور
type AgentShare struct {
	AgentID      uuid.UUID
	SharePercent decimal.Decimal // 0-100; مجموع باید =100
}

type CreateCommissionsForDocInput struct {
	TenantID        uuid.UUID
	SalesDocumentID uuid.UUID
	Shares          []AgentShare // اگر empty باشد، فقط primary agent استفاده می‌شود
	// Phase 3.2: amounts بر حسب پایه‌ی محاسبه
	// engine بر اساس rule.Base یکی از این سه را انتخاب می‌کند
	GrossAmount decimal.Decimal // قبل از تخفیف
	NetAmount   decimal.Decimal // پس از تخفیف، قبل از مالیات (subtotal)
	TotalAmount decimal.Decimal // کل فاکتور با مالیات (برای base=collected هم پایه net است؛
	//                              این صرفاً برای مرجع نگه‌داری می‌شود)
	// Legacy: اگر فقط BaseAmount داده شود، هر سه به همین مقدار ست می‌شوند
	BaseAmount  decimal.Decimal
	ProductIDs  []uuid.UUID // برای resolve قواعد per-product
	CategoryIDs []uuid.UUID // برای resolve قواعد per-category
	CustomerID  uuid.UUID
}

type CommissionFilters struct {
	AgentID  *uuid.UUID
	Status   *CommissionStatus
	Base     *CommissionBase // Phase 3.2: filter by base
	FromDate *time.Time
	ToDate   *time.Time
	Search   string
}

// ════════════════════════════════════════════════════════════════
// Marketer Attribution
// ════════════════════════════════════════════════════════════════

type AttributionStatus string

const (
	AttribActive  AttributionStatus = "active"
	AttribExpired AttributionStatus = "expired"
	AttribRevoked AttributionStatus = "revoked"
)

type MarketerAttribution struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	MarketerAgentID uuid.UUID
	CustomerID      uuid.UUID
	AttributedAt    time.Time
	ValidUntil      time.Time
	Status          AttributionStatus
	Notes           string
	CreatedAt       time.Time
	CreatedBy       *uuid.UUID

	// computed
	MarketerName string
	CustomerName string
}

type CreateAttributionInput struct {
	TenantID        uuid.UUID
	MarketerAgentID uuid.UUID
	CustomerID      uuid.UUID
	AttributedAt    time.Time
	Notes           string
	CreatedBy       uuid.UUID
}

// ════════════════════════════════════════════════════════════════
// Visit Log
// ════════════════════════════════════════════════════════════════

type VisitOutcome string

const (
	OutcomeOrderPlaced VisitOutcome = "order_placed"
	OutcomeNoOrder     VisitOutcome = "no_order"
	OutcomeNotPresent  VisitOutcome = "not_present"
	OutcomeRescheduled VisitOutcome = "rescheduled"
	OutcomeCancelled   VisitOutcome = "cancelled"
)

type VisitLog struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	AgentID           uuid.UUID
	CustomerID        uuid.UUID
	VisitDate         time.Time
	VisitTime         *time.Time
	DurationMinutes   *int
	Outcome           VisitOutcome
	RelatedSalesDocID *uuid.UUID
	Notes             string
	LocationAddress   string
	CreatedAt         time.Time
	CreatedBy         *uuid.UUID

	// Phase 4.3: GPS coordinates
	Latitude           *decimal.Decimal
	Longitude          *decimal.Decimal
	AccuracyMeters     *int
	LocationRecordedAt *time.Time

	// computed
	AgentName    string
	CustomerName string
}

type CreateVisitInput struct {
	TenantID          uuid.UUID
	AgentID           uuid.UUID
	CustomerID        uuid.UUID
	VisitDate         time.Time
	VisitTime         *time.Time
	DurationMinutes   *int
	Outcome           VisitOutcome
	RelatedSalesDocID *uuid.UUID
	Notes             string
	LocationAddress   string
	CreatedBy         uuid.UUID

	// Phase 4.3: GPS coordinates (optional)
	Latitude           *decimal.Decimal
	Longitude          *decimal.Decimal
	AccuracyMeters     *int
	LocationRecordedAt *time.Time
}

type VisitFilters struct {
	AgentID    *uuid.UUID
	CustomerID *uuid.UUID
	Outcome    *VisitOutcome
	FromDate   *time.Time
	ToDate     *time.Time
	Limit      int
}

// ════════════════════════════════════════════════════════════════
// Repository
// ════════════════════════════════════════════════════════════════

type Repository interface {
	// Agents
	CreateAgent(ctx context.Context, in *CreateAgentInput) (*SalesAgent, error)
	GetAgent(ctx context.Context, tenantID, id uuid.UUID) (*SalesAgent, error)
	UpdateAgent(ctx context.Context, tenantID, id uuid.UUID, in *UpdateAgentInput) (*SalesAgent, error)
	DeleteAgent(ctx context.Context, tenantID, id uuid.UUID) error
	ListAgents(ctx context.Context, tenantID uuid.UUID, filters AgentFilters) ([]*SalesAgent, error)

	// Commission Rules
	UpsertRule(ctx context.Context, in *UpsertRuleInput) (*CommissionRule, error)
	DeleteRule(ctx context.Context, tenantID, id uuid.UUID) error
	ListRulesByAgent(ctx context.Context, tenantID, agentID uuid.UUID) ([]*CommissionRule, error)
	// FindMatchingRules — قواعد مرتبط با یک محصول/دسته/مشتری برای یک agent
	FindMatchingRules(ctx context.Context, tenantID, agentID uuid.UUID,
		productID, categoryID *uuid.UUID, customerID uuid.UUID) ([]*CommissionRule, error)

	// Commissions
	CreateCommission(ctx context.Context, c *Commission) (*Commission, error)
	GetCommission(ctx context.Context, tenantID, id uuid.UUID) (*Commission, error)
	UpdateCommissionStatus(ctx context.Context, tenantID, id uuid.UUID,
		status CommissionStatus, byUser uuid.UUID, paymentJournalID *uuid.UUID) error
	ListCommissions(ctx context.Context, tenantID uuid.UUID, filters CommissionFilters) ([]*Commission, error)
	ListCommissionsByDoc(ctx context.Context, tenantID, docID uuid.UUID) ([]*Commission, error)
	// Phase 3.2: فقط pending هایی که base=collected دارند (برای auto-approve روی payment)
	ListPendingCollectedByDoc(ctx context.Context, tenantID, docID uuid.UUID) ([]*Commission, error)
	DeleteCommissionsByDoc(ctx context.Context, tenantID, docID uuid.UUID) error // وقتی doc void می‌شود

	// Attributions
	CreateAttribution(ctx context.Context, in *CreateAttributionInput) (*MarketerAttribution, error)
	GetAttribution(ctx context.Context, tenantID, id uuid.UUID) (*MarketerAttribution, error)
	RevokeAttribution(ctx context.Context, tenantID, id uuid.UUID) error
	ListAttributions(ctx context.Context, tenantID uuid.UUID, marketerID, customerID *uuid.UUID) ([]*MarketerAttribution, error)
	// FindActiveAttribution — برای یک مشتری در یک تاریخ خاص
	FindActiveAttribution(ctx context.Context, tenantID, customerID uuid.UUID,
		atDate time.Time) (*MarketerAttribution, error)

	// Visits
	CreateVisit(ctx context.Context, in *CreateVisitInput) (*VisitLog, error)
	GetVisit(ctx context.Context, tenantID, id uuid.UUID) (*VisitLog, error)
	DeleteVisit(ctx context.Context, tenantID, id uuid.UUID) error
	ListVisits(ctx context.Context, tenantID uuid.UUID, filters VisitFilters) ([]*VisitLog, error)

	// Stats
	CountVisitsByDateRange(ctx context.Context, tenantID, agentID uuid.UUID,
		from, to time.Time) (total, withOrder int, err error)
}
