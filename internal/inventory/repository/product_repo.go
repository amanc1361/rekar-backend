package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type productRepo struct{ db *pgxpool.Pool }

func NewProductRepo(db *pgxpool.Pool) domain.ProductRepository {
	return &productRepo{db: db}
}

const productCols = `
	id, tenant_id, category_id, code, name, COALESCE(description, ''),
	product_type, base_unit, valuation_method,
	track_stock, COALESCE(tracking_mode, 'none'), min_stock_level, max_stock_level, reorder_point,
	COALESCE(barcode, ''), COALESCE(sku, ''), COALESCE(image_url, ''), tax_rate,
	inventory_account_id, cogs_account_id, revenue_account_id,
	is_active, created_at, updated_at`

func (r *productRepo) scan(row pgx.Row) (*domain.Product, error) {
	p := &domain.Product{}
	err := row.Scan(
		&p.ID, &p.TenantID, &p.CategoryID, &p.Code, &p.Name, &p.Description,
		&p.ProductType, &p.BaseUnit, &p.ValuationMethod,
		&p.TrackStock, &p.TrackingMode, &p.MinStockLevel, &p.MaxStockLevel, &p.ReorderPoint,
		&p.Barcode, &p.SKU, &p.ImageURL, &p.TaxRate,
		&p.InventoryAccountID, &p.COGSAccountID, &p.RevenueAccountID,
		&p.IsActive, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *productRepo) Create(ctx context.Context, in *domain.CreateProductInput) (*domain.Product, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO products
		  (tenant_id, category_id, code, name, description,
		   product_type, base_unit, valuation_method,
		   track_stock, tracking_mode, min_stock_level, max_stock_level, reorder_point,
		   barcode, sku, tax_rate,
		   inventory_account_id, cogs_account_id, revenue_account_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		RETURNING `+productCols,
		in.TenantID, in.CategoryID, in.Code, in.Name, in.Description,
		in.ProductType, in.BaseUnit, in.ValuationMethod,
		in.TrackStock, normalizeTrackingMode(in.TrackingMode), in.MinStockLevel, in.MaxStockLevel, in.ReorderPoint,
		nullableStr(in.Barcode), nullableStr(in.SKU), in.TaxRate,
		in.InventoryAccountID, in.COGSAccountID, in.RevenueAccountID,
	)
	p, err := r.scan(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_PRODUCT_CODE", "کد محصول تکراری است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *productRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateProductInput) (*domain.Product, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE products
		SET category_id = $1, name = $2, description = $3, base_unit = $4,
		    min_stock_level = $5, max_stock_level = $6, reorder_point = $7,
		    barcode = $8, sku = $9, tax_rate = $10,
		    inventory_account_id = $11, cogs_account_id = $12, revenue_account_id = $13,
		    is_active = $14, tracking_mode = $17, updated_at = NOW()
		WHERE id = $15 AND tenant_id = $16
		RETURNING `+productCols,
		in.CategoryID, in.Name, in.Description, in.BaseUnit,
		in.MinStockLevel, in.MaxStockLevel, in.ReorderPoint,
		nullableStr(in.Barcode), nullableStr(in.SKU), in.TaxRate,
		in.InventoryAccountID, in.COGSAccountID, in.RevenueAccountID,
		in.IsActive, id, tenantID, normalizeTrackingMode(in.TrackingMode))
	p, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PRODUCT_NOT_FOUND", "محصول یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *productRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM products WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("PRODUCT_NOT_FOUND", "محصول یافت نشد", 404)
	}
	return nil
}

func (r *productRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Product, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+productCols+` FROM products WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	p, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PRODUCT_NOT_FOUND", "محصول یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *productRepo) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.Product, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+productCols+` FROM products WHERE code = $1 AND tenant_id = $2`,
		code, tenantID)
	p, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PRODUCT_NOT_FOUND", "محصول یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *productRepo) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListProductOptions) ([]*domain.Product, int64, error) {
	where := ` WHERE tenant_id = $1`
	args := []any{tenantID}
	i := 2
	if opts.CategoryID != nil {
		where += fmt.Sprintf(" AND category_id = $%d", i)
		args = append(args, *opts.CategoryID)
		i++
	}
	if opts.ActiveOnly {
		where += " AND is_active = TRUE"
	}
	if opts.ProductType != nil {
		where += fmt.Sprintf(" AND product_type = $%d", i)
		args = append(args, *opts.ProductType)
		i++
	}
	if opts.Search != "" {
		where += fmt.Sprintf(" AND (name ILIKE $%d OR code ILIKE $%d OR barcode ILIKE $%d)", i, i, i)
		args = append(args, "%"+opts.Search+"%")
		i++
	}

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM products"+where, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	query := `SELECT ` + productCols + ` FROM products` + where + " ORDER BY code"
	if opts.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", i, i+1)
		args = append(args, opts.Limit, opts.Offset)
		i += 2
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	products := []*domain.Product{}
	for rows.Next() {
		p, err := r.scan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		products = append(products, p)
	}
	return products, total, nil
}

func (r *productRepo) Search(ctx context.Context, tenantID uuid.UUID, query string, limit int) ([]*domain.Product, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+productCols+` FROM products
		WHERE tenant_id = $1 AND is_active = TRUE
		  AND (name ILIKE $2 OR code ILIKE $2 OR barcode ILIKE $2 OR sku ILIKE $2)
		ORDER BY name
		LIMIT $3`,
		tenantID, "%"+query+"%", limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	products := []*domain.Product{}
	for rows.Next() {
		p, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		products = append(products, p)
	}
	return products, nil
}

func (r *productRepo) HasMovements(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM stock_movements WHERE product_id = $1 AND tenant_id = $2)`,
		id, tenantID).Scan(&exists)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return exists, nil
}

func normalizeTrackingMode(m domain.TrackingMode) domain.TrackingMode {
	switch m {
	case domain.TrackingBatch, domain.TrackingSerial:
		return m
	default:
		return domain.TrackingNone
	}
}

func nullableStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

// UpdateImageURL — به‌روزرسانی فقط فیلد image_url (Phase 4.2)
func (r *productRepo) UpdateImageURL(
	ctx context.Context, tenantID, id uuid.UUID, imageURL string,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE products SET image_url = NULLIF($1, ''), updated_at = NOW()
		WHERE tenant_id = $2 AND id = $3`,
		imageURL, tenantID, id,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("PRODUCT_NOT_FOUND", "محصول یافت نشد", 404)
	}
	return nil
}
