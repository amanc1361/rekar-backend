// Package importer — ورود از اکسل انبار: کالاها (با واحد، قیمت، مالیات، ردیابی و
// گونه)، موجودی اول دوره، و اسناد رسید/حواله.
//
// همه از مسیرهای خود انبار می‌گذرند: کالا از catalog.Service.CreateProductTx و
// موجودی و اسناد از transactions.Service.PostInTx (موتور رسید و حواله، با سند
// حسابداری). اجرا در یک تراکنش؛ هر گروه (کالا یا سند) در savepoint خودش تا
// همه‌ی خطاها با شماره‌ی ردیف گزارش شوند. آزمایشی = اجرای کامل و rollback.
package importer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
	"github.com/shopspring/decimal"
)

type Service struct {
	db  *pgxpool.Pool
	cat *catalog.Service
	tx  *transactions.Service
}

func NewService(db *pgxpool.Pool, cat *catalog.Service, tx *transactions.Service) *Service {
	return &Service{db: db, cat: cat, tx: tx}
}

// ═══════════════════════════════════════════════════════════════════════
// تعریف ورودها
// ═══════════════════════════════════════════════════════════════════════

var ProductsSpec = x.Spec{Key: "products", Title: "کالاها",
	Description: "هر ردیف یک کالا؛ برای کالای چندگونه هر گونه یک ردیف با همان کد کالا و ستون «گونه». گروه و زیرگروه اختیاری‌اند؛ با گزینهٔ به‌روزرسانی، فقط گروه‌بندی کالای موجود اصلاح می‌شود.",
	Fields: []x.Field{
		{Key: "code", Title: "کد کالا", Required: true, Aliases: []string{"کد"}, Example: "1001"},
		{Key: "name", Title: "نام کالا", Aliases: []string{"نام", "شرح کالا", "عنوان"}, Example: "پیراهن مردانه", Help: "برای کالای جدید الزامی"},
		{Key: "type", Title: "نوع کالا", Aliases: []string{"نوع"}, Example: "کالا", Help: "کالا، محصول، نیمه‌ساخته، مواد اولیه، مواد کمکی، قطعات یدکی، امانی نزد دیگران، امانی دیگران، سایر (خالی = کالا)"},
		{Key: "category", Title: "گروه اصلی", Aliases: []string{"گروه کالا", "گروه", "دسته", "دسته‌بندی", "category", "group"}, Example: "پوشاک", Help: "نام گروه ریشه؛ ساخت گروه جدید با گزینهٔ ساخت خودکار"},
		{Key: "subcategory", Title: "زیرگروه", Aliases: []string{"زیر گروه", "نام زیرگروه", "subcategory", "sub_category", "subgroup"}, Example: "پیراهن", Help: "نام زیرگروه داخل گروه اصلی؛ گروه اصلی هم باید مشخص شود"},
		{Key: "base_unit", Title: "واحد اصلی", Aliases: []string{"واحد"}, Example: "عدد", Help: "نام واحد اصلی؛ اگر خالی باشد «عدد»؛ واحد ناموجود با گزینهٔ ساخت خودکار ساخته می‌شود"},
		{Key: "units", Title: "واحدهای فرعی", Aliases: []string{"واحد فرعی"}, Example: "کارتن=24، بسته=6", Help: "«واحد=ضریب» جداشده با ویرگول؛ ضریب = چند واحد اصلی"},
		{Key: "variant", Title: "گونه", Aliases: []string{"ویژگی‌ها", "مشخصه"}, Example: "رنگ: مشکی، سایز: M", Help: "فقط کالای چندگونه: «ویژگی: مقدار» جداشده با ویرگول؛ ویژگی/مقدار جدید ساخته می‌شود"},
		{Key: "sku", Title: "SKU", Aliases: []string{"کد گونه"}},
		{Key: "barcode", Title: "بارکد", Aliases: []string{"بارکدها"}, Example: "6260000000017", Help: "یک یا چند بارکد واحد اصلی، جداشده با ویرگول"},
		{Key: "price", Title: "قیمت فروش", Aliases: []string{"قیمت", "فی فروش"}, Example: "1500000", Help: "در فهرست قیمت پیش‌فرض، برای واحد اصلی"},
		{Key: "tax", Title: "مالیات", Aliases: []string{"پروفایل مالیاتی", "نرخ مالیات"}, Example: "", Help: "عنوان پروفایل مالیاتی؛ خالی = پیش‌فرض"},
		{Key: "reorder_point", Title: "نقطه سفارش", Aliases: []string{"حداقل موجودی"}},
		{Key: "tracking", Title: "ردیابی", Aliases: []string{"نوع ردیابی"}, Example: "بدون", Help: "بدون، بچ یا سریال"},
		{Key: "description", Title: "توضیح", Aliases: []string{"توضیحات"}},
		{Key: "active", Title: "فعال", Example: "بله"},
	}}

