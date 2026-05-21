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
}

// MemberRepository عضویت کاربران در شرکت
type MemberRepository interface {
	AddMember(ctx context.Context, tenantID, userID uuid.UUID) (*TenantMember, error)
	GetMember(ctx context.Context, tenantID, userID uuid.UUID) (*TenantMember, error)
	ListMembers(ctx context.Context, tenantID uuid.UUID, page, perPage int) ([]*TenantMemberWithUser, int64, error)
	RemoveMember(ctx context.Context, tenantID, memberID uuid.UUID) error
	LoadContextData(ctx context.Context, tenantID, userID uuid.UUID) (*TenantContextData, error)
}

// FiscalYearRepository سال مالی
type FiscalYearRepository interface {
	Create(ctx context.Context, in *CreateFiscalYearInput) (*FiscalYear, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*FiscalYear, error)
	GetActive(ctx context.Context, tenantID uuid.UUID) (*FiscalYear, error)
	ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]*FiscalYear, error)
	Close(ctx context.Context, id, tenantID, closedBy uuid.UUID) error
}
