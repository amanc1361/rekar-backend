package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ── DepartmentUseCase ─────────────────────────────────────────────

type DepartmentUseCase struct {
	repo domain.DepartmentRepository
}

func NewDepartmentUseCase(repo domain.DepartmentRepository) *DepartmentUseCase {
	return &DepartmentUseCase{repo: repo}
}

func (uc *DepartmentUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateDepartmentInput) (*domain.Department, error) {
	if strings.TrimSpace(in.Code) == "" {
		return nil, apperror.New("INVALID_CODE", "کد دپارتمان الزامی است", 400)
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_NAME", "نام دپارتمان الزامی است", 400)
	}
	existing, err := uc.repo.GetByCode(ctx, tenantID, in.Code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperror.New("DEPT_CODE_TAKEN", "این کد دپارتمان قبلاً وجود دارد", 409)
	}
	d := &domain.Department{
		TenantID: tenantID, Code: strings.TrimSpace(in.Code), Name: strings.TrimSpace(in.Name),
		Description: in.Description, IsActive: in.IsActive,
	}
	if err := uc.repo.Create(ctx, d); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, d.ID)
}

func (uc *DepartmentUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdateDepartmentInput) (*domain.Department, error) {
	d, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_NAME", "نام دپارتمان الزامی است", 400)
	}
	d.Name = strings.TrimSpace(in.Name)
	d.Description = in.Description
	d.IsActive = in.IsActive
	if err := uc.repo.Update(ctx, d); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *DepartmentUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *DepartmentUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Department, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *DepartmentUseCase) List(ctx context.Context, tenantID uuid.UUID, includeInactive bool) ([]*domain.Department, error) {
	return uc.repo.List(ctx, tenantID, includeInactive)
}

// ── PositionUseCase ───────────────────────────────────────────────

type PositionUseCase struct {
	repo domain.PositionRepository
}

func NewPositionUseCase(repo domain.PositionRepository) *PositionUseCase {
	return &PositionUseCase{repo: repo}
}

func (uc *PositionUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreatePositionInput) (*domain.Position, error) {
	if strings.TrimSpace(in.Code) == "" {
		return nil, apperror.New("INVALID_CODE", "کد سمت الزامی است", 400)
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, apperror.New("INVALID_TITLE", "عنوان سمت الزامی است", 400)
	}
	existing, err := uc.repo.GetByCode(ctx, tenantID, in.Code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperror.New("POSITION_CODE_TAKEN", "این کد سمت قبلاً وجود دارد", 409)
	}
	p := &domain.Position{
		TenantID: tenantID, Code: strings.TrimSpace(in.Code), Title: strings.TrimSpace(in.Title),
		DepartmentID: in.DepartmentID, Description: in.Description, IsActive: in.IsActive,
	}
	if err := uc.repo.Create(ctx, p); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, p.ID)
}

func (uc *PositionUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdatePositionInput) (*domain.Position, error) {
	p, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, apperror.New("INVALID_TITLE", "عنوان سمت الزامی است", 400)
	}
	p.Title = strings.TrimSpace(in.Title)
	p.DepartmentID = in.DepartmentID
	p.Description = in.Description
	p.IsActive = in.IsActive
	if err := uc.repo.Update(ctx, p); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *PositionUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *PositionUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Position, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *PositionUseCase) List(ctx context.Context, tenantID uuid.UUID, includeInactive bool) ([]*domain.Position, error) {
	return uc.repo.List(ctx, tenantID, includeInactive)
}
