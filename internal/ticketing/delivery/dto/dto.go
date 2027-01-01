// Package dto — قرارداد JSON ماژول تیکتینگ با فرانت‌اند.
package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/ticketing/domain"
)

// ── درخواست‌ها ───────────────────────────────────────────────────

type CreateTicketRequest struct {
	Scope        string      `json:"scope"`       // internal (پیش‌فرض) | platform
	TicketType   string      `json:"ticket_type"` // support | internal_request | complaint | violation_report | user_message
	Subject      string      `json:"subject" validate:"required,min=3,max=200"`
	Body         string      `json:"body" validate:"required,min=2"`
	Priority     string      `json:"priority"`
	CategoryID   *uuid.UUID  `json:"category_id"`
	DepartmentID *uuid.UUID  `json:"department_id"`
	RecipientID  *uuid.UUID  `json:"recipient_id"`
	RelatedType  string      `json:"related_type"`
	RelatedID    *uuid.UUID  `json:"related_id"`
	RelatedLabel string      `json:"related_label"`
	IsPrivate    bool        `json:"is_private"`
	WatcherIDs   []uuid.UUID `json:"watcher_ids"`
}

type UpdateTicketRequest struct {
	Subject      *string    `json:"subject"`
	Priority     *string    `json:"priority"`
	CategoryID   *uuid.UUID `json:"category_id"`
	DepartmentID *uuid.UUID `json:"department_id"`
	RelatedType  *string    `json:"related_type"`
	RelatedID    *uuid.UUID `json:"related_id"`
	RelatedLabel *string    `json:"related_label"`
}

type ReplyRequest struct {
	Body       string `json:"body" validate:"required,min=1"`
	IsInternal bool   `json:"is_internal"`
}

type ChangeStatusRequest struct {
	Status string `json:"status" validate:"required"`
	Note   string `json:"note"`
}

type AssignRequest struct {
	AssigneeID   *uuid.UUID `json:"assignee_id"`
	DepartmentID *uuid.UUID `json:"department_id"`
	Note         string     `json:"note"`
}

type ParticipantRequest struct {
	UserID uuid.UUID `json:"user_id" validate:"required"`
}

type RateRequest struct {
	Rating  int    `json:"rating" validate:"required,min=1,max=5"`
	Comment string `json:"comment"`
}

type DepartmentRequest struct {
	Code        string     `json:"code" validate:"required,max=40"`
	Name        string     `json:"name" validate:"required,max=120"`
	Description string     `json:"description"`
	LeadUserID  *uuid.UUID `json:"lead_user_id"`
	SortOrder   int        `json:"sort_order"`
	IsActive    *bool      `json:"is_active"`
}

type CategoryRequest struct {
	Code         string     `json:"code" validate:"required,max=40"`
	Name         string     `json:"name" validate:"required,max=120"`
	Description  string     `json:"description"`
	DepartmentID *uuid.UUID `json:"department_id"`
	SortOrder    int        `json:"sort_order"`
	IsActive     *bool      `json:"is_active"`
}

type SLARequest struct {
	Name              string     `json:"name" validate:"required,max=120"`
	CategoryID        *uuid.UUID `json:"category_id"`
	Priority          *string    `json:"priority"`
	FirstResponseMins int        `json:"first_response_mins" validate:"required,min=1"`
	ResolutionMins    int        `json:"resolution_mins" validate:"required,min=1"`
	IsActive          *bool      `json:"is_active"`
}

// ── پاسخ‌ها ──────────────────────────────────────────────────────

