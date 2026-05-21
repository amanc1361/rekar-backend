package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type dimensionTypeRepo struct{ db *pgxpool.Pool }

func NewDimensionTypeRepo(db *pgxpool.Pool) domain.DimensionTypeRepository {
	return &dimensionTypeRepo{db: db}
}

func (r *dimensionTypeRepo) Create(ctx context.Context, in *domain.CreateDimensionTypeInput) (*domain.DimensionType, error) {
	dt := &domain.DimensionType{}
	err := r.db.QueryRow(ctx, `
		INSERT INTO dimension_types (tenant_id, code, name, is_system, sort_order)
		VALUES ($1,$2,$3,$4,$5)
		RETURNING id, tenant_id, code, name, is_system, sort_order, created_at, updated_at`,
		in.TenantID, in.Code, in.Name, in.IsSystem, in.SortOrder,
	).Scan(&dt.ID, &dt.TenantID, &dt.Code, &dt.Name, &dt.IsSystem, &dt.SortOrder, &dt.CreatedAt, &dt.UpdatedAt)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create dimension type: %w", err))
	}
	return dt, nil
}

func (r *dimensionTypeRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.DimensionType, error) {
	dt := &domain.DimensionType{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, code, name, is_system, sort_order, created_at, updated_at
		FROM dimension_types WHERE id=$1 AND tenant_id=$2`, id, tenantID,
	).Scan(&dt.ID, &dt.TenantID, &dt.Code, &dt.Name, &dt.IsSystem, &dt.SortOrder, &dt.CreatedAt, &dt.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("DIMENSION_TYPE_NOT_FOUND", "dimension type not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return dt, nil
}

func (r *dimensionTypeRepo) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.DimensionType, error) {
	dt := &domain.DimensionType{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, code, name, is_system, sort_order, created_at, updated_at
		FROM dimension_types WHERE code=$1 AND tenant_id=$2`, code, tenantID,
	).Scan(&dt.ID, &dt.TenantID, &dt.Code, &dt.Name, &dt.IsSystem, &dt.SortOrder, &dt.CreatedAt, &dt.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("DIMENSION_TYPE_NOT_FOUND", "dimension type not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return dt, nil
}

func (r *dimensionTypeRepo) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.DimensionType, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, code, name, is_system, sort_order, created_at, updated_at
		FROM dimension_types WHERE tenant_id=$1 ORDER BY sort_order, name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	results := []*domain.DimensionType{}
	for rows.Next() {
		dt := &domain.DimensionType{}
		if err := rows.Scan(&dt.ID, &dt.TenantID, &dt.Code, &dt.Name, &dt.IsSystem, &dt.SortOrder, &dt.CreatedAt, &dt.UpdatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, dt)
	}
	return results, nil
}

func (r *dimensionTypeRepo) Update(ctx context.Context, tenantID, id uuid.UUID, name string, sortOrder int) error {
	_, err := r.db.Exec(ctx, `
		UPDATE dimension_types SET name=$1, sort_order=$2, updated_at=NOW()
		WHERE id=$3 AND tenant_id=$4`, name, sortOrder, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *dimensionTypeRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک: اگر system است، اجازه نده
	var isSystem bool
	err := r.db.QueryRow(ctx, `SELECT is_system FROM dimension_types WHERE id=$1 AND tenant_id=$2`,
		id, tenantID).Scan(&isSystem)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("DIMENSION_TYPE_NOT_FOUND", "not found", 404)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if isSystem {
		return apperror.New("DIMENSION_TYPE_IS_SYSTEM", "system dimension types cannot be deleted", 400)
	}
	_, err = r.db.Exec(ctx, `DELETE FROM dimension_types WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// BulkCreateSystem ایجاد همه dimension types پیش‌فرض برای یک tenant
func (r *dimensionTypeRepo) BulkCreateSystem(ctx context.Context, tenantID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, sd := range domain.SystemDimensionTypes {
		_, err := tx.Exec(ctx, `
			INSERT INTO dimension_types (tenant_id, code, name, is_system, sort_order)
			VALUES ($1,$2,$3,true,$4)
			ON CONFLICT (tenant_id, code) DO NOTHING`,
			tenantID, sd.Code, sd.Name, sd.SortOrder)
		if err != nil {
			return apperror.ErrInternal.Wrap(fmt.Errorf("seed dim %s: %w", sd.Code, err))
		}
	}
	return tx.Commit(ctx)
}
