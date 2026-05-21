package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

type TenantDetailOutput struct {
	Tenant        *domain.Tenant
	Settings      *domain.TenantSettings
	ActiveFY      *domain.FiscalYear
	ActiveModules []string
	IsOwner       bool
}

type GetTenantUseCase struct {
	tenants     domain.TenantRepository
	members     domain.MemberRepository
	fiscalYears domain.FiscalYearRepository
}

func NewGetTenantUseCase(t domain.TenantRepository, m domain.MemberRepository, f domain.FiscalYearRepository) *GetTenantUseCase {
	return &GetTenantUseCase{tenants: t, members: m, fiscalYears: f}
}

func (uc *GetTenantUseCase) Execute(ctx context.Context, tenantID, userID uuid.UUID) (*TenantDetailOutput, error) {
	member, err := uc.members.GetMember(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if member == nil || !member.IsActive {
		return nil, apperror.ErrNotTenantMember
	}

	tenant, err := uc.tenants.GetByID(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	settings, err := uc.tenants.GetSettings(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	modules, err := uc.tenants.GetActiveModules(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	fy, _ := uc.fiscalYears.GetActive(ctx, tenantID)

	return &TenantDetailOutput{
		Tenant: tenant, Settings: settings,
		ActiveFY: fy, ActiveModules: modules,
		IsOwner: member.IsOwner,
	}, nil
}
