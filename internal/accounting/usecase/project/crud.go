// Package project — مدیریت پروژه‌ها
//
// پروژه یک type ویژه از FloatingSub با dimension_type = 'project' است.
// هنگام ساخت پروژه:
//   1. ابتدا FloatingSub ساخته می‌شود (در floating_subs)
//   2. سپس ProjectDetails ساخته می‌شود (در project_details)
//
// ساختار اتمیک نیست به دلیل سادگی — اگر مرحله ۲ شکست بخورد، sub باقی می‌ماند

package project

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CRUDUseCase struct {
	subs     domain.FloatingSubRepository
	dimTypes domain.DimensionTypeRepository
	projects domain.ProjectRepository
}

func NewCRUDUseCase(
	subs domain.FloatingSubRepository,
	dimTypes domain.DimensionTypeRepository,
	projects domain.ProjectRepository,
) *CRUDUseCase {
	return &CRUDUseCase{subs: subs, dimTypes: dimTypes, projects: projects}
}

func (uc *CRUDUseCase) Create(
	ctx context.Context, in *domain.CreateProjectInput,
) (*domain.Project, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("NAME_REQUIRED", "نام پروژه الزامی است", 400)
	}

	// پیدا کردن dimension_type = project
	dimType, err := uc.dimTypes.GetByCode(ctx, in.TenantID, "project")
	if err != nil {
		return nil, apperror.New("DIM_PROJECT_NOT_FOUND",
			"نوع تفصیلی project یافت نشد — لطفاً ابتدا dimension types را seed کنید", 400)
	}

	// auto-code اگر خالی
	code := in.Code
	if code == "" {
		c, err := uc.subs.NextSubCode(ctx, in.TenantID, dimType.ID)
		if err != nil {
			return nil, err
		}
		code = "PRJ-" + c
	}

	// مرحله ۱: ساخت FloatingSub
	sub, err := uc.subs.Create(ctx, &domain.CreateFloatingSubInput{
		TenantID:        in.TenantID,
		DimensionTypeID: dimType.ID,
		Code:            code,
		Name:            in.Name,
		Description:     in.Description,
		ParentID:        in.ParentID,
		Metadata:        map[string]any{"kind": "project"},
	})
	if err != nil {
		return nil, err
	}

	// مرحله ۲: ساخت ProjectDetails
	status := in.Status
	if status == "" {
		status = domain.ProjectStatusPlanning
	}
	details := &domain.ProjectDetails{
		FloatingSubID:  sub.ID,
		TenantID:       in.TenantID,
		StartDate:      in.StartDate,
		EndDate:        in.EndDate,
		Status:         status,
		BudgetAmount:   in.BudgetAmount,
		ContractAmount: in.ContractAmount,
		ManagerUserID:  in.ManagerUserID,
		CustomerSubID:  in.CustomerSubID,
		Notes:          in.Notes,
	}
	if err := uc.projects.CreateDetails(ctx, details); err != nil {
		// rollback: حذف sub اگر details شکست خورد
		_ = uc.subs.Delete(ctx, in.TenantID, sub.ID)
		return nil, err
	}

	return &domain.Project{
		FloatingSub: *sub,
		Details:     details,
	}, nil
}

func (uc *CRUDUseCase) Update(
	ctx context.Context, tenantID, projectID uuid.UUID, in *domain.UpdateProjectInput,
) (*domain.Project, error) {
	// به‌روزرسانی sub
	_, err := uc.subs.Update(ctx, tenantID, projectID, &domain.UpdateFloatingSubInput{
		Name:        in.Name,
		Description: in.Description,
		IsActive:    in.IsActive,
		Metadata:    map[string]any{"kind": "project"},
	})
	if err != nil {
		return nil, err
	}
	// به‌روزرسانی details
	if err := uc.projects.UpdateDetails(ctx, tenantID, projectID, in); err != nil {
		return nil, err
	}
	return uc.projects.GetProject(ctx, tenantID, projectID)
}

func (uc *CRUDUseCase) Get(
	ctx context.Context, tenantID, projectID uuid.UUID,
) (*domain.Project, error) {
	return uc.projects.GetProject(ctx, tenantID, projectID)
}

func (uc *CRUDUseCase) List(
	ctx context.Context, tenantID uuid.UUID, status *domain.ProjectStatus, page, perPage int,
) ([]*domain.Project, int64, error) {
	return uc.projects.ListProjects(ctx, tenantID, status, page, perPage)
}

func (uc *CRUDUseCase) Delete(
	ctx context.Context, tenantID, projectID uuid.UUID,
) error {
	// چک: پروژه استفاده در sند ندارد
	used, err := uc.subs.HasJournalUsage(ctx, tenantID, projectID)
	if err != nil {
		return err
	}
	if used {
		return apperror.New("PROJECT_IN_USE",
			"پروژه در اسناد حسابداری استفاده شده و قابل حذف نیست. می‌توانید آن را غیرفعال کنید.", 409)
	}
	// حذف details + sub (CASCADE خودکار)
	if err := uc.projects.DeleteDetails(ctx, tenantID, projectID); err != nil {
		return err
	}
	return uc.subs.Delete(ctx, tenantID, projectID)
}
