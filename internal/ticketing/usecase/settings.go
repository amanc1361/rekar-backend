package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
)

// SettingsUseCase — واحدها، دسته‌ها و سیاست‌های SLA.
type SettingsUseCase struct {
	departments domain.DepartmentRepository
	categories  domain.CategoryRepository
	sla         domain.SLARepository
}

func NewSettingsUseCase(
	departments domain.DepartmentRepository,
	categories domain.CategoryRepository,
	sla domain.SLARepository,
) *SettingsUseCase {
	return &SettingsUseCase{departments: departments, categories: categories, sla: sla}
}

// ── واحدها ───────────────────────────────────────────────────────

func (uc *SettingsUseCase) ListDepartments(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]domain.Department, error) {
	return uc.departments.List(ctx, tenantID, activeOnly)
}

func (uc *SettingsUseCase) CreateDepartment(ctx context.Context, d *domain.Department) (*domain.Department, error) {
	d.Code = strings.TrimSpace(d.Code)
	d.Name = strings.TrimSpace(d.Name)
	if d.Code == "" || d.Name == "" {
		return nil, apperror.New("DEPARTMENT_INVALID", "کد و نام واحد الزامی است", 422)
	}
	if err := uc.departments.Create(ctx, d); err != nil {
		return nil, err
	}
	return uc.departments.GetByID(ctx, d.TenantID, d.ID)
}

func (uc *SettingsUseCase) UpdateDepartment(ctx context.Context, d *domain.Department) (*domain.Department, error) {
	if strings.TrimSpace(d.Name) == "" {
		return nil, apperror.New("DEPARTMENT_INVALID", "نام واحد الزامی است", 422)
	}
	if err := uc.departments.Update(ctx, d); err != nil {
		return nil, err
	}
	return uc.departments.GetByID(ctx, d.TenantID, d.ID)
}

func (uc *SettingsUseCase) DeleteDepartment(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.departments.Delete(ctx, tenantID, id)
}

func (uc *SettingsUseCase) ListDepartmentMembers(ctx context.Context, tenantID, departmentID uuid.UUID) ([]domain.DepartmentMember, error) {
	return uc.departments.ListMembers(ctx, tenantID, departmentID)
}

func (uc *SettingsUseCase) AddDepartmentMember(ctx context.Context, tenantID, departmentID, userID uuid.UUID) error {
	return uc.departments.AddMember(ctx, &domain.DepartmentMember{
		TenantID: tenantID, DepartmentID: departmentID, UserID: userID,
	})
}

func (uc *SettingsUseCase) RemoveDepartmentMember(ctx context.Context, tenantID, departmentID, userID uuid.UUID) error {
	return uc.departments.RemoveMember(ctx, tenantID, departmentID, userID)
}

// ── دسته‌ها ──────────────────────────────────────────────────────

func (uc *SettingsUseCase) ListCategories(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]domain.Category, error) {
	return uc.categories.List(ctx, tenantID, activeOnly)
}

func (uc *SettingsUseCase) CreateCategory(ctx context.Context, c *domain.Category) (*domain.Category, error) {
	c.Code = strings.TrimSpace(c.Code)
	c.Name = strings.TrimSpace(c.Name)
	if c.Code == "" || c.Name == "" {
		return nil, apperror.New("CATEGORY_INVALID", "کد و نام دسته الزامی است", 422)
	}
	if err := uc.categories.Create(ctx, c); err != nil {
		return nil, err
	}
	return uc.categories.GetByID(ctx, c.TenantID, c.ID)
}

func (uc *SettingsUseCase) UpdateCategory(ctx context.Context, c *domain.Category) (*domain.Category, error) {
	if strings.TrimSpace(c.Name) == "" {
		return nil, apperror.New("CATEGORY_INVALID", "نام دسته الزامی است", 422)
	}
	if err := uc.categories.Update(ctx, c); err != nil {
		return nil, err
	}
	return uc.categories.GetByID(ctx, c.TenantID, c.ID)
}

func (uc *SettingsUseCase) DeleteCategory(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.categories.Delete(ctx, tenantID, id)
}

// ── SLA ──────────────────────────────────────────────────────────

func (uc *SettingsUseCase) ListSLA(ctx context.Context, tenantID uuid.UUID) ([]domain.SLAPolicy, error) {
	return uc.sla.List(ctx, tenantID)
}

func (uc *SettingsUseCase) CreateSLA(ctx context.Context, p *domain.SLAPolicy) (*domain.SLAPolicy, error) {
	if err := validateSLA(p); err != nil {
		return nil, err
	}
	if err := uc.sla.Create(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (uc *SettingsUseCase) UpdateSLA(ctx context.Context, p *domain.SLAPolicy) (*domain.SLAPolicy, error) {
	if err := validateSLA(p); err != nil {
		return nil, err
	}
	if err := uc.sla.Update(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (uc *SettingsUseCase) DeleteSLA(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.sla.Delete(ctx, tenantID, id)
}

// validateSLA — زمان حل نباید کمتر از زمان پاسخ اول باشد، وگرنه سیاست
// از لحظه‌ی ساخت نقض‌شده است.
func validateSLA(p *domain.SLAPolicy) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return apperror.New("SLA_INVALID", "نام سیاست الزامی است", 422)
	}
	if p.FirstResponseMins <= 0 || p.ResolutionMins <= 0 {
		return apperror.New("SLA_INVALID", "زمان پاسخ و زمان حل باید بزرگ‌تر از صفر باشند", 422)
	}
	if p.ResolutionMins < p.FirstResponseMins {
		return apperror.New("SLA_INVALID", "زمان حل نمی‌تواند کمتر از زمان پاسخ اول باشد", 422)
	}
	return nil
}
