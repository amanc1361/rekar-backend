package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
)

// ═══════════════════════════════════════════════════════════════════════
// repository کاتالوگ کالا
//
//   - ساخت و ویرایش کالا در یک تراکنش؛ گونه‌ها، مقادیر ویژگی، بارکدها و
//     قیمت‌ها با pgx.Batch (یک رفت‌وبرگشت، نه یکی‌یکی)
//   - جزئیات کالا: تعداد ثابت کوئری در یک Batch، مستقل از تعداد گونه‌ها
//   - گونه‌ی دارای حرکت انبار هرگز حذف قطعی نمی‌شود؛ فقط غیرفعال
//
// همه‌ی کوئری‌ها tenant_id دارند؛ شناسه‌های ورودی کاربر (واحد، ویژگی، فهرست
// قیمت، مالیات) با شرکت جاری بررسی می‌شوند.
// ═══════════════════════════════════════════════════════════════════════

type catalogRepo struct{ db *pgxpool.Pool }

func NewCatalogRepo(db *pgxpool.Pool) domain.CatalogRepository { return &catalogRepo{db: db} }

// CatalogListSpec — ستون‌های مجاز لیست کالاها
var CatalogListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"code":           {SQL: "x.code", Kind: listquery.Text},
		"name":           {SQL: "x.name", Kind: listquery.Text},
		"category":       {SQL: "x.category", Kind: listquery.Text},
		"product_type":   {SQL: "x.product_type", Kind: listquery.Enum},
		"structure_type": {SQL: "x.structure_type", Kind: listquery.Enum},
		"base_unit":      {SQL: "x.base_unit", Kind: listquery.Text},
		"tracking_type":  {SQL: "x.tracking_type", Kind: listquery.Enum},
		"reorder_point":  {SQL: "x.reorder_point", Kind: listquery.Number},
		"variant_count":  {SQL: "x.variant_count", Kind: listquery.Number},
		"is_active":      {SQL: "x.is_active", Kind: listquery.Enum},
	},
	DefaultSort: "code",
	TieBreaker:  "x.id",
}

// ── خطاهای قید دیتابیس ← پیام مشخص ──────────────────────────────────────

func catalogErr(err error) error {
	if err == nil {
		return nil
	}
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			return ae
		}
		return apperror.ErrInternal.Wrap(err)
	}
	switch pe.ConstraintName {
	case "products_tenant_id_code_key":
		return apperror.New("DUPLICATE_PRODUCT_CODE", "کد کالا تکراری است", 409)
	case "uq_product_variants_sku":
		return apperror.New("DUPLICATE_SKU", "SKU تکراری است", 409)
	case "product_barcodes_tenant_id_barcode_key":
		return apperror.New("DUPLICATE_BARCODE", "بارکد تکراری است: "+detailValue(pe.Detail), 409)
	case "product_variants_product_id_combination_key_key":
		return apperror.New("DUPLICATE_VARIANT", "این ترکیب ویژگی‌ها قبلاً ساخته شده است", 409)
	case "uq_product_variants_default":
		return apperror.New("DEFAULT_VARIANT_EXISTS", "کالا فقط یک گونه‌ی پیش‌فرض می‌تواند داشته باشد", 409)
	case "product_variant_attribute_values_product_id_attribute_id_fkey":
		return apperror.New("ATTRIBUTE_NOT_ASSIGNED", "ویژگی گونه به این کالا تخصیص داده نشده است", 400)
	case "product_variant_attribute_values_value_id_attribute_id_fkey":
		return apperror.New("INVALID_ATTRIBUTE_VALUE", "مقدار انتخاب‌شده مال این ویژگی نیست", 400)
	case "product_variant_attribute_values_pkey":
		return apperror.New("DUPLICATE_ATTRIBUTE_ON_VARIANT", "یک گونه برای هر ویژگی فقط یک مقدار دارد", 400)
	case "product_units_product_id_unit_id_key":
		return apperror.New("DUPLICATE_UNIT", "یک واحد دو بار برای کالا تعریف شده است", 400)
	case "uq_pvp_slot":
		return apperror.New("DUPLICATE_PRICE", "برای این فهرست، گونه، واحد و تاریخ شروع، قیمت تکراری است", 409)
	case "units_tenant_id_name_key":
		return apperror.New("DUPLICATE_UNIT_NAME", "این واحد قبلاً تعریف شده است", 409)
	case "product_attributes_tenant_id_code_key", "product_attribute_values_attribute_id_code_key":
		return apperror.New("DUPLICATE_ATTRIBUTE_CODE", "کد ویژگی یا مقدار تکراری است", 409)
	case "price_lists_tenant_id_code_key":
		return apperror.New("DUPLICATE_PRICE_LIST", "کد فهرست قیمت تکراری است", 409)
	case "tax_profiles_tenant_id_title_key":
		return apperror.New("DUPLICATE_TAX_PROFILE", "عنوان پروفایل مالیات تکراری است", 409)
	case "inventory_batches_variant_id_batch_number_key":
		return apperror.New("DUPLICATE_BATCH", "شماره‌ی بچ برای این گونه تکراری است", 409)
	case "inventory_serials_tenant_id_serial_number_key":
		return apperror.New("DUPLICATE_SERIAL", "شماره سریال تکراری است: "+detailValue(pe.Detail), 409)
	}
	switch pe.Code {
	case "23514":
		return apperror.New("INVALID_VALUE", "مقدار نامعتبر ("+pe.ConstraintName+")", 400)
	case "23503":
		return apperror.New("INVALID_REFERENCE", "ارجاع نامعتبر ("+pe.ConstraintName+")", 400)
	}
	return apperror.ErrInternal.Wrap(err)
}

// detailValue — «Key (tenant_id, barcode)=(…, 123) already exists» ← «123»
func detailValue(d string) string {
	i := strings.LastIndex(d, ", ")
	j := strings.LastIndex(d, ")=(")
	if i > j && j >= 0 {
		return strings.TrimSuffix(strings.TrimSuffix(d[i+2:], " already exists."), ")")
	}
	return ""
}

// ── ساخت کالا ───────────────────────────────────────────────────────────

func (r *catalogRepo) CreateProduct(ctx context.Context, tenantID uuid.UUID, in *domain.SaveProductInput) (uuid.UUID, error) {
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var err error
		id, err = r.createProductTx(ctx, tx, tenantID, in)
		return err
	})
	if err != nil {
		return uuid.Nil, catalogErr(err)
	}
	return id, nil
}

// CreateProductTx — ساخت کالا در تراکنش فراخوان (ورود گروهی اتمی)؛ همان مسیر CreateProduct
func (r *catalogRepo) CreateProductTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *domain.SaveProductInput) (uuid.UUID, error) {
	id, err := r.createProductTx(ctx, tx, tenantID, in)
	if err != nil {
		return uuid.Nil, catalogErr(err)
	}
	return id, nil
}

