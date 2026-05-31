package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type DepLineRepo struct{ db *pgxpool.Pool }

func NewDepLineRepo(db *pgxpool.Pool) *DepLineRepo { return &DepLineRepo{db: db} }

const depLineColumns = `l.id, l.tenant_id, l.period_id, l.asset_id, l.category_id,
	l.opening_book_value, l.depreciation_amount, l.closing_book_value,
	l.method_used, COALESCE(l.notes,''), l.created_at,
	COALESCE(a.asset_no,''), COALESCE(a.name,''),
	COALESCE(c.name,''),
	COALESCE(c.dep_expense_account_code,''),
	COALESCE(c.accumulated_dep_account_code,'')`

const depLineJoins = `FROM fa_depreciation_lines l
	LEFT JOIN fa_assets a ON a.id = l.asset_id
	LEFT JOIN fa_categories c ON c.id = l.category_id`

func scanDepLine(row pgx.Row) (*domain.DepreciationLine, error) {
	l := &domain.DepreciationLine{}
	err := row.Scan(
		&l.ID, &l.TenantID, &l.PeriodID, &l.AssetID, &l.CategoryID,
		&l.OpeningBookValue, &l.DepreciationAmount, &l.ClosingBookValue,
		&l.MethodUsed, &l.Notes, &l.CreatedAt,
		&l.AssetNo, &l.AssetName, &l.CategoryName,
		&l.CategoryDepExpAccCode, &l.CategoryAccDepAccCode,
	)
	if err != nil {
		return nil, err
	}
	l.AssetName = strings.TrimSpace(l.AssetName)
	return l, nil
}

func (r *DepLineRepo) Create(ctx context.Context, l *domain.DepreciationLine) error {
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO fa_depreciation_lines (
			id, tenant_id, period_id, asset_id, category_id,
			opening_book_value, depreciation_amount, closing_book_value,
			method_used, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''))`,
		l.ID, l.TenantID, l.PeriodID, l.AssetID, l.CategoryID,
		l.OpeningBookValue, l.DepreciationAmount, l.ClosingBookValue,
		l.MethodUsed, l.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("DEP_LINE_EXISTS",
				"این دارایی قبلاً در این دوره استهلاک شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *DepLineRepo) DeleteByPeriod(ctx context.Context, tenantID, periodID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM fa_depreciation_lines WHERE tenant_id=$1 AND period_id=$2`,
		tenantID, periodID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *DepLineRepo) ListByPeriod(ctx context.Context, tenantID, periodID uuid.UUID) ([]*domain.DepreciationLine, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+depLineColumns+` `+depLineJoins+`
		 WHERE l.tenant_id=$1 AND l.period_id=$2
		 ORDER BY a.asset_no`,
		tenantID, periodID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.DepreciationLine, 0)
	for rows.Next() {
		l, err := scanDepLine(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, l)
	}
	return out, nil
}

func (r *DepLineRepo) ListByAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]*domain.DepreciationLine, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+depLineColumns+` `+depLineJoins+`
		 LEFT JOIN fa_depreciation_periods p ON p.id = l.period_id
		 WHERE l.tenant_id=$1 AND l.asset_id=$2
		 ORDER BY p.year_jalali DESC, p.month_jalali DESC`,
		tenantID, assetID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.DepreciationLine, 0)
	for rows.Next() {
		l, err := scanDepLine(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, l)
	}
	return out, nil
}

func (r *DepLineRepo) GetByPeriodAsset(ctx context.Context, tenantID, periodID, assetID uuid.UUID) (*domain.DepreciationLine, error) {
	l, err := scanDepLine(r.db.QueryRow(ctx,
		`SELECT `+depLineColumns+` `+depLineJoins+`
		 WHERE l.tenant_id=$1 AND l.period_id=$2 AND l.asset_id=$3`,
		tenantID, periodID, assetID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return l, nil
}
