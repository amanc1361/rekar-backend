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

type warehouseRepo struct{ db *pgxpool.Pool }

func NewWarehouseRepo(db *pgxpool.Pool) domain.WarehouseRepository {
	return &warehouseRepo{db: db}
}

const warehouseCols = "id, tenant_id, code, name, COALESCE(description, ''), COALESCE(address, ''), manager_id, is_default, is_active, created_at, updated_at"

func (r *warehouseRepo) scan(row pgx.Row) (*domain.Warehouse, error) {
	w := &domain.Warehouse{}
	err := row.Scan(&w.ID, &w.TenantID, &w.Code, &w.Name, &w.Description, &w.Address, &w.ManagerID, &w.IsDefault, &w.IsActive, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return w, nil
}

func (r *warehouseRepo) Create(ctx context.Context, in *domain.CreateWarehouseInput) (*domain.Warehouse, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// If marking as default, unmark previous default
	if in.IsDefault {
		_, err = tx.Exec(ctx, `UPDATE warehouses SET is_default = FALSE WHERE tenant_id = $1`, in.TenantID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}

	row := tx.QueryRow(ctx, `
		INSERT INTO warehouses (tenant_id, code, name, description, address, is_default)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+warehouseCols,
		in.TenantID, in.Code, in.Name, in.Description, in.Address, in.IsDefault)
	w, err := r.scan(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return w, nil
}

func (r *warehouseRepo) Update(ctx context.Context, tenantID, id uuid.UUID, name, desc, addr string, isActive bool) (*domain.Warehouse, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE warehouses
		SET name = $1, description = $2, address = $3, is_active = $4, updated_at = NOW()
		WHERE id = $5 AND tenant_id = $6
		RETURNING `+warehouseCols,
		name, desc, addr, isActive, id, tenantID)
	w, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("WAREHOUSE_NOT_FOUND", "warehouse not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return w, nil
}

func (r *warehouseRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM warehouses WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("WAREHOUSE_NOT_FOUND", "warehouse not found", 404)
	}
	return nil
}

func (r *warehouseRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Warehouse, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+warehouseCols+` FROM warehouses WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	w, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("WAREHOUSE_NOT_FOUND", "warehouse not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return w, nil
}

func (r *warehouseRepo) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.Warehouse, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+warehouseCols+` FROM warehouses WHERE tenant_id = $1 ORDER BY is_default DESC, code`,
		tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Warehouse{}
	for rows.Next() {
		w, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, w)
	}
	return result, nil
}

func (r *warehouseRepo) SetDefault(ctx context.Context, tenantID, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `UPDATE warehouses SET is_default = FALSE WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	cmd, err := tx.Exec(ctx, `UPDATE warehouses SET is_default = TRUE WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("WAREHOUSE_NOT_FOUND", "warehouse not found", 404)
	}
	return tx.Commit(ctx)
}

func (r *warehouseRepo) HasMovements(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM stock_movements WHERE warehouse_id = $1 AND tenant_id = $2)`,
		id, tenantID).Scan(&exists)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return exists, nil
}
