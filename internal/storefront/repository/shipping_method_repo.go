package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

type shippingMethodRepo struct{ db *pgxpool.Pool }

func NewShippingMethodRepo(db *pgxpool.Pool) domain.ShippingMethodRepository {
	return &shippingMethodRepo{db: db}
}

const shippingCols = `
	id, tenant_id, name, description, cost_type,
	base_cost, free_above, estimated_days, is_active, sort_order`

func scanShipping(row pgx.Row) (*domain.ShippingMethod, error) {
	m := &domain.ShippingMethod{}
	var freeAbove decimal.NullDecimal
	err := row.Scan(
		&m.ID, &m.TenantID, &m.Name, &m.Description, &m.CostType,
		&m.BaseCost, &freeAbove, &m.EstimatedDays, &m.IsActive, &m.SortOrder,
	)
	if err != nil {
		return nil, err
	}
	if freeAbove.Valid {
		m.FreeAbove = &freeAbove.Decimal
	}
	return m, nil
}

func (r *shippingMethodRepo) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*domain.ShippingMethod, error) {
	q := `SELECT ` + shippingCols + ` FROM shipping_methods WHERE tenant_id=$1`
	if activeOnly {
		q += ` AND is_active = true`
	}
	q += ` ORDER BY sort_order ASC, created_at ASC`
	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.ShippingMethod
	for rows.Next() {
		m, err := scanShipping(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, m)
	}
	return out, nil
}

func (r *shippingMethodRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.ShippingMethod, error) {
	row := r.db.QueryRow(ctx, `SELECT `+shippingCols+` FROM shipping_methods WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	m, err := scanShipping(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHIPPING_NOT_FOUND", "روش ارسال یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return m, nil
}

func (r *shippingMethodRepo) Create(ctx context.Context, m *domain.ShippingMethod) error {
	var freeAbove any
	if m.FreeAbove != nil {
		freeAbove = *m.FreeAbove
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO shipping_methods
			(tenant_id, name, description, cost_type, base_cost, free_above, estimated_days, is_active, sort_order)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING `+shippingCols,
		m.TenantID, m.Name, m.Description, m.CostType, m.BaseCost, freeAbove,
		m.EstimatedDays, m.IsActive, m.SortOrder)
	created, err := scanShipping(row)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	*m = *created
	return nil
}

func (r *shippingMethodRepo) Update(ctx context.Context, m *domain.ShippingMethod) error {
	var freeAbove any
	if m.FreeAbove != nil {
		freeAbove = *m.FreeAbove
	}
	row := r.db.QueryRow(ctx, `
		UPDATE shipping_methods SET
			name=$3, description=$4, cost_type=$5, base_cost=$6,
			free_above=$7, estimated_days=$8, is_active=$9, sort_order=$10,
			updated_at=NOW()
		WHERE id=$1 AND tenant_id=$2
		RETURNING `+shippingCols,
		m.ID, m.TenantID, m.Name, m.Description, m.CostType, m.BaseCost,
		freeAbove, m.EstimatedDays, m.IsActive, m.SortOrder)
	updated, err := scanShipping(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("SHIPPING_NOT_FOUND", "روش ارسال یافت نشد", 404)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	*m = *updated
	return nil
}

func (r *shippingMethodRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM shipping_methods WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
