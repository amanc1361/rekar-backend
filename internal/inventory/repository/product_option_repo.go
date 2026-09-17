package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type productOptionRepo struct{ db *pgxpool.Pool }

func NewProductOptionRepo(db *pgxpool.Pool) domain.ProductOptionRepository {
	return &productOptionRepo{db: db}
}

func (r *productOptionRepo) ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.ProductOption, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, product_id, key, label, kind, COALESCE(role,''), is_required, sort_order,
		       min_value, max_value, step_value, default_value, COALESCE(unit_label,''),
		       addon_price, COALESCE(addon_price_mode,'fixed'), created_at, updated_at
		FROM product_options
		WHERE tenant_id = $1 AND product_id = $2
		ORDER BY sort_order, created_at`, tenantID, productID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.ProductOption
	byID := map[uuid.UUID]*domain.ProductOption{}
	for rows.Next() {
		o := &domain.ProductOption{}
		if err := rows.Scan(
			&o.ID, &o.TenantID, &o.ProductID, &o.Key, &o.Label, &o.Kind, &o.Role, &o.IsRequired, &o.SortOrder,
			&o.MinValue, &o.MaxValue, &o.StepValue, &o.DefaultValue, &o.UnitLabel,
			&o.AddonPrice, &o.AddonPriceMode, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		o.Values = []*domain.ProductOptionValue{}
		out = append(out, o)
		byID[o.ID] = o
	}
	if len(out) == 0 {
		return []*domain.ProductOption{}, nil
	}

	ids := make([]uuid.UUID, 0, len(out))
	for _, o := range out {
		ids = append(ids, o.ID)
	}
	vrows, err := r.db.Query(ctx, `
		SELECT id, option_id, value, price_delta, COALESCE(delta_mode,'fixed'), sort_order, is_active
		FROM product_option_values WHERE option_id = ANY($1) ORDER BY sort_order, value`, ids)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer vrows.Close()
	for vrows.Next() {
		v := &domain.ProductOptionValue{}
		if err := vrows.Scan(&v.ID, &v.OptionID, &v.Value, &v.PriceDelta, &v.DeltaMode, &v.SortOrder, &v.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if o, ok := byID[v.OptionID]; ok {
			o.Values = append(o.Values, v)
		}
	}
	return out, nil
}

// ReplaceForProduct — جایگزینی کامل گزینه‌ها و مقادیر در یک تراکنش
func (r *productOptionRepo) ReplaceForProduct(ctx context.Context, tenantID, productID uuid.UUID, options []domain.ProductOptionInput) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `DELETE FROM product_options WHERE tenant_id=$1 AND product_id=$2`, tenantID, productID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	for i, o := range options {
		if o.Key == "" || o.Label == "" {
			continue
		}
		mode := o.AddonPriceMode
		if mode == "" {
			mode = domain.DeltaFixed
		}
		var optID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO product_options
			  (tenant_id, product_id, key, label, kind, role, is_required, sort_order,
			   min_value, max_value, step_value, default_value, unit_label, addon_price, addon_price_mode)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`,
			tenantID, productID, o.Key, o.Label, string(o.Kind), string(o.Role), o.IsRequired, i,
			o.MinValue, o.MaxValue, o.StepValue, o.DefaultValue, o.UnitLabel, o.AddonPrice, string(mode),
		).Scan(&optID); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		for j, v := range o.Values {
			if v.Value == "" {
				continue
			}
			dm := v.DeltaMode
			if dm == "" {
				dm = domain.DeltaFixed
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO product_option_values (option_id, value, price_delta, delta_mode, sort_order)
				VALUES ($1,$2,$3,$4,$5)`, optID, v.Value, v.PriceDelta, string(dm), j); err != nil {
				return apperror.ErrInternal.Wrap(err)
			}
		}
	}
	return tx.Commit(ctx)
}