var OpeningStockSpec = x.Spec{Key: "opening_stock", Title: "موجودی اول دوره",
	Description: "هر ردیف موجودی یک کالا (یا گونه/بچ) در یک انبار؛ برای هر انبار یک رسید موجودی اول دوره ساخته و قطعی می‌شود (با سند حسابداری).",
	Fields: []x.Field{
		{Key: "warehouse", Title: "انبار", Required: true, Aliases: []string{"کد انبار", "نام انبار"}, Example: "مرکزی"},
		{Key: "product", Title: "کد کالا", Required: true, Aliases: []string{"کد"}, Example: "1001"},
		{Key: "variant", Title: "گونه", Aliases: []string{"SKU", "بارکد"}, Help: "برای کالای چندگونه: SKU، بارکد یا برچسب گونه («مشکی / M»)"},
		{Key: "unit", Title: "واحد", Help: "خالی = واحد اصلی"},
		{Key: "quantity", Title: "مقدار", Required: true, Aliases: []string{"تعداد", "موجودی"}, Example: "10"},
		{Key: "unit_cost", Title: "بهای واحد", Required: true, Aliases: []string{"فی", "بها", "نرخ"}, Example: "1000000"},
		{Key: "batch", Title: "شماره بچ", Aliases: []string{"بچ"}},
		{Key: "production_date", Title: "تاریخ تولید"},
		{Key: "expiration_date", Title: "تاریخ انقضا"},
		{Key: "serials", Title: "سریال‌ها", Aliases: []string{"سریال"}, Help: "تعداد سریال = مقدار به واحد اصلی"},
		{Key: "date", Title: "تاریخ", Help: "خالی = امروز"},
	}}

var DocumentsSpec = x.Spec{Key: "documents", Title: "اسناد رسید و حواله",
	Description: "ردیف‌های هم‌شماره یک سند می‌شوند؛ هر سند ساخته و قطعی می‌شود (موجودی و سند حسابداری). ستون‌های طرف مقابل، مرکز هزینه، پروژه و انبار مقصد طبق نوع عملیات الزامی‌اند.",
	Fields: []x.Field{
		{Key: "number", Title: "شماره سند", Required: true, Aliases: []string{"شماره"}, Example: "1"},
		{Key: "type", Title: "نوع عملیات", Required: true, Aliases: []string{"نوع سند", "نوع"}, Example: "رسید خرید", Help: "عنوان یا کد نوع عملیات انبار"},
		{Key: "date", Title: "تاریخ", Required: true, Example: "1405/01/15"},
		{Key: "warehouse", Title: "انبار", Required: true, Example: "مرکزی"},
		{Key: "destination", Title: "انبار مقصد", Help: "فقط انتقال"},
		{Key: "counterparty", Title: "طرف مقابل", Help: "کد تفصیلی یا نام طرف حساب"},
		{Key: "cost_center", Title: "مرکز هزینه", Help: "کد یا نام"},
		{Key: "project", Title: "پروژه", Help: "کد یا نام تفصیلی پروژه"},
		{Key: "product", Title: "کد کالا", Required: true, Example: "1001"},
		{Key: "variant", Title: "گونه", Aliases: []string{"SKU", "بارکد"}},
		{Key: "unit", Title: "واحد"},
		{Key: "quantity", Title: "مقدار", Required: true, Aliases: []string{"تعداد"}, Example: "2"},
		{Key: "unit_cost", Title: "بهای واحد", Aliases: []string{"فی"}, Help: "فقط رسید؛ حواله از میانگین موزون"},
		{Key: "batch", Title: "شماره بچ"},
		{Key: "expiration_date", Title: "تاریخ انقضا"},
		{Key: "serials", Title: "سریال‌ها"},
		{Key: "description", Title: "شرح", Aliases: []string{"توضیح"}},
	}}

// ═══════════════════════════════════════════════════════════════════════
// اجرای گروه‌ها: یک تراکنش، savepoint برای هر گروه
// ═══════════════════════════════════════════════════════════════════════

type group struct {
	row int // نخستین ردیف گروه (برای گزارش خطای موتور)
	run func(ctx context.Context, tx pgx.Tx) error
}

var errProductValidation = errors.New("product validation failed")

func errMsg(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Message
	}
	return "خطای داخلی: " + err.Error()
}

// execute — هر گروه در savepoint؛ خطای هر گروه ثبت و ادامه. خطا یا آزمایشی ← rollback کامل.
func (s *Service) execute(ctx context.Context, groups []group, errs *x.Errs, dryRun bool) (int, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	done := 0
	for _, g := range groups {
		sp, err := tx.Begin(ctx) // savepoint
		if err != nil {
			return 0, err
		}
		if err := g.run(ctx, sp); err != nil {
			_ = sp.Rollback(ctx)
			if !errors.Is(err, errProductValidation) {
				errs.Add(g.row, "", "%s", errMsg(err))
			}
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return 0, err
		}
		done++
	}
	if errs.Any() || dryRun {
		return done, nil // rollback با defer
	}
	return done, tx.Commit(ctx)
}

// ═══════════════════════════════════════════════════════════════════════
// داده‌ی مرجع (یک بار برای هر ورود)
// ═══════════════════════════════════════════════════════════════════════

type refs struct {
	units      map[string]uuid.UUID // نام یکسان‌شده ← شناسه
	warehouses map[string]uuid.UUID // کد یا نام
	taxes      map[string]uuid.UUID
	priceList  *uuid.UUID
	products   map[string]uuid.UUID // کد کالا ← شناسه
	variants   map[uuid.UUID][]variantRef
	tracking   map[uuid.UUID]string // کالا ← نوع ردیابی
}

type variantRef struct {
	id                  uuid.UUID
	sku, label          string
	barcodes            []string
	isDefault, isActive bool
}

