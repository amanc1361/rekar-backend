package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/shopspring/decimal"
)

type publicProductRepo struct {
	db *pgxpool.Pool
}

func NewPublicProductRepo(db *pgxpool.Pool) domain.PublicProductRepository {
	return &publicProductRepo{db: db}
}

// ─── Query base ────────────────────────────────────────────────────
//
// JOIN ها:
//   - product_storefront: تنظیمات نمایش آنلاین
//   - products: داده‌ی پایه
//   - stock_items: موجودی SUM شده
//   - product_categories: نام category
//
// قاعده‌ی قیمت:
//
//	coalesce(ps.online_price, fallback_price)
//
//	fallback_price = max(avg_cost) × 1.3
//	اگر avg_cost هم 0 باشد، 0 برمی‌گردد (تنظیم نشده — admin باید قیمت بگذارد)
//
// قاعده‌ی موجودی:
//
//	coalesce(ps.display_stock, SUM(stock_items.quantity))
const publicProductBase = `
SELECT
	p.id AS product_id,
	p.tenant_id,
	p.code,
	COALESCE(NULLIF(ps.online_title, ''), p.name) AS name,
	COALESCE(ps.online_short_desc, '') AS short_desc,
	COALESCE(ps.online_description, '') AS description,
	COALESCE(
		ps.online_price,
		NULLIF(MAX(s.avg_cost), 0) * 1.3,
		0
	)::numeric(20,2) AS price,
	COALESCE(p.image_url, '') AS image_url,
	COALESCE(ps.gallery_urls, '[]'::jsonb) AS gallery_urls,
	COALESCE(ps.display_stock, COALESCE(SUM(s.quantity), 0)) AS stock,
	COALESCE(ps.is_featured, FALSE) AS is_featured,
	p.base_unit,
	p.tax_rate,
	p.category_id,
	COALESCE(c.name, '') AS category_name,
	p.track_stock,
	p.has_variants,
	COALESCE(p.variant_label, '') AS variant_label,
	COALESCE(p.variant_attrs::text, '') AS variant_attrs,
	COALESCE(p.pricing_mode,'fixed'), COALESCE(p.base_price,0), COALESCE(p.pricing_unit_label,'')
FROM products p
LEFT JOIN product_storefront ps ON ps.product_id = COALESCE(p.parent_product_id, p.id)
LEFT JOIN stock_items s ON s.product_id = p.id AND s.tenant_id = p.tenant_id
LEFT JOIN product_categories c ON c.id = p.category_id
`

func scanPublicProduct(row pgx.Row) (*domain.PublicProduct, error) {
	p := &domain.PublicProduct{}
	var galleryRaw []byte
	var trackStock bool
	var variantAttrsRaw string
	err := row.Scan(
		&p.ProductID, &p.TenantID, &p.Code, &p.Name,
		&p.ShortDesc, &p.Description, &p.Price,
		&p.ImageURL, &galleryRaw, &p.Stock,
		&p.IsFeatured, &p.BaseUnit, &p.TaxRate,
		&p.CategoryID, &p.CategoryName, &trackStock,
		&p.HasVariants, &p.VariantLabel, &variantAttrsRaw,
		&p.PricingMode, &p.BasePrice, &p.PricingUnitLabel,
	)
	if err != nil {
		return nil, err
	}
	if variantAttrsRaw != "" {
		_ = json.Unmarshal([]byte(variantAttrsRaw), &p.VariantAttrs)
	}
	// gallery URLs
	if len(galleryRaw) > 0 && string(galleryRaw) != "null" {
		_ = json.Unmarshal(galleryRaw, &p.GalleryURLs)
	}
	// در stock فقط برای محصولات track_stock معنی دارد
	if trackStock {
		p.InStock = p.Stock.IsPositive()
	} else {
		// خدمت — همیشه موجود
		p.InStock = true
	}
	return p, nil
}

// ─── List ──────────────────────────────────────────────────────────

