package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Tenant موجودیت شرکت
type Tenant struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	Name       string
	LegalName  *string
	NationalID *string
	TaxID      *string
	LogoURL    *string
	IsActive   bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// راه‌اندازی خودکار و نمای ساده (migration 068)
	BusinessType          string     // retail | service | company | manufacturing
	UIMode                string     // simple | full
	OnboardingCompletedAt *time.Time // nil = هنوز راه‌اندازی نشده (wizard نمایش داده شود)
}

// BusinessType / UIMode — مقادیر مجاز
const (
	BusinessTypeRetail        = "retail"
	BusinessTypeService       = "service"
	BusinessTypeCompany       = "company"
	BusinessTypeManufacturing = "manufacturing"

	UIModeSimple = "simple"
	UIModeFull   = "full"
)

// IsValidBusinessType
func IsValidBusinessType(s string) bool {
	switch s {
	case BusinessTypeRetail, BusinessTypeService, BusinessTypeCompany, BusinessTypeManufacturing:
		return true
	}
	return false
}

// TenantSettings تنظیمات شرکت
type TenantSettings struct {
	TenantID         uuid.UUID
	BaseCurrencyCode string
	FiscalYearStart  int16
	DateFormat       string
	Language         string
	Timezone         string
	DecimalPlaces    int16
	UpdatedAt        time.Time
}

// FiscalYear سال مالی
type FiscalYear struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Name      string
	StartDate time.Time
	EndDate   time.Time
	Status    FiscalYearStatus
	ClosedAt  *time.Time
	ClosedBy  *uuid.UUID
	CreatedAt time.Time
}

type FiscalYearStatus string

const (
	FiscalYearOpen     FiscalYearStatus = "open"
	FiscalYearClosed   FiscalYearStatus = "closed"
	FiscalYearArchived FiscalYearStatus = "archived"
)

func (s FiscalYearStatus) IsOpen() bool { return s == FiscalYearOpen }

// TenantMember عضویت کاربر در شرکت
type TenantMember struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	UserID   uuid.UUID
	IsOwner  bool
	IsActive bool
	JoinedAt time.Time
}

// TenantMemberWithUser عضو + اطلاعات کاربر — برای ListMembers
type TenantMemberWithUser struct {
	TenantMember
	FullName  string
	Phone     string
	Email     *string
	AvatarURL *string
}

// TenantContextData داده‌های لازم برای middleware — شامل دسترسی‌ها
type TenantContextData struct {
	MemberID      uuid.UUID
	IsOwner       bool
	IsActive      bool
	ActiveModules []string
	FiscalYearID  *uuid.UUID
	Permissions   []string // کدهای دسترسی محاسبه‌شده (از نقش‌ها + overrides)
}

// ── Input types ───────────────────────────────────────────────────

type CreateTenantInput struct {
	OwnerID          uuid.UUID
	Name             string
	LegalName        string
	NationalID       string
	TaxID            string
	BaseCurrencyCode string
	FiscalYearStart  int16
	DateFormat       string
	Language         string
	Timezone         string
}

type UpdateTenantInput struct {
	Name       *string
	LegalName  *string
	NationalID *string
	TaxID      *string
	LogoURL    *string
}

type UpdateSettingsInput struct {
	BaseCurrencyCode *string
	FiscalYearStart  *int16
	DateFormat       *string
	Language         *string
	Timezone         *string
	DecimalPlaces    *int16
}

type CreateFiscalYearInput struct {
	TenantID  uuid.UUID
	Name      string
	StartDate string
	EndDate   string
}

// TenantListItem برای ListByUserID
type TenantListItem struct {
	Tenant        *Tenant
	IsOwner       bool
	ActiveModules []string
}

// RoleInitializer واسط راه‌اندازی نقش‌های پیش‌فرض
// پیاده‌سازی در ماژول rbac — تعریف اینجا برای جلوگیری از circular import
type RoleInitializer interface {
	// InitForTenant نقش owner را به سازنده tenant اختصاص می‌دهد
	InitForTenant(ctx context.Context, tenantID, ownerMemberID uuid.UUID) error
	// AssignDefaultRole نقش پایه را به عضو جدید اختصاص می‌دهد
	AssignDefaultRole(ctx context.Context, tenantID, memberID uuid.UUID) error
	// AssignRoles نقش‌های انتخاب‌شده هنگام ساخت/دعوت کاربر (به‌جای نقش پیش‌فرض)
	AssignRoles(ctx context.Context, tenantID, memberID uuid.UUID, roleIDs []uuid.UUID) error
}

// AccountingInitializer واسط راه‌اندازی داده‌های حسابداری پیش‌فرض
// (انواع تفصیلی + سرفصل‌های پیش‌فرض)
// پیاده‌سازی در ماژول accounting — تعریف اینجا برای جلوگیری از circular import
type AccountingInitializer interface {
	// InitForTenant انواع تفصیلی پایه و سرفصل‌های پیش‌فرض را برای شرکت جدید می‌سازد
	InitForTenant(ctx context.Context, tenantID uuid.UUID) error
}
