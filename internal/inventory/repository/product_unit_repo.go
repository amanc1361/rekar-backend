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

type productUnitRepo struct{ db *pgxpool.Pool }

func NewProductUnitRepo(db *pgxpool.Pool) domain.ProductUnitRepository {
	return &productUnitRepo{db: db}
}

func (r *productUnitRepo) ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.ProductUnit, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, product_id, unit_name, conversion_to_base,
		       COALESCE(barcode, ''), is_active, created_at, updated_at
		FROM product_units
		WHERE tenant_id = $1 AND product_id = $2
		ORDER BY conversion_to_base`,
		tenantID, productID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var result []*domain.ProductUnit
	for rows.Next() {
		u := &domain.ProductUnit{}
		if err := rows.Scan(
			&u.ID, &u.TenantID, &u.ProductID, &u.UnitName, &u.ConversionToBase,
			&u.Barcode, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, u)
	}
	return result, nil
}

// ReplaceForProduct — حذف همه‌ی واحدهای موجود و درج لیست جدید در یک تراکنش.
func (r *productUnitRepo) ReplaceForProduct(ctx context.Context, tenantID, productID uuid.UUID, units []domain.ProductUnitInput) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`DELETE FROM product_units WHERE tenant_id = $1 AND product_id = $2`,
		tenantID, productID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	for _, u := range units {
		if u.UnitName == "" || u.ConversionToBase.LessThanOrEqual(decimal.Zero) {
			continue // ردیف ناقص نادیده گرفته می‌شود
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO product_units
			  (tenant_id, product_id, unit_name, conversion_to_base, barcode)
			VALUES ($1, $2, $3, $4, $5)`,
			tenantID, productID, u.UnitName, u.ConversionToBase, u.Barcode); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *productUnitRepo) GetConversion(ctx context.Context, tenantID, productID uuid.UUID, unitName string) (decimal.Decimal, bool, error) {
	row := r.db.QueryRow(ctx, `
		SELECT conversion_to_base FROM product_units
		WHERE tenant_id = $1 AND product_id = $2 AND unit_name = $3 AND is_active = TRUE`,
		tenantID, productID, unitName)
	var conv decimal.Decimal
	if err := row.Scan(&conv); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return decimal.Zero, false, nil
		}
		return decimal.Zero, false, apperror.ErrInternal.Wrap(err)
	}
	return conv, true, nil
}
