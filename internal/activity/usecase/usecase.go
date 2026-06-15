package usecase

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/activity/domain"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

// ActivityUseCase — ثبت و خواندن لاگ فعالیت شرکت
type ActivityUseCase struct {
	repo domain.ActivityRepository
}

func NewActivityUseCase(repo domain.ActivityRepository) *ActivityUseCase {
	return &ActivityUseCase{repo: repo}
}

// Record — ثبت یک فعالیت (non-fatal: شکست لاگ نباید عملیات اصلی را خراب کند)
func (uc *ActivityUseCase) Record(ctx context.Context, in *domain.RecordInput) {
	if err := uc.repo.Record(ctx, in); err != nil {
		slog.Warn("activity log record failed",
			slog.String("entity", in.EntityType),
			slog.String("action", in.Action),
			slog.Any("error", err))
	}
}

// RecordFromContext — راحت‌ترین راه ثبت: tenant_id و user_id و ip را از context می‌گیرد
func (uc *ActivityUseCase) RecordFromContext(
	ctx context.Context,
	action, entityType, entityLabel, summary string,
	entityID *uuid.UUID,
	metadata map[string]any,
) {
	tenantID := contextkey.TenantID(ctx)
	if tenantID == uuid.Nil {
		return // بدون tenant، لاگ معنی ندارد
	}
	var userID *uuid.UUID
	if uid := contextkey.UserID(ctx); uid != uuid.Nil {
		userID = &uid
	}
	uc.Record(ctx, &domain.RecordInput{
		TenantID:    tenantID,
		UserID:      userID,
		Action:      action,
		EntityType:  entityType,
		EntityID:    entityID,
		EntityLabel: entityLabel,
		Summary:     summary,
		Metadata:    metadata,
	})
}

// List — فهرست فعالیت‌ها برای نمای صاحب شرکت
func (uc *ActivityUseCase) List(ctx context.Context, f domain.ListFilter) ([]*domain.ActivityLog, int64, error) {
	return uc.repo.List(ctx, f)
}

// ListActiveUsers — کاربران دارای فعالیت (برای فیلتر)
func (uc *ActivityUseCase) ListActiveUsers(ctx context.Context, tenantID uuid.UUID) ([]domain.ActivityUser, error) {
	return uc.repo.ListActiveUsers(ctx, tenantID)
}
