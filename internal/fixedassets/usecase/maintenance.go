package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/fixedassets/usecase/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type MaintenanceUseCase struct {
	maintenance domain.MaintenanceRepository
	assets      domain.AssetRepository
	posting     *posting.PostingEngine
}

func NewMaintenanceUseCase(
	maintenance domain.MaintenanceRepository,
	assets domain.AssetRepository,
	postingEngine *posting.PostingEngine,
) *MaintenanceUseCase {
	return &MaintenanceUseCase{
		maintenance: maintenance, assets: assets, posting: postingEngine,
	}
}

// Create — ثبت تعمیر + اختیاری: capitalize (اضافه به cost) و صدور سند
func (uc *MaintenanceUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateMaintenanceInput, userID uuid.UUID) (*domain.Maintenance, error) {
	if in.AssetID == uuid.Nil {
		return nil, apperror.New("INVALID_ASSET", "انتخاب دارایی الزامی است", 400)
	}
	in.Description = strings.TrimSpace(in.Description)
	if in.Description == "" {
		return nil, apperror.New("INVALID_DESCRIPTION", "شرح تعمیر الزامی است", 400)
	}
	if in.MaintenanceDate.IsZero() {
		return nil, apperror.New("INVALID_DATE", "تاریخ تعمیر الزامی است", 400)
	}
	if in.Cost.IsNegative() {
		return nil, apperror.New("INVALID_COST", "هزینه نمی‌تواند منفی باشد", 400)
	}
	if in.MaintenanceType == "" {
		in.MaintenanceType = domain.MaintenanceRepair
	}

	asset, err := uc.assets.GetByID(ctx, tenantID, in.AssetID)
	if err != nil {
		return nil, err
	}
	if asset.Status == domain.AssetDisposed || asset.Status == domain.AssetWrittenOff {
		return nil, apperror.New("ASSET_DISPOSED",
			"دارایی واگذار/معدوم شده — تعمیر برای آن ثبت نمی‌شود", 409)
	}

	maintNo, err := uc.maintenance.NextMaintenanceNo(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	m := &domain.Maintenance{
		TenantID:        tenantID,
		AssetID:         in.AssetID,
		MaintenanceNo:   maintNo,
		MaintenanceType: in.MaintenanceType,
		MaintenanceDate: in.MaintenanceDate,
		Description:     in.Description,
		Cost:            in.Cost,
		Vendor:          strings.TrimSpace(in.Vendor),
		Capitalize:      in.Capitalize,
		PerformedBy:     in.PerformedBy,
		Notes:           in.Notes,

		// برای posting
		AssetNo:                 asset.AssetNo,
		AssetName:               asset.Name,
		CategoryCostAccountCode: asset.CategoryCostAccountCode,
	}

	if err := uc.maintenance.Create(ctx, m); err != nil {
		return nil, err
	}

	// اگر capitalize است: cost دارایی را افزایش بده
	if in.Capitalize && in.Cost.IsPositive() {
		if err := uc.assets.UpdateAcquisitionCost(ctx, tenantID, in.AssetID, in.Cost.String()); err != nil {
			return nil, err
		}
	}

	// صدور سند (در صورت وجود posting و cost > 0)
	if uc.posting != nil && in.Cost.IsPositive() {
		jeID, err := uc.posting.PostMaintenance(ctx, m, userID)
		if err != nil {
			return nil, err
		}
		if jeID != nil {
			_ = uc.maintenance.SetJournalEntry(ctx, tenantID, m.ID, jeID)
			m.JournalEntryID = jeID
		}
	}

	return uc.maintenance.GetByID(ctx, tenantID, m.ID)
}

func (uc *MaintenanceUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.maintenance.Delete(ctx, tenantID, id)
}

func (uc *MaintenanceUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Maintenance, error) {
	return uc.maintenance.GetByID(ctx, tenantID, id)
}

func (uc *MaintenanceUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.MaintenanceListFilter) ([]*domain.Maintenance, int64, error) {
	return uc.maintenance.List(ctx, tenantID, filter)
}

func (uc *MaintenanceUseCase) ListByAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]*domain.Maintenance, error) {
	return uc.maintenance.ListByAsset(ctx, tenantID, assetID)
}
