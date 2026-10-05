package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ── Production Order Costs ────────────────────────────────────────

type ProductionCostRepo struct{ db *pgxpool.Pool }

func NewProductionCostRepo(db *pgxpool.Pool) *ProductionCostRepo {
	return &ProductionCostRepo{db: db}
}

func (r *ProductionCostRepo) Add(ctx context.Context, tenantID uuid.UUID, in *domain.AddProductionCostInput) (*domain.ProductionOrderCost, error) {
	c := &domain.ProductionOrderCost{}
	err := r.db.QueryRow(ctx, `
		INSERT INTO production_order_costs
			(tenant_id, production_order_id, cost_type, description, amount, source_account_id)
		VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING id, tenant_id, production_order_id, cost_type, COALESCE(description,''), amount, source_account_id, created_at`,
		tenantID, in.ProductionOrderID, string(in.CostType), in.Description, in.Amount, in.SourceAccountID,
	).Scan(&c.ID, &c.TenantID, &c.ProductionOrderID, &c.CostType, &c.Description, &c.Amount, &c.SourceAccountID, &c.CreatedAt)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *ProductionCostRepo) ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.ProductionOrderCost, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, production_order_id, cost_type, COALESCE(description,''), amount, source_account_id, created_at
		FROM production_order_costs
		WHERE tenant_id = $1 AND production_order_id = $2
		ORDER BY created_at`, tenantID, orderID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.ProductionOrderCost
	for rows.Next() {
		c := &domain.ProductionOrderCost{}
		if err := rows.Scan(&c.ID, &c.TenantID, &c.ProductionOrderID, &c.CostType,
			&c.Description, &c.Amount, &c.SourceAccountID, &c.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *ProductionCostRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// ردیفی که به کالای در جریان ساخت جذب شده (سند حسابداری دارد) حذف نمی‌شود: تولید و حسابداری باید هم‌خوان بمانند
	ct, err := r.db.Exec(ctx, `DELETE FROM production_order_costs WHERE tenant_id=$1 AND id=$2 AND absorbed_at IS NULL`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		var absorbed bool
		if r.db.QueryRow(ctx, `SELECT absorbed_at IS NOT NULL FROM production_order_costs WHERE tenant_id=$1 AND id=$2`, tenantID, id).Scan(&absorbed) == nil && absorbed {
			return apperror.New("COST_ABSORBED", "این هزینه با ثبت رسید محصول به کالای در جریان ساخت جذب و سند حسابداری آن صادر شده؛ حذف آن ممکن نیست", 400)
		}
		return apperror.New("COST_NOT_FOUND", "ردیف هزینه یافت نشد", 404)
	}
	return nil
}

// SumByType — جمع سربار و دستمزد یک سفارش
func (r *ProductionCostRepo) SumByType(ctx context.Context, tenantID, orderID uuid.UUID) (overhead, labor decimal.Decimal, err error) {
	rows, err := r.db.Query(ctx, `
		SELECT cost_type, COALESCE(SUM(amount),0)
		FROM production_order_costs
		WHERE tenant_id=$1 AND production_order_id=$2
		GROUP BY cost_type`, tenantID, orderID)
	if err != nil {
		return decimal.Zero, decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	overhead, labor = decimal.Zero, decimal.Zero
	for rows.Next() {
		var ct string
		var amt decimal.Decimal
		if err := rows.Scan(&ct, &amt); err != nil {
			return decimal.Zero, decimal.Zero, apperror.ErrInternal.Wrap(err)
		}
		switch domain.ProdCostType(ct) {
		case domain.CostTypeOverhead:
			overhead = amt
		case domain.CostTypeLabor:
			labor = amt
		}
	}
	return overhead, labor, rows.Err()
}

// ── Manufacturing Settings ────────────────────────────────────────

type ManufacturingSettingsRepo struct{ db *pgxpool.Pool }

func NewManufacturingSettingsRepo(db *pgxpool.Pool) *ManufacturingSettingsRepo {
	return &ManufacturingSettingsRepo{db: db}
}

func (r *ManufacturingSettingsRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.ManufacturingSettings, error) {
	s := &domain.ManufacturingSettings{}
	err := r.db.QueryRow(ctx, `
		SELECT tenant_id, default_overhead_percent, default_labor_per_unit,
		       overhead_account_id, labor_account_id, auto_apply_defaults, created_at, updated_at
		FROM manufacturing_settings WHERE tenant_id = $1`, tenantID,
	).Scan(&s.TenantID, &s.DefaultOverheadPercent, &s.DefaultLaborPerUnit,
		&s.OverheadAccountID, &s.LaborAccountID, &s.AutoApplyDefaults, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// پیش‌فرض خالی (هنوز تنظیم نشده)
			return &domain.ManufacturingSettings{
				TenantID:               tenantID,
				DefaultOverheadPercent: decimal.Zero,
				DefaultLaborPerUnit:    decimal.Zero,
				AutoApplyDefaults:      false,
			}, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *ManufacturingSettingsRepo) Upsert(ctx context.Context, s *domain.ManufacturingSettings) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO manufacturing_settings
			(tenant_id, default_overhead_percent, default_labor_per_unit,
			 overhead_account_id, labor_account_id, auto_apply_defaults, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,NOW())
		ON CONFLICT (tenant_id) DO UPDATE SET
			default_overhead_percent = EXCLUDED.default_overhead_percent,
			default_labor_per_unit   = EXCLUDED.default_labor_per_unit,
			overhead_account_id      = EXCLUDED.overhead_account_id,
			labor_account_id         = EXCLUDED.labor_account_id,
			auto_apply_defaults      = EXCLUDED.auto_apply_defaults,
			updated_at               = NOW()`,
		s.TenantID, s.DefaultOverheadPercent, s.DefaultLaborPerUnit,
		s.OverheadAccountID, s.LaborAccountID, s.AutoApplyDefaults)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
