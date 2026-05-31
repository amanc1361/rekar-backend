package repository

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CategoryRepo struct{ db *pgxpool.Pool }

func NewCategoryRepo(db *pgxpool.Pool) *CategoryRepo { return &CategoryRepo{db: db} }

func itoa(n int) string { return strconv.Itoa(n) }

const catColumns = `id, tenant_id, code, name,
	COALESCE(cost_account_code,''),
	COALESCE(accumulated_dep_account_code,''),
	COALESCE(dep_expense_account_code,''),
	default_useful_life_years, default_dep_method, default_salvage_percent,
	is_active, COALESCE(notes,''), created_at, updated_at`

func scanCategory(row pgx.Row) (*domain.AssetCategory, error) {
	c := &domain.AssetCategory{}
	err := row.Scan(
		&c.ID, &c.TenantID, &c.Code, &c.Name,
		&c.CostAccountCode, &c.AccumulatedDepAccountCode, &c.DepExpenseAccountCode,
		&c.DefaultUsefulLifeYears, &c.DefaultDepMethod, &c.DefaultSalvagePercent,
		&c.IsActive, &c.Notes, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (r *CategoryRepo) Create(ctx context.Context, c *domain.AssetCategory) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO fa_categories (
			id, tenant_id, code, name,
			cost_account_code, accumulated_dep_account_code, dep_expense_account_code,
			default_useful_life_years, default_dep_method, default_salvage_percent,
			is_active, notes
		) VALUES (
			$1,$2,$3,$4,
			NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),
			$8,$9,$10,$11,NULLIF($12,'')
		)`,
		c.ID, c.TenantID, c.Code, c.Name,
		c.CostAccountCode, c.AccumulatedDepAccountCode, c.DepExpenseAccountCode,
		c.DefaultUsefulLifeYears, c.DefaultDepMethod, c.DefaultSalvagePercent,
		c.IsActive, c.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("CATEGORY_CODE_TAKEN", "این کد گروه قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *CategoryRepo) Update(ctx context.Context, c *domain.AssetCategory) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE fa_categories SET
			name=$3,
			cost_account_code=NULLIF($4,''),
			accumulated_dep_account_code=NULLIF($5,''),
			dep_expense_account_code=NULLIF($6,''),
			default_useful_life_years=$7,
			default_dep_method=$8,
			default_salvage_percent=$9,
			is_active=$10,
			notes=NULLIF($11,''),
			updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		c.TenantID, c.ID,
		c.Name,
		c.CostAccountCode, c.AccumulatedDepAccountCode, c.DepExpenseAccountCode,
		c.DefaultUsefulLifeYears, c.DefaultDepMethod, c.DefaultSalvagePercent,
		c.IsActive, c.Notes,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("CATEGORY_NOT_FOUND", "گروه دارایی یافت نشد", 404)
	}
	return nil
}

func (r *CategoryRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	count, err := r.CountAssetsInCategory(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return apperror.New("CATEGORY_HAS_ASSETS",
			"این گروه دارای دارایی است و قابل حذف نیست — می‌توانید آن را غیرفعال کنید", 409)
	}
	ct, err := r.db.Exec(ctx, `DELETE FROM fa_categories WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("CATEGORY_NOT_FOUND", "گروه دارایی یافت نشد", 404)
	}
	return nil
}

func (r *CategoryRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.AssetCategory, error) {
	c, err := scanCategory(r.db.QueryRow(ctx,
		`SELECT `+catColumns+` FROM fa_categories WHERE tenant_id=$1 AND id=$2`,
		tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CATEGORY_NOT_FOUND", "گروه دارایی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *CategoryRepo) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.AssetCategory, error) {
	c, err := scanCategory(r.db.QueryRow(ctx,
		`SELECT `+catColumns+` FROM fa_categories WHERE tenant_id=$1 AND code=$2`,
		tenantID, code))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *CategoryRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.CategoryListFilter) ([]*domain.AssetCategory, error) {
	args := []any{tenantID}
	conds := []string{"tenant_id=$1"}
	if filter.OnlyActive {
		conds = append(conds, "is_active=TRUE")
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		i := itoa(len(args))
		conds = append(conds, "(code ILIKE $"+i+" OR name ILIKE $"+i+")")
	}
	where := strings.Join(conds, " AND ")

	rows, err := r.db.Query(ctx,
		`SELECT `+catColumns+` FROM fa_categories WHERE `+where+` ORDER BY code`,
		args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.AssetCategory, 0)
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		// محاسبه تعداد دارایی
		cnt, _ := r.CountAssetsInCategory(ctx, tenantID, c.ID)
		c.AssetCount = int(cnt)
		out = append(out, c)
	}
	return out, nil
}

func (r *CategoryRepo) CountAssetsInCategory(ctx context.Context, tenantID, categoryID uuid.UUID) (int64, error) {
	var count int64
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM fa_assets WHERE tenant_id=$1 AND category_id=$2`,
		tenantID, categoryID).Scan(&count)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return count, nil
}