func (r *catalogRepo) createProductTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *domain.SaveProductInput) (uuid.UUID, error) {
	var id uuid.UUID
	if err := r.checkRefs(ctx, tx, tenantID, in); err != nil {
		return uuid.Nil, err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO products (tenant_id, code, name, description, category_id, product_type, base_unit_id,
		                      structure_type, tracking_type, reorder_point, tax_profile_id, is_active, specification_definitions, specification_values)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, COALESCE($13, '[]'::jsonb), COALESCE($14, '{}'::jsonb)) RETURNING id`,
		tenantID, in.Code, in.Name, in.Description, in.CategoryID, in.ProductType, in.BaseUnitID,
		in.StructureType, in.TrackingType, in.ReorderPoint, in.TaxProfileID, in.IsActive, in.SpecificationDefinitions, in.SpecificationValues).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	unitMap, err := r.syncUnits(ctx, tx, tenantID, id, in, false)
	if err != nil {
		return uuid.Nil, err
	}
	if err := r.syncParametric(ctx, tx, tenantID, id, in.Parametric); err != nil {
		return uuid.Nil, err
	}
	return id, r.syncVariants(ctx, tx, tenantID, id, in, unitMap, false)
}

// ── ویرایش کالا ─────────────────────────────────────────────────────────

func (r *catalogRepo) UpdateProduct(ctx context.Context, tenantID, productID uuid.UUID, in *domain.SaveProductInput) error {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var curUnit uuid.UUID
		var curStructure domain.StructureType
		if err := tx.QueryRow(ctx, `SELECT base_unit_id, structure_type FROM products WHERE id = $1 AND tenant_id = $2 FOR UPDATE`,
			productID, tenantID).Scan(&curUnit, &curStructure); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperror.New("PRODUCT_NOT_FOUND", "کالا یافت نشد", 404)
			}
			return err
		}
		hasTx, err := productHasTransactions(ctx, tx, productID)
		if err != nil {
			return err
		}
		// واحد اصلی و ساختار کالای دارای حرکت قفل‌اند: موجودی بر اساس واحد اصلی
		// ثبت شده و گونه‌ها حرکت دارند
		if hasTx && in.BaseUnitID != curUnit {
			return apperror.New("BASE_UNIT_LOCKED", "کالا گردش دارد؛ واحد اصلی قابل تغییر نیست", 409)
		}
		if hasTx && in.StructureType != curStructure {
			return apperror.New("STRUCTURE_LOCKED", "کالا گردش دارد؛ نوع ساختار (ساده/متغیر) قابل تغییر نیست", 409)
		}
		if err := r.checkRefs(ctx, tx, tenantID, in); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE products SET code = $3, name = $4, description = $5, category_id = $6, product_type = $7,
			       base_unit_id = $8, structure_type = $9, tracking_type = $10, reorder_point = $11,
			       tax_profile_id = $12, is_active = $13, specification_definitions = COALESCE($14, '[]'::jsonb),
			       specification_values = COALESCE($15, '{}'::jsonb), updated_at = NOW()
			 WHERE id = $1 AND tenant_id = $2`,
			productID, tenantID, in.Code, in.Name, in.Description, in.CategoryID, in.ProductType, in.BaseUnitID,
			in.StructureType, in.TrackingType, in.ReorderPoint, in.TaxProfileID, in.IsActive, in.SpecificationDefinitions, in.SpecificationValues); err != nil {
			return err
		}
		unitMap, err := r.syncUnits(ctx, tx, tenantID, productID, in, true)
		if err != nil {
			return err
		}
		if err := r.syncParametric(ctx, tx, tenantID, productID, in.Parametric); err != nil {
			return err
		}
		return r.syncVariants(ctx, tx, tenantID, productID, in, unitMap, true)
	})
	return catalogErr(err)
}

// checkRefs — مرجع‌های ورودی باید مال همین شرکت باشند (یک کوئری)
func (r *catalogRepo) checkRefs(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *domain.SaveProductInput) error {
	unitIDs := []uuid.UUID{in.BaseUnitID}
	for _, u := range in.Units {
		unitIDs = append(unitIDs, u.UnitID)
	}
	var units, cats, taxes, attrs, lists int
	priceLists := map[uuid.UUID]bool{}
	for _, p := range in.Prices {
		priceLists[p.PriceListID] = true
	}
	for _, v := range in.Variants {
		for _, p := range v.Prices {
			priceLists[p.PriceListID] = true
		}
	}
	plIDs := make([]uuid.UUID, 0, len(priceLists))
	for id := range priceLists {
		plIDs = append(plIDs, id)
	}
	uniqueUnits := map[uuid.UUID]bool{}
	for _, u := range unitIDs {
		uniqueUnits[u] = true
	}
	if err := tx.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM units WHERE tenant_id = $1 AND id = ANY($2) AND is_active),
		       (SELECT count(*) FROM product_categories WHERE tenant_id = $1 AND id = $3),
		       (SELECT count(*) FROM tax_profiles WHERE tenant_id = $1 AND id = $4 AND is_active),
		       (SELECT count(*) FROM product_attributes WHERE tenant_id = $1 AND id = ANY($5)),
		       (SELECT count(*) FROM price_lists WHERE tenant_id = $1 AND id = ANY($6))`,
		tenantID, unitIDs, in.CategoryID, in.TaxProfileID, in.AttributeIDs, plIDs).Scan(&units, &cats, &taxes, &attrs, &lists); err != nil {
		return err
	}
	switch {
	case units != len(uniqueUnits):
		return apperror.New("INVALID_UNIT", "واحد انتخاب‌شده معتبر نیست", 400)
	case in.CategoryID != nil && cats != 1:
		return apperror.New("INVALID_CATEGORY", "دسته‌بندی معتبر نیست", 400)
	case in.TaxProfileID != nil && taxes != 1:
		return apperror.New("INVALID_TAX_PROFILE", "پروفایل مالیات معتبر نیست", 400)
	case attrs != len(in.AttributeIDs):
		return apperror.New("INVALID_ATTRIBUTE", "ویژگی معتبر نیست", 400)
	case lists != len(plIDs):
		return apperror.New("INVALID_PRICE_LIST", "فهرست قیمت معتبر نیست", 400)
	}
	return nil
}

// syncUnits — واحد اصلی (ضریب ۱) و واحدهای فرعی. نگاشت «واحد ← واحد کالا»
func (r *catalogRepo) syncUnits(ctx context.Context, tx pgx.Tx, tenantID, productID uuid.UUID, in *domain.SaveProductInput, update bool) (map[uuid.UUID]uuid.UUID, error) {
	keep := []uuid.UUID{in.BaseUnitID}
	if update {
		// واحد اصلی تازه اگر قبلاً واحد فرعی بوده، اول آن ردیف برداشته شود
		if _, err := tx.Exec(ctx, `DELETE FROM product_units WHERE product_id = $1 AND unit_id = $2 AND NOT is_base`, productID, in.BaseUnitID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE product_units SET unit_id = $2 WHERE product_id = $1 AND is_base`, productID, in.BaseUnitID); err != nil {
			return nil, err
		}
	}
	b := &pgx.Batch{}
	b.Queue(`INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base)
	         VALUES ($1, $2, $3, 1, TRUE) ON CONFLICT (product_id, unit_id) DO NOTHING`, tenantID, productID, in.BaseUnitID)
	for _, u := range in.Units {
		if u.UnitID == in.BaseUnitID {
			return nil, apperror.New("UNIT_IS_BASE", "واحد فرعی نمی‌تواند همان واحد اصلی باشد", 400)
		}
		keep = append(keep, u.UnitID)
		b.Queue(`INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active)
		         VALUES ($1, $2, $3, $4, FALSE, $5)
		         ON CONFLICT (product_id, unit_id) DO UPDATE SET conversion_factor = EXCLUDED.conversion_factor, is_active = EXCLUDED.is_active`,
			tenantID, productID, u.UnitID, u.ConversionFactor, u.IsActive)
	}
	b.Queue(`DELETE FROM product_units WHERE product_id = $1 AND NOT (unit_id = ANY($2))`, productID, keep)
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT unit_id, id FROM product_units WHERE product_id = $1`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[uuid.UUID]uuid.UUID{}
	for rows.Next() {
		var unitID, puID uuid.UUID
		if err := rows.Scan(&unitID, &puID); err != nil {
			return nil, err
		}
		m[unitID] = puID
	}
	return m, rows.Err()
}

func (r *catalogRepo) syncParametric(ctx context.Context, tx pgx.Tx, tenantID, productID uuid.UUID, pp *domain.ParametricPricing) error {
	if pp == nil || !pp.Mode.IsParametric() {
		_, err := tx.Exec(ctx, `DELETE FROM product_parametric_pricing WHERE product_id = $1`, productID)
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO product_parametric_pricing (product_id, tenant_id, pricing_mode, unit_label) VALUES ($1, $2, $3, $4)
		ON CONFLICT (product_id) DO UPDATE SET pricing_mode = EXCLUDED.pricing_mode, unit_label = EXCLUDED.unit_label, updated_at = NOW()`,
		productID, tenantID, pp.Mode, pp.UnitLabel)
	return err
}

