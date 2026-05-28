package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/subscription/domain"
)

type PlanRepo struct {
	db *pgxpool.Pool
}

func NewPlanRepo(db *pgxpool.Pool) *PlanRepo {
	return &PlanRepo{db: db}
}

func (r *PlanRepo) List(ctx context.Context, onlyActive bool) ([]*domain.Plan, error) {
	q := `SELECT id, code, name, description, duration_days, price_irr, discount_percent, is_active,
	             limits, display_order, created_at, updated_at
	      FROM subscription_plans`
	if onlyActive {
		q += ` WHERE is_active = TRUE`
	}
	q += ` ORDER BY display_order, price_irr`
	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن پلن‌ها")
	}
	defer rows.Close()
	var out []*domain.Plan
	for rows.Next() {
		p := &domain.Plan{}
		var desc *string
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &desc, &p.DurationDays, &p.PriceIRR,
			&p.DiscountPercent, &p.IsActive, &p.Limits, &p.DisplayOrder, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, apperror.Wrap(err, "DB_ERROR", "خطا در scan")
		}
		if desc != nil {
			p.Description = *desc
		}
		out = append(out, p)
	}
	return out, nil
}

func (r *PlanRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Plan, error) {
	return r.queryOne(ctx, "WHERE id = $1", id)
}

func (r *PlanRepo) GetByCode(ctx context.Context, code string) (*domain.Plan, error) {
	return r.queryOne(ctx, "WHERE code = $1", code)
}

func (r *PlanRepo) queryOne(ctx context.Context, where string, args ...any) (*domain.Plan, error) {
	p := &domain.Plan{}
	var desc *string
	err := r.db.QueryRow(ctx, `
		SELECT id, code, name, description, duration_days, price_irr, discount_percent, is_active,
		       limits, display_order, created_at, updated_at
		FROM subscription_plans `+where, args...).Scan(
		&p.ID, &p.Code, &p.Name, &desc, &p.DurationDays, &p.PriceIRR,
		&p.DiscountPercent, &p.IsActive, &p.Limits, &p.DisplayOrder, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrNotFound
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن پلن")
	}
	if desc != nil {
		p.Description = *desc
	}
	return p, nil
}

func (r *PlanRepo) Create(ctx context.Context, p *domain.Plan) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if len(p.Limits) == 0 {
		p.Limits = []byte("{}")
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO subscription_plans (id, code, name, description, duration_days,
		                                 price_irr, discount_percent, is_active, limits, display_order)
		VALUES ($1, $2, $3, NULLIF($4,''), $5, $6, $7, $8, $9, $10)`,
		p.ID, p.Code, p.Name, p.Description, p.DurationDays,
		p.PriceIRR, p.DiscountPercent, p.IsActive, p.Limits, p.DisplayOrder,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ایجاد پلن")
	}
	return nil
}

func (r *PlanRepo) Update(ctx context.Context, p *domain.Plan) error {
	if len(p.Limits) == 0 {
		p.Limits = []byte("{}")
	}
	_, err := r.db.Exec(ctx, `
		UPDATE subscription_plans SET
			name = $2, description = NULLIF($3,''), duration_days = $4,
			price_irr = $5, discount_percent = $6, is_active = $7, limits = $8,
			display_order = $9, updated_at = NOW()
		WHERE id = $1`,
		p.ID, p.Name, p.Description, p.DurationDays,
		p.PriceIRR, p.DiscountPercent, p.IsActive, p.Limits, p.DisplayOrder,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ویرایش پلن")
	}
	return nil
}

func (r *PlanRepo) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM subscription_plans WHERE id = $1`, id)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در حذف پلن")
	}
	return nil
}