func load(ctx context.Context, db *pgxpool.Pool, tenantID uuid.UUID, withVariants bool) (*refs, error) {
	r := &refs{units: map[string]uuid.UUID{}, warehouses: map[string]uuid.UUID{}, taxes: map[string]uuid.UUID{},
		products: map[string]uuid.UUID{}, variants: map[uuid.UUID][]variantRef{}, tracking: map[uuid.UUID]string{}}
	pairs := func(q string, into map[string]uuid.UUID) error {
		rows, err := db.Query(ctx, q, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			var id uuid.UUID
			if err := rows.Scan(&k, &id); err != nil {
				return err
			}
			if k = x.Normalize(k); k != "" {
				into[k] = id
			}
		}
		return rows.Err()
	}
	for _, q := range []struct {
		sql  string
		into map[string]uuid.UUID
	}{
		{`SELECT name, id FROM units WHERE tenant_id = $1`, r.units},
		{`SELECT name, id FROM warehouses WHERE tenant_id = $1 AND is_active UNION ALL SELECT code, id FROM warehouses WHERE tenant_id = $1 AND is_active`, r.warehouses},
		{`SELECT title, id FROM tax_profiles WHERE tenant_id = $1 AND is_active`, r.taxes},
		{`SELECT code, id FROM products WHERE tenant_id = $1`, r.products},
	} {
		if err := pairs(q.sql, q.into); err != nil {
			return nil, err
		}
	}
	var pl uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM price_lists WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1`, tenantID).Scan(&pl); err == nil {
		r.priceList = &pl
	}
	if !withVariants {
		return r, nil
	}
	rows, err := db.Query(ctx, `
		SELECT v.product_id, v.id, COALESCE(v.sku, ''), COALESCE(c.label, ''), v.is_default, v.is_active, p.tracking_type::text,
		       COALESCE((SELECT array_agg(b.barcode) FROM product_barcodes b WHERE b.variant_id = v.id AND b.is_active), '{}')
		  FROM product_variants v JOIN products p ON p.id = v.product_id JOIN variant_catalog c ON c.variant_id = v.id
		 WHERE v.tenant_id = $1`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid uuid.UUID
		var v variantRef
		var tracking string
		if err := rows.Scan(&pid, &v.id, &v.sku, &v.label, &v.isDefault, &v.isActive, &tracking, &v.barcodes); err != nil {
			return nil, err
		}
		v.label = x.Normalize(v.label)
		r.variants[pid] = append(r.variants[pid], v)
		r.tracking[pid] = tracking
	}
	return r, rows.Err()
}

// variant — گونه‌ی کالا: کالای تک‌گونه ← همان؛ چندگونه ← با SKU، بارکد یا برچسب
func (r *refs) variant(productCode, spec string) (uuid.UUID, string, error) {
	pid, ok := r.products[x.Normalize(productCode)]
	if !ok {
		return uuid.Nil, "", fmt.Errorf("کالای %q یافت نشد", productCode)
	}
	vs := r.variants[pid]
	spec = x.Normalize(spec)
	if spec == "" {
		if len(vs) == 1 {
			return vs[0].id, r.tracking[pid], nil
		}
		return uuid.Nil, "", fmt.Errorf("کالای %s چندگونه است؛ ستون «گونه» (SKU، بارکد یا برچسب) لازم است", productCode)
	}
	for _, v := range vs {
		if strings.EqualFold(v.sku, spec) || v.label == spec || strings.ReplaceAll(v.label, " ", "") == strings.ReplaceAll(spec, " ", "") {
			return v.id, r.tracking[pid], nil
		}
		for _, b := range v.barcodes {
			if b == spec {
				return v.id, r.tracking[pid], nil
			}
		}
	}
	return uuid.Nil, "", fmt.Errorf("گونه‌ی %q برای کالای %s یافت نشد", spec, productCode)
}

func (r *refs) unit(name string) (*uuid.UUID, error) {
	if name == "" {
		return nil, nil
	}
	id, ok := r.units[x.Normalize(name)]
	if !ok {
		return nil, fmt.Errorf("واحد %q تعریف نشده است", name)
	}
	return &id, nil
}

// ═══════════════════════════════════════════════════════════════════════
// کالاها
// ═══════════════════════════════════════════════════════════════════════

var productTypes = map[string]domain.ProductType{
	"": domain.ProductTypeGoods, "کالا": domain.ProductTypeGoods, "کالای آماده فروش": domain.ProductTypeGoods, "goods": domain.ProductTypeGoods,
	"محصول": domain.ProductTypeFinishedGoods, "کالای ساخته شده": domain.ProductTypeFinishedGoods, "finished_goods": domain.ProductTypeFinishedGoods,
	"نیمه ساخته": domain.ProductTypeSemiFinished, "semi_finished": domain.ProductTypeSemiFinished,
	"مواد اولیه": domain.ProductTypeRawMaterial, "raw_material": domain.ProductTypeRawMaterial,
	"مواد کمکی": domain.ProductTypeSupplies, "بسته بندی": domain.ProductTypeSupplies, "supplies": domain.ProductTypeSupplies,
	"قطعات یدکی": domain.ProductTypeSpareParts, "spare_parts": domain.ProductTypeSpareParts,
	"امانی نزد دیگران": domain.ProductTypeConsignedOut, "consigned_out": domain.ProductTypeConsignedOut,
	"امانی دیگران": domain.ProductTypeConsignedIn, "consigned_in": domain.ProductTypeConsignedIn,
	"سایر": "other_inventory", "other_inventory": "other_inventory",
}

var trackingTypes = map[string]domain.TrackingType{
	"": domain.TrackingNone, "بدون": domain.TrackingNone, "ندارد": domain.TrackingNone, "none": domain.TrackingNone,
	"بچ": domain.TrackingBatch, "سری ساخت": domain.TrackingBatch, "batch": domain.TrackingBatch,
	"سریال": domain.TrackingSerial, "serial": domain.TrackingSerial,
}

type ProductOptions struct {
	CreateUnits      bool
	CreateCategories bool
	UpdateCategories bool
}

// Omitted options preserve the existing importer API's automatic group creation.
func (s *Service) ImportProducts(ctx context.Context, tenantID uuid.UUID, rows []x.Row, dryRun bool, options ...ProductOptions) (*x.Result, error) {
	opt := ProductOptions{CreateCategories: true}
	if len(options) > 0 {
		opt = options[0]
	}
	r, err := load(ctx, s.db, tenantID, false)
	if err != nil {
		return nil, err
	}
	res := &x.Result{DryRun: dryRun, TotalRows: len(rows), Info: map[string]any{}}
	var errs x.Errs
	byCode := map[string][]x.Row{}
	var order []string
	for _, row := range rows {
		c := x.Normalize(row.Str("code"))
		if c == "" {
			errs.Add(row.No, "code", "کد کالا الزامی است")
			continue
		}
		if _, ok := byCode[c]; !ok {
			order = append(order, c)
		}
		byCode[c] = append(byCode[c], row)
	}
	existing, created, updated := 0, 0, 0
	categoryPaths := []string{}
	unitNames := []string{}
	var groups []group
	for _, code := range order {
		rs := byCode[code]
		productID, exists := r.products[code]
		if exists && !opt.UpdateCategories {
			existing++
			continue
		}
		category, subcategory, valid := productCategoryNames(rs, &errs)
		if !valid {
			continue
		}
		if exists {
			if category == "" {
				existing++
				continue
			}
			groups = append(groups, group{row: rs[0].No, run: func(ctx context.Context, tx pgx.Tx) error {
				id, paths, err := resolveProductCategory(ctx, tx, tenantID, category, subcategory, opt.CreateCategories)
				if err != nil {
					return err
				}
				tag, err := tx.Exec(ctx, `UPDATE products SET category_id=$1, updated_at=NOW() WHERE tenant_id=$2 AND id=$3 AND category_id IS DISTINCT FROM $1`, id, tenantID, productID)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 0 {
					existing++
				} else {
					updated++
				}
				categoryPaths = append(categoryPaths, paths...)
				return nil
			}})
			continue
		}
		groups = append(groups, group{row: rs[0].No, run: func(ctx context.Context, tx pgx.Tx) error {
			scoped, units, err := resolveProductUnits(ctx, tx, tenantID, rs[0], r, opt.CreateUnits)
			if err != nil {
				return err
			}
			in, attrs, ok := s.productInput(scoped, code, rs, &errs)
			if !ok {
				return errProductValidation
			}

			var paths []string
			if category != "" {
				id, made, err := resolveProductCategory(ctx, tx, tenantID, category, subcategory, opt.CreateCategories)
				if err != nil {
					return err
				}
				in.CategoryID, paths = &id, made
			}
			if err := resolveAttributes(ctx, tx, tenantID, in, attrs); err != nil {
				return err
			}
			if _, err := s.cat.CreateProductTx(ctx, tx, tenantID, in); err != nil {
				return err
			}
			created++
			categoryPaths = append(categoryPaths, paths...)
			unitNames = append(unitNames, units...)
			return nil
		}})
	}
	if _, err := s.execute(ctx, groups, &errs, dryRun); err != nil {
		return nil, err
	}
	res.Errors, res.Created, res.Updated, res.Skipped = errs.List, created, updated, existing
	if res.Errors == nil {
		res.Errors = []x.RowError{}
	}
	res.Info["existing_skipped"] = existing
	res.Info["categories_created"] = categoryPaths
	res.Info["units_created"] = unitNames
	if errs.Any() || dryRun {
		res.Created, res.Updated = 0, 0
		res.Info["valid_products"], res.Info["valid_updates"] = created, updated
	}

	return res, nil
}

// attrSpec — «ویژگی: مقدار» های هر گونه (با نام؛ شناسه‌ها در تراکنش حل می‌شوند)
type attrSpec [][2]string

func (s *Service) productInput(r *refs, code string, rs []x.Row, errs *x.Errs) (*domain.SaveProductInput, []attrSpec, bool) {
	h := rs[0]
	ok := true
	fail := func(row int, field, format string, a ...any) { errs.Add(row, field, format, a...); ok = false }
	in := &domain.SaveProductInput{Code: code, Name: h.Str("name"), Description: h.Str("description"), StructureType: domain.StructureSimple}
	if in.Name == "" {
		fail(h.No, "name", "نام کالا الزامی است")
	}
	pt, found := productTypes[x.Normalize(h.Str("type"))]
	if !found {
		fail(h.No, "type", "نوع کالای ناشناخته: %q", h.Str("type"))
	}
	in.ProductType = pt
	tt, found := trackingTypes[x.Normalize(h.Str("tracking"))]
	if !found {
		fail(h.No, "tracking", "ردیابی باید بدون، بچ یا سریال باشد: %q", h.Str("tracking"))
	}
	in.TrackingType = tt
	baseName := x.Normalize(h.Str("base_unit"))
	if baseName == "" {
		baseName = "عدد"
	}
	base, err := r.unit(baseName)
	if err != nil || base == nil {
		fail(h.No, "base_unit", "واحد اصلی %q تعریف نشده است", h.Str("base_unit"))
	} else {
		in.BaseUnitID = *base
	}
	for _, u := range h.List("units") {
		parts := strings.SplitN(u, "=", 2)
		if len(parts) != 2 {
			fail(h.No, "units", "واحد فرعی باید «واحد=ضریب» باشد: %q", u)
			continue
		}
		uid, err := r.unit(strings.TrimSpace(parts[0]))
		f, ferr := decimal.NewFromString(strings.TrimSpace(x.Normalize(parts[1])))
		if err != nil || uid == nil || ferr != nil || !f.GreaterThan(decimal.NewFromInt(1)) {
			fail(h.No, "units", "واحد فرعی نامعتبر (واحد ناموجود یا ضریب کمتر از ۲): %q", u)
			continue
		}
		in.Units = append(in.Units, domain.ProductUnitInput{UnitID: *uid, ConversionFactor: f, IsActive: true})
	}
	if t := x.Normalize(h.Str("tax")); t != "" {
		id, found := r.taxes[t]
		if !found {
			fail(h.No, "tax", "پروفایل مالیاتی %q تعریف نشده است", h.Str("tax"))
		} else {
			in.TaxProfileID = &id
		}
	}
	if rp, has, err := h.Decimal("reorder_point"); err != nil || rp.IsNegative() {
		fail(h.No, "reorder_point", "نقطه سفارش نامعتبر")
	} else if has {
		in.ReorderPoint = rp
	}
	active, err := h.Bool("active", true)
	if err != nil {
		fail(h.No, "active", "%s", err.Error())
	}
	in.IsActive = active
	// قیمت و بارکد هر ردیف (کالای ساده: خود کالا؛ چندگونه: هر گونه)
	priceAndBarcodes := func(row x.Row) ([]domain.PriceInput, []domain.BarcodeInput) {
		var prices []domain.PriceInput
		if p, has, err := row.Decimal("price"); err != nil || p.IsNegative() {
			fail(row.No, "price", "قیمت نامعتبر")
		} else if has {
			if r.priceList == nil {
				fail(row.No, "price", "فهرست قیمت پیش‌فرض تعریف نشده است")
			} else {
				prices = append(prices, domain.PriceInput{PriceListID: *r.priceList, Price: p, IsActive: true})
			}
		}
		var bcs []domain.BarcodeInput
		for i, b := range row.List("barcode") {
			bcs = append(bcs, domain.BarcodeInput{Barcode: b, IsPrimary: i == 0})
		}
		return prices, bcs
	}
	var attrs []attrSpec
	if !h.Has("variant") {
		if len(rs) > 1 {
			fail(rs[1].No, "code", "کد %s تکراری است؛ برای کالای چندگونه ستون «گونه» را پر کنید", code)
		}
		in.Prices, in.Barcodes = priceAndBarcodes(h)
		if sku := h.Str("sku"); sku != "" {
			in.SKU = &sku
		}
		return in, nil, ok
	}
	in.StructureType = domain.StructureVariable
	seen := map[string]int{}
	for _, row := range rs {
		var spec attrSpec
		for _, part := range row.List("variant") {
			kv := strings.SplitN(strings.ReplaceAll(part, "：", ":"), ":", 2)
			if len(kv) != 2 || strings.TrimSpace(kv[0]) == "" || strings.TrimSpace(kv[1]) == "" {
				fail(row.No, "variant", "گونه باید «ویژگی: مقدار» باشد: %q", part)
				continue
			}
			spec = append(spec, [2]string{x.Normalize(kv[0]), x.Normalize(kv[1])})
		}
		if len(spec) == 0 {
			fail(row.No, "variant", "در کالای چندگونه همه‌ی ردیف‌ها ستون «گونه» لازم دارند")
			continue
		}
		key := fmt.Sprint(spec)
		if prev, dup := seen[key]; dup {
			fail(row.No, "variant", "گونه‌ی تکراری (ردیف %d)", prev)
			continue
		}
		seen[key] = row.No
		prices, bcs := priceAndBarcodes(row)
		v := domain.VariantInput{IsActive: true, Prices: prices, Barcodes: bcs}
		if sku := row.Str("sku"); sku != "" {
			v.SKU = &sku
		}
		in.Variants = append(in.Variants, v)
		attrs = append(attrs, spec)
	}
	return in, attrs, ok
}

// Resolve units in the current savepoint. Never share newly created IDs with
// another product: a later validation error may roll this savepoint back.
func resolveProductUnits(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, row x.Row, references *refs, create bool) (*refs, []string, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, tenantID.String()+":import-categories"); err != nil {
		return nil, nil, err
	}
	scoped := *references
	scoped.units = map[string]uuid.UUID{}
	records, err := tx.Query(ctx, `SELECT id, name, is_active FROM units WHERE tenant_id=$1`, tenantID)
	if err != nil {
		return nil, nil, err
	}
	inactive, ambiguous := map[string]bool{}, map[string]bool{}
	for records.Next() {
		var id uuid.UUID
		var name string
		var active bool
		if err := records.Scan(&id, &name, &active); err != nil {
			records.Close()
			return nil, nil, err
		}
		name = x.Normalize(name)
		if _, exists := scoped.units[name]; exists {
			ambiguous[name] = true
		}
		scoped.units[name] = id
		inactive[name] = !active
	}
	err = records.Err()
	records.Close()
	if err != nil {
		return nil, nil, err
	}
	baseName := x.Normalize(row.Str("base_unit"))
	if baseName == "" {
		baseName = "عدد"
	}
	names := []string{baseName}
	for _, value := range row.List("units") {
		parts := strings.SplitN(value, "=", 2)
		if len(parts) == 2 && x.Normalize(parts[0]) != "" {
			names = append(names, x.Normalize(parts[0]))
		}
	}
	created := []string{}
	for _, name := range names {
		label := "واحد فرعی"
		if name == baseName {
			label = "واحد اصلی"
		}
		if ambiguous[name] {
			return nil, nil, fmt.Errorf("واحد «%s» مبهم است؛ چند واحد هم‌نام وجود دارد", name)
		}
		if inactive[name] {
			return nil, nil, fmt.Errorf("واحد «%s» غیرفعال است", name)
		}
		if _, found := scoped.units[name]; found {
			continue
		}
		if !create {
			return nil, nil, fmt.Errorf("%s «%s» تعریف نشده است؛ گزینهٔ «ساخت خودکار واحدهای ناموجود» را در تنظیمات ورود کالاها فعال کنید", label, name)
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO units (tenant_id, name, unit_group) VALUES ($1,$2,'other') ON CONFLICT (tenant_id, name) DO UPDATE SET name=units.name RETURNING id`, tenantID, name).Scan(&id); err != nil {
			return nil, nil, err
		}
		scoped.units[name] = id
		created = append(created, name)
	}
	return &scoped, created, nil
}

