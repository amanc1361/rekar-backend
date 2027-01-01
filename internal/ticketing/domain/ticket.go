// Package domain — موجودیت‌های ماژول تیکتینگ و قواعد کسب‌وکار خالصِ آن.
//
// این لایه هیچ وابستگی بیرونی ندارد (نه pgx، نه http) تا قواعدی مثل گذار
// وضعیت و محاسبه‌ی SLA بدون دیتابیس قابل تست باشند.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// ── ثابت‌ها ──────────────────────────────────────────────────────

// Scope — تیکت داخل شرکت است یا با پشتیبانی خودِ سامانه.
type Scope string

const (
	ScopeInternal Scope = "internal" // بین اعضای همان شرکت
	ScopePlatform Scope = "platform" // شرکت ↔ پشتیبانی سامانه
)

// Type — کاربرد تیکت. چرخه‌ی همه یکی است و فقط سیاست دسترسی فرق می‌کند.
type Type string

const (
	TypeSupport         Type = "support"          // پشتیبانی کاربر
	TypeInternalRequest Type = "internal_request" // درخواست داخلی
	TypeComplaint       Type = "complaint"        // اعتراض و شکایت
	TypeViolationReport Type = "violation_report" // گزارش تخلف
	TypeUserMessage     Type = "user_message"     // گفتگوی کنترل‌شده‌ی کاربر↔کاربر
)

// Status — وضعیت تیکت.
//
//	new               ثبت شده، هنوز کسی برنداشته
//	open              در حال بررسی توسط کارشناس
//	pending_requester منتظر پاسخ درخواست‌دهنده
//	answered          کارشناس پاسخ داده
//	resolved          حل شده (هنوز قابل بازگشایی)
//	closed            بسته‌ی نهایی
type Status string

const (
	StatusNew              Status = "new"
	StatusOpen             Status = "open"
	StatusPendingRequester Status = "pending_requester"
	StatusAnswered         Status = "answered"
	StatusResolved         Status = "resolved"
	StatusClosed           Status = "closed"
)

// Priority — اولویت تیکت که SLA از روی آن انتخاب می‌شود.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityNormal Priority = "normal"
	PriorityHigh   Priority = "high"
	PriorityUrgent Priority = "urgent"
)

// Visibility — پیام عمومی (درخواست‌دهنده می‌بیند) یا یادداشت داخلی کارشناسان.
type Visibility string

const (
	VisibilityPublic   Visibility = "public"
	VisibilityInternal Visibility = "internal"
)

// ActorKind — نویسنده‌ی پیام/رویداد از کدام دنیاست.
type ActorKind string

const (
	ActorUser          ActorKind = "user"
	ActorPlatformAdmin ActorKind = "platform_admin"
	ActorSystem        ActorKind = "system"
)

// ParticipantRole — نقش یک کاربر در یک تیکت.
type ParticipantRole string

const (
	RoleRequester ParticipantRole = "requester"
	RoleAssignee  ParticipantRole = "assignee"
	RoleRecipient ParticipantRole = "recipient"
	RoleWatcher   ParticipantRole = "watcher"
)

// EventType — انواع رویدادِ تاریخچه.
const (
	EventCreated        = "created"
	EventStatusChanged  = "status_changed"
	EventAssigned       = "assigned"
	EventReferred       = "referred"
	EventPriorityChange = "priority_changed"
	EventReplied        = "replied"
	EventInternalNote   = "internal_note"
	EventParticipantAdd = "participant_added"
	EventReopened       = "reopened"
	EventRated          = "rated"
	EventRelatedLinked  = "related_linked"
)

// ── موجودیت‌ها ───────────────────────────────────────────────────

type Department struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Code        string
	Name        string
	Description string
	LeadUserID  *uuid.UUID
	SortOrder   int
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// محاسبه‌شده
	LeadName    string
	MemberCount int
}

type DepartmentMember struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	DepartmentID uuid.UUID
	UserID       uuid.UUID
	UserName     string
	CreatedAt    time.Time
}

type Category struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Code         string
	Name         string
	Description  string
	DepartmentID *uuid.UUID
	SortOrder    int
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
	// محاسبه‌شده
	DepartmentName string
}

type SLAPolicy struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	Name              string
	CategoryID        *uuid.UUID
	Priority          *Priority
	FirstResponseMins int
	ResolutionMins    int
	IsActive          bool
	CreatedAt         time.Time
	UpdatedAt         time.Time
	// محاسبه‌شده
	CategoryName string
}