// syncVariants — گونه‌ها، مقادیر ویژگی، بارکدها و قیمت‌ها
//
//	ساده:  دقیقاً یک گونه‌ی پیش‌فرض؛ گونه‌های دیگر (از ساختار متغیر قبلی) حذف
//	متغیر: گونه‌ی دارای شناسه به‌روز، بی‌شناسه تازه، و گونه‌ی حذف‌شده از ورودی:
//	       با حرکت انبار ← غیرفعال؛ بدون حرکت ← حذف
func (r *catalogRepo) syncVariants(ctx context.Context, tx pgx.Tx, tenantID, productID uuid.UUID, in *domain.SaveProductInput, unitMap map[uuid.UUID]uuid.UUID, update bool) error {
	type target struct {
		id     uuid.UUID
		in     domain.VariantInput
		isNew  bool
		values []domain.VariantValue
	}
	var targets []target

	existing := map[uuid.UUID]bool{}
	if update {
		rows, err := tx.Query(ctx, `SELECT id FROM product_variants WHERE product_id = $1`, productID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			existing[id] = true
		}
		rows.Close()
	}

	if in.StructureType == domain.StructureSimple {
		var defID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM product_variants WHERE product_id = $1 AND is_default`, productID).Scan(&defID)
		isNew := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !isNew {
			return err
		}
		if isNew {
			defID = uuid.New()
		}
		targets = append(targets, target{id: defID, isNew: isNew,
			in: domain.VariantInput{SKU: in.SKU, IsActive: true, Barcodes: in.Barcodes, Prices: in.Prices}})
	} else {
		seen := map[string]bool{}
		for _, v := range in.Variants {
			if len(v.Values) != len(in.AttributeIDs) {
				return apperror.New("INCOMPLETE_VARIANT", "هر گونه باید برای همه‌ی ویژگی‌های کالا یک مقدار داشته باشد", 400)
			}
			key := domain.CombinationKey(v.Values)
			if seen[key] {
				return apperror.New("DUPLICATE_VARIANT", "ترکیب ویژگی‌ها در گونه‌ها تکراری است", 400)
			}
			seen[key] = true
			if v.ID != nil {
				if !existing[*v.ID] {
					return apperror.New("VARIANT_NOT_FOUND", "گونه مال این کالا نیست", 400)
				}
				targets = append(targets, target{id: *v.ID, in: v, values: v.Values})
			} else {
				targets = append(targets, target{id: uuid.New(), in: v, isNew: true, values: v.Values})
			}
		}
		if len(targets) == 0 {
			return apperror.New("NO_VARIANTS", "کالای متغیر دست‌کم یک گونه لازم دارد", 400)
		}
	}

	// گونه‌های حذف‌شده از ورودی: با حرکت ← غیرفعال، بدون حرکت ← حذف
	keep := make([]uuid.UUID, 0, len(targets))
	for _, t := range targets {
		keep = append(keep, t.id)
	}
	if update {
		if _, err := tx.Exec(ctx, `
			UPDATE product_variants v SET is_active = FALSE, is_default = FALSE, updated_at = NOW()
			 WHERE v.product_id = $1 AND NOT (v.id = ANY($2)) AND `+variantInUse, productID, keep); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM product_variants v
			 WHERE v.product_id = $1 AND NOT (v.id = ANY($2)) AND NOT `+variantInUse, productID, keep); err != nil {
			return err
		}
	}

	// ویژگی‌های کالا: تخصیص‌ها (ترتیب = ترتیب نمایش)
	if in.StructureType == domain.StructureVariable {
		b := &pgx.Batch{}
		for i, aid := range in.AttributeIDs {
			b.Queue(`INSERT INTO product_attribute_assignments (product_id, attribute_id, sequence) VALUES ($1, $2, $3)
			         ON CONFLICT (product_id, attribute_id) DO UPDATE SET sequence = EXCLUDED.sequence`, productID, aid, i)
		}
		if err := tx.SendBatch(ctx, b).Close(); err != nil {
			return err
		}
	}

	// گونه‌ها و مقادیرشان — یک Batch
	b := &pgx.Batch{}
	for i, t := range targets {
		isDefault := in.StructureType == domain.StructureSimple
		key := ""
		if !isDefault {
			key = domain.CombinationKey(t.values)
		}
		if t.isNew {
			b.Queue(`INSERT INTO product_variants (id, tenant_id, product_id, sku, combination_key, is_default, is_active, sort_order, specification_values)
			         VALUES ($1, $2, $3, $4, $5, $6, $7, $8, COALESCE($9, '{}'::jsonb))`, t.id, tenantID, productID, nullIfBlank(t.in.SKU), key, isDefault, t.in.IsActive, i, t.in.SpecificationValues)
		} else {
			b.Queue(`UPDATE product_variants SET sku = $2, combination_key = $3, is_default = $4, is_active = $5, sort_order = $6,
			         specification_values = COALESCE($7, '{}'::jsonb), updated_at = NOW()
			         WHERE id = $1`, t.id, nullIfBlank(t.in.SKU), key, isDefault, t.in.IsActive, i, t.in.SpecificationValues)
			b.Queue(`DELETE FROM product_variant_attribute_values WHERE variant_id = $1`, t.id)
		}
		for _, v := range t.values {
			b.Queue(`INSERT INTO product_variant_attribute_values (variant_id, product_id, attribute_id, value_id) VALUES ($1, $2, $3, $4)`,
				t.id, productID, v.AttributeID, v.ValueID)
		}
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return err
	}

	// ویژگی‌هایی که دیگر تخصیص ندارند (پس از حذف گونه‌های قدیمی)
	if _, err := tx.Exec(ctx, `
		DELETE FROM product_attribute_assignments a WHERE a.product_id = $1 AND NOT (a.attribute_id = ANY($2))`,
		productID, in.AttributeIDs); err != nil {
		return err
	}

	// بارکدها و قیمت‌ها: جایگزینی کامل برای گونه‌های ورودی — یک Batch
	b = &pgx.Batch{}
	b.Queue(`DELETE FROM product_barcodes WHERE variant_id = ANY($1)`, keep)
	b.Queue(`DELETE FROM product_variant_prices WHERE variant_id = ANY($1)`, keep)
	for _, t := range targets {
		for _, bc := range t.in.Barcodes {
			var pu *uuid.UUID
			if bc.UnitID != nil && *bc.UnitID != in.BaseUnitID {
				id, ok := unitMap[*bc.UnitID]
				if !ok {
					return apperror.New("BARCODE_UNIT_NOT_ON_PRODUCT", "واحد بارکد از واحدهای این کالا نیست", 400)
				}
				pu = &id
			}
			b.Queue(`INSERT INTO product_barcodes (tenant_id, variant_id, product_unit_id, barcode, is_primary) VALUES ($1, $2, $3, $4, $5)`,
				tenantID, t.id, pu, strings.TrimSpace(bc.Barcode), bc.IsPrimary)
		}
		for _, p := range t.in.Prices {
			if p.Price.IsNegative() {
				return apperror.New("NEGATIVE_PRICE", "قیمت نمی‌تواند منفی باشد", 400)
			}
			var pu *uuid.UUID
			if p.UnitID != nil && *p.UnitID != in.BaseUnitID {
				id, ok := unitMap[*p.UnitID]
				if !ok {
					return apperror.New("PRICE_UNIT_NOT_ON_PRODUCT", "واحد قیمت از واحدهای این کالا نیست", 400)
				}
				pu = &id
			}
			b.Queue(`INSERT INTO product_variant_prices (tenant_id, price_list_id, variant_id, product_unit_id, price, start_date, end_date, is_active)
			         VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				tenantID, p.PriceListID, t.id, pu, p.Price, p.StartDate, p.EndDate, p.IsActive)
		}
	}
	return tx.SendBatch(ctx, b).Close()
}

func nullIfBlank(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}

// variantInUse — گونه‌ی «استفاده‌شده» (شرط SQL روی v.id): هر ارجاع، نه فقط حرکت
// انبار — سند انبار (حتی پیش‌نویس)، انبارگردانی، ردیف موجودی. گونه‌ی استفاده‌شده
// حذف نمی‌شود (فقط غیرفعال)؛ همین تعریف در فرم «دارای گردش» را نشان می‌دهد.
const variantInUse = `(EXISTS (SELECT 1 FROM stock_movements m WHERE m.variant_id = v.id)
	OR EXISTS (SELECT 1 FROM inventory_transaction_lines l WHERE l.variant_id = v.id)
	OR EXISTS (SELECT 1 FROM stock_count_lines c WHERE c.variant_id = v.id)
	OR EXISTS (SELECT 1 FROM stock_items i WHERE i.variant_id = v.id))`

func productHasTransactions(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, productID uuid.UUID) (bool, error) {
	var has bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = $1 AND `+variantInUse+`)`,
		productID).Scan(&has)
	return has, err
}

// ── حذف کالا ────────────────────────────────────────────────────────────

func (r *catalogRepo) DeleteProduct(ctx context.Context, tenantID, productID uuid.UUID) error {
	hasTx, err := productHasTransactions(ctx, r.db, productID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if hasTx {
		return apperror.New("PRODUCT_HAS_TRANSACTIONS", "کالا در اسناد انبار یا انبارگردانی استفاده شده و حذف نمی‌شود؛ آن را غیرفعال کنید", 409)
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM products WHERE id = $1 AND tenant_id = $2`, productID, tenantID)
	if err != nil {
		return catalogErr(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("PRODUCT_NOT_FOUND", "کالا یافت نشد", 404)
	}
	return nil
}

// ── جزئیات کالا: یک Batch، تعداد ثابت کوئری ─────────────────────────────

func (r *catalogRepo) GetProductDetail(ctx context.Context, tenantID, productID uuid.UUID) (*domain.ProductDetail, error) {
	b := &pgx.Batch{}
	b.Queue(`SELECT p.id, p.tenant_id, p.code, p.name, COALESCE(p.description, ''), p.category_id, p.product_type, p.base_unit_id,
	                p.structure_type, p.tracking_type, p.reorder_point, p.tax_profile_id, p.is_active,
	                p.specification_definitions, p.specification_values, p.created_at, p.updated_at, u.name
	           FROM products p JOIN units u ON u.id = p.base_unit_id WHERE p.id = $1 AND p.tenant_id = $2`, productID, tenantID)
	b.Queue(`SELECT pu.id, pu.unit_id, u.name, pu.conversion_factor, pu.is_base, pu.is_active
	           FROM product_units pu JOIN units u ON u.id = pu.unit_id WHERE pu.product_id = $1 ORDER BY pu.is_base DESC, pu.conversion_factor`, productID)
	b.Queue(`SELECT a.id, a.code, a.name, a.is_active FROM product_attribute_assignments x JOIN product_attributes a ON a.id = x.attribute_id
	          WHERE x.product_id = $1 ORDER BY x.sequence`, productID)
	b.Queue(`SELECT v.id, v.attribute_id, v.code, v.value, v.sort_order, v.is_active FROM product_attribute_values v
	          WHERE v.attribute_id IN (SELECT attribute_id FROM product_attribute_assignments WHERE product_id = $1) ORDER BY v.sort_order, v.value`, productID)
	b.Queue(`SELECT v.id, v.sku, v.is_default, v.is_active, v.sort_order, v.specification_values, `+variantInUse+`
	           FROM product_variants v WHERE v.product_id = $1 ORDER BY v.sort_order, v.created_at`, productID)
	b.Queue(`SELECT x.variant_id, x.attribute_id, x.value_id FROM product_variant_attribute_values x WHERE x.product_id = $1`, productID)
	b.Queue(`SELECT b.id, b.variant_id, b.product_unit_id, b.barcode, b.is_primary, b.is_active
	           FROM product_barcodes b JOIN product_variants v ON v.id = b.variant_id WHERE v.product_id = $1 ORDER BY b.is_primary DESC, b.barcode`, productID)
	b.Queue(`SELECT `+imageCols+` FROM product_images WHERE product_id = $1 ORDER BY sort_order`, productID)
	b.Queue(`SELECT p.id, p.price_list_id, p.variant_id, p.product_unit_id, p.price, p.start_date, p.end_date, p.is_active
	           FROM product_variant_prices p JOIN product_variants v ON v.id = p.variant_id WHERE v.product_id = $1
	          ORDER BY p.price_list_id, p.start_date NULLS FIRST`, productID)
	b.Queue(`SELECT pricing_mode, unit_label FROM product_parametric_pricing WHERE product_id = $1`, productID)

	br := r.db.SendBatch(ctx, b)
	defer br.Close()
	d := &domain.ProductDetail{Product: &domain.Product{}}
	p := d.Product
	if err := br.QueryRow().Scan(&p.ID, &p.TenantID, &p.Code, &p.Name, &p.Description, &p.CategoryID, &p.ProductType, &p.BaseUnitID,
		&p.StructureType, &p.TrackingType, &p.ReorderPoint, &p.TaxProfileID, &p.IsActive,
		&p.SpecificationDefinitions, &p.SpecificationValues, &p.CreatedAt, &p.UpdatedAt, &d.BaseUnitName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PRODUCT_NOT_FOUND", "کالا یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	scan := func(fn func(pgx.Rows) error) error {
		rows, err := br.Query()
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := fn(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	steps := []func(pgx.Rows) error{
		func(rows pgx.Rows) error {
			u := &domain.ProductUnit{ProductID: productID}
			if err := rows.Scan(&u.ID, &u.UnitID, &u.UnitName, &u.ConversionFactor, &u.IsBase, &u.IsActive); err != nil {
				return err
			}
			d.Units = append(d.Units, u)
			return nil
		},
		func(rows pgx.Rows) error {
			a := &domain.ProductAttribute{TenantID: tenantID}
			if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.IsActive); err != nil {
				return err
			}
			d.Attributes = append(d.Attributes, a)
			return nil
		},
		func(rows pgx.Rows) error {
			v := &domain.ProductAttributeValue{}
			if err := rows.Scan(&v.ID, &v.AttributeID, &v.Code, &v.Value, &v.SortOrder, &v.IsActive); err != nil {
				return err
			}
			for _, a := range d.Attributes {
				if a.ID == v.AttributeID {
					a.Values = append(a.Values, v)
				}
			}
			return nil
		},
		func(rows pgx.Rows) error {
			v := &domain.ProductVariant{ProductID: productID}
			if err := rows.Scan(&v.ID, &v.SKU, &v.IsDefault, &v.IsActive, &v.SortOrder, &v.SpecificationValues, &v.HasTransactions); err != nil {
				return err
			}
			if v.HasTransactions {
				d.HasTransactions = true
			}
			d.Variants = append(d.Variants, v)
			return nil
		},
		func(rows pgx.Rows) error {
			var vid uuid.UUID
			var vv domain.VariantValue
			if err := rows.Scan(&vid, &vv.AttributeID, &vv.ValueID); err != nil {
				return err
			}
			for _, v := range d.Variants {
				if v.ID == vid {
					v.Values = append(v.Values, vv)
				}
			}
			return nil
		},
		func(rows pgx.Rows) error {
			bc := &domain.ProductBarcode{}
			if err := rows.Scan(&bc.ID, &bc.VariantID, &bc.ProductUnitID, &bc.Barcode, &bc.IsPrimary, &bc.IsActive); err != nil {
				return err
			}
			d.Barcodes = append(d.Barcodes, bc)
			return nil
		},
		func(rows pgx.Rows) error {
			img, err := scanImage(rows)
			if err != nil {
				return err
			}
			d.Images = append(d.Images, img)
			return nil
		},
		func(rows pgx.Rows) error {
			pr := &domain.VariantPrice{}
			if err := rows.Scan(&pr.ID, &pr.PriceListID, &pr.VariantID, &pr.ProductUnitID, &pr.Price, &pr.StartDate, &pr.EndDate, &pr.IsActive); err != nil {
				return err
			}
			d.Prices = append(d.Prices, pr)
			return nil
		},
		func(rows pgx.Rows) error {
			pp := &domain.ParametricPricing{}
			if err := rows.Scan(&pp.Mode, &pp.UnitLabel); err != nil {
				return err
			}
			d.Parametric = pp
			return nil
		},
	}
	for _, step := range steps {
		if err := scan(step); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	// برچسب گونه: مقادیر به ترتیب ویژگی‌ها
	valueName := map[uuid.UUID]string{}
	order := map[uuid.UUID]int{}
	for i, a := range d.Attributes {
		order[a.ID] = i
		for _, v := range a.Values {
			valueName[v.ID] = v.Value
		}
	}
	for _, v := range d.Variants {
		parts := make([]string, len(d.Attributes))
		for _, vv := range v.Values {
			if i, ok := order[vv.AttributeID]; ok {
				parts[i] = valueName[vv.ValueID]
			}
		}
		v.Label = strings.Trim(strings.Join(parts, " / "), " /")
	}
	return d, nil
}

// ── لیست کالاها: DTO سبک، یک کوئری ─────────────────────────────────────

func (r *catalogRepo) ListProducts(ctx context.Context, tenantID uuid.UUID, q *listquery.Query) ([]*domain.ProductListRow, int64, error) {
	args := []any{tenantID}
	conds, fargs := q.Where(2)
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
			SELECT c.id, cat.path || ' / ' || c.name FROM product_categories c JOIN cat ON c.parent_id = cat.id WHERE c.tenant_id = $1
		),
		x AS (
			SELECT p.id, p.code, p.name, COALESCE(cat.path, '') AS category, p.product_type::text AS product_type,
			       p.structure_type::text AS structure_type, u.name AS base_unit, p.tracking_type::text AS tracking_type,
			       p.reorder_point,
			       (SELECT count(*) FROM product_variants v WHERE v.product_id = p.id AND v.is_active) AS variant_count,
			       COALESCE((SELECT i.thumb_url FROM product_images i WHERE i.product_id = p.id AND i.is_primary LIMIT 1), '') AS primary_image,
			       p.is_active::text AS is_active
			  FROM products p
			  JOIN units u ON u.id = p.base_unit_id
			  LEFT JOIN cat ON cat.id = p.category_id
			 WHERE p.tenant_id = $1
		)
		SELECT x.id, x.code, x.name, x.category, x.product_type, x.structure_type, x.base_unit, x.tracking_type,
		       x.reorder_point, x.variant_count, x.primary_image, x.is_active = 'true', count(*) OVER ()
		  FROM x` + where + q.OrderBy() + lo
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(fmt.Errorf("product list: %w", err))
	}
	defer rows.Close()
	out := []*domain.ProductListRow{}
	var total int64
	for rows.Next() {
		x := &domain.ProductListRow{}
		if err := rows.Scan(&x.ID, &x.Code, &x.Name, &x.Category, &x.ProductType, &x.StructureType, &x.BaseUnit, &x.TrackingType,
			&x.ReorderPoint, &x.VariantCount, &x.PrimaryImage, &x.IsActive, &total); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}

// ── جست‌وجوی بارکد (ایندکس یکتای tenant+barcode) ──────────────────────────

func (r *catalogRepo) FindByBarcode(ctx context.Context, tenantID uuid.UUID, barcode string) (uuid.UUID, *uuid.UUID, error) {
	var vid uuid.UUID
	var pu *uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT variant_id, product_unit_id FROM product_barcodes WHERE tenant_id = $1 AND barcode = $2 AND is_active`,
		tenantID, strings.TrimSpace(barcode)).Scan(&vid, &pu)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil, apperror.New("BARCODE_NOT_FOUND", "بارکد پیدا نشد", 404)
	}
	if err != nil {
		return uuid.Nil, nil, apperror.ErrInternal.Wrap(err)
	}
	return vid, pu, nil
}

// ── فهرست‌های پایه ──────────────────────────────────────────────────────

func (r *catalogRepo) ListUnits(ctx context.Context, tenantID uuid.UUID) ([]*domain.Unit, error) {
	rows, err := r.db.Query(ctx, `SELECT id, name, unit_group, is_active FROM units WHERE tenant_id = $1 ORDER BY unit_group, name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.Unit{}
	for rows.Next() {
		u := &domain.Unit{}
		if err := rows.Scan(&u.ID, &u.Name, &u.Group, &u.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r *catalogRepo) CreateUnit(ctx context.Context, tenantID uuid.UUID, name string, group domain.UnitGroup) (*domain.Unit, error) {
	u := &domain.Unit{Name: strings.TrimSpace(name), Group: group, IsActive: true}
	if u.Group == "" {
		u.Group = "other"
	}
	if err := r.db.QueryRow(ctx, `INSERT INTO units (tenant_id, name, unit_group) VALUES ($1, $2, $3) RETURNING id`,
		tenantID, u.Name, u.Group).Scan(&u.ID); err != nil {
		return nil, catalogErr(err)
	}
	return u, nil
}

func (r *catalogRepo) ListTaxProfiles(ctx context.Context, tenantID uuid.UUID) ([]*domain.TaxProfile, error) {
	rows, err := r.db.Query(ctx, `SELECT id, title, rate, is_default, is_active FROM tax_profiles WHERE tenant_id = $1 ORDER BY is_default DESC, title`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.TaxProfile{}
	for rows.Next() {
		t := &domain.TaxProfile{TenantID: tenantID}
		if err := rows.Scan(&t.ID, &t.Title, &t.Rate, &t.IsDefault, &t.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *catalogRepo) SaveTaxProfile(ctx context.Context, tenantID uuid.UUID, t *domain.TaxProfile) (*domain.TaxProfile, error) {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if t.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE tax_profiles SET is_default = FALSE WHERE tenant_id = $1 AND id <> $2`, tenantID, t.ID); err != nil {
				return err
			}
		}
		if t.ID == uuid.Nil {
			return tx.QueryRow(ctx, `INSERT INTO tax_profiles (tenant_id, title, rate, is_default, is_active) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
				tenantID, strings.TrimSpace(t.Title), t.Rate, t.IsDefault, t.IsActive).Scan(&t.ID)
		}
		tag, err := tx.Exec(ctx, `UPDATE tax_profiles SET title = $3, rate = $4, is_default = $5, is_active = $6, updated_at = NOW()
		                          WHERE id = $1 AND tenant_id = $2`, t.ID, tenantID, strings.TrimSpace(t.Title), t.Rate, t.IsDefault, t.IsActive)
		if err == nil && tag.RowsAffected() == 0 {
			return apperror.New("TAX_PROFILE_NOT_FOUND", "پروفایل مالیات یافت نشد", 404)
		}
		return err
	})
	if err != nil {
		return nil, catalogErr(err)
	}
	t.TenantID = tenantID
	return t, nil
}

func (r *catalogRepo) ListAttributes(ctx context.Context, tenantID uuid.UUID) ([]*domain.ProductAttribute, error) {
	b := &pgx.Batch{}
	b.Queue(`SELECT id, code, name, is_active FROM product_attributes WHERE tenant_id = $1 ORDER BY name`, tenantID)
	b.Queue(`SELECT v.id, v.attribute_id, v.code, v.value, v.sort_order, v.is_active FROM product_attribute_values v
	          JOIN product_attributes a ON a.id = v.attribute_id WHERE a.tenant_id = $1 ORDER BY v.sort_order, v.value`, tenantID)
	br := r.db.SendBatch(ctx, b)
	defer br.Close()
	out := []*domain.ProductAttribute{}
	byID := map[uuid.UUID]*domain.ProductAttribute{}
	rows, err := br.Query()
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	for rows.Next() {
		a := &domain.ProductAttribute{TenantID: tenantID}
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.IsActive); err != nil {
			rows.Close()
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
		byID[a.ID] = a
	}
	rows.Close()
	rows, err = br.Query()
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		v := &domain.ProductAttributeValue{}
		if err := rows.Scan(&v.ID, &v.AttributeID, &v.Code, &v.Value, &v.SortOrder, &v.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if a := byID[v.AttributeID]; a != nil {
			a.Values = append(a.Values, v)
		}
	}
	return out, rows.Err()
}

// SaveAttribute — ویژگی و مقادیرش. مقدار دارای شناسه به‌روز، بی‌شناسه تازه؛
// مقداری که در ورودی نیست و گونه‌ای از آن استفاده می‌کند غیرفعال، وگرنه حذف.
func (r *catalogRepo) SaveAttribute(ctx context.Context, tenantID uuid.UUID, a *domain.ProductAttribute) (*domain.ProductAttribute, error) {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if a.ID == uuid.Nil {
			if err := tx.QueryRow(ctx, `INSERT INTO product_attributes (tenant_id, code, name, is_active) VALUES ($1, $2, $3, $4) RETURNING id`,
				tenantID, strings.TrimSpace(a.Code), strings.TrimSpace(a.Name), a.IsActive).Scan(&a.ID); err != nil {
				return err
			}
		} else {
			tag, err := tx.Exec(ctx, `UPDATE product_attributes SET code = $3, name = $4, is_active = $5 WHERE id = $1 AND tenant_id = $2`,
				a.ID, tenantID, strings.TrimSpace(a.Code), strings.TrimSpace(a.Name), a.IsActive)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return apperror.New("ATTRIBUTE_NOT_FOUND", "ویژگی یافت نشد", 404)
			}
		}
		keep := []uuid.UUID{}
		b := &pgx.Batch{}
		for i, v := range a.Values {
			if v.ID == uuid.Nil {
				v.ID = uuid.New()
				b.Queue(`INSERT INTO product_attribute_values (id, attribute_id, code, value, sort_order, is_active) VALUES ($1, $2, $3, $4, $5, $6)`,
					v.ID, a.ID, strings.TrimSpace(v.Code), strings.TrimSpace(v.Value), i, v.IsActive)
			} else {
				b.Queue(`UPDATE product_attribute_values SET code = $3, value = $4, sort_order = $5, is_active = $6 WHERE id = $1 AND attribute_id = $2`,
					v.ID, a.ID, strings.TrimSpace(v.Code), strings.TrimSpace(v.Value), i, v.IsActive)
			}
			v.AttributeID = a.ID
			keep = append(keep, v.ID)
		}
		b.Queue(`UPDATE product_attribute_values v SET is_active = FALSE WHERE v.attribute_id = $1 AND NOT (v.id = ANY($2))
		           AND EXISTS (SELECT 1 FROM product_variant_attribute_values x WHERE x.value_id = v.id)`, a.ID, keep)
		b.Queue(`DELETE FROM product_attribute_values v WHERE v.attribute_id = $1 AND NOT (v.id = ANY($2))
		           AND NOT EXISTS (SELECT 1 FROM product_variant_attribute_values x WHERE x.value_id = v.id)`, a.ID, keep)
		return tx.SendBatch(ctx, b).Close()
	})
	if err != nil {
		return nil, catalogErr(err)
	}
	a.TenantID = tenantID
	return a, nil
}

func (r *catalogRepo) ListPriceLists(ctx context.Context, tenantID uuid.UUID) ([]*domain.PriceList, error) {
	rows, err := r.db.Query(ctx, priceListSelect+` WHERE tenant_id = $1 ORDER BY is_default DESC, title`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.PriceList{}
	for rows.Next() {
		p, err := scanPriceList(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

const priceListSelect = `SELECT id, tenant_id, code, title, currency_code, base_price_list_id, price_multiplier, price_offset, is_default, is_active FROM price_lists`

func scanPriceList(row pgx.Row) (*domain.PriceList, error) {
	p := &domain.PriceList{}
	err := row.Scan(&p.ID, &p.TenantID, &p.Code, &p.Title, &p.CurrencyCode, &p.BasePriceListID, &p.Multiplier, &p.Offset, &p.IsDefault, &p.IsActive)
	return p, err
}

func (r *catalogRepo) GetPriceList(ctx context.Context, tenantID, id uuid.UUID) (*domain.PriceList, error) {
	p, err := scanPriceList(r.db.QueryRow(ctx, priceListSelect+` WHERE id = $1 AND tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("PRICE_LIST_NOT_FOUND", "فهرست قیمت یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *catalogRepo) DefaultPriceList(ctx context.Context, tenantID uuid.UUID) (*domain.PriceList, error) {
	p, err := scanPriceList(r.db.QueryRow(ctx, priceListSelect+` WHERE tenant_id = $1 AND is_default`, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NO_DEFAULT_PRICE_LIST", "فهرست قیمت پیش‌فرض تعریف نشده است", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *catalogRepo) SavePriceList(ctx context.Context, tenantID uuid.UUID, p *domain.PriceList) (*domain.PriceList, error) {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if p.BasePriceListID != nil {
			// فهرست پایه مال همین شرکت، و زنجیره بدون دور
			var ok bool
			if err := tx.QueryRow(ctx, `
				WITH RECURSIVE chain AS (
					SELECT id, base_price_list_id, 1 AS depth FROM price_lists WHERE id = $1 AND tenant_id = $2
					UNION ALL
					SELECT l.id, l.base_price_list_id, c.depth + 1 FROM price_lists l JOIN chain c ON l.id = c.base_price_list_id WHERE c.depth < 10
				)
				SELECT EXISTS (SELECT 1 FROM chain) AND NOT EXISTS (SELECT 1 FROM chain WHERE id = $3)`,
				*p.BasePriceListID, tenantID, p.ID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return apperror.New("INVALID_BASE_PRICE_LIST", "فهرست پایه نامعتبر است یا زنجیره‌ی دوری می‌سازد", 400)
			}
		}
		if p.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE price_lists SET is_default = FALSE WHERE tenant_id = $1 AND id <> $2`, tenantID, p.ID); err != nil {
				return err
			}
		}
		if p.CurrencyCode == "" {
			p.CurrencyCode = "IRR"
		}
		if p.ID == uuid.Nil {
			return tx.QueryRow(ctx, `
				INSERT INTO price_lists (tenant_id, code, title, currency_code, base_price_list_id, price_multiplier, price_offset, is_default, is_active)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
				tenantID, strings.TrimSpace(p.Code), strings.TrimSpace(p.Title), p.CurrencyCode, p.BasePriceListID, p.Multiplier, p.Offset, p.IsDefault, p.IsActive).Scan(&p.ID)
		}
		tag, err := tx.Exec(ctx, `
			UPDATE price_lists SET code = $3, title = $4, currency_code = $5, base_price_list_id = $6, price_multiplier = $7,
			       price_offset = $8, is_default = $9, is_active = $10, updated_at = NOW()
			 WHERE id = $1 AND tenant_id = $2`,
			p.ID, tenantID, strings.TrimSpace(p.Code), strings.TrimSpace(p.Title), p.CurrencyCode, p.BasePriceListID, p.Multiplier, p.Offset, p.IsDefault, p.IsActive)
		if err == nil && tag.RowsAffected() == 0 {
			return apperror.New("PRICE_LIST_NOT_FOUND", "فهرست قیمت یافت نشد", 404)
		}
		return err
	})
	if err != nil {
		return nil, catalogErr(err)
	}
	p.TenantID = tenantID
	return p, nil
}

// ── قیمت: داده‌ی خام برای سرویس حل قیمت ─────────────────────────────────

func (r *catalogRepo) PriceCandidates(ctx context.Context, tenantID, variantID uuid.UUID, priceListIDs []uuid.UUID, productUnitID *uuid.UUID, at time.Time) ([]*domain.VariantPrice, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, price_list_id, variant_id, product_unit_id, price, start_date, end_date, is_active
		  FROM product_variant_prices
		 WHERE tenant_id = $1 AND variant_id = $2 AND price_list_id = ANY($3) AND is_active
		   AND (product_unit_id IS NULL OR product_unit_id = $4)
		   AND (start_date IS NULL OR start_date <= $5) AND (end_date IS NULL OR end_date >= $5)`,
		tenantID, variantID, priceListIDs, productUnitID, at)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.VariantPrice{}
	for rows.Next() {
		p := &domain.VariantPrice{}
		if err := rows.Scan(&p.ID, &p.PriceListID, &p.VariantID, &p.ProductUnitID, &p.Price, &p.StartDate, &p.EndDate, &p.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetProductUnitForVariant — واحد کالا برای گونه (unitID از فهرست شرکت)؛ واحد
// باید از واحدهای همان کالا باشد
func (r *catalogRepo) GetProductUnitForVariant(ctx context.Context, tenantID, variantID, unitID uuid.UUID) (*domain.ProductUnit, error) {
	u := &domain.ProductUnit{UnitID: unitID}
	err := r.db.QueryRow(ctx, `
		SELECT pu.id, pu.product_id, pu.conversion_factor, pu.is_base, pu.is_active
		  FROM product_variants v JOIN product_units pu ON pu.product_id = v.product_id
		 WHERE v.id = $1 AND v.tenant_id = $2 AND pu.unit_id = $3`, variantID, tenantID, unitID).
		Scan(&u.ID, &u.ProductID, &u.ConversionFactor, &u.IsBase, &u.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("UNIT_NOT_ON_PRODUCT", "این واحد برای کالا تعریف نشده است", 400)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return u, nil
}

// ── ردیابی ──────────────────────────────────────────────────────────────

func (r *catalogRepo) CreateBatch(ctx context.Context, tenantID uuid.UUID, b *domain.InventoryBatch) (*domain.InventoryBatch, error) {
	err := r.db.QueryRow(ctx, `
		INSERT INTO inventory_batches (tenant_id, variant_id, batch_number, production_date, expiration_date)
		SELECT $1, v.id, $3, $4, $5 FROM product_variants v JOIN products p ON p.id = v.product_id
		 WHERE v.id = $2 AND v.tenant_id = $1 AND p.tracking_type = 'batch'
		RETURNING id`, tenantID, b.VariantID, strings.TrimSpace(b.BatchNumber), b.ProductionDate, b.ExpirationDate).Scan(&b.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_BATCH_TRACKED", "گونه پیدا نشد یا کالایش با بچ ردیابی نمی‌شود", 400)
	}
	if err != nil {
		return nil, catalogErr(err)
	}
	return b, nil
}

func (r *catalogRepo) RegisterSerials(ctx context.Context, tenantID, variantID uuid.UUID, serials []string) error {
	return catalogErr(pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var tracking domain.TrackingType
		if err := tx.QueryRow(ctx, `SELECT p.tracking_type FROM product_variants v JOIN products p ON p.id = v.product_id
		                            WHERE v.id = $1 AND v.tenant_id = $2`, variantID, tenantID).Scan(&tracking); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperror.New("VARIANT_NOT_FOUND", "گونه یافت نشد", 404)
			}
			return err
		}
		if tracking != domain.TrackingSerial {
			return apperror.New("NOT_SERIAL_TRACKED", "کالای این گونه با شماره سریال ردیابی نمی‌شود", 400)
		}
		clean := make([]string, 0, len(serials))
		seen := map[string]bool{}
		for _, s := range serials {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if seen[s] {
				return apperror.New("DUPLICATE_SERIAL", "شماره سریال تکراری است: "+s, 409)
			}
			seen[s] = true
			clean = append(clean, s)
		}
		_, err := tx.Exec(ctx, `INSERT INTO inventory_serials (tenant_id, variant_id, serial_number) SELECT $1, $2, unnest($3::text[])`,
			tenantID, variantID, clean)
		return err
	}))
}

// ── اطلاعات گونه (view variant_catalog) ─────────────────────────────────

func (r *catalogRepo) GetVariant(ctx context.Context, tenantID, variantID uuid.UUID) (*domain.VariantInfo, error) {
	v := &domain.VariantInfo{}
	err := r.db.QueryRow(ctx, `
		SELECT variant_id, product_id, code, name, label, display_name, base_unit, product_type, tracking_type, reorder_point, is_active
		  FROM variant_catalog WHERE variant_id = $1 AND tenant_id = $2`, variantID, tenantID).
		Scan(&v.VariantID, &v.ProductID, &v.Code, &v.Name, &v.Label, &v.DisplayName, &v.BaseUnit, &v.ProductType, &v.TrackingType, &v.ReorderPoint, &v.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("VARIANT_NOT_FOUND", "کالا یا گونه یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return v, nil
}

// NewVariantLookup — همان repository کاتالوگ، با قرارداد سبک برای انبار
func NewVariantLookup(db *pgxpool.Pool) domain.VariantLookup { return &catalogRepo{db: db} }

func (r *catalogRepo) FindVariantByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.VariantInfo, error) {
	v := &domain.VariantInfo{}
	err := r.db.QueryRow(ctx, `
		SELECT variant_id, product_id, code, name, label, display_name, base_unit, product_type, tracking_type, reorder_point, is_active
		  FROM variant_catalog
		 WHERE tenant_id = $1 AND (sku = $2 OR (code = $2 AND is_default))
		 ORDER BY (sku = $2) DESC NULLS LAST LIMIT 1`, tenantID, strings.TrimSpace(code)).
		Scan(&v.VariantID, &v.ProductID, &v.Code, &v.Name, &v.Label, &v.DisplayName, &v.BaseUnit, &v.ProductType, &v.TrackingType, &v.ReorderPoint, &v.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("VARIANT_NOT_FOUND", "کالایی با کد یا SKU «"+code+"» پیدا نشد (برای کالای متغیر، SKU گونه را وارد کنید)", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return v, nil
}

func (r *catalogRepo) UnitByName(ctx context.Context, tenantID uuid.UUID, name string) (*domain.Unit, error) {
	u := &domain.Unit{}
	err := r.db.QueryRow(ctx, `SELECT id, name, unit_group, is_active FROM units WHERE tenant_id = $1 AND name = $2`,
		tenantID, strings.TrimSpace(name)).Scan(&u.ID, &u.Name, &u.Group, &u.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return u, nil
}

func (r *catalogRepo) IDsInCategoryTree(ctx context.Context, tenantID, categoryID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx, `
		WITH RECURSIVE tree AS (
			SELECT id FROM product_categories WHERE tenant_id = $1 AND id = $2
			UNION ALL
			SELECT c.id FROM product_categories c JOIN tree t ON c.parent_id = t.id WHERE c.tenant_id = $1
		)
		SELECT p.id FROM products p JOIN tree t ON p.category_id = t.id WHERE p.tenant_id = $1`, tenantID, categoryID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *catalogRepo) ProductExists(ctx context.Context, tenantID, productID uuid.UUID) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1 AND tenant_id = $2)`, productID, tenantID).Scan(&ok)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return ok, nil
}

func (r *catalogRepo) SearchVariants(ctx context.Context, tenantID uuid.UUID, q string, limit int) ([]*domain.VariantInfo, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	q = strings.TrimSpace(q)
	rows, err := r.db.Query(ctx, `
		SELECT c.variant_id, c.product_id, c.code, c.name, c.label, c.display_name, c.base_unit, c.product_type, c.tracking_type, c.reorder_point, c.is_active
		  FROM variant_catalog c
		 WHERE c.tenant_id = $1 AND c.is_active
		   AND ($2 = '' OR c.code ILIKE $2 || '%' OR c.display_name ILIKE '%' || $2 || '%' OR c.sku ILIKE $2 || '%'
		        OR EXISTS (SELECT 1 FROM product_barcodes b WHERE b.tenant_id = $1 AND b.variant_id = c.variant_id AND b.barcode = $2))
		 ORDER BY (c.code = $2) DESC, c.code, c.label
		 LIMIT $3`, tenantID, q, limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.VariantInfo{}
	for rows.Next() {
		v := &domain.VariantInfo{}
		if err := rows.Scan(&v.VariantID, &v.ProductID, &v.Code, &v.Name, &v.Label, &v.DisplayName, &v.BaseUnit, &v.ProductType, &v.TrackingType, &v.ReorderPoint, &v.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *catalogRepo) DefaultVariantID(ctx context.Context, tenantID, productID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT id FROM product_variants WHERE product_id = $1 AND tenant_id = $2 AND is_active
	                           ORDER BY is_default DESC, sort_order LIMIT 1`, productID, tenantID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, apperror.New("VARIANT_NOT_FOUND", "کالا گونه‌ی فعالی ندارد", 404)
	}
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	return id, nil
}

// NextProductCode — بزرگ‌ترین کد عددی کالا + ۱
func (r *catalogRepo) NextProductCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var next int64
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(MAX(code::bigint), 0) + 1 FROM products WHERE tenant_id = $1 AND code ~ '^[0-9]{1,15}$'`,
		tenantID).Scan(&next); err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprint(next), nil
}
