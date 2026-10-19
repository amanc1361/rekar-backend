package repository

import (
	"sort"
	"encoding/json"
	"github.com/shopspring/decimal"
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
	is_active, created_at, updated_at,
	COALESCE(pricing_mode,'fixed'), COALESCE(base_price,0), COALESCE(pricing_unit_label,''),
	parent_product_id, has_variants, COALESCE(variant_attrs::text,''), COALESCE(variant_label,''),
	COALESCE(production_mode,'none'), COALESCE(mto_quantity_source,'quantity')`

func (r *productRepo) scan(row pgx.Row) (*domain.Product, error) {
	p := &domain.Product{}
	var attrsJSON string
	err := row.Scan(
		&p.ID, &p.TenantID, &p.CategoryID, &p.Code, &p.Name, &p.Description,
		&p.ProductType, &p.BaseUnit, &p.ValuationMethod,
		&p.TrackStock, &p.TrackingMode, &p.MinStockLevel, &p.MaxStockLevel, &p.ReorderPoint,
		&p.Barcode, &p.SKU, &p.ImageURL, &p.TaxRate,
		&p.InventoryAccountID, &p.COGSAccountID, &p.RevenueAccountID,
		&p.IsActive, &p.CreatedAt, &p.UpdatedAt,
		&p.PricingMode, &p.BasePrice, &p.PricingUnitLabel,
		&p.ParentProductID, &p.HasVariants, &attrsJSON, &p.VariantLabel,
		&p.ProductionMode, &p.MTOQuantitySource,
	)
	if err != nil {
		return nil, err
	}
	if attrsJSON != "" {
		_ = json.Unmarshal([]byte(attrsJSON), &p.VariantAttrs)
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
		    is_active = $14, tracking_mode = $17,
		    code = COALESCE(NULLIF($18, ''), code), updated_at = NOW()
		WHERE id = $15 AND tenant_id = $16
		RETURNING `+productCols,
		in.CategoryID, in.Name, in.Description, in.BaseUnit,
		in.MinStockLevel, in.MaxStockLevel, in.ReorderPoint,
		nullableStr(in.Barcode), nullableStr(in.SKU), in.TaxRate,
		in.InventoryAccountID, in.COGSAccountID, in.RevenueAccountID,
		in.IsActive, id, tenantID, normalizeTrackingMode(in.TrackingMode), in.Code)
	p, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PRODUCT_NOT_FOUND", "محصول یافت نشد", 404)
		}
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_PRODUCT_CODE", "کد کالا تکراری است", 409)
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
	if opts.ParentID != nil {
		where += fmt.Sprintf(" AND parent_product_id = $%d", i)
		args = append(args, *opts.ParentID)
		i++
	} else if !opts.IncludeVariants {
		where += " AND parent_product_id IS NULL"
	}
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
	rows.Close()
	if err := r.fillStockQty(ctx, tenantID, products); err != nil {
		return nil, 0, err
	}
	return products, total, nil
}

// fillStockQty — جمع موجودی همه‌ی انبارها برای هر کالای فهرست (کالای واریانت‌دار = جمع فرزندها).
func (r *productRepo) fillStockQty(ctx context.Context, tenantID uuid.UUID, products []*domain.Product) error {
	if len(products) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(products))
	byID := make(map[uuid.UUID]*domain.Product, len(products))
	for i, p := range products {
		ids[i] = p.ID
		byID[p.ID] = p
		zero := decimal.Zero
		p.StockQty = &zero
	}
	rows, err := r.db.Query(ctx, `
		SELECT CASE WHEN p.id = ANY($2) THEN p.id ELSE p.parent_product_id END, SUM(si.quantity)
		FROM stock_items si
		JOIN products p ON p.id = si.product_id AND p.tenant_id = si.tenant_id
		WHERE si.tenant_id = $1 AND (p.id = ANY($2) OR p.parent_product_id = ANY($2))
		GROUP BY 1`, tenantID, ids)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var qty decimal.Decimal
		if err := rows.Scan(&id, &qty); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if p := byID[id]; p != nil {
			q := qty
			p.StockQty = &q
		}
	}
	return rows.Err()
}

// NextCode — prefix خالی: بزرگ‌ترین کدِ تمام‌عددی + ۱ با همان تعداد رقم (کد ۱۲۰۱۰۲۷۶ → ۱۲۰۱۰۲۷۷)؛
// با prefix (کد گروه): prefix + بزرگ‌ترین شماره‌ی ترتیبی بعد از آن + ۱ (حداقل ۴ رقم).
// prefix در لایه‌ی usecase به رقم/حرف لاتین/خط تیره محدود شده، پس LIKE امن است.
func (r *productRepo) NextCode(ctx context.Context, tenantID uuid.UUID, prefix string) (string, error) {
	var maxNum decimal.NullDecimal
	var width int
	err := r.db.QueryRow(ctx, `
		SELECT MAX(CAST(s AS NUMERIC)), COALESCE(MAX(char_length(s)), 0)
		FROM (
			SELECT substring(code FROM char_length($2) + 1) AS s
			FROM products
			WHERE tenant_id = $1 AND code LIKE $2 || '%'
		) t
		WHERE s ~ '^[0-9]+$'`, tenantID, prefix).Scan(&maxNum, &width)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	if prefix != "" && width < 4 {
		width = 4
	}
	if width < 4 && !maxNum.Valid {
		width = 4
	}
	next := decimal.NewFromInt(1)
	if maxNum.Valid {
		next = maxNum.Decimal.Add(decimal.NewFromInt(1))
	}
	s := next.String()
	for len(s) < width {
		s = "0" + s
	}
	return prefix + s, nil
}

