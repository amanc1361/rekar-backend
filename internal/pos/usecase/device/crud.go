// Package device — مدیریت دستگاه‌های POS با ساخت خودکار floating_sub
package device

import (
	"context"
	"strings"

	"github.com/google/uuid"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/pos/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type UseCase struct {
	repo     domain.Repository
	dimTypes accdomain.DimensionTypeRepository
	subs     accdomain.FloatingSubRepository
}

func New(
	repo domain.Repository,
	dimTypes accdomain.DimensionTypeRepository,
	subs accdomain.FloatingSubRepository,
) *UseCase {
	return &UseCase{repo: repo, dimTypes: dimTypes, subs: subs}
}

// Create — می‌سازد device + floating_sub متناظر
func (uc *UseCase) Create(
	ctx context.Context, in *domain.CreateDeviceInput,
) (*domain.Device, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("MISSING_NAME", "نام دستگاه الزامی است", 400)
	}

	// 1) ساخت device
	dev, err := uc.repo.CreateDevice(ctx, in)
	if err != nil {
		return nil, err
	}

	// 2) ساخت floating_sub متناظر در dimension_type 'pos_device'
	dimType, err := uc.dimTypes.GetByCode(ctx, in.TenantID, "pos_device")
	if err != nil {
		// dimension_type وجود ندارد — می‌گذریم (در migration ساخته می‌شود)
		return dev, nil
	}
	sub, err := uc.subs.Create(ctx, &accdomain.CreateFloatingSubInput{
		TenantID:        in.TenantID,
		DimensionTypeID: dimType.ID,
		Name:            in.Name,
		Description:     "دستگاه POS — " + in.Name,
	})
	if err == nil && sub != nil {
		// به device متصل می‌کنیم
		_ = uc.repo.UpdateDeviceFloatingSub(ctx, in.TenantID, dev.ID, sub.ID)
		dev.FloatingSubID = &sub.ID
		dev.FloatingSubName = sub.Name
	}
	return dev, nil
}

func (uc *UseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Device, error) {
	return uc.repo.GetDevice(ctx, tenantID, id)
}

func (uc *UseCase) Update(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateDeviceInput,
) (*domain.Device, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("MISSING_NAME", "نام دستگاه الزامی است", 400)
	}
	return uc.repo.UpdateDevice(ctx, tenantID, id, in)
}

func (uc *UseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.DeleteDevice(ctx, tenantID, id)
}

func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, onlyActive bool,
) ([]*domain.Device, error) {
	return uc.repo.ListDevices(ctx, tenantID, onlyActive)
}