type Ticket struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	TicketNumber int
	Scope        Scope
	TicketType   Type
	Subject      string
	Status       Status
	Priority     Priority

	CategoryID   *uuid.UUID
	DepartmentID *uuid.UUID

	RequesterID     uuid.UUID
	AssigneeID      *uuid.UUID
	RecipientID     *uuid.UUID
	PlatformAdminID *uuid.UUID

	RelatedType  string
	RelatedID    *uuid.UUID
	RelatedLabel string

	SLAPolicyID      *uuid.UUID
	FirstResponseDue *time.Time
	ResolutionDue    *time.Time
	FirstResponseAt  *time.Time
	ResolvedAt       *time.Time
	ClosedAt         *time.Time
	LastActivityAt   time.Time
	ReopenedCount    int

	Rating        *int
	RatingComment string

	IsPrivate bool
	CreatedBy uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time

	// محاسبه‌شده (join)
	CategoryName   string
	DepartmentName string
	RequesterName  string
	AssigneeName   string
	RecipientName  string
	MessageCount   int
	TenantName     string // فقط برای صف پشتیبانی سامانه
}

type Message struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	TicketID      uuid.UUID
	AuthorID      *uuid.UUID
	AuthorAdminID *uuid.UUID
	AuthorKind    ActorKind
	Body          string
	Visibility    Visibility
	CreatedAt     time.Time
	EditedAt      *time.Time
	// محاسبه‌شده
	AuthorName  string
	Attachments []Attachment
}

type Attachment struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	TicketID  uuid.UUID
	MessageID *uuid.UUID
	FileURL   string
	// StorageKey — کلید شیء در storage؛ ردیف‌های قدیمی خالی‌اند و کلیدشان
	// از FileURL درمی‌آید. هیچ‌کدام به کاربر داده نمی‌شود.
	StorageKey  string
	FileName    string
	ContentType string
	SizeBytes   int64
	UploadedBy  *uuid.UUID
	CreatedAt   time.Time
}

type Participant struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	TicketID  uuid.UUID
	UserID    uuid.UUID
	Role      ParticipantRole
	CreatedAt time.Time
	// محاسبه‌شده
	UserName string
}

type Event struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	TicketID     uuid.UUID
	ActorID      *uuid.UUID
	ActorAdminID *uuid.UUID
	ActorKind    ActorKind
	EventType    string
	FromValue    string
	ToValue      string
	Note         string
	Metadata     []byte
	CreatedAt    time.Time
	// محاسبه‌شده
	ActorName string
}

// ── ورودی‌ها ─────────────────────────────────────────────────────

type CreateTicketInput struct {
	TenantID     uuid.UUID
	Scope        Scope
	TicketType   Type
	Subject      string
	Body         string
	Priority     Priority
	CategoryID   *uuid.UUID
	DepartmentID *uuid.UUID
	RecipientID  *uuid.UUID
	RelatedType  string
	RelatedID    *uuid.UUID
	RelatedLabel string
	IsPrivate    bool
	RequesterID  uuid.UUID
	WatcherIDs   []uuid.UUID
}

type UpdateTicketInput struct {
	Subject      *string
	Priority     *Priority
	CategoryID   *uuid.UUID
	DepartmentID *uuid.UUID
	RelatedType  *string
	RelatedID    *uuid.UUID
	RelatedLabel *string
}

type AddMessageInput struct {
	TenantID      uuid.UUID
	TicketID      uuid.UUID
	AuthorID      *uuid.UUID
	AuthorAdminID *uuid.UUID
	AuthorKind    ActorKind
	Body          string
	Visibility    Visibility
}

type ListFilter struct {
	Scope        Scope
	Status       []Status
	Priority     []Priority
	TicketType   Type
	CategoryID   *uuid.UUID
	DepartmentID *uuid.UUID
	AssigneeID   *uuid.UUID
	RequesterID  *uuid.UUID
	// محدودکننده‌ی دسترسی: فقط تیکت‌هایی که این کاربر در آن‌ها نقش دارد
	VisibleToUserID *uuid.UUID
	Search          string
	OverdueOnly     bool
	Unassigned      bool
	From            *time.Time
	To              *time.Time
	Page            int
	PerPage         int
}

// Stats — خروجی گزارش عملکرد پشتیبانی.
type Stats struct {
	Total             int     `json:"total"`
	Open              int     `json:"open"`
	Resolved          int     `json:"resolved"`
	Closed            int     `json:"closed"`
	Unassigned        int     `json:"unassigned"`
	OverdueResponse   int     `json:"overdue_response"`
	OverdueResolution int     `json:"overdue_resolution"`
	AvgFirstRespMins  float64 `json:"avg_first_response_mins"`
	AvgResolutionMins float64 `json:"avg_resolution_mins"`
	SLACompliancePct  float64 `json:"sla_compliance_pct"`
	AvgRating         float64 `json:"avg_rating"`
}

// AgentStat — عملکرد یک کارشناس.
type AgentStat struct {
	UserID            uuid.UUID `json:"user_id"`
	UserName          string    `json:"user_name"`
	Assigned          int       `json:"assigned"`
	Resolved          int       `json:"resolved"`
	AvgFirstRespMins  float64   `json:"avg_first_response_mins"`
	AvgResolutionMins float64   `json:"avg_resolution_mins"`
	AvgRating         float64   `json:"avg_rating"`
}

