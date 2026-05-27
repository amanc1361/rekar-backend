package floating_subs

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CRUDUseCase همه عملیات CRUD برای تفصیلی شناور
type CRUDUseCase struct {
	subs           domain.FloatingSubRepository
	dimensionTypes domain.DimensionTypeRepository
	audit          domain.AuditLogRepository
}

func NewCRUDUseCase(
	subs domain.FloatingSubRepository,
	dimensionTypes domain.DimensionTypeRepository,
	audit domain.AuditLogRepository,
) *CRUDUseCase {
	return &CRUDUseCase{subs: subs, dimensionTypes: dimensionTypes, audit: audit}
}

// Create
func (uc *CRUDUseCase) Create(
	ctx context.Context,
	in *domain.CreateFloatingSubInput,
	userID uuid.UUID,
) (*domain.FloatingSub, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام تفصیلی الزامی است", 400)
	}

	// چک وجود dimension type
	if _, err := uc.dimensionTypes.GetByID(ctx, in.TenantID, in.DimensionTypeID); err != nil {
		return nil, apperror.New("DIMENSION_TYPE_NOT_FOUND",
			"نوع تفصیلی یافت نشد", 400)
	}

	// اگر code خالی، خودکار محاسبه (ترتیبی در گروه یا کل dimension)
	if in.Code == "" {
		nextCode, err := uc.subs.NextSubCode(ctx, in.TenantID, in.DimensionTypeID)
		if err != nil {
			return nil, err
		}
		in.Code = nextCode
	}

	if in.Metadata == nil {
		in.Metadata = map[string]any{}
	}

	created, err := uc.subs.Create(ctx, in)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   in.TenantID,
		EntityType: "floating_sub",
		EntityID:   created.ID,
		Action:     "create",
		UserID:     userID,
		After:      map[string]any{"code": created.Code, "name": created.Name},
	})

	return created, nil
}

// Update
func (uc *CRUDUseCase) Update(
	ctx context.Context,
	tenantID, id uuid.UUID,
	in *domain.UpdateFloatingSubInput,
	userID uuid.UUID,
) (*domain.FloatingSub, error) {
	before, err := uc.subs.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}

	if in.Metadata == nil {
		in.Metadata = before.Metadata
	}

	updated, err := uc.subs.Update(ctx, tenantID, id, in)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "floating_sub",
		EntityID:   id,
		Action:     "update",
		UserID:     userID,
		Before:     map[string]any{"name": before.Name},
		After:      map[string]any{"name": updated.Name},
	})

	return updated, nil
}

// Delete
func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) error {
	sub, err := uc.subs.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}

	used, err := uc.subs.HasJournalUsage(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if used {
		return apperror.New("FLOATING_SUB_IN_USE",
			"این تفصیلی در اسناد حسابداری استفاده شده است و قابل حذف نیست — به جای حذف، آن را غیرفعال کنید", 400)
	}

	if err := uc.subs.Delete(ctx, tenantID, id); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "floating_sub",
		EntityID:   id,
		Action:     "delete",
		UserID:     userID,
		Before:     map[string]any{"code": sub.Code, "name": sub.Name},
	})

	return nil
}

// List
func (uc *CRUDUseCase) List(
	ctx context.Context,
	tenantID, dimensionTypeID uuid.UUID,
	page, perPage int,
	search string,
) ([]*domain.FloatingSub, int64, error) {
	if perPage <= 0 || perPage > 100 {
		perPage = 50
	}
	if page < 1 {
		page = 1
	}
	return uc.subs.List(ctx, tenantID, dimensionTypeID, page, perPage, search)
}

// ListDimensionTypes
func (uc *CRUDUseCase) ListDimensionTypes(ctx context.Context, tenantID uuid.UUID) ([]*domain.DimensionType, error) {
	return uc.dimensionTypes.List(ctx, tenantID)
}
