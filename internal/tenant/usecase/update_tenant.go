package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

type UpdateTenantInput struct {
	Name       *string
	LegalName  *string
	NationalID *string
	TaxID      *string
	LogoURL    *string
}

type UpdateTenantUseCase struct {
	tenants domain.TenantRepository
	members domain.MemberRepository
}

func NewUpdateTenantUseCase(t domain.TenantRepository, m domain.MemberRepository) *UpdateTenantUseCase {
	return &UpdateTenantUseCase{tenants: t, members: m}
}

func (uc *UpdateTenantUseCase) Execute(ctx context.Context, actorID, tenantID uuid.UUID, in UpdateTenantInput) (*domain.Tenant, error) {
	// چک owner
	member, err := uc.members.GetMember(ctx, tenantID, actorID)
	if err != nil {
		return nil, err
	}
	if !member.IsOwner {
		return nil, apperror.New("FORBIDDEN", "فقط صاحب شرکت می‌تواند اطلاعات را ویرایش کند", 403)
	}

	return uc.tenants.Update(ctx, tenantID, &domain.UpdateTenantInput{
		Name:       in.Name,
		LegalName:  in.LegalName,
		NationalID: in.NationalID,
		TaxID:      in.TaxID,
		LogoURL:    in.LogoURL,
	})
}
