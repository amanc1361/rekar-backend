package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type categoryRepo struct{ db *pgxpool.Pool }

var errDuplicateCategoryCode = apperror.New("DUPLICATE_CATEGORY_CODE", "کد گروه تکراری است", 409)

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func NewCategoryRepo(db *pgxpool.Pool) domain.CategoryRepository {
	return &categoryRepo{db: db}
}

const categoryCols = "id, tenant_id, parent_id, COALESCE(code, ''), name, COALESCE(description, ''), path, level, is_active, created_at, updated_at"

func (r *categoryRepo) scanCategory(row pgx.Row) (*domain.ProductCategory, error) {
	c := &domain.ProductCategory{}
	err := row.Scan(&c.ID, &c.TenantID, &c.ParentID, &c.Code, &c.Name, &c.Description, &c.Path, &c.Level, &c.IsActive, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (r *categoryRepo) Create(ctx context.Context, in *domain.CreateCategoryInput) (*domain.ProductCategory, error) {
	// Calc path and level
	path := in.Name
	level := 0
	if in.ParentID != nil {
		parent, err := r.GetByID(ctx, in.TenantID, *in.ParentID)
		if err != nil {
			return nil, apperror.New("PARENT_NOT_FOUND", "دسته‌ی والد یافت نشد", 400)
		}
		path = parent.Path + "/" + in.Name
		level = parent.Level + 1
	}

	row := r.db.QueryRow(ctx, `
		INSERT INTO product_categories
		  (tenant_id, parent_id, code, name, description, path, level)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7)
		RETURNING `+categoryCols,
		in.TenantID, in.ParentID, in.Code, in.Name, in.Description, path, level)
	c, err := r.scanCategory(row)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, errDuplicateCategoryCode
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *categoryRepo) Update(ctx context.Context, tenantID, id uuid.UUID, code, name, description string) (*domain.ProductCategory, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE product_categories
		SET code = NULLIF($5, ''), name = $1, description = $2, updated_at = NOW()
		WHERE id = $3 AND tenant_id = $4
		RETURNING `+categoryCols,
		name, description, id, tenantID, code)
	c, err := r.scanCategory(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CATEGORY_NOT_FOUND", "دسته یافت نشد", 404)
		}
		if isUniqueViolation(err) {
			return nil, errDuplicateCategoryCode
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *categoryRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM product_categories WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CATEGORY_NOT_FOUND", "دسته یافت نشد", 404)
	}
	return nil
}

func (r *categoryRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.ProductCategory, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+categoryCols+` FROM product_categories WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	c, err := r.scanCategory(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CATEGORY_NOT_FOUND", "دسته یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *categoryRepo) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.ProductCategory, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+categoryCols+` FROM product_categories WHERE tenant_id = $1 ORDER BY path`,
		tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	cats := []*domain.ProductCategory{}
	for rows.Next() {
		c, err := r.scanCategory(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		cats = append(cats, c)
	}
	return cats, nil
}

func (r *categoryRepo) HasChildren(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM product_categories WHERE parent_id = $1 AND tenant_id = $2)`,
		id, tenantID).Scan(&exists)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return exists, nil
}

func (r *categoryRepo) HasProducts(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM products WHERE category_id = $1 AND tenant_id = $2)`,
		id, tenantID).Scan(&exists)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return exists, nil
}

var _ = fmt.Sprintf
