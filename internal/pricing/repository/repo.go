package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/pricing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) domain.Repository {
	return &repo{db: db}
}

// ════════════════════════════════════════════════════════════════
// Price Lists
// ════════════════════════════════════════════════════════════════

const priceListCols = `
	pl.id, pl.tenant_id, pl.name, COALESCE(pl.code,''), COALESCE(pl.description,''),
	pl.default_pricing_method, pl.currency_code, pl.fallback_to_product_price,
	pl.is_active, pl.is_default,
	pl.valid_from, pl.valid_to,
	pl.created_at, pl.created_by, pl.updated_at,
	COALESCE((SELECT COUNT(*) FROM price_list_items WHERE price_list_id = pl.id), 0)
`

func scanPriceList(row pgx.Row) (*domain.PriceList, error) {
	pl := &domain.PriceList{}
	var method string
	err := row.Scan(
		&pl.ID, &pl.TenantID, &pl.Name, &pl.Code, &pl.Description,
		&method, &pl.CurrencyCode, &pl.FallbackToProductPrice,
		&pl.IsActive, &pl.IsDefault,
		&pl.ValidFrom, &pl.ValidTo,
		&pl.CreatedAt, &pl.CreatedBy, &pl.UpdatedAt,
		&pl.ItemCount,
	)
	if err != nil {
		return nil, err
	}
	pl.DefaultPricingMethod = domain.PricingMethod(method)
	return pl, nil
}

