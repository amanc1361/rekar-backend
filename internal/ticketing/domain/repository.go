package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// TicketRepository — دسترسی به تیکت‌ها. همه‌ی متدها tenant_id را در شرط
// دارند؛ هیچ کوئری‌ای بدون tenant اجرا نمی‌شود (جز صف پشتیبانی سامانه که
// عمداً بین شرکت‌ها است و فقط از پنل ادمین صدا زده می‌شود).
type TicketRepository interface {
	Create(ctx context.Context, t *Ticket, firstMessage *Message, watchers []uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Ticket, error)
	// GetByIDAnyTenant برای پنل ادمین پلتفرم (تیکت scope=platform)
	GetByIDAnyTenant(ctx context.Context, id uuid.UUID) (*Ticket, error)
	List(ctx context.Context, tenantID uuid.UUID, f ListFilter) ([]Ticket, int, error)
	// ListPlatform صف پشتیبانی سامانه بین همه‌ی شرکت‌ها
	ListPlatform(ctx context.Context, f ListFilter) ([]Ticket, int, error)
	Update(ctx context.Context, tenantID uuid.UUID, t *Ticket) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	Stats(ctx context.Context, tenantID uuid.UUID, from, to *time.Time) (*Stats, error)
	AgentStats(ctx context.Context, tenantID uuid.UUID, from, to *time.Time) ([]AgentStat, error)
	// CountOpenForUser برای نشان‌دادن تعداد تیکت باز در منو
	CountOpenForUser(ctx context.Context, tenantID, userID uuid.UUID) (int, error)
}

type MessageRepository interface {
	Add(ctx context.Context, m *Message) error
	ListByTicket(ctx context.Context, tenantID, ticketID uuid.UUID, includeInternal bool) ([]Message, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
}

type AttachmentRepository interface {
	Add(ctx context.Context, a *Attachment) error
	ListByTicket(ctx context.Context, tenantID, ticketID uuid.UUID) ([]Attachment, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Attachment, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
}

type ParticipantRepository interface {
	Add(ctx context.Context, p *Participant) error
	ListByTicket(ctx context.Context, tenantID, ticketID uuid.UUID) ([]Participant, error)
	Remove(ctx context.Context, tenantID, ticketID, userID uuid.UUID) error
	UserIDs(ctx context.Context, tenantID, ticketID uuid.UUID) ([]uuid.UUID, error)
}

type EventRepository interface {
	Add(ctx context.Context, e *Event) error
	ListByTicket(ctx context.Context, tenantID, ticketID uuid.UUID) ([]Event, error)
}

type DepartmentRepository interface {
	Create(ctx context.Context, d *Department) error
	Update(ctx context.Context, d *Department) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Department, error)
	List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]Department, error)
	AddMember(ctx context.Context, m *DepartmentMember) error
	RemoveMember(ctx context.Context, tenantID, departmentID, userID uuid.UUID) error
	ListMembers(ctx context.Context, tenantID, departmentID uuid.UUID) ([]DepartmentMember, error)
}

type CategoryRepository interface {
	Create(ctx context.Context, c *Category) error
	Update(ctx context.Context, c *Category) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Category, error)
	List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]Category, error)
}

type SLARepository interface {
	Create(ctx context.Context, p *SLAPolicy) error
	Update(ctx context.Context, p *SLAPolicy) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	List(ctx context.Context, tenantID uuid.UUID) ([]SLAPolicy, error)
}

// Notifier — قرارداد حداقلی با سیستم اعلان.
//
// عمداً اینترفیس را اینجا تعریف می‌کنیم (نه import ماژول notification) تا
// جهت وابستگی به بیرون نشکند؛ آداپتور آن در container بسته می‌شود.
type Notifier interface {
	NotifyUser(ctx context.Context, tenantID, userID uuid.UUID, title, message, actionURL string) error
}
