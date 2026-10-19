package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type settingsRepo struct{ db *pgxpool.Pool }

func NewSettingsRepo(db *pgxpool.Pool) domain.SettingsRepository {
	return &settingsRepo{db: db}
}

// ستون‌های باقی‌مانده‌ی inventory_settings (حساب‌ها و رفتار ثبت در migration 109 حذف شدند)
const settingsCols = `tenant_id, allow_negative_stock, updated_at`

func (r *settingsRepo) scan(row pgx.Row) (*domain.InventorySettings, error) {
	s := &domain.InventorySettings{}
	if err := row.Scan(&s.TenantID, &s.AllowNegativeStock, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return s, nil
}

func (r *settingsRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.InventorySettings, error) {
	s, err := r.scan(r.db.QueryRow(ctx, `SELECT `+settingsCols+` FROM inventory_settings WHERE tenant_id = $1`, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return &domain.InventorySettings{TenantID: tenantID}, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *settingsRepo) Upsert(ctx context.Context, tenantID uuid.UUID, in *domain.UpdateInventorySettingsInput) (*domain.InventorySettings, error) {
	s, err := r.scan(r.db.QueryRow(ctx, `INSERT INTO inventory_settings (tenant_id, allow_negative_stock) VALUES ($1, $2)
		ON CONFLICT (tenant_id) DO UPDATE SET allow_negative_stock = EXCLUDED.allow_negative_stock, updated_at = NOW()
		RETURNING `+settingsCols, tenantID, in.AllowNegativeStock))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}
