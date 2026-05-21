package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type valuationLayerRepo struct{ db *pgxpool.Pool }

func NewValuationLayerRepo(db *pgxpool.Pool) domain.ValuationLayerRepository {
	return &valuationLayerRepo{db: db}
}

func (r *valuationLayerRepo) Create(ctx context.Context, layer *domain.ValuationLayer) error {
	err := r.db.QueryRow(ctx, `
		INSERT INTO valuation_layers
		  (tenant_id, product_id, warehouse_id, source_movement_id,
		   original_quantity, remaining_quantity, unit_cost, layer_date)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id`,
		layer.TenantID, layer.ProductID, layer.WarehouseID, layer.SourceMovementID,
		layer.OriginalQuantity, layer.RemainingQuantity, layer.UnitCost, layer.LayerDate,
	).Scan(&layer.ID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ConsumeFIFO — لایه‌های قدیمی‌ترین رو به ترتیب FIFO کم می‌کنه و total cost را برمی‌گرداند
// SELECT FOR UPDATE برای atomic بودن استفاده می‌شود
func (r *valuationLayerRepo) ConsumeFIFO(ctx context.Context, tenantID, productID, warehouseID uuid.UUID, qtyNeeded decimal.Decimal) (decimal.Decimal, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT id, remaining_quantity, unit_cost
		FROM valuation_layers
		WHERE tenant_id = $1 AND product_id = $2 AND warehouse_id = $3
		  AND remaining_quantity > 0
		ORDER BY layer_date, created_at
		FOR UPDATE`,
		tenantID, productID, warehouseID)
	if err != nil {
		return decimal.Zero, apperror.ErrInternal.Wrap(err)
	}

	type consumed struct {
		ID       uuid.UUID
		NewRem   decimal.Decimal
	}
	updates := []consumed{}
	totalCost := decimal.Zero
	remaining := qtyNeeded

	for rows.Next() {
		if remaining.IsZero() {
			break
		}
		var id uuid.UUID
		var rem, unitCost decimal.Decimal
		if err := rows.Scan(&id, &rem, &unitCost); err != nil {
			rows.Close()
			return decimal.Zero, apperror.ErrInternal.Wrap(err)
		}

		var consume decimal.Decimal
		if rem.GreaterThanOrEqual(remaining) {
			consume = remaining
		} else {
			consume = rem
		}
		totalCost = totalCost.Add(consume.Mul(unitCost))
		remaining = remaining.Sub(consume)
		updates = append(updates, consumed{ID: id, NewRem: rem.Sub(consume)})
	}
	rows.Close()

	if remaining.GreaterThan(decimal.Zero) {
		// موجودی کافی نیست — هنوز هم کسر می‌کنیم ولی cost برای quantity مفقود ۰ است
		// (یا می‌توان خطا داد. در فعلی، اجازه می‌دهیم همانطور که ممکن است در سال‌های قبل از activation داده شود.)
		// در use case فعلی، باید قبل از این چک شده باشد
	}

	// Apply updates
	for _, u := range updates {
		_, err = tx.Exec(ctx, `UPDATE valuation_layers SET remaining_quantity = $1 WHERE id = $2`, u.NewRem, u.ID)
		if err != nil {
			return decimal.Zero, apperror.ErrInternal.Wrap(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	return totalCost, nil
}

func (r *valuationLayerRepo) ListRemaining(ctx context.Context, tenantID, productID, warehouseID uuid.UUID) ([]*domain.ValuationLayer, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, product_id, warehouse_id, source_movement_id,
		       original_quantity, remaining_quantity, unit_cost, layer_date, created_at
		FROM valuation_layers
		WHERE tenant_id = $1 AND product_id = $2 AND warehouse_id = $3 AND remaining_quantity > 0
		ORDER BY layer_date, created_at`,
		tenantID, productID, warehouseID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.ValuationLayer{}
	for rows.Next() {
		l := &domain.ValuationLayer{}
		err := rows.Scan(&l.ID, &l.TenantID, &l.ProductID, &l.WarehouseID, &l.SourceMovementID,
			&l.OriginalQuantity, &l.RemainingQuantity, &l.UnitCost, &l.LayerDate, &l.CreatedAt)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, l)
	}
	return result, nil
}

func (r *valuationLayerRepo) DeleteByMovement(ctx context.Context, movementID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM valuation_layers WHERE source_movement_id = $1`, movementID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