type TicketResponse struct {
	ID           uuid.UUID `json:"id"`
	TenantID     uuid.UUID `json:"tenant_id"`
	TenantName   string    `json:"tenant_name,omitempty"`
	TicketNumber int       `json:"ticket_number"`
	Scope        string    `json:"scope"`
	TicketType   string    `json:"ticket_type"`
	Subject      string    `json:"subject"`
	Status       string    `json:"status"`
	Priority     string    `json:"priority"`

	CategoryID     *uuid.UUID `json:"category_id"`
	CategoryName   string     `json:"category_name"`
	DepartmentID   *uuid.UUID `json:"department_id"`
	DepartmentName string     `json:"department_name"`

	RequesterID   uuid.UUID  `json:"requester_id"`
	RequesterName string     `json:"requester_name"`
	AssigneeID    *uuid.UUID `json:"assignee_id"`
	AssigneeName  string     `json:"assignee_name"`
	RecipientID   *uuid.UUID `json:"recipient_id"`
	RecipientName string     `json:"recipient_name"`

	RelatedType  string     `json:"related_type"`
	RelatedID    *uuid.UUID `json:"related_id"`
	RelatedLabel string     `json:"related_label"`

	FirstResponseDue *time.Time `json:"first_response_due"`
	ResolutionDue    *time.Time `json:"resolution_due"`
	FirstResponseAt  *time.Time `json:"first_response_at"`
	ResolvedAt       *time.Time `json:"resolved_at"`
	ClosedAt         *time.Time `json:"closed_at"`
	LastActivityAt   time.Time  `json:"last_activity_at"`
	ReopenedCount    int        `json:"reopened_count"`
	// محاسبه‌شده در سرور تا فرانت لازم نباشد ساعت را حساب کند
	IsResponseOverdue   bool `json:"is_response_overdue"`
	IsResolutionOverdue bool `json:"is_resolution_overdue"`

	Rating        *int   `json:"rating"`
	RatingComment string `json:"rating_comment"`
	MessageCount  int    `json:"message_count"`
	IsPrivate     bool   `json:"is_private"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func ToTicketResponse(t *domain.Ticket) TicketResponse {
	now := time.Now()
	return TicketResponse{
		ID: t.ID, TenantID: t.TenantID, TenantName: t.TenantName,
		TicketNumber: t.TicketNumber, Scope: string(t.Scope), TicketType: string(t.TicketType),
		Subject: t.Subject, Status: string(t.Status), Priority: string(t.Priority),
		CategoryID: t.CategoryID, CategoryName: t.CategoryName,
		DepartmentID: t.DepartmentID, DepartmentName: t.DepartmentName,
		RequesterID: t.RequesterID, RequesterName: t.RequesterName,
		AssigneeID: t.AssigneeID, AssigneeName: t.AssigneeName,
		RecipientID: t.RecipientID, RecipientName: t.RecipientName,
		RelatedType: t.RelatedType, RelatedID: t.RelatedID, RelatedLabel: t.RelatedLabel,
		FirstResponseDue: t.FirstResponseDue, ResolutionDue: t.ResolutionDue,
		FirstResponseAt: t.FirstResponseAt, ResolvedAt: t.ResolvedAt, ClosedAt: t.ClosedAt,
		LastActivityAt: t.LastActivityAt, ReopenedCount: t.ReopenedCount,
		IsResponseOverdue:   t.IsResponseOverdue(now),
		IsResolutionOverdue: t.IsResolutionOverdue(now),
		Rating:              t.Rating, RatingComment: t.RatingComment,
		MessageCount: t.MessageCount, IsPrivate: t.IsPrivate,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func ToTicketList(ts []domain.Ticket) []TicketResponse {
	out := make([]TicketResponse, 0, len(ts))
	for i := range ts {
		out = append(out, ToTicketResponse(&ts[i]))
	}
	return out
}

type MessageResponse struct {
	ID         uuid.UUID  `json:"id"`
	TicketID   uuid.UUID  `json:"ticket_id"`
	AuthorID   *uuid.UUID `json:"author_id"`
	AuthorKind string     `json:"author_kind"`
	AuthorName string     `json:"author_name"`
	Body       string     `json:"body"`
	Visibility string     `json:"visibility"`
	CreatedAt  time.Time  `json:"created_at"`
	EditedAt   *time.Time `json:"edited_at"`
}

func ToMessageResponse(m *domain.Message) MessageResponse {
	return MessageResponse{
		ID: m.ID, TicketID: m.TicketID, AuthorID: m.AuthorID,
		AuthorKind: string(m.AuthorKind), AuthorName: m.AuthorName,
		Body: m.Body, Visibility: string(m.Visibility),
		CreatedAt: m.CreatedAt, EditedAt: m.EditedAt,
	}
}

type EventResponse struct {
	ID        uuid.UUID `json:"id"`
	ActorName string    `json:"actor_name"`
	ActorKind string    `json:"actor_kind"`
	EventType string    `json:"event_type"`
	FromValue string    `json:"from_value"`
	ToValue   string    `json:"to_value"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

type ParticipantResponse struct {
	UserID   uuid.UUID `json:"user_id"`
	UserName string    `json:"user_name"`
	Role     string    `json:"role"`
}

type AttachmentResponse struct {
	ID       uuid.UUID `json:"id"`
	TicketID uuid.UUID `json:"ticket_id"`
	// FileURL و DownloadURL هر دو مسیر endpoint دانلود احرازشده‌اند؛
	// URL عمومی فایل دیگر ساخته نمی‌شود (پوشه‌ی پیوست خصوصی است).
	FileURL     string    `json:"file_url"`
	DownloadURL string    `json:"download_url"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

// ThreadResponse — همه‌ی چیزی که صفحه‌ی جزئیات تیکت لازم دارد، در یک پاسخ.
type ThreadResponse struct {
	Ticket       TicketResponse        `json:"ticket"`
	Messages     []MessageResponse     `json:"messages"`
	Events       []EventResponse       `json:"events"`
	Participants []ParticipantResponse `json:"participants"`
	Attachments  []AttachmentResponse  `json:"attachments"`
}

type DepartmentResponse struct {
	ID          uuid.UUID  `json:"id"`
	Code        string     `json:"code"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	LeadUserID  *uuid.UUID `json:"lead_user_id"`
	LeadName    string     `json:"lead_name"`
	MemberCount int        `json:"member_count"`
	SortOrder   int        `json:"sort_order"`
	IsActive    bool       `json:"is_active"`
}

func ToDepartmentResponse(d *domain.Department) DepartmentResponse {
	return DepartmentResponse{
		ID: d.ID, Code: d.Code, Name: d.Name, Description: d.Description,
		LeadUserID: d.LeadUserID, LeadName: d.LeadName, MemberCount: d.MemberCount,
		SortOrder: d.SortOrder, IsActive: d.IsActive,
	}
}

type DepartmentMemberResponse struct {
	UserID   uuid.UUID `json:"user_id"`
	UserName string    `json:"user_name"`
}

type CategoryResponse struct {
	ID             uuid.UUID  `json:"id"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	DepartmentID   *uuid.UUID `json:"department_id"`
	DepartmentName string     `json:"department_name"`
	SortOrder      int        `json:"sort_order"`
	IsActive       bool       `json:"is_active"`
}

func ToCategoryResponse(c *domain.Category) CategoryResponse {
	return CategoryResponse{
		ID: c.ID, Code: c.Code, Name: c.Name, Description: c.Description,
		DepartmentID: c.DepartmentID, DepartmentName: c.DepartmentName,
		SortOrder: c.SortOrder, IsActive: c.IsActive,
	}
}

type SLAResponse struct {
	ID                uuid.UUID  `json:"id"`
	Name              string     `json:"name"`
	CategoryID        *uuid.UUID `json:"category_id"`
	CategoryName      string     `json:"category_name"`
	Priority          *string    `json:"priority"`
	FirstResponseMins int        `json:"first_response_mins"`
	ResolutionMins    int        `json:"resolution_mins"`
	IsActive          bool       `json:"is_active"`
}

func ToSLAResponse(p *domain.SLAPolicy) SLAResponse {
	var prio *string
	if p.Priority != nil {
		s := string(*p.Priority)
		prio = &s
	}
	return SLAResponse{
		ID: p.ID, Name: p.Name, CategoryID: p.CategoryID, CategoryName: p.CategoryName,
		Priority: prio, FirstResponseMins: p.FirstResponseMins,
		ResolutionMins: p.ResolutionMins, IsActive: p.IsActive,
	}
}
