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
	"github.com/saas-accounting/backend/internal/shared/listquery"
)

// ProductStockListSpec — ستون‌های مجاز لیست کالاها (کلیدها همان کلیدهای UI‌اند)
var ProductStockListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"code":          {SQL: "x.code", Kind: listquery.Text},
		"name":          {SQL: "x.name", Kind: listquery.Text},
		"unit":          {SQL: "x.unit", Kind: listquery.Text},
		"category":      {SQL: "x.category", Kind: listquery.Text},
		"stock":         {SQL: "x.stock", Kind: listquery.Number},
		"sale_price":    {SQL: "x.sale_price", Kind: listquery.Number},
		"barcode":       {SQL: "x.barcode", Kind: listquery.Text},
		"tax_item_code": {SQL: "x.tax_item_code", Kind: listquery.Text},
		"warehouse":     {SQL: "x.warehouse", Kind: listquery.Text},
		"location":      {SQL: "x.location", Kind: listquery.Text},
	},
	DefaultSort: "code",
	TieBreaker:  "x.warehouse, x.variant_id",
}

type productListRepo struct{ db *pgxpool.Pool }

func NewProductListRepo(db *pgxpool.Pool) domain.ProductListRepository {
	return &productListRepo{db: db}
}

// StockList — ردیف‌ها:
//   - انبارهای انتخاب‌شده: هر کالا × هر انبار انتخابی (موجودی صفر هم)
//   - همه‌ی انبارها: ردیف‌های موجودی واقعی + یک ردیف برای کالای بدون موجودی
//
// کالای مادرِ دارای گونه (موجودی ندارد؛ گونه‌ها دارند) نمی‌آید.
func (r *productListRepo) StockList(ctx context.Context, tenantID uuid.UUID, warehouseIDs []uuid.UUID, q *listquery.Query) ([]*domain.ProductStockRow, int64, error) {
	args := []any{tenantID}
	var rowsSQL string
	if len(warehouseIDs) > 0 {
		args = append(args, warehouseIDs)
		rowsSQL = `
			SELECT pr.*, w.id AS warehouse_id, w.name AS warehouse,
			       COALESCE(si.quantity, 0) AS stock, COALESCE(pl.location, '') AS location
			  FROM prod pr
			 CROSS JOIN warehouses w
			  LEFT JOIN stock_items si ON si.variant_id = pr.variant_id AND si.warehouse_id = w.id
			  LEFT JOIN product_locations pl ON pl.variant_id = pr.variant_id AND pl.warehouse_id = w.id
			 WHERE w.tenant_id = $1 AND w.id = ANY($2)`
	} else {
		rowsSQL = `
			SELECT pr.*, w.id AS warehouse_id, w.name AS warehouse,
			       si.quantity AS stock, COALESCE(pl.location, '') AS location
			  FROM prod pr
			  JOIN stock_items si ON si.variant_id = pr.variant_id AND si.tenant_id = $1
			  JOIN warehouses w ON w.id = si.warehouse_id
			  LEFT JOIN product_locations pl ON pl.variant_id = pr.variant_id AND pl.warehouse_id = w.id
			UNION ALL
			SELECT pr.*, NULL::uuid, ''::text, 0::numeric, ''::text
			  FROM prod pr
			 WHERE NOT EXISTS (SELECT 1 FROM stock_items si WHERE si.variant_id = pr.variant_id)`
	}
	conds, fargs := q.Where(len(args) + 1)
	args = append(args, fargs...)
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	lo, largs := q.LimitOffset(len(args) + 1)
	args = append(args, largs...)

	sql := `
		WITH RECURSIVE cat AS (
			SELECT id, name::text AS path FROM product_categories WHERE tenant_id = $1 AND parent_id IS NULL
			UNION ALL
			SELECT c.id, cat.path || ' / ' || c.name FROM product_categories c JOIN cat ON c.parent_id = cat.id
			 WHERE c.tenant_id = $1
		),
		prod AS (
			-- هر گونه یک قلم؛ فی فروش = قیمت فعال گونه در فهرست پیش‌فرض (واحد اصلی،
			-- معتبر امروز)، بارکد = بارکد اصلی گونه
			SELECT p.variant_id, p.product_id, p.code, p.display_name AS name, p.base_unit AS unit,
			       COALESCE(cat.path, '') AS category,
			       COALESCE((SELECT vp.price FROM product_variant_prices vp
			                   JOIN price_lists dl ON dl.id = vp.price_list_id AND dl.is_default
			                  WHERE vp.variant_id = p.variant_id AND vp.product_unit_id IS NULL AND vCOALESCE((SELECT tc.tax_item_code FROM tax_item_codes tc WHERE tc.tenant_id=$1 AND tc.item_type='goods' AND tc.item_id=p.variant_id), '') AS tax_item_code,
 p.is_active
			                    AND (vp.start_date IS NULL OR vp.start_date <= CURRENT_DATE)
			                    AND (vp.end_date IS NULL OR vp.end_date >= CURRENT_DATE)
			                  ORDER BY vp.start_date DESC NULLS LAST LIMIT 1), 0) AS sale_price,
			       COALESCE((SELECT b.barcode FROM product_barcodes b
			                  WHERE b.variant_id = p.variant_id AND b.product_unit_id IS NULL AND b.is_active
			                  ORDER BY b.is_primary DESC LIMIT 1), '') AS barcode,
			       COALESCE((SELECT tc.tax_item_code FROM tax_item_codes tc WHERE tc.tenant_id=$1 AND tc.item_type='goods' AND tc.item_id=p.variant_id), '') AS tax_item_code,
 p.is_active
			  FROM variant_catalog p
			  LEFT JOIN cat ON cat.id = p.category_id
			 WHERE p.tenant_id = $1
		),
		x AS (` + rowsSQL + `)
		SELECT x.variant_id, x.product_id, x.code, x.name, x.unit, x.category, x.stock, x.sale_price, x.barcode,
		       x.warehouse_id, x.warehouse, x.location, x.is_active, x.tax_item_code, count(*) OVER ()
		  FROM x` + where + q.OrderBy() + lo

	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(fmt.Errorf("product stock list: %w", err))
	}
	defer rows.Close()
	out := []*domain.ProductStockRow{}
	var total int64
	for rows.Next() {
		x := &domain.ProductStockRow{}
		if err := rows.Scan(&x.VariantID, &x.ProductID, &x.Code, &x.Name, &x.Unit, &x.Category, &x.Stock, &x.SalePrice, &x.Barcode,
			&x.WarehouseID, &x.Warehouse, &x.Location, &x.IsActive, &x.TaxItemCode, &total); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}