// productCategoryNames keeps every variant of one product in the same classification.
// Empty continuation rows inherit the first row's category.
func productCategoryNames(rows []x.Row, errs *x.Errs) (string, string, bool) {
	category, subcategory := x.Normalize(rows[0].Str("category")), x.Normalize(rows[0].Str("subcategory"))
	valid := true
	if category == "" && subcategory != "" {
		errs.Add(rows[0].No, "subcategory", "برای زیرگروه باید گروه اصلی هم مشخص شود")
		valid = false
	}
	for _, row := range rows[1:] {
		c, sub := x.Normalize(row.Str("category")), x.Normalize(row.Str("subcategory"))
		if c == "" && sub == "" {
			continue
		}
		if c != category || sub != subcategory {
			errs.Add(row.No, "subcategory", "گروه و زیرگروه گونه‌های یک کالا باید یکسان باشد")
			valid = false
		}
	}
	return category, subcategory, valid
}

// Resolve within the savepoint, without caching IDs that a failed row could roll back.
func resolveProductCategory(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, category, subcategory string, create bool) (uuid.UUID, []string, error) {
	// Root names have a nullable parent in the legacy unique constraint. Serialize
	// importers for this tenant so concurrent uploads cannot create duplicate roots.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, tenantID.String()+":import-categories"); err != nil {
		return uuid.Nil, nil, err
	}
	var paths []string
	root, path, made, err := resolveCategory(ctx, tx, tenantID, nil, category, create)
	if err != nil {
		return uuid.Nil, nil, err
	}
	if made {
		paths = append(paths, path)
	}
	if subcategory == "" {
		return root, paths, nil
	}
	sub, path, made, err := resolveCategory(ctx, tx, tenantID, &root, subcategory, create)
	if made {
		paths = append(paths, path)
	}
	return sub, paths, err
}