func (r *productRepo) Search(ctx context.Context, tenantID uuid.UUID, query string, limit int) ([]*domain.Product, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+productCols+` FROM products
		WHERE tenant_id = $1 AND is_active = TRUE AND has_variants = FALSE
		  AND (name ILIKE $2 OR code ILIKE $2 OR barcode ILIKE $2 OR sku ILIKE $2 OR variant_label ILIKE $2)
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


// UpdatePricing — تنظیمات قیمت‌گذاری پارامتری محصول
func (r *productRepo) UpdatePricing(ctx context.Context, tenantID, id uuid.UUID, mode domain.PricingMode, basePrice decimal.Decimal, unitLabel string) error {
	_, err := r.db.Exec(ctx, `UPDATE products SET pricing_mode=$1, base_price=$2, pricing_unit_label=$3, updated_at=NOW()
		WHERE id=$4 AND tenant_id=$5`, string(mode), basePrice, unitLabel, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}


// ── واریانت ──────────────────────────────────────────────────────

func (r *productRepo) ListVariants(ctx context.Context, tenantID, parentID uuid.UUID) ([]*domain.Product, error) {
	rows, err := r.db.Query(ctx, `SELECT `+productCols+` FROM products
		WHERE tenant_id = $1 AND parent_product_id = $2 ORDER BY variant_label, code`, tenantID, parentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.Product
	for rows.Next() {
		p, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	if out == nil {
		out = []*domain.Product{}
	}
	return out, nil
}

// CreateVariant — فرزند از روی مادر: همه‌ی تنظیمات انبار/حسابداری/واحد/مالیات ارث می‌برد.
func (r *productRepo) CreateVariant(ctx context.Context, parent *domain.Product, spec domain.VariantSpec) (*domain.Product, error) {
	attrs, _ := json.Marshal(spec.Attrs)
	// برچسب: مقادیر به ترتیب کلید (پایدار)
	keys := make([]string, 0, len(spec.Attrs))
	for k := range spec.Attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, spec.Attrs[k])
	}
	label := strings.Join(parts, " / ")
	suffix := spec.CodeSuffix
	if suffix == "" {
		suffix = shortHash(label)
	}
	code := parent.Code + "-" + suffix
	name := parent.Name + " — " + label

	row := r.db.QueryRow(ctx, `
		INSERT INTO products
		  (tenant_id, category_id, code, name, description, product_type, base_unit, valuation_method,
		   track_stock, tracking_mode, min_stock_level, max_stock_level, reorder_point,
		   barcode, sku, image_url, tax_rate, inventory_account_id, cogs_account_id, revenue_account_id, is_active,
		   pricing_mode, base_price, pricing_unit_label,
		   parent_product_id, has_variants, variant_attrs, variant_label)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NULLIF($14,''),NULL,$15,$16,$17,$18,$19,$20,
		        $21,$22,$23,$24,FALSE,$25::jsonb,$26)
		ON CONFLICT (tenant_id, code) DO UPDATE SET variant_attrs = EXCLUDED.variant_attrs, variant_label = EXCLUDED.variant_label, updated_at = NOW()
		RETURNING `+productCols,
		parent.TenantID, parent.CategoryID, code, name, parent.Description, string(parent.ProductType), parent.BaseUnit, string(parent.ValuationMethod),
		parent.TrackStock, string(parent.TrackingMode), parent.MinStockLevel, parent.MaxStockLevel, parent.ReorderPoint,
		spec.Barcode, parent.ImageURL, parent.TaxRate, parent.InventoryAccountID, parent.COGSAccountID, parent.RevenueAccountID, spec.IsActive,
		string(parent.PricingMode), parent.BasePrice, parent.PricingUnitLabel,
		parent.ID, string(attrs), label,
	)
	p, err := r.scan(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *productRepo) SetHasVariants(ctx context.Context, tenantID, id uuid.UUID, has bool) error {
	_, err := r.db.Exec(ctx, `UPDATE products SET has_variants=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3`, has, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *productRepo) UpdateVariant(ctx context.Context, tenantID, id uuid.UUID, barcode string, isActive bool) error {
	_, err := r.db.Exec(ctx, `UPDATE products SET barcode=NULLIF($1,''), is_active=$2, updated_at=NOW()
		WHERE id=$3 AND tenant_id=$4 AND parent_product_id IS NOT NULL`, barcode, isActive, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// shortHash — پسوند کد کوتاه و پایدار از برچسب (وقتی کاربر پسوند نداده)
func shortHash(s string) string {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, 4)
	for i := range out {
		out[i] = alphabet[h%uint32(len(alphabet))]
		h /= uint32(len(alphabet))
	}
	return string(out)
}


// UpdateProductionMode — تنظیم «ساخت بر اساس سفارش»
func (r *productRepo) UpdateProductionMode(ctx context.Context, tenantID, id uuid.UUID, mode domain.ProductionMode, src domain.MTOQuantitySource) error {
	_, err := r.db.Exec(ctx, `UPDATE products SET production_mode=$1, mto_quantity_source=$2, updated_at=NOW()
		WHERE id=$3 AND tenant_id=$4`, string(mode), string(src), id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// UpdateCategory changes only the classification, preserving all other product settings.
func (r *productRepo) UpdateCategory(ctx context.Context, tenantID, id uuid.UUID, categoryID *uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `UPDATE products SET category_id=$1, updated_at=NOW() WHERE tenant_id=$2 AND id=$3`, categoryID, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("PRODUCT_NOT_FOUND", "کالا یافت نشد", 404)
	}
	return nil
}