// ── موقعیت کالا در انبار ──────────────────────────────────────────

type productLocationRepo struct{ db *pgxpool.Pool }

func NewProductLocationRepo(db *pgxpool.Pool) domain.ProductLocationRepository {
	return &productLocationRepo{db: db}
}

// Set — انبار و کالا باید متعلق به همین شرکت باشند (در همان کوئری بررسی می‌شود)
func (r *productLocationRepo) Set(ctx context.Context, tenantID, warehouseID, productID uuid.UUID, location string, by uuid.UUID) error {
	location = strings.TrimSpace(location)
	if location == "" {
		_, err := r.db.Exec(ctx, `DELETE FROM product_locations WHERE tenant_id = $1 AND warehouse_id = $2 AND variant_id = $3`,
			tenantID, warehouseID, productID)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		return nil
	}
	if len([]rune(location)) > 200 {
		return apperror.New("LOCATION_TOO_LONG", "موقعیت حداکثر ۲۰۰ حرف است", 400)
	}
	cmd, err := r.db.Exec(ctx, `
		INSERT INTO product_locations (tenant_id, warehouse_id, variant_id, location, updated_by)
		SELECT $1, w.id, p.id, $4, $5
		  FROM warehouses w, product_variants p
		 WHERE w.id = $2 AND w.tenant_id = $1 AND p.id = $3 AND p.tenant_id = $1
		ON CONFLICT (warehouse_id, variant_id)
		DO UPDATE SET location = EXCLUDED.location, updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		tenantID, warehouseID, productID, location, by)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("NOT_FOUND", "انبار یا کالا پیدا نشد", 404)
	}
	return nil
}

func (r *productLocationRepo) Get(ctx context.Context, tenantID, warehouseID, productID uuid.UUID) (string, error) {
	var loc string
	err := r.db.QueryRow(ctx, `SELECT location FROM product_locations WHERE tenant_id = $1 AND warehouse_id = $2 AND variant_id = $3`,
		tenantID, warehouseID, productID).Scan(&loc)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return loc, nil
}

// DistinctUnits — واحدهای استفاده‌شده در کالاهای شرکت (واحد اصلی و واحدهای فرعی)؛
// برای پیشنهاد در ورودی قابل تایپ واحد
func (r *productListRepo) DistinctUnits(ctx context.Context, tenantID uuid.UUID) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT name FROM units WHERE tenant_id = $1 AND is_active ORDER BY unit_group, name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