func resolveCategory(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, parent *uuid.UUID, name string, create bool) (uuid.UUID, string, bool, error) {
	path, level := name, 0
	if parent != nil {
		var parentPath string
		if err := tx.QueryRow(ctx, `SELECT path, level + 1 FROM product_categories WHERE tenant_id=$1 AND id=$2`, tenantID, parent).Scan(&parentPath, &level); err != nil {
			return uuid.Nil, "", false, err
		}
		path = parentPath + "/" + name
	}
	rows, err := tx.Query(ctx, `SELECT id, name, is_active FROM product_categories WHERE tenant_id=$1 AND parent_id IS NOT DISTINCT FROM $2::uuid`, tenantID, parent)
	if err != nil {
		return uuid.Nil, "", false, err
	}
	var found uuid.UUID
	active, count := false, 0
	for rows.Next() {
		var id uuid.UUID
		var candidate string
		var enabled bool
		if err := rows.Scan(&id, &candidate, &enabled); err != nil {
			rows.Close()
			return uuid.Nil, "", false, err
		}
		if x.Normalize(candidate) == name {
			found, active = id, enabled
			count++
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return uuid.Nil, "", false, err
	}
	if count > 1 {
		return uuid.Nil, "", false, fmt.Errorf("گروه «%s» مبهم است؛ چند گروه هم‌نام وجود دارد", path)
	}
	if count == 1 {
		if !active {
			return uuid.Nil, "", false, fmt.Errorf("گروه «%s» غیرفعال است", path)
		}
		return found, path, false, nil
	}
	if !create {
		return uuid.Nil, "", false, fmt.Errorf("گروه «%s» یافت نشد؛ ساخت خودکار گروه‌ها را فعال کنید", path)
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO product_categories (tenant_id, parent_id, name, path, level) VALUES ($1,$2,$3,$4,$5) RETURNING id`, tenantID, parent, name, path, level).Scan(&id)
	return id, path, err == nil, err
}

// resolveAttributes — ویژگی و مقدار با نام؛ نبود ← ساخت (ON CONFLICT)
func resolveAttributes(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *domain.SaveProductInput, attrs []attrSpec) error {
	if len(attrs) == 0 {
		return nil
	}
	attrID := map[string]uuid.UUID{}
	for i, spec := range attrs {
		for _, kv := range spec {
			aid, ok := attrID[kv[0]]
			if !ok {
				if err := tx.QueryRow(ctx, `INSERT INTO product_attributes (tenant_id, code, name) VALUES ($1, $2, $2)
				                           ON CONFLICT (tenant_id, code) DO UPDATE SET name = product_attributes.name RETURNING id`, tenantID, kv[0]).Scan(&aid); err != nil {
					return err
				}
				attrID[kv[0]] = aid
				in.AttributeIDs = append(in.AttributeIDs, aid)
			}
			var vid uuid.UUID
			if err := tx.QueryRow(ctx, `INSERT INTO product_attribute_values (attribute_id, code, value) VALUES ($1, $2, $2)
			                           ON CONFLICT (attribute_id, code) DO UPDATE SET value = product_attribute_values.value RETURNING id`, aid, kv[1]).Scan(&vid); err != nil {
				return err
			}
			in.Variants[i].Values = append(in.Variants[i].Values, domain.VariantValue{AttributeID: aid, ValueID: vid})
		}
	}
	return nil
}

// ═══════════════════════════════════════════════════════════════════════
// موجودی اول دوره و اسناد — از موتور رسید و حواله
// ═══════════════════════════════════════════════════════════════════════

func (s *Service) line(r *refs, row x.Row, needCost bool, errs *x.Errs) (domain.TransactionLineInput, bool) {
	l := domain.TransactionLineInput{Description: row.Str("description")}
	ok := true
	fail := func(field, format string, a ...any) { errs.Add(row.No, field, format, a...); ok = false }
	vid, tracking, err := r.variant(row.Str("product"), row.Str("variant"))
	if err != nil {
		fail("product", "%s", err.Error())
		return l, false
	}
	l.VariantID = vid
	if l.UnitID, err = r.unit(row.Str("unit")); err != nil {
		fail("unit", "%s", err.Error())
	}
	q, has, err := row.Decimal("quantity")
	if err != nil || !has || !q.IsPositive() {
		fail("quantity", "مقدار باید عدد مثبت باشد")
	}
	l.Quantity = q
	c, hasCost, err := row.Decimal("unit_cost")
	if err != nil || c.IsNegative() || needCost && !hasCost {
		fail("unit_cost", "بهای واحد %s", map[bool]string{true: "الزامی و نامنفی است", false: "نامعتبر است"}[needCost])
	}
	l.UnitCost = c
	l.BatchNumber = row.Str("batch")
	if l.ProductionDate, err = row.Date("production_date"); err != nil {
		fail("production_date", "%s", err.Error())
	}
	if l.ExpirationDate, err = row.Date("expiration_date"); err != nil {
		fail("expiration_date", "%s", err.Error())
	}
	l.Serials = row.List("serials")
	switch tracking {
	case "batch":
		if l.BatchNumber == "" {
			fail("batch", "کالای بچ‌دار شماره بچ لازم دارد")
		}
	case "serial":
		if len(l.Serials) == 0 {
			fail("serials", "کالای سریال‌دار سریال‌ها را لازم دارد")
		}
	default:
		if l.BatchNumber != "" || len(l.Serials) > 0 {
			fail("batch", "این کالا ردیابی بچ/سریال ندارد")
		}
	}
	return l, ok
}

func (s *Service) ImportOpeningStock(ctx context.Context, tenantID, userID uuid.UUID, rows []x.Row, dryRun bool) (*x.Result, error) {
	r, err := load(ctx, s.db, tenantID, true)
	if err != nil {
		return nil, err
	}
	typeID, err := s.tx.TypeID(ctx, "INV_R_OPENING")
	if err != nil {
		return nil, err
	}
	res := &x.Result{DryRun: dryRun, TotalRows: len(rows), Info: map[string]any{}}
	var errs x.Errs
	type doc struct {
		row   int
		wh    uuid.UUID
		date  time.Time
		lines []domain.TransactionLineInput
	}
	docs := map[string]*doc{}
	var order []string
	today := time.Now().UTC().Truncate(24 * time.Hour)
	for _, row := range rows {
		wh, ok := r.warehouses[x.Normalize(row.Str("warehouse"))]
		if !ok {
			errs.Add(row.No, "warehouse", "انبار %q یافت نشد", row.Str("warehouse"))
			continue
		}
		d, err := row.Date("date")
		if err != nil {
			errs.Add(row.No, "date", "%s", err.Error())
			continue
		}
		date := today
		if d != nil {
			date = *d
		}
		key := wh.String() + date.Format("2006-01-02")
		l, ok := s.line(r, row, true, &errs)
		if !ok {
			continue
		}
		if docs[key] == nil {
			docs[key] = &doc{row: row.No, wh: wh, date: date}
			order = append(order, key)
		}
		docs[key].lines = append(docs[key].lines, l)
	}
	var groups []group
	for _, k := range order {
		d := docs[k]
		groups = append(groups, group{row: d.row, run: func(ctx context.Context, tx pgx.Tx) error {
			_, _, err := s.tx.PostInTx(ctx, tx, tenantID, userID, &domain.SaveTransactionInput{TypeID: typeID, WarehouseID: d.wh, DocumentDate: d.date,
				Description: "موجودی اول دوره (ورود از اکسل)", Lines: d.lines}, nil, false)
			return err
		}})
	}
	n, err := s.execute(ctx, groups, &errs, dryRun)
	if err != nil {
		return nil, err
	}
	res.Errors = errs.List
	res.Info["documents"] = len(groups)
	if !errs.Any() && !dryRun {
		res.Created = n
	}
	return res, nil
}

func (s *Service) ImportDocuments(ctx context.Context, tenantID, userID uuid.UUID, rows []x.Row, dryRun bool) (*x.Result, error) {
	r, err := load(ctx, s.db, tenantID, true)
	if err != nil {
		return nil, err
	}
	types, err := s.tx.ListTypes(ctx, nil, false)
	if err != nil {
		return nil, err
	}
	typeBy := map[string]*domain.TransactionType{}
	for _, t := range types {
		if t.IsActive && !t.IsSystem {
			typeBy[x.Normalize(t.Title)], typeBy[x.Normalize(t.Code)] = t, t
		}
	}
	// طرف مقابل، مرکز هزینه و پروژه: تفصیلی حسابداری (Inventory → Accounting)
	details := map[string]map[string]uuid.UUID{"counterparty": {}, "cost_center": {}, "project": {}}
	drows, err := s.db.Query(ctx, `
		SELECT CASE WHEN type_id BETWEEN 11 AND 16 THEN 'counterparty' WHEN type_id BETWEEN 31 AND 33 THEN 'cost_center' ELSE 'project' END, code, name, id
		  FROM tafsili_accounts WHERE tenant_id = $1 AND is_active AND (type_id BETWEEN 11 AND 16 OR type_id BETWEEN 31 AND 33 OR type_id = 51)`, tenantID)
	if err != nil {
		return nil, err
	}
	for drows.Next() {
		var kind, code, name string
		var id uuid.UUID
		if err := drows.Scan(&kind, &code, &name, &id); err != nil {
			drows.Close()
			return nil, err
		}
		details[kind][code], details[kind][x.Normalize(name)] = id, id
	}
	drows.Close()
	// مرکز هزینه: با نام یا کد تفصیلی‌اش
	ccRows, err := s.db.Query(ctx, `SELECT c.id, COALESCE(t.code, ''), c.name FROM cost_centers c
	                                LEFT JOIN tafsili_accounts t ON t.id = c.accounting_detail_id WHERE c.tenant_id = $1 AND c.is_active`, tenantID)
	if err != nil {
		return nil, err
	}
	costCenters := map[string]uuid.UUID{}
	for ccRows.Next() {
		var id uuid.UUID
		var code, name string
		if err := ccRows.Scan(&id, &code, &name); err != nil {
			ccRows.Close()
			return nil, err
		}
		if code != "" {
			costCenters[code] = id
		}
		costCenters[x.Normalize(name)] = id
	}
	ccRows.Close()
	res := &x.Result{DryRun: dryRun, TotalRows: len(rows), Info: map[string]any{}}
	var errs x.Errs
	type doc struct {
		row     int
		in      *domain.SaveTransactionInput
		typ     *domain.TransactionType
		invalid bool // ردیفی نامعتبر داشت؛ خطایش ثبت شده و سند به موتور نمی‌رود
	}
	docs := map[string]*doc{}
	var order []string
	for _, row := range rows {
		num := row.Str("number")
		d := docs[num]
		if d == nil {
			t := typeBy[x.Normalize(row.Str("type"))]
			if t == nil {
				errs.Add(row.No, "type", "نوع عملیات انبار %q یافت نشد یا غیرفعال است", row.Str("type"))
				continue
			}
			date, err := row.Date("date")
			if err != nil || date == nil {
				errs.Add(row.No, "date", "تاریخ نامعتبر یا خالی")
				continue
			}
			wh, ok := r.warehouses[x.Normalize(row.Str("warehouse"))]
			if !ok {
				errs.Add(row.No, "warehouse", "انبار %q یافت نشد", row.Str("warehouse"))
				continue
			}
			in := &domain.SaveTransactionInput{TypeID: t.ID, WarehouseID: wh, DocumentDate: *date, Description: "ورود از اکسل — سند " + num}
			ok = true
			lookup := func(field string, m map[string]uuid.UUID, required bool, label string) *uuid.UUID {
				v := x.Normalize(row.Str(field))
				if v == "" {
					if required {
						errs.Add(row.No, field, "برای «%s» %s الزامی است", t.Title, label)
						ok = false
					}
					return nil
				}
				id, found := m[v]
				if !found {
					errs.Add(row.No, field, "%s %q یافت نشد", label, row.Str(field))
					ok = false
					return nil
				}
				return &id
			}
			in.CounterpartyDetailID = lookup("counterparty", details["counterparty"], t.RequiresCounterparty, "طرف مقابل")
			in.CostCenterID = lookup("cost_center", costCenters, t.RequiresCostCenter, "مرکز هزینه")
			in.ProjectDetailID = lookup("project", details["project"], t.RequiresProject, "پروژه")
			in.DestinationWarehouseID = lookup("destination", r.warehouses, t.RequiresDestinationWarehouse, "انبار مقصد")
			if !ok {
				continue
			}
			d = &doc{row: row.No, in: in, typ: t}
			docs[num] = d
			order = append(order, num)
		}
		l, ok := s.line(r, row, d.typ.Direction == domain.DirectionReceipt, &errs)
		if ok {
			d.in.Lines = append(d.in.Lines, l)
		} else {
			d.invalid = true
		}
	}
	var groups []group
	for _, num := range order {
		d := docs[num]
		if d.invalid {
			continue
		}
		groups = append(groups, group{row: d.row, run: func(ctx context.Context, tx pgx.Tx) error {
			_, _, err := s.tx.PostInTx(ctx, tx, tenantID, userID, d.in, nil, false)
			return err
		}})
	}
	n, err := s.execute(ctx, groups, &errs, dryRun)
	if err != nil {
		return nil, err
	}
	res.Errors = errs.List
	res.Info["documents"] = len(groups)
	if !errs.Any() && !dryRun {
		res.Created = n
	}
	return res, nil
}
