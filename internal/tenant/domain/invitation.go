package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// InvitationChannel روش ارسال دعوت‌نامه
type InvitationChannel string

const (
	InvitationChannelSMS   InvitationChannel = "sms"
	InvitationChannelEmail InvitationChannel = "email"
)

// TenantInvitation دعوت‌نامه برای کاربری که هنوز در سیستم نیست
type TenantInvitation struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	InvitedBy        uuid.UUID
	Phone            string // اختیاری
	Email            string // اختیاری — حداقل یکی از این دو
	FullName         string
	Channel          InvitationChannel
	Token            string
	ExpiresAt        time.Time
	AcceptedAt       *time.Time
	AcceptedByUserID *uuid.UUID
	RevokedAt        *time.Time
	CreatedAt        time.Time
	// RoleIDs — نقش‌های کاربر پس از پذیرش دعوت (انتخاب اجباری هنگام دعوت)
	RoleIDs []uuid.UUID
}

// IsValid آیا دعوت‌نامه قابل پذیرش است
func (i *TenantInvitation) IsValid() bool {
	return i.AcceptedAt == nil &&
		i.RevokedAt == nil &&
		time.Now().Before(i.ExpiresAt)
}

// IsExpired
func (i *TenantInvitation) IsExpired() bool {
	return time.Now().After(i.ExpiresAt)
}

// CreateInvitationInput
type CreateInvitationInput struct {
	TenantID  uuid.UUID
	InvitedBy uuid.UUID
	Phone     string
	Email     string
	FullName  string
	Channel   InvitationChannel
	Token     string
	ExpiresAt time.Time
	RoleIDs   []uuid.UUID
}

// InvitationRepository
type InvitationRepository interface {
	Create(ctx context.Context, in *CreateInvitationInput) (*TenantInvitation, error)
	GetByToken(ctx context.Context, token string) (*TenantInvitation, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*TenantInvitation, error)
	// FindActiveByPhone برای جلوگیری از دعوت تکراری به یک شرکت
	FindActiveByPhone(ctx context.Context, tenantID uuid.UUID, phone string) (*TenantInvitation, error)
	FindActiveByEmail(ctx context.Context, tenantID uuid.UUID, email string) (*TenantInvitation, error)
	List(ctx context.Context, tenantID uuid.UUID, includeAccepted bool) ([]*TenantInvitation, error)
	// MarkAccepted دعوت‌نامه را به‌عنوان پذیرفته‌شده علامت می‌زند
	MarkAccepted(ctx context.Context, id, userID uuid.UUID) error
	// Renew — توکن و مهلت تازه برای دعوت پذیرفته‌نشده و لغونشده (حتی منقضی‌شده)
	Renew(ctx context.Context, id, tenantID uuid.UUID, token string, expiresAt time.Time) (*TenantInvitation, error)
	// Revoke حذف نرم (cancel توسط مدیر)
	Revoke(ctx context.Context, id, tenantID uuid.UUID) error
}