// ── قواعد خالص ───────────────────────────────────────────────────

// allowedTransitions — گذارهای مجاز وضعیت.
//
// چرا جدول صریح و نه «هر چیزی به هر چیزی»: تیکت بسته نباید بی‌سروصدا به
// «در حال بررسی» برگردد؛ بازگشایی یک رویداد جداست که شمارنده‌ی
// reopened_count را بالا می‌برد و در تاریخچه ثبت می‌شود.
var allowedTransitions = map[Status][]Status{
	StatusNew:              {StatusOpen, StatusPendingRequester, StatusAnswered, StatusResolved, StatusClosed},
	StatusOpen:             {StatusPendingRequester, StatusAnswered, StatusResolved, StatusClosed},
	StatusPendingRequester: {StatusOpen, StatusAnswered, StatusResolved, StatusClosed},
	StatusAnswered:         {StatusOpen, StatusPendingRequester, StatusResolved, StatusClosed},
	StatusResolved:         {StatusOpen, StatusClosed}, // بازگشایی یا بستن نهایی
	StatusClosed:           {StatusOpen},               // فقط بازگشایی
}

// CanTransition می‌گوید آیا گذار از یک وضعیت به وضعیت دیگر مجاز است.
func CanTransition(from, to Status) bool {
	if from == to {
		return false
	}
	for _, s := range allowedTransitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// IsReopen — آیا این گذار «بازگشایی» محسوب می‌شود.
func IsReopen(from, to Status) bool {
	return (from == StatusResolved || from == StatusClosed) && to == StatusOpen
}

// IsTerminal — تیکت به پایان رسیده است.
func (s Status) IsTerminal() bool { return s == StatusResolved || s == StatusClosed }

// MatchSLA — از میان سیاست‌های یک شرکت، دقیق‌ترین تطابق را برمی‌گرداند.
//
// اولویت تطابق: (دسته + اولویت) > (دسته) > (اولویت) > عمومی.
// اگر هیچ سیاستی نخورد، nil برمی‌گردد و تیکت بدون سررسید می‌ماند.
func MatchSLA(policies []SLAPolicy, categoryID *uuid.UUID, priority Priority) *SLAPolicy {
	var best *SLAPolicy
	bestScore := -1

	for i := range policies {
		p := &policies[i]
		if !p.IsActive {
			continue
		}

		catMatch := p.CategoryID == nil || (categoryID != nil && *p.CategoryID == *categoryID)
		prioMatch := p.Priority == nil || *p.Priority == priority
		if !catMatch || !prioMatch {
			continue
		}

		score := 0
		if p.CategoryID != nil {
			score += 2
		}
		if p.Priority != nil {
			score++
		}
		if score > bestScore {
			bestScore, best = score, p
		}
	}
	return best
}

// SLADue سررسید پاسخ اول و حل را از لحظه‌ی ثبت حساب می‌کند.
func SLADue(p *SLAPolicy, from time.Time) (firstResponse, resolution *time.Time) {
	if p == nil {
		return nil, nil
	}
	fr := from.Add(time.Duration(p.FirstResponseMins) * time.Minute)
	rs := from.Add(time.Duration(p.ResolutionMins) * time.Minute)
	return &fr, &rs
}

// IsResponseOverdue — پاسخ اول از سررسید گذشته و هنوز داده نشده.
func (t *Ticket) IsResponseOverdue(now time.Time) bool {
	if t.FirstResponseAt != nil || t.FirstResponseDue == nil || t.Status.IsTerminal() {
		return false
	}
	return now.After(*t.FirstResponseDue)
}

// IsResolutionOverdue — تیکت از سررسید حل گذشته و هنوز حل نشده.
func (t *Ticket) IsResolutionOverdue(now time.Time) bool {
	if t.ResolutionDue == nil || t.Status.IsTerminal() {
		return false
	}
	return now.After(*t.ResolutionDue)
}

// CanUserView — آیا این کاربر اجازه‌ی دیدن تیکت را دارد.
//
// manageAll یعنی کاربر مجوز مدیریتی «همه‌ی تیکت‌های شرکت» را دارد.
// تیکت خصوصی (مثل شکایت یا گفتگوی دو کاربر) فقط برای شرکت‌کنندگان است؛
// بدون این قید، یک گزارش تخلف برای همه‌ی همکاران قابل خواندن می‌شد.
func (t *Ticket) CanUserView(userID uuid.UUID, manageAll bool, participantIDs []uuid.UUID) bool {
	if t.RequesterID == userID || t.CreatedBy == userID {
		return true
	}
	if t.AssigneeID != nil && *t.AssigneeID == userID {
		return true
	}
	if t.RecipientID != nil && *t.RecipientID == userID {
		return true
	}
	for _, id := range participantIDs {
		if id == userID {
			return true
		}
	}
	if t.IsPrivate {
		return false
	}
	return manageAll
}
