package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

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

const warehouseCols = "id, tenant_id, code, name, COALESCE(description, ''), COALESCE(address, ''), COALESCE(keeper_name, ''), COALESCE(phone, ''), is_default, is_active, created_at, updated_at, sale_blocked"

func (r *warehouseRepo) scan(row pgx.Row) (*domain.Warehouse, error) {
	w := &domain.Warehouse{}
	err := row.Scan(&w.ID, &w.TenantID, &w.Code, &w.Name, &w.Description, &w.Address, &w.KeeperName, &w.Phone, &w.IsDefault, &w.IsActive, &w.CreatedAt, &w.UpdatedAt, &w.SaleBlocked)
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
		INSERT INTO warehouses (tenant_id, code, name, description, address, keeper_name, phone, is_default, sale_blocked)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+warehouseCols,
		in.TenantID, in.Code, in.Name, in.Description, in.Address, in.KeeperName, in.Phone, in.IsDefault, in.SaleBlocked)
	w, err := r.scan(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_WAREHOUSE_CODE", "کد انبار تکراری است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return w, nil
}

func (r *warehouseRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateWarehouseInput) (*domain.Warehouse, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	var currentlyBlocked bool
	if err := tx.QueryRow(ctx, `SELECT sale_blocked FROM warehouses WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id).Scan(&currentlyBlocked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("WAREHOUSE_NOT_FOUND", "انبار یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if currentlyBlocked && !in.SaleBlocked {
		var hasDefect bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_receipts WHERE tenant_id=$1 AND status='posted' AND (output_kind='defective' AND warehouse_id=$2 OR defective_quantity>0 AND defective_warehouse_id=$2))`, tenantID, id).Scan(&hasDefect); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if hasDefect {
			return nil, apperror.New("WAREHOUSE_HAS_DEFECTS", "تا زمانی که رسید معیوب فعال در این انبار وجود دارد، امکان آزاد کردن فروش نیست", 409)
		}
	}
	row := tx.QueryRow(ctx, `
		UPDATE warehouses
		SET code = $1, name = $2, description = $3, address = $4, keeper_name = $5, phone = $6,
		    is_active = $7, sale_blocked=$10, updated_at = NOW()
		WHERE id = $8 AND tenant_id = $9
		RETURNING `+warehouseCols,
		in.Code, in.Name, in.Description, in.Address, in.KeeperName, in.Phone, in.IsActive, id, tenantID, in.SaleBlocked)
	w, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("WAREHOUSE_NOT_FOUND", "انبار یافت نشد", 404)
		}
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_WAREHOUSE_CODE", "کد انبار تکراری است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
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
		return apperror.New("WAREHOUSE_NOT_FOUND", "انبار یافت نشد", 404)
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
			return nil, apperror.New("WAREHOUSE_NOT_FOUND", "انبار یافت نشد", 404)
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
		return apperror.New("WAREHOUSE_NOT_FOUND", "انبار یافت نشد", 404)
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

// NextCode — بزرگ‌ترین کد تمام‌عددی + ۱، دست‌کم دو رقم (۰۱، ۰۲، …)
func (r *warehouseRepo) NextCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var next int64
	if err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(code::bigint), 0) + 1 FROM warehouses
		 WHERE tenant_id = $1 AND code ~ '^[0-9]{1,15}$'`, tenantID).Scan(&next); err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%02d", next), nil
}
