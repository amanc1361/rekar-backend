package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

type UpdateSettingsInput struct {
	BaseCurrencyCode *string
	FiscalYearStart  *int16
	DateFormat       *string
	Language         *string
	Timezone         *string
	DecimalPlaces    *int16
}

type UpdateSettingsUseCase struct {
	tenants domain.TenantRepository
	members domain.MemberRepository
}

func NewUpdateSettingsUseCase(t domain.TenantRepository, m domain.MemberRepository) *UpdateSettingsUseCase {
	return &UpdateSettingsUseCase{tenants: t, members: m}
}

func (uc *UpdateSettingsUseCase) Execute(ctx context.Context, tenantID, userID uuid.UUID, in UpdateSettingsInput) (*domain.TenantSettings, error) {
	if err := requireOwner(ctx, uc.members, tenantID, userID); err != nil {
		return nil, err
	}
	return uc.tenants.UpdateSettings(ctx, tenantID, &domain.UpdateSettingsInput{
		BaseCurrencyCode: in.BaseCurrencyCode, FiscalYearStart: in.FiscalYearStart,
		DateFormat: in.DateFormat, Language: in.Language,
		Timezone: in.Timezone, DecimalPlaces: in.DecimalPlaces,
	})
}

// requireOwner — shared helper
func requireOwner(ctx context.Context, members domain.MemberRepository, tenantID, userID uuid.UUID) error {
	m, err := members.GetMember(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if m == nil || !m.IsActive {
		return apperror.ErrNotTenantMember
	}
	if !m.IsOwner {
		return apperror.ErrNotTenantOwner
	}
	return nil
}