func (r *publicProductRepo) List(
	ctx context.Context, f domain.PublicProductFilter,
) ([]*domain.PublicProduct, error) {
	args := []interface{}{f.TenantID}
	conds := []string{
		"p.tenant_id = $1",
		"p.is_active = TRUE",
		"ps.is_listed = TRUE",         // مهم: فقط محصولات listed
		"p.parent_product_id IS NULL", // واریانت‌ها زیر مادر نمایش داده می‌شوند
	}
	idx := 2

	if f.CategoryID != nil {
		conds = append(conds, fmt.Sprintf("p.category_id = $%d", idx))
		args = append(args, *f.CategoryID)
		idx++
	}
	if f.FeaturedOnly {
		conds = append(conds, "ps.is_featured = TRUE")
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		conds = append(conds, fmt.Sprintf(
			`(p.name ILIKE '%%' || $%d || '%%' OR p.code ILIKE '%%' || $%d || '%%' OR ps.online_title ILIKE '%%' || $%d || '%%')`,
			idx, idx, idx,
		))
		args = append(args, s)
		idx++
	}

	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	having := ""
	if f.InStockOnly {
		// محصولاتی که یا track_stock=false هستند یا موجودی دارند
		having = `HAVING (
			NOT BOOL_AND(p.track_stock)
			OR COALESCE(MAX(ps.display_stock), COALESCE(SUM(s.quantity), 0)) > 0
		)`
	}

	args = append(args, limit, offset)
	q := publicProductBase +
		` WHERE ` + strings.Join(conds, " AND ") +
		` GROUP BY p.id, p.has_variants, p.variant_label, p.variant_attrs, p.pricing_mode, p.base_price, p.pricing_unit_label, ps.online_title, ps.online_short_desc, ps.online_description,
		           ps.online_price, ps.gallery_urls, ps.display_stock, ps.is_featured,
		           ps.sort_order, c.name ` +
		having +
		` ORDER BY ps.is_featured DESC NULLS LAST, ps.sort_order ASC, p.name ASC` +
		fmt.Sprintf(" LIMIT $%d OFFSET $%d", idx, idx+1)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.PublicProduct
	for rows.Next() {
		p, err := scanPublicProduct(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, nil
}

// ─── GetByID ───────────────────────────────────────────────────────

func (r *publicProductRepo) GetByID(
	ctx context.Context, tenantID, productID uuid.UUID,
) (*domain.PublicProduct, error) {
	q := publicProductBase + `
		WHERE p.tenant_id = $1
		  AND p.id = $2
		  AND p.is_active = TRUE
		  AND ps.is_listed = TRUE
		GROUP BY p.id, p.has_variants, p.variant_label, p.variant_attrs, p.pricing_mode, p.base_price, p.pricing_unit_label, ps.online_title, ps.online_short_desc, ps.online_description,
		         ps.online_price, ps.gallery_urls, ps.display_stock, ps.is_featured,
		         c.name`
	row := r.db.QueryRow(ctx, q, tenantID, productID)
	p, err := scanPublicProduct(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("PRODUCT_NOT_FOUND",
			"محصول یافت نشد یا برای فروش آنلاین فعال نیست", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

// ─── helper ───────────────────────────────────────────────────────

var _ = decimal.Zero // unused-import guard

// ListVariants — فرزندهای فعال یک مادر برای صفحه‌ی محصول (انتخابگر رنگ/سایز)
func (r *publicProductRepo) ListVariants(ctx context.Context, tenantID, parentID uuid.UUID) ([]*domain.PublicProduct, error) {
	q := publicProductBase + `
		WHERE p.tenant_id = $1
		  AND p.parent_product_id = $2
		  AND p.is_active = TRUE
		GROUP BY p.id, p.has_variants, p.variant_label, p.variant_attrs, p.pricing_mode, p.base_price, p.pricing_unit_label, ps.online_title, ps.online_short_desc, ps.online_description,
		         ps.online_price, ps.gallery_urls, ps.display_stock, ps.is_featured,
		         c.name
		ORDER BY p.variant_label`
	rows, err := r.db.Query(ctx, q, tenantID, parentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.PublicProduct{}
	for rows.Next() {
		p, err := scanPublicProduct(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, nil
}
