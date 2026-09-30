// Package cost_center — مرکز هزینه با سه نوع (غیرتولیدی، تولیدی، خدماتی) و
// تفصیلی نوع‌دار خودکار برای هر مرکز
package cost_center

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CRUDUseCase struct {
	centers domain.CostCenterRepository
}

func NewCRUDUseCase(centers domain.CostCenterRepository) *CRUDUseCase {
	return &CRUDUseCase{centers: centers}
}

func normalize(in *domain.CostCenterInput) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if in.Name == "" {
		return apperror.New("NAME_REQUIRED", "نام مرکز هزینه الزامی است", 400)
	}
	if _, ok := in.CenterType.TafsiliType(); !ok {
		return apperror.New("INVALID_COST_CENTER_TYPE", "نوع مرکز هزینه باید غیرتولیدی، تولیدی یا خدماتی باشد", 400)
	}
	return nil
}

func (uc *CRUDUseCase) Create(ctx context.Context, tenantID uuid.UUID, in *domain.CostCenterInput) (*domain.CostCenter, error) {
	if err := normalize(in); err != nil {
		return nil, err
	}
	return uc.centers.Create(ctx, tenantID, in)
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.CostCenterInput) (*domain.CostCenter, error) {
	if err := normalize(in); err != nil {
		return nil, err
	}
	return uc.centers.Update(ctx, tenantID, id, in)
}

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.CostCenter, error) {
	return uc.centers.Get(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID, centerType *domain.CostCenterType) ([]*domain.CostCenter, error) {
	return uc.centers.List(ctx, tenantID, centerType)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.centers.Delete(ctx, tenantID, id)
}
