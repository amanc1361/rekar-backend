package usecase

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

type CreateTenantInput struct {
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

type CreateTenantOutput struct {
	Tenant   *domain.Tenant
	Settings *domain.TenantSettings
}

type CreateTenantUseCase struct {
	tenants    domain.TenantRepository
	members    domain.MemberRepository
	roles      domain.RoleInitializer       // اختیاری
	accounting domain.AccountingInitializer // اختیاری
}

func NewCreateTenantUseCase(
	tenants domain.TenantRepository,
	members domain.MemberRepository,
	roles domain.RoleInitializer,
	accounting domain.AccountingInitializer,
) *CreateTenantUseCase {
	return &CreateTenantUseCase{tenants: tenants, members: members, roles: roles, accounting: accounting}
}

func (uc *CreateTenantUseCase) Execute(ctx context.Context, ownerID uuid.UUID, in CreateTenantInput) (*CreateTenantOutput, error) {
	tenant, err := uc.tenants.Create(ctx, &domain.CreateTenantInput{
		OwnerID:          ownerID,
		Name:             in.Name,
		LegalName:        in.LegalName,
		NationalID:       in.NationalID,
		TaxID:            in.TaxID,
		BaseCurrencyCode: in.BaseCurrencyCode,
		FiscalYearStart:  in.FiscalYearStart,
		DateFormat:       in.DateFormat,
		Language:         in.Language,
		Timezone:         in.Timezone,
	})
	if err != nil {
		return nil, err
	}

	settings, err := uc.tenants.GetSettings(ctx, tenant.ID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("get settings after create: %w", err))
	}

	// یافتن memberID owner برای تنظیم نقش
	member, err := uc.members.GetMember(ctx, tenant.ID, ownerID)
	if err != nil || member == nil {
		// tenant ساخته شده، نقش non-fatal است
		return &CreateTenantOutput{Tenant: tenant, Settings: settings}, nil
	}

	// راه‌اندازی نقش‌های پیش‌فرض و اختصاص نقش owner — non-fatal
	if uc.roles != nil {
		_ = uc.roles.InitForTenant(ctx, tenant.ID, member.ID)
	}

	// راه‌اندازی انواع تفصیلی + سرفصل‌های پیش‌فرض — non-fatal
	// اگر شکست خورد، کاربر می‌تواند بعداً از دکمه «بارگذاری سرفصل‌های پیش‌فرض» استفاده کند
	if uc.accounting != nil {
		_ = uc.accounting.InitForTenant(ctx, tenant.ID)
	}

	return &CreateTenantOutput{Tenant: tenant, Settings: settings}, nil
}
