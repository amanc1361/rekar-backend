package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

type posProductRepo struct {
	db *pgxpool.Pool
}

func NewPOSProductRepo(db *pgxpool.Pool) domain.POSProductRepository {
	return &posProductRepo{db: db}
}

// ─── Query base ────────────────────────────────────────────────────
//
// یک LEFT JOIN روی stock_items با SUM(quantity) برای جمع موجودی
// از همه warehouse ها. اگر یک محصول track_stock=false (مثل خدمت) باشد،
// موجودی NULL خواهد بود (که 0 می‌کنیم).
const posProductBaseQuery = `
SELECT
	p.id, p.tenant_id, p.code, p.name,
	COALESCE(p.barcode, ''), COALESCE(p.sku, ''),
	COALESCE(p.image_url, ''), p.base_unit, p.tax_rate,
	-- قیمت فروش: فعلاً قیمت ثابتی نداریم. در فاز بعد از price_list می‌آید.
	-- موقتاً از avg_cost stock_items × 1.3 استفاده می‌کنیم (markup 30%)
	-- یا 0 اگر اطلاعاتی نیست. در عمل tenant باید قیمت‌ها را در price_list
	-- تنظیم کند.
	COALESCE(NULLIF(MAX(s.avg_cost), 0) * 1.3, 0)::numeric(20,2) AS sale_price,
	COALESCE(SUM(s.quantity), 0) AS stock_on_hand,
	p.track_stock,
	p.category_id, COALESCE(c.name, '') AS category_name,
	p.updated_at
FROM products p
LEFT JOIN stock_items s ON s.product_id = p.id AND s.tenant_id = p.tenant_id
LEFT JOIN product_categories c ON c.id = p.category_id
`

// ─── Scan ───────────────────────────────────────────────────────────

func scanPOSProduct(row pgx.Row) (*domain.POSProduct, error) {
	p := &domain.POSProduct{}
	var trackStock bool
	err := row.Scan(
		&p.ID, &p.TenantID, &p.Code, &p.Name,
		&p.Barcode, &p.SKU, &p.ImageURL, &p.BaseUnit, &p.TaxRate,
		&p.SalePrice, &p.StockOnHand, &trackStock,
		&p.CategoryID, &p.CategoryName, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	p.IsService = !trackStock
	p.Sellable = !trackStock || p.StockOnHand.IsPositive()
	return p, nil
}

// ─── List ───────────────────────────────────────────────────────────

func (r *posProductRepo) List(
	ctx context.Context, f domain.POSProductFilter,
) ([]*domain.POSProduct, error) {

	args := []interface{}{f.TenantID}
	conds := []string{"p.tenant_id = $1", "p.is_active = TRUE"}
	idx := 2

	add := func(cond string, value interface{}) {
		conds = append(conds, fmt.Sprintf(cond, idx))
		args = append(args, value)
		idx++
	}

	if f.CategoryID != nil {
		add("p.category_id = $%d", *f.CategoryID)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		// جستجو در name/code/barcode/sku — case-insensitive
		add(`(
			p.name ILIKE '%%' || $%d || '%%'
			OR p.code ILIKE '%%' || $%d || '%%'
			OR p.barcode ILIKE '%%' || $%d || '%%'
			OR p.sku ILIKE '%%' || $%d || '%%'
		)`, s)
		// چون 4 جا $%d داریم، args را 3 بار dup می‌کنیم
		args = append(args, s, s, s)
		// ولی add فقط idx را 1 می‌برد. باید تنظیم کنیم:
	}

	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	// به دلیل پیچیدگی search، query را بازنویسی می‌کنم
	if s := strings.TrimSpace(f.Search); s != "" {
		// reset to simple build
		args = []interface{}{f.TenantID}
		conds = []string{"p.tenant_id = $1", "p.is_active = TRUE"}
		idx = 2
		if f.CategoryID != nil {
			conds = append(conds, fmt.Sprintf("p.category_id = $%d", idx))
			args = append(args, *f.CategoryID)
			idx++
		}
		conds = append(conds, fmt.Sprintf(
			`(p.name ILIKE '%%' || $%d || '%%' OR p.code ILIKE '%%' || $%d || '%%' OR p.barcode ILIKE '%%' || $%d || '%%' OR p.sku ILIKE '%%' || $%d || '%%')`,
			idx, idx, idx, idx,
		))
		args = append(args, s)
		idx++
	}

	args = append(args, limit, offset)

	having := ""
	if f.SellableOnly {
		having = "HAVING (NOT BOOL_AND(p.track_stock) OR COALESCE(SUM(s.quantity), 0) > 0)"
	}

	q := posProductBaseQuery +
		` WHERE ` + strings.Join(conds, " AND ") +
		` GROUP BY p.id, c.name ` + having +
		` ORDER BY p.name ASC` +
		fmt.Sprintf(` LIMIT $%d OFFSET $%d`, idx, idx+1)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.POSProduct
	for rows.Next() {
		p, err := scanPOSProduct(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, nil
}

// ─── LookupByCode ──────────────────────────────────────────────────
//
// جستجو دقیق با code، barcode، یا sku — تک نتیجه برمی‌گرداند.
// مناسب برای اسکن بارکد در POS.
func (r *posProductRepo) LookupByCode(
	ctx context.Context, tenantID uuid.UUID, code string,
) (*domain.POSProduct, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, apperror.New("MISSING_CODE", "کد محصول مشخص نشده", 400)
	}

	q := posProductBaseQuery + `
		WHERE p.tenant_id = $1
		  AND p.is_active = TRUE
		  AND (p.code = $2 OR p.barcode = $2 OR p.sku = $2)
		GROUP BY p.id, c.name
		LIMIT 1`

	row := r.db.QueryRow(ctx, q, tenantID, code)
	p, err := scanPOSProduct(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("PRODUCT_NOT_FOUND",
			"محصولی با این کد یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}