func (r *repo) CreatePriceList(
	ctx context.Context, in *domain.CreatePriceListInput,
) (*domain.PriceList, error) {
	// اگر is_default=true، باید قبلش default های دیگر را پاک کنیم
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	if in.IsDefault {
		_, err = tx.Exec(ctx,
			`UPDATE price_lists SET is_default=FALSE WHERE tenant_id=$1 AND is_default=TRUE`,
			in.TenantID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}

	currency := in.CurrencyCode
	if currency == "" {
		currency = "IRR"
	}
	method := string(in.DefaultPricingMethod)
	if method == "" {
		method = "absolute"
	}

	row := tx.QueryRow(ctx, `
		INSERT INTO price_lists
		  (tenant_id, name, code, description, default_pricing_method,
		   currency_code, fallback_to_product_price,
		   is_active, is_default, valid_from, valid_to, created_by)
		VALUES ($1, $2, NULLIF($3,''), $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING `+priceListCols,
		in.TenantID, in.Name, in.Code, in.Description, method,
		currency, in.FallbackToProductPrice,
		in.IsActive, in.IsDefault, in.ValidFrom, in.ValidTo, in.CreatedBy,
	)
	pl, err := scanPriceList(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_PRICELIST",
				"لیست قیمتی با این نام یا کد قبلاً ثبت شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return pl, nil
}

func (r *repo) GetPriceList(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.PriceList, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+priceListCols+` FROM price_lists pl WHERE pl.id=$1 AND pl.tenant_id=$2`,
		id, tenantID)
	pl, err := scanPriceList(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PRICELIST_NOT_FOUND", "لیست قیمت یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return pl, nil
}

func (r *repo) UpdatePriceList(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdatePriceListInput,
) (*domain.PriceList, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	if in.IsDefault {
		_, err = tx.Exec(ctx,
			`UPDATE price_lists SET is_default=FALSE WHERE tenant_id=$1 AND id != $2 AND is_default=TRUE`,
			tenantID, id)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}

	_, err = tx.Exec(ctx, `
		UPDATE price_lists SET
			name=$1, code=NULLIF($2,''), description=$3,
			default_pricing_method=$4, fallback_to_product_price=$5,
			is_active=$6, is_default=$7,
			valid_from=$8, valid_to=$9, updated_at=NOW()
		WHERE id=$10 AND tenant_id=$11`,
		in.Name, in.Code, in.Description,
		string(in.DefaultPricingMethod), in.FallbackToProductPrice,
		in.IsActive, in.IsDefault, in.ValidFrom, in.ValidTo,
		id, tenantID,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_PRICELIST",
				"لیست دیگری با این نام/کد وجود دارد", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetPriceList(ctx, tenantID, id)
}

func (r *repo) DeletePriceList(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک: آیا مشتری به این لیست متصل است؟
	var n int
	_ = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM floating_subs WHERE tenant_id=$1 AND price_list_id=$2`,
		tenantID, id,
	).Scan(&n)
	if n > 0 {
		return apperror.New("PRICELIST_IN_USE",
			fmt.Sprintf("این لیست توسط %d مشتری استفاده می‌شود و قابل حذف نیست. می‌توانید آن را غیرفعال کنید", n), 409)
	}

	// چک: آیا فاکتور از این لیست استفاده کرده؟
	_ = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM sales_documents WHERE tenant_id=$1 AND price_list_id=$2`,
		tenantID, id,
	).Scan(&n)
	if n > 0 {
		return apperror.New("PRICELIST_IN_USE",
			"این لیست در فاکتورها استفاده شده و قابل حذف نیست. می‌توانید آن را غیرفعال کنید", 409)
	}

	cmd, err := r.db.Exec(ctx,
		`DELETE FROM price_lists WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("PRICELIST_NOT_FOUND", "لیست یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListPriceLists(
	ctx context.Context, tenantID uuid.UUID, filters domain.PriceListFilters,
) ([]*domain.PriceList, error) {
	args := []any{tenantID}
	where := []string{"pl.tenant_id=$1"}
	i := 2
	if filters.OnlyActive {
		where = append(where, "pl.is_active=TRUE")
	}
	if filters.Search != "" {
		where = append(where, fmt.Sprintf("(pl.name ILIKE $%d OR pl.code ILIKE $%d)", i, i))
		args = append(args, "%"+filters.Search+"%")
		i++
	}
	q := `SELECT ` + priceListCols + `
		FROM price_lists pl
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY pl.is_default DESC, pl.is_active DESC, pl.name`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.PriceList{}
	for rows.Next() {
		pl, err := scanPriceList(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, pl)
	}
	return result, nil
}

func (r *repo) GetDefaultPriceList(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.PriceList, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+priceListCols+`
		 FROM price_lists pl
		 WHERE pl.tenant_id=$1 AND pl.is_default=TRUE AND pl.is_active=TRUE
		 LIMIT 1`,
		tenantID)
	pl, err := scanPriceList(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil // no default — not an error
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return pl, nil
}

func (r *repo) UnsetOtherDefaults(
	ctx context.Context, tenantID, exceptID uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE price_lists SET is_default=FALSE WHERE tenant_id=$1 AND id != $2 AND is_default=TRUE`,
		tenantID, exceptID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// Price List Items
// ════════════════════════════════════════════════════════════════

const itemCols = `
	pli.id, pli.tenant_id, pli.price_list_id, pli.product_id,
	pli.pricing_method,
	pli.absolute_price, pli.formula_multiplier, pli.formula_offset,
	pli.min_quantity,
	COALESCE(pli.notes,''),
	pli.created_at,
	COALESCE(p.code, ''), COALESCE(p.name, '')
`

func scanPriceListItem(row pgx.Row) (*domain.PriceListItem, error) {
	it := &domain.PriceListItem{}
	var method string
	err := row.Scan(
		&it.ID, &it.TenantID, &it.PriceListID, &it.ProductID,
		&method,
		&it.AbsolutePrice, &it.FormulaMultiplier, &it.FormulaOffset,
		&it.MinQuantity,
		&it.Notes,
		&it.CreatedAt,
		&it.ProductCode, &it.ProductName,
	)
	if err != nil {
		return nil, err
	}
	it.PricingMethod = domain.PricingMethod(method)
	// BasePrice توسط caller پر می‌شود (از sales_doc_lines یا فاکتور قبلی)
	return it, nil
}

func (r *repo) UpsertItem(
	ctx context.Context, in *domain.UpsertPriceListItemInput,
) (*domain.PriceListItem, error) {
	row := r.db.QueryRow(ctx, `
		WITH ups AS (
			INSERT INTO price_list_items
			  (tenant_id, price_list_id, product_id, pricing_method,
			   absolute_price, formula_multiplier, formula_offset, min_quantity, notes)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (tenant_id, price_list_id, product_id, min_quantity)
			DO UPDATE SET
			    pricing_method = EXCLUDED.pricing_method,
			    absolute_price = EXCLUDED.absolute_price,
			    formula_multiplier = EXCLUDED.formula_multiplier,
			    formula_offset = EXCLUDED.formula_offset,
			    notes = EXCLUDED.notes
			RETURNING *
		)
		SELECT `+itemCols+`
		FROM ups pli
		LEFT JOIN products p ON p.id = pli.product_id`,
		in.TenantID, in.PriceListID, in.ProductID, string(in.PricingMethod),
		in.AbsolutePrice, in.FormulaMultiplier, in.FormulaOffset,
		in.MinQuantity, in.Notes,
	)
	it, err := scanPriceListItem(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return it, nil
}

func (r *repo) DeleteItem(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM price_list_items WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ITEM_NOT_FOUND", "ردیف یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListItems(
	ctx context.Context, tenantID, priceListID uuid.UUID, search string,
) ([]*domain.PriceListItem, error) {
	args := []any{tenantID, priceListID}
	q := `SELECT ` + itemCols + `
		FROM price_list_items pli
		LEFT JOIN products p ON p.id = pli.product_id
		WHERE pli.tenant_id=$1 AND pli.price_list_id=$2`
	if search != "" {
		q += ` AND (p.code ILIKE $3 OR p.name ILIKE $3)`
		args = append(args, "%"+search+"%")
	}
	q += ` ORDER BY p.code, pli.min_quantity`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.PriceListItem{}
	for rows.Next() {
		it, err := scanPriceListItem(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, it)
	}
	return result, nil
}

func (r *repo) BulkUpsertItems(
	ctx context.Context, items []*domain.UpsertPriceListItemInput,
) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	count := 0
	for _, in := range items {
		_, err = tx.Exec(ctx, `
			INSERT INTO price_list_items
			  (tenant_id, price_list_id, product_id, pricing_method,
			   absolute_price, formula_multiplier, formula_offset, min_quantity, notes)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (tenant_id, price_list_id, product_id, min_quantity)
			DO UPDATE SET
			    pricing_method = EXCLUDED.pricing_method,
			    absolute_price = EXCLUDED.absolute_price,
			    formula_multiplier = EXCLUDED.formula_multiplier,
			    formula_offset = EXCLUDED.formula_offset`,
			in.TenantID, in.PriceListID, in.ProductID, string(in.PricingMethod),
			in.AbsolutePrice, in.FormulaMultiplier, in.FormulaOffset,
			in.MinQuantity, in.Notes,
		)
		if err != nil {
			return count, apperror.ErrInternal.Wrap(err)
		}
		count++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return count, nil
}

// ResolvePrice — قیمت محصول را با اعمال price list محاسبه می‌کند.
// basePrice از caller می‌آید چون products جدول قیمت پایه ندارد.
func (r *repo) ResolvePrice(
	ctx context.Context, tenantID, priceListID, productID uuid.UUID,
	basePrice, quantity decimal.Decimal,
) (*domain.ResolvedPrice, error) {
	// تأیید وجود محصول
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM products WHERE id=$1 AND tenant_id=$2)`,
		productID, tenantID,
	).Scan(&exists)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if !exists {
		return nil, apperror.New("PRODUCT_NOT_FOUND", "محصول یافت نشد", 404)
	}

	result := &domain.ResolvedPrice{
		BasePrice:     basePrice,
		ResolvedPrice: basePrice,
		PriceListUsed: false,
	}

	if priceListID == uuid.Nil {
		return result, nil
	}

	// یافتن بهترین match در price_list_items
	var (
		method     string
		absolute   *decimal.Decimal
		multiplier *decimal.Decimal
		offset     *decimal.Decimal
	)
	err = r.db.QueryRow(ctx, `
		SELECT pricing_method, absolute_price, formula_multiplier, formula_offset
		FROM price_list_items
		WHERE price_list_id=$1 AND product_id=$2 AND min_quantity <= $3
		ORDER BY min_quantity DESC
		LIMIT 1`,
		priceListID, productID, quantity,
	).Scan(&method, &absolute, &multiplier, &offset)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// محصول در لیست نیست — چک کنیم fallback فعال است؟
			var fallback bool
			_ = r.db.QueryRow(ctx,
				`SELECT fallback_to_product_price FROM price_lists WHERE id=$1`,
				priceListID,
			).Scan(&fallback)
			if fallback {
				return result, nil // قیمت پایه استفاده می‌شود
			}
			return nil, apperror.New("PRICE_NOT_DEFINED",
				"قیمت این محصول در لیست قیمت تعریف نشده است", 400)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	result.PriceListUsed = true
	result.Method = domain.PricingMethod(method)

	switch method {
	case "absolute":
		if absolute != nil {
			result.ResolvedPrice = *absolute
		}
	case "formula":
		m := decimal.NewFromInt(1)
		o := decimal.Zero
		if multiplier != nil {
			m = *multiplier
		}
		if offset != nil {
			o = *offset
		}
		result.ResolvedPrice = basePrice.Mul(m).Add(o)
		if result.ResolvedPrice.IsNegative() {
			result.ResolvedPrice = decimal.Zero
		}
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Coupons
// ════════════════════════════════════════════════════════════════

const couponCols = `
	c.id, c.tenant_id, c.code, c.name, COALESCE(c.description, ''),
	c.discount_type, c.discount_value,
	c.min_invoice_amount, c.max_discount_amount,
	c.valid_from, c.valid_to,
	c.max_usage_total, c.max_usage_per_customer, c.current_usage_count,
	c.is_active,
	c.created_at, c.created_by, c.updated_at
`

// couponColsNoAlias — برای INSERT/UPDATE ... RETURNING که alias جدول مجاز نیست
const couponColsNoAlias = `
	id, tenant_id, code, name, COALESCE(description, ''),
	discount_type, discount_value,
	min_invoice_amount, max_discount_amount,
	valid_from, valid_to,
	max_usage_total, max_usage_per_customer, current_usage_count,
	is_active,
	created_at, created_by, updated_at
`

func scanCoupon(row pgx.Row) (*domain.Coupon, error) {
	c := &domain.Coupon{}
	var dtype string
	err := row.Scan(
		&c.ID, &c.TenantID, &c.Code, &c.Name, &c.Description,
		&dtype, &c.DiscountValue,
		&c.MinInvoiceAmount, &c.MaxDiscountAmount,
		&c.ValidFrom, &c.ValidTo,
		&c.MaxUsageTotal, &c.MaxUsagePerCustomer, &c.CurrentUsageCount,
		&c.IsActive,
		&c.CreatedAt, &c.CreatedBy, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	c.DiscountType = domain.DiscountType(dtype)
	return c, nil
}

func (r *repo) CreateCoupon(
	ctx context.Context, in *domain.CreateCouponInput,
) (*domain.Coupon, error) {
	maxPerCustomer := in.MaxUsagePerCustomer
	if maxPerCustomer == 0 {
		maxPerCustomer = 1
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO discount_coupons
		  (tenant_id, code, name, description, discount_type, discount_value,
		   min_invoice_amount, max_discount_amount,
		   valid_from, valid_to,
		   max_usage_total, max_usage_per_customer,
		   is_active, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING `+couponColsNoAlias,
		in.TenantID, in.Code, in.Name, in.Description,
		string(in.DiscountType), in.DiscountValue,
		in.MinInvoiceAmount, in.MaxDiscountAmount,
		in.ValidFrom, in.ValidTo,
		in.MaxUsageTotal, maxPerCustomer,
		in.IsActive, in.CreatedBy,
	)
	c, err := scanCoupon(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_COUPON",
				"کوپنی با این کد قبلاً ثبت شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *repo) GetCoupon(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Coupon, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+couponCols+` FROM discount_coupons c WHERE c.id=$1 AND c.tenant_id=$2`,
		id, tenantID)
	c, err := scanCoupon(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("COUPON_NOT_FOUND", "کوپن یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *repo) GetCouponByCode(
	ctx context.Context, tenantID uuid.UUID, code string,
) (*domain.Coupon, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+couponCols+` FROM discount_coupons c
		 WHERE c.tenant_id=$1 AND UPPER(c.code) = UPPER($2)`,
		tenantID, code)
	c, err := scanCoupon(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("COUPON_NOT_FOUND", "کوپن یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *repo) UpdateCoupon(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateCouponInput,
) (*domain.Coupon, error) {
	_, err := r.db.Exec(ctx, `
		UPDATE discount_coupons SET storefront_starts_at=NULL,storefront_ends_at=NULL,
			name=$1, description=$2,
			discount_value=$3, min_invoice_amount=$4, max_discount_amount=$5,
			valid_from=$6, valid_to=$7,
			max_usage_total=$8, max_usage_per_customer=$9,
			is_active=$10, updated_at=NOW()
		WHERE id=$11 AND tenant_id=$12`,
		in.Name, in.Description,
		in.DiscountValue, in.MinInvoiceAmount, in.MaxDiscountAmount,
		in.ValidFrom, in.ValidTo,
		in.MaxUsageTotal, in.MaxUsagePerCustomer,
		in.IsActive, id, tenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetCoupon(ctx, tenantID, id)
}

func (r *repo) DeleteCoupon(ctx context.Context, tenantID, id uuid.UUID) error {
	// اگر استفاده شده، حذف ممکن نیست
	var usageCount int
	_ = r.db.QueryRow(ctx,
		`SELECT current_usage_count FROM discount_coupons WHERE id=$1 AND tenant_id=$2`,
		id, tenantID,
	).Scan(&usageCount)
	if usageCount > 0 {
		return apperror.New("COUPON_IN_USE",
			"این کوپن قبلاً استفاده شده و قابل حذف نیست. می‌توانید آن را غیرفعال کنید", 409)
	}

	cmd, err := r.db.Exec(ctx,
		`DELETE FROM discount_coupons WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("COUPON_NOT_FOUND", "کوپن یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListCoupons(
	ctx context.Context, tenantID uuid.UUID, filters domain.CouponFilters,
) ([]*domain.Coupon, error) {
	args := []any{tenantID}
	where := []string{"c.tenant_id=$1"}
	i := 2
	if filters.OnlyActive {
		where = append(where, "c.is_active=TRUE")
	}
	if filters.OnlyValid {
		where = append(where, "CURRENT_DATE BETWEEN c.valid_from AND c.valid_to")
	}
	if filters.Search != "" {
		where = append(where, fmt.Sprintf("(c.code ILIKE $%d OR c.name ILIKE $%d)", i, i))
		args = append(args, "%"+filters.Search+"%")
		i++
	}
	q := `SELECT ` + couponCols + `
		FROM discount_coupons c
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY c.is_active DESC, c.valid_to DESC`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Coupon{}
	for rows.Next() {
		c, err := scanCoupon(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	return result, nil
}

func (r *repo) IncrementCouponUsage(
	ctx context.Context, tenantID, couponID uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE discount_coupons SET current_usage_count = current_usage_count + 1, updated_at=NOW()
		 WHERE id=$1 AND tenant_id=$2`,
		couponID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) CountCouponUsageByCustomer(
	ctx context.Context, tenantID, couponID, customerID uuid.UUID,
) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM coupon_usages
		 WHERE tenant_id=$1 AND coupon_id=$2 AND customer_id=$3`,
		tenantID, couponID, customerID,
	).Scan(&n)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return n, nil
}

func (r *repo) RecordCouponUsage(
	ctx context.Context, tenantID, couponID, salesDocID, customerID uuid.UUID,
	discountApplied decimal.Decimal,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO coupon_usages
		  (tenant_id, coupon_id, sales_document_id, customer_id, discount_applied)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (sales_document_id) DO UPDATE SET
		    coupon_id = EXCLUDED.coupon_id,
		    discount_applied = EXCLUDED.discount_applied,
		    used_at = NOW()`,
		tenantID, couponID, salesDocID, customerID, discountApplied,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	_, err = tx.Exec(ctx,
		`UPDATE discount_coupons SET current_usage_count = current_usage_count + 1
		 WHERE id=$1`, couponID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	return tx.Commit(ctx)
}

func (r *repo) RemoveCouponUsage(
	ctx context.Context, tenantID, salesDocID uuid.UUID,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	var couponID uuid.UUID
	err = tx.QueryRow(ctx,
		`SELECT coupon_id FROM coupon_usages WHERE tenant_id=$1 AND sales_document_id=$2`,
		tenantID, salesDocID,
	).Scan(&couponID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // no usage to remove
		}
		return apperror.ErrInternal.Wrap(err)
	}

	_, err = tx.Exec(ctx,
		`DELETE FROM coupon_usages WHERE tenant_id=$1 AND sales_document_id=$2`,
		tenantID, salesDocID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	_, err = tx.Exec(ctx,
		`UPDATE discount_coupons SET current_usage_count = GREATEST(0, current_usage_count - 1)
		 WHERE id=$1`, couponID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	return tx.Commit(ctx)
}

// ════════════════════════════════════════════════════════════════
// Customer
// ════════════════════════════════════════════════════════════════

func (r *repo) SetCustomerPriceList(
	ctx context.Context, tenantID, customerID uuid.UUID, priceListID *uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE floating_subs SET price_list_id=$1 WHERE id=$2 AND tenant_id=$3`,
		priceListID, customerID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) GetCustomerPriceListID(
	ctx context.Context, tenantID, customerID uuid.UUID,
) (*uuid.UUID, error) {
	var plID *uuid.UUID
	err := r.db.QueryRow(ctx,
		`SELECT price_list_id FROM floating_subs WHERE id=$1 AND tenant_id=$2`,
		customerID, tenantID,
	).Scan(&plID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil // مشتری یافت نشد، اشکالی ندارد
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return plID, nil
}
