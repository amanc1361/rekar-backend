package domain

import (
	"context"

	"github.com/google/uuid"
)

// TenantRepository CRUD شرکت
type TenantRepository interface {
	Create(ctx context.Context, in *CreateTenantInput) (*Tenant, error)
	GetByID(ctx context.Context, id uuid.UUID) (*Tenant, error)
	Update(ctx context.Context, id uuid.UUID, in *UpdateTenantInput) (*Tenant, error)
	GetSettings(ctx context.Context, tenantID uuid.UUID) (*TenantSettings, error)
	UpdateSettings(ctx context.Context, tenantID uuid.UUID, in *UpdateSettingsInput) (*TenantSettings, error)
	GetActiveModules(ctx context.Context, tenantID uuid.UUID) ([]string, error)
	ListByUserID(ctx context.Context, userID uuid.UUID) ([]*TenantListItem, error)
	// SetOnboarding — ثبت نوع کسب‌وکار، نمای UI و زمان اتمام راه‌اندازی
	SetOnboarding(ctx context.Context, tenantID uuid.UUID, businessType, uiMode string, completed bool) error
	// SetUIMode — سوییچ نمای ساده/کامل
	SetUIMode(ctx context.Context, tenantID uuid.UUID, uiMode string) error
}

// MemberRepository عضویت کاربران در شرکت
type MemberRepository interface {
	AddMember(ctx context.Context, tenantID, userID uuid.UUID) (*TenantMember, error)
	GetMember(ctx context.Context, tenantID, userID uuid.UUID) (*TenantMember, error)
	ListMembers(ctx context.Context, tenantID uuid.UUID, page, perPage int) ([]*TenantMemberWithUser, int64, error)
	RemoveMember(ctx context.Context, tenantID, memberID uuid.UUID) error
	// MemberActivity — نخستین جدولی که عضو در آن رکورد ثبت کرده (خالی = بی‌فعالیت)
	MemberActivity(ctx context.Context, tenantID, memberID uuid.UUID) (string, error)
	// DeleteMember — حذف واقعی عضویت (فقط عضو بی‌فعالیت؛ مالک هرگز)
	DeleteMember(ctx context.Context, tenantID, memberID uuid.UUID) error
	// SetMemberActive — فعال/غیرفعال کردن عضو (مالک هرگز)
	SetMemberActive(ctx context.Context, tenantID, memberID uuid.UUID, active bool) error
	// MemberUserID — شناسه‌ی کاربرِ یک عضویت در همین شرکت
	MemberUserID(ctx context.Context, tenantID, memberID uuid.UUID) (uuid.UUID, error)
	// TransferOwnership — انتقال مالکیت در یک تراکنش (مالک قبلی ← نقش مدیر)
	TransferOwnership(ctx context.Context, tenantID, fromMemberID, toMemberID uuid.UUID) error
	LoadContextData(ctx context.Context, tenantID, userID uuid.UUID) (*TenantContextData, error)

	// ── حفظ‌شده از مخزن ──
	// SeatUsage — تعداد کاربران فعال و سقف مجاز اشتراک شرکت (limit<=0 یعنی نامحدود)
	SeatUsage(ctx context.Context, tenantID uuid.UUID) (used int, limit int, err error)
}

// FiscalYearRepository سال مالی
type FiscalYearRepository interface {
	Create(ctx context.Context, in *CreateFiscalYearInput) (*FiscalYear, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*FiscalYear, error)
	GetActive(ctx context.Context, tenantID uuid.UUID) (*FiscalYear, error)
	ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]*FiscalYear, error)
	Close(ctx context.Context, id, tenantID, closedBy uuid.UUID) error
}
