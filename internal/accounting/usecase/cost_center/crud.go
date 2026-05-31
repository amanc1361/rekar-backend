// Package cost_center — مدیریت مراکز هزینه
//
// مرکز هزینه type ویژه از FloatingSub با dimension_type = 'cost_center' است.
// ساختار سلسله‌مراتبی دارد (شعبه → بخش → تیم) با parent_id.

package cost_center

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CRUDUseCase struct {
	subs         domain.FloatingSubRepository
	dimTypes     domain.DimensionTypeRepository
	costCenters  domain.CostCenterRepository
}

func NewCRUDUseCase(
	subs domain.FloatingSubRepository,
	dimTypes domain.DimensionTypeRepository,
	cc domain.CostCenterRepository,
) *CRUDUseCase {
	return &CRUDUseCase{subs: subs, dimTypes: dimTypes, costCenters: cc}
}

func (uc *CRUDUseCase) Create(
	ctx context.Context, in *domain.CreateCostCenterInput,
) (*domain.CostCenter, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("NAME_REQUIRED", "نام مرکز هزینه الزامی است", 400)
	}

	dimType, err := uc.dimTypes.GetByCode(ctx, in.TenantID, "cost_center")
	if err != nil {
		return nil, apperror.New("DIM_CC_NOT_FOUND",
			"نوع تفصیلی cost_center یافت نشد", 400)
	}

	code := in.Code
	if code == "" {
		c, err := uc.subs.NextSubCode(ctx, in.TenantID, dimType.ID)
		if err != nil {
			return nil, err
		}
		code = "CC-" + c
	}

	sub, err := uc.subs.Create(ctx, &domain.CreateFloatingSubInput{
		TenantID:        in.TenantID,
		DimensionTypeID: dimType.ID,
		Code:            code,
		Name:            in.Name,
		Description:     in.Description,
		ParentID:        in.ParentID,
		Metadata:        map[string]any{"kind": "cost_center"},
	})
	if err != nil {
		return nil, err
	}

	ct := in.CenterType
	if ct == "" {
		ct = domain.CostCenterDepartment
	}
	details := &domain.CostCenterDetails{
		FloatingSubID: sub.ID,
		TenantID:      in.TenantID,
		CenterType:    ct,
		AnnualBudget:  in.AnnualBudget,
		ManagerUserID: in.ManagerUserID,
		Address:       in.Address,
		Notes:         in.Notes,
	}
	if err := uc.costCenters.CreateDetails(ctx, details); err != nil {
		_ = uc.subs.Delete(ctx, in.TenantID, sub.ID)
		return nil, err
	}

	return &domain.CostCenter{
		FloatingSub: *sub,
		Details:     details,
	}, nil
}

func (uc *CRUDUseCase) Update(
	ctx context.Context, tenantID, ccID uuid.UUID, in *domain.UpdateCostCenterInput,
) (*domain.CostCenter, error) {
	_, err := uc.subs.Update(ctx, tenantID, ccID, &domain.UpdateFloatingSubInput{
		Name: in.Name, Description: in.Description, IsActive: in.IsActive,
		Metadata: map[string]any{"kind": "cost_center"},
	})
	if err != nil {
		return nil, err
	}
	if err := uc.costCenters.UpdateDetails(ctx, tenantID, ccID, in); err != nil {
		return nil, err
	}
	return uc.costCenters.GetCostCenter(ctx, tenantID, ccID)
}

func (uc *CRUDUseCase) Get(
	ctx context.Context, tenantID, ccID uuid.UUID,
) (*domain.CostCenter, error) {
	return uc.costCenters.GetCostCenter(ctx, tenantID, ccID)
}

func (uc *CRUDUseCase) List(
	ctx context.Context, tenantID uuid.UUID, centerType *domain.CostCenterType,
) ([]*domain.CostCenter, error) {
	return uc.costCenters.ListCostCenters(ctx, tenantID, centerType)
}

func (uc *CRUDUseCase) Delete(
	ctx context.Context, tenantID, ccID uuid.UUID,
) error {
	used, err := uc.subs.HasJournalUsage(ctx, tenantID, ccID)
	if err != nil {
		return err
	}
	if used {
		return apperror.New("CC_IN_USE",
			"مرکز هزینه در اسناد حسابداری استفاده شده و قابل حذف نیست. می‌توانید آن را غیرفعال کنید.", 409)
	}
	// چک children
	children, err := uc.subs.ListChildren(ctx, tenantID, ccID)
	if err == nil && len(children) > 0 {
		return apperror.New("CC_HAS_CHILDREN",
			"این مرکز هزینه دارای زیرمراکز است. ابتدا آنها را حذف کنید.", 409)
	}
	if err := uc.costCenters.DeleteDetails(ctx, tenantID, ccID); err != nil {
		return err
	}
	return uc.subs.Delete(ctx, tenantID, ccID)
}
