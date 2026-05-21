package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

// ── Create ────────────────────────────────────────────────────────

type CreateFiscalYearInput struct {
	Name      string
	StartDate string
	EndDate   string
}

type CreateFiscalYearUseCase struct {
	fiscalYears domain.FiscalYearRepository
	members     domain.MemberRepository
}

func NewCreateFiscalYearUseCase(f domain.FiscalYearRepository, m domain.MemberRepository) *CreateFiscalYearUseCase {
	return &CreateFiscalYearUseCase{fiscalYears: f, members: m}
}

func (uc *CreateFiscalYearUseCase) Execute(ctx context.Context, tenantID, userID uuid.UUID, in CreateFiscalYearInput) (*domain.FiscalYear, error) {
	if err := requireOwner(ctx, uc.members, tenantID, userID); err != nil {
		return nil, err
	}
	return uc.fiscalYears.Create(ctx, &domain.CreateFiscalYearInput{
		TenantID: tenantID, Name: in.Name, StartDate: in.StartDate, EndDate: in.EndDate,
	})
}

// ── List ──────────────────────────────────────────────────────────

type ListFiscalYearsUseCase struct {
	fiscalYears domain.FiscalYearRepository
	members     domain.MemberRepository
}

func NewListFiscalYearsUseCase(f domain.FiscalYearRepository, m domain.MemberRepository) *ListFiscalYearsUseCase {
	return &ListFiscalYearsUseCase{fiscalYears: f, members: m}
}

func (uc *ListFiscalYearsUseCase) Execute(ctx context.Context, tenantID, userID uuid.UUID) ([]*domain.FiscalYear, error) {
	m, err := uc.members.GetMember(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if m == nil || !m.IsActive {
		return nil, apperror.ErrNotTenantMember
	}
	return uc.fiscalYears.ListByTenant(ctx, tenantID)
}

// ── Close ─────────────────────────────────────────────────────────

type CloseFiscalYearUseCase struct {
	fiscalYears domain.FiscalYearRepository
	members     domain.MemberRepository
}

func NewCloseFiscalYearUseCase(f domain.FiscalYearRepository, m domain.MemberRepository) *CloseFiscalYearUseCase {
	return &CloseFiscalYearUseCase{fiscalYears: f, members: m}
}

func (uc *CloseFiscalYearUseCase) Execute(ctx context.Context, fyID, tenantID, userID uuid.UUID) error {
	if err := requireOwner(ctx, uc.members, tenantID, userID); err != nil {
		return err
	}
	return uc.fiscalYears.Close(ctx, fyID, tenantID, userID)
}
