package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type stockRepo struct{ db *pgxpool.Pool }

func NewStockRepo(db *pgxpool.Pool) domain.StockRepository {
	return &stockRepo{db: db}
}

func (r *stockRepo) GetItem(ctx context.Context, tenantID, productID, warehouseID uuid.UUID) (*domain.StockItem, error) {
	s := &domain.StockItem{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, variant_id, warehouse_id, quantity, avg_cost, total_value, updated_at
		FROM stock_items
		WHERE tenant_id = $1 AND variant_id = $2 AND warehouse_id = $3`,
		tenantID, productID, warehouseID,
	).Scan(&s.ID, &s.TenantID, &s.VariantID, &s.WarehouseID, &s.Quantity, &s.AvgCost, &s.TotalValue, &s.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// زمانی که هیچ موجودی هنوز ثبت نشده، یک StockItem خالی برمی‌گردانیم
			return &domain.StockItem{
				TenantID: tenantID, VariantID: productID, WarehouseID: warehouseID,
				Quantity: decimal.Zero, AvgCost: decimal.Zero, TotalValue: decimal.Zero,
			}, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *stockRepo) ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.StockItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, variant_id, warehouse_id, quantity, avg_cost, total_value, updated_at
		FROM stock_items
		WHERE tenant_id = $1 AND variant_id = $2`,
		tenantID, productID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	items := []*domain.StockItem{}
	for rows.Next() {
		s := &domain.StockItem{}
		err := rows.Scan(&s.ID, &s.TenantID, &s.VariantID, &s.WarehouseID, &s.Quantity, &s.AvgCost, &s.TotalValue, &s.UpdatedAt)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		items = append(items, s)
	}
	return items, nil
}

func (r *stockRepo) ListByWarehouse(ctx context.Context, tenantID, warehouseID uuid.UUID) ([]*domain.StockItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, variant_id, warehouse_id, quantity, avg_cost, total_value, updated_at
		FROM stock_items
		WHERE tenant_id = $1 AND warehouse_id = $2`,
		tenantID, warehouseID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	items := []*domain.StockItem{}
	for rows.Next() {
		s := &domain.StockItem{}
		err := rows.Scan(&s.ID, &s.TenantID, &s.VariantID, &s.WarehouseID, &s.Quantity, &s.AvgCost, &s.TotalValue, &s.UpdatedAt)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		items = append(items, s)
	}
	return items, nil
}

func (r *stockRepo) ListAll(ctx context.Context, tenantID uuid.UUID, warehouseID *uuid.UUID) ([]*domain.StockBalanceRow, error) {
	query := `
		SELECT si.variant_id, p.product_id, p.code, p.name, p.label, p.base_unit,
		       si.warehouse_id, w.name,
		       si.quantity, si.avg_cost, si.total_value,
		       p.reorder_point
		FROM stock_items si
		JOIN variant_catalog p ON p.variant_id = si.variant_id
		JOIN warehouses w ON w.id = si.warehouse_id
		WHERE si.tenant_id = $1`
	args := []any{tenantID}
	if warehouseID != nil {
		query += " AND si.warehouse_id = $2"
		args = append(args, *warehouseID)
	}
	query += " ORDER BY p.code, p.label, w.name"

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.StockBalanceRow{}
	for rows.Next() {
		b := &domain.StockBalanceRow{}
		err := rows.Scan(
			&b.VariantID, &b.ProductID, &b.ProductCode, &b.ProductName, &b.VariantLabel, &b.BaseUnit,
			&b.WarehouseID, &b.WarehouseName,
			&b.Quantity, &b.AvgCost, &b.TotalValue,
			&b.ReorderPoint,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, b)
	}
	return result, nil
}

func (r *stockRepo) UpsertStock(ctx context.Context, tenantID, productID, warehouseID uuid.UUID, qty, avgCost decimal.Decimal) error {
	totalValue := qty.Mul(avgCost)
	_, err := r.db.Exec(ctx, `
		INSERT INTO stock_items (tenant_id, variant_id, warehouse_id, quantity, avg_cost, total_value)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant_id, variant_id, warehouse_id) DO UPDATE
		SET quantity = $4, avg_cost = $5, total_value = $6, updated_at = NOW()`,
		tenantID, productID, warehouseID, qty, avgCost, totalValue)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
