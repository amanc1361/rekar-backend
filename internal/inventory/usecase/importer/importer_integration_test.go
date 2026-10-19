package importer_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/inventory/usecase/importer"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
)

type env struct {
	t    *testing.T
	ctx  context.Context
	db   *pgxpool.Pool
	tn   uuid.UUID
	user uuid.UUID
	svc  *importer.Service
}

func setup(t *testing.T) *env {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(db.Close)
	e := &env{t: t, ctx: ctx, db: db}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('ورود انبار', $1, $2) RETURNING id`, "ii"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	y := time.Now().Year()
	_, err = db.Exec(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, 'جاری', make_date($2, 1, 1), make_date($2 + 1, 12, 31))`, e.tn, y-1)
	must(err)
	_, err = db.Exec(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, 'W1', 'مرکزی', TRUE)`, e.tn)
	must(err)
	_, err = db.Exec(ctx, `INSERT INTO price_lists (tenant_id, code, title, is_default) SELECT $1, 'P1', 'پایه', TRUE
	                       WHERE NOT EXISTS (SELECT 1 FROM price_lists WHERE tenant_id = $1 AND is_default)`, e.tn)
	must(err)
	e.svc = importer.NewService(db, catalog.NewService(repository.NewCatalogRepo(db)),
		transactions.NewService(db, posting.NewEngine(accrepo.NewPostingRepo(db))))
	return e
}

func rows(t *testing.T, spec x.Spec, headers []string, data ...[]string) []x.Row {
	m := x.AutoMap(spec, headers)
	if err := x.CheckMapping(spec, m, headers); err != nil {
		t.Fatalf("نگاشت: %v", err)
	}
	return x.Rows(&x.Sheet{Headers: headers, Rows: data}, m)
}

func (e *env) n(q string, a ...any) (v int) { _ = e.db.QueryRow(e.ctx, q, a...).Scan(&v); return }

func hasErr(res *x.Result, row int, part string) bool {
	for _, er := range res.Errors {
		if er.Row == row && strings.Contains(er.Message, part) {
			return true
		}
	}
	return false
}

func TestInventoryImport(t *testing.T) {
	e := setup(t)
	ph := []string{"کد کالا", "نام کالا", "واحد اصلی", "واحدهای فرعی", "گونه", "بارکد", "قیمت فروش", "ردیابی"}
	// ── کالا: خطاها ← هیچ کالایی ──
	bad, err := e.svc.ImportProducts(e.ctx, e.tn, rows(t, importer.ProductsSpec, ph,
		[]string{"A1", "آب معدنی", "عدد", "کارتن=24", "", "6260000000017", "120000", ""},
		[]string{"B1", "بی‌واحد", "واحد ناموجود", "", "", "", "", ""},
		[]string{"C1", "بد", "عدد", "کارتن=یک", "", "", "", "بچ‌ها"},
	), false)
	if err != nil {
		t.Fatal(err)
	}
	if !hasErr(bad, 3, "واحد اصلی") || !hasErr(bad, 4, "واحد فرعی") || !hasErr(bad, 4, "ردیابی") || e.n(`SELECT count(*) FROM products WHERE tenant_id = $1`, e.tn) != 0 {
		t.Fatalf("خطاهای کالا با ردیف و بدون ساخت: %+v", bad.Errors)
	}
	// ── کالا: ساده (واحد فرعی، بارکد، قیمت)، چندگونه (ویژگی تازه)، بچ‌دار، سریال‌دار ──
	good := rows(t, importer.ProductsSpec, ph,
		[]string{"A1", "آب معدنی", "عدد", "کارتن=24", "", "6260000000017", "۱۲۰٬۰۰۰", ""},
		[]string{"T1", "تیشرت", "عدد", "", "رنگ: مشکی، سایز: M", "6260000000024", "500000", ""},
		[]string{"T1", "تیشرت", "عدد", "", "رنگ: سفید، سایز: M", "", "520000", ""},
		[]string{"M1", "دارو", "عدد", "", "", "", "", "بچ"},
		[]string{"S1", "گوشی", "عدد", "", "", "", "", "سریال"},
	)
	dry, _ := e.svc.ImportProducts(e.ctx, e.tn, good, true)
	if len(dry.Errors) != 0 || e.n(`SELECT count(*) FROM products WHERE tenant_id = $1`, e.tn) != 0 {
		t.Fatalf("آزمایشی: %+v", dry.Errors)
	}
	res, err := e.svc.ImportProducts(e.ctx, e.tn, good, false)
	if err != nil || len(res.Errors) != 0 || res.Created != 4 {
		t.Fatalf("کالاها: %v %+v", err, res)
	}
	if e.n(`SELECT count(*) FROM product_variants v JOIN products p ON p.id = v.product_id WHERE p.tenant_id = $1 AND p.code = 'T1'`, e.tn) != 2 ||
		e.n(`SELECT count(*) FROM product_units pu JOIN products p ON p.id = pu.product_id WHERE p.code = 'A1' AND p.tenant_id = $1`, e.tn) != 2 ||
		e.n(`SELECT count(*) FROM product_barcodes b WHERE b.tenant_id = $1 AND b.barcode = '6260000000017'`, e.tn) != 1 ||
		e.n(`SELECT count(*) FROM product_variant_prices x JOIN product_variants v ON v.id = x.variant_id WHERE v.tenant_id = $1 AND x.price = 120000`, e.tn) != 1 {
		t.Error("گونه‌ها، واحد فرعی، بارکد و قیمت (ارقام فارسی و جداکننده)")
	}
	again, _ := e.svc.ImportProducts(e.ctx, e.tn, good, false)
	if again.Created != 0 || again.Skipped != 4 {
		t.Errorf("کالای موجود دست نمی‌خورد: %+v", again)
	}

	// ── موجودی اول دوره: یک ردیف خطا ← هیچ رسیدی ──
	oh := []string{"انبار", "کد کالا", "گونه", "واحد", "مقدار", "بهای واحد", "شماره بچ", "سریال‌ها"}
	obad, _ := e.svc.ImportOpeningStock(e.ctx, e.tn, e.user, rows(t, importer.OpeningStockSpec, oh,
		[]string{"مرکزی", "A1", "", "کارتن", "2", "2000000", "", ""},
		[]string{"مرکزی", "T1", "", "", "5", "300000", "", ""},    // چندگونه بدون گونه
		[]string{"مرکزی", "M1", "", "", "5", "1000", "", ""},      // بچ‌دار بدون بچ
		[]string{"مرکزی", "S1", "", "", "2", "9000000", "", "X1"}, // ۲ عدد با یک سریال (موتور)
	), false)
	if !hasErr(obad, 3, "چندگونه") || !hasErr(obad, 4, "شماره بچ") || e.n(`SELECT count(*) FROM inventory_transactions WHERE tenant_id = $1`, e.tn) != 0 {
		t.Fatalf("خطاهای موجودی اول دوره: %+v", obad.Errors)
	}
	ores, err := e.svc.ImportOpeningStock(e.ctx, e.tn, e.user, rows(t, importer.OpeningStockSpec, oh,
		[]string{"مرکزی", "A1", "", "کارتن", "2", "2400000", "", ""},
		[]string{"W1", "T1", "مشکی / M", "", "5", "300000", "", ""},
		[]string{"مرکزی", "T1", "6260000000024", "", "1", "300000", "", ""}, // همان گونه با بارکد
		[]string{"مرکزی", "M1", "", "", "10", "1000", "L-01", ""},
		[]string{"مرکزی", "S1", "", "", "2", "9000000", "", "SN-1، SN-2"},
	), false)
	if err != nil || len(ores.Errors) != 0 || ores.Created != 1 {
		t.Fatalf("موجودی اول دوره: %v %+v", err, ores)
	}
	stock := func(code, label string) (q int) {
		_ = e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(i.quantity), 0)::int FROM stock_items i JOIN variant_catalog c ON c.variant_id = i.variant_id
		                          WHERE c.tenant_id = $1 AND c.code = $2 AND ($3 = '' OR c.label = $3)`, e.tn, code, label).Scan(&q)
		return
	}
	if stock("A1", "") != 48 || stock("T1", "مشکی / M") != 6 || stock("M1", "") != 10 || stock("S1", "") != 2 ||
		e.n(`SELECT count(*) FROM journal_entries WHERE tenant_id = $1 AND source_module = 'INVENTORY'`, e.tn) != 1 {
		t.Errorf("موجودی: A1=%d (۴۸) T1=%d (۶) M1=%d S1=%d؛ و یک سند حسابداری", stock("A1", ""), stock("T1", "مشکی / M"), stock("M1", ""), stock("S1", ""))
	}

	// ── اسناد: طرف مقابل (تفصیلی)، مرکز هزینه، کمبود موجودی (موتور) ← هیچ سندی ──
	var detail, cc uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, '1100777', 'تأمین‌کننده‌ی نمونه') RETURNING id`, e.tn).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	var ccName string
	_ = e.db.QueryRow(e.ctx, `SELECT id, name FROM cost_centers WHERE tenant_id = $1 AND is_active LIMIT 1`, e.tn).Scan(&cc, &ccName)
	dh := []string{"شماره سند", "نوع عملیات", "تاریخ", "انبار", "طرف مقابل", "مرکز هزینه", "کد کالا", "گونه", "مقدار", "بهای واحد"}
	today := time.Now().Format("2006-01-02")
	dbad, _ := e.svc.ImportDocuments(e.ctx, e.tn, e.user, rows(t, importer.DocumentsSpec, dh,
		[]string{"1", "INV_R_CONSIGNMENT_IN", today, "مرکزی", "", "", "A1", "", "10", "100000"}, // طرف مقابل الزامی
		[]string{"2", "INV_I_CONSUMPTION", today, "مرکزی", "", ccName, "M1", "", "500", ""},     // کمبود (موتور)
		[]string{"3", "INV_I_CONSUMPTION", today, "مرکزی", "", ccName, "A1", "", "1", ""},       // معتبر
	), false)
	if !hasErr(dbad, 2, "طرف مقابل") || !hasErr(dbad, 3, "") || e.n(`SELECT count(*) FROM inventory_transactions WHERE tenant_id = $1`, e.tn) != 1 {
		t.Fatalf("خطاها (اعتبارسنجی و موتور) ← هیچ سند تازه‌ای: %+v", dbad.Errors)
	}
	dres, err := e.svc.ImportDocuments(e.ctx, e.tn, e.user, rows(t, importer.DocumentsSpec, dh,
		[]string{"1", "INV_R_CONSIGNMENT_IN", today, "مرکزی", "1100777", "", "A1", "", "10", "100000"},
		[]string{"1", "INV_R_CONSIGNMENT_IN", today, "مرکزی", "", "", "T1", "سفید / M", "3", "310000"},
		[]string{"2", "INV_I_CONSUMPTION", today, "مرکزی", "", ccName, "A1", "", "5", ""},
	), false)
	if err != nil || len(dres.Errors) != 0 || dres.Created != 2 {
		t.Fatalf("اسناد: %v %+v", err, dres)
	}
	if stock("A1", "") != 53 || stock("T1", "سفید / M") != 3 ||
		e.n(`SELECT count(*) FROM inventory_transactions WHERE tenant_id = $1 AND counterparty_detail_id = $2`, e.tn, detail) != 1 {
		t.Errorf("پس از اسناد: A1=%d (۵۳) T1 سفید=%d (۳)", stock("A1", ""), stock("T1", "سفید / M"))
	}
}

func TestProductCategoryImport(t *testing.T) {
	e := setup(t)
	headers := []string{"کد کالا", "نام کالا", "واحد اصلی", "گروه اصلی", "زیرگروه"}
	input := rows(t, importer.ProductsSpec, headers,
		[]string{"C1", "پیچ", "عدد", "ابزار", "قطعات"},
		[]string{"C2", "مهره", "عدد", "ابزار", "قطعات"},
		[]string{"C3", "واشر", "عدد", "تجهیزات", "قطعات"},
	)
	opt := importer.ProductOptions{CreateCategories: true}
	check := func(res *x.Result, err error) {
		t.Helper()
		if err != nil || res == nil || len(res.Errors) != 0 {
			t.Fatalf("%+v %v", res, err)
		}
	}
	res, err := e.svc.ImportProducts(e.ctx, e.tn, input, true, opt)
	check(res, err)
	if e.n(`SELECT count(*) FROM product_categories WHERE tenant_id=$1`, e.tn) != 0 || e.n(`SELECT count(*) FROM products WHERE tenant_id=$1`, e.tn) != 0 {
		t.Fatal("preview persisted data")
	}
	res, err = e.svc.ImportProducts(e.ctx, e.tn, input, false, opt)
	check(res, err)
	if res.Created != 3 || e.n(`SELECT count(*) FROM product_categories WHERE tenant_id=$1`, e.tn) != 4 {
		t.Fatalf("%+v", res)
	}
	var first, second, other uuid.UUID
	for code, ptr := range map[string]*uuid.UUID{"C1": &first, "C2": &second, "C3": &other} {
		if err := e.db.QueryRow(e.ctx, `SELECT category_id FROM products WHERE tenant_id=$1 AND code=$2`, e.tn, code).Scan(ptr); err != nil {
			t.Fatal(err)
		}
	}
	if first != second || first == other {
		t.Fatal("subgroups confused across parents")
	}
	if e.n(`SELECT count(*) FROM product_categories c JOIN product_categories p ON p.id=c.parent_id WHERE c.tenant_id=$1 AND c.name='قطعات' AND c.level=1 AND c.path=p.path||'/قطعات'`, e.tn) != 2 {
		t.Fatal("hierarchy path or level wrong")
	}
	updates := rows(t, importer.ProductsSpec, []string{"کد کالا", "گروه اصلی", "زیرگروه"}, []string{"C1", "تجهیزات", "قطعات"})
	res, err = e.svc.ImportProducts(e.ctx, e.tn, updates, false, importer.ProductOptions{})
	check(res, err)
	if res.Skipped != 1 {
		t.Fatalf("%+v", res)
	}
	update := importer.ProductOptions{UpdateCategories: true}
	res, err = e.svc.ImportProducts(e.ctx, e.tn, updates, true, update)
	check(res, err)
	var after uuid.UUID
	_ = e.db.QueryRow(e.ctx, `SELECT category_id FROM products WHERE tenant_id=$1 AND code='C1'`, e.tn).Scan(&after)
	if after != first {
		t.Fatal("preview changed existing category")
	}
	res, err = e.svc.ImportProducts(e.ctx, e.tn, updates, false, update)
	check(res, err)
	if res.Updated != 1 {
		t.Fatalf("%+v", res)
	}
	var name string
	if err := e.db.QueryRow(e.ctx, `SELECT category_id,name FROM products WHERE tenant_id=$1 AND code='C1'`, e.tn).Scan(&after, &name); err != nil {
		t.Fatal(err)
	}
	if after != other || name != "پیچ" {
		t.Fatal("category update changed other fields")
	}
	// An empty classification preserves the previous category.
	blank := rows(t, importer.ProductsSpec, []string{"کد کالا"}, []string{"C1"})
	res, err = e.svc.ImportProducts(e.ctx, e.tn, blank, false, update)
	check(res, err)
	if res.Skipped != 1 {
		t.Fatalf("%+v", res)
	}
	// One error rolls back both a new hierarchy and an otherwise valid update.
	bad := rows(t, importer.ProductsSpec, headers, []string{"C1", "", "", "ابزار", "قطعات"}, []string{"C4", "جدید", "عدد", "تازه", "تازه"}, []string{"C5", "بد", "عدد", "", "یتیم"})
	res, err = e.svc.ImportProducts(e.ctx, e.tn, bad, false, importer.ProductOptions{CreateCategories: true, UpdateCategories: true})
	if err != nil || !hasErr(res, 4, "گروه اصلی") || res.Created != 0 || res.Updated != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	_ = e.db.QueryRow(e.ctx, `SELECT category_id FROM products WHERE tenant_id=$1 AND code='C1'`, e.tn).Scan(&after)
	if after != other || e.n(`SELECT count(*) FROM product_categories WHERE tenant_id=$1 AND name='تازه'`, e.tn) != 0 {
		t.Fatal("failed import was not rolled back")
	}
	// A failed savepoint must not leave cached IDs for the following product.
	collision := rows(t, importer.ProductsSpec, []string{"کد کالا", "نام کالا", "واحد اصلی", "گروه اصلی", "زیرگروه", "بارکد"},
		[]string{"C6", "اول", "عدد", "موجود", "مشترک", "duplicate-category-test"},
		[]string{"C7", "دوم", "عدد", "آزمایشی", "مشترک", "duplicate-category-test"},
		[]string{"C8", "سوم", "عدد", "آزمایشی", "مشترک", ""},
	)
	res, err = e.svc.ImportProducts(e.ctx, e.tn, collision, false, opt)
	if err != nil || len(res.Errors) != 1 || res.Errors[0].Row != 3 {
		t.Fatalf("savepoint errors: %+v %v", res, err)
	}
	// Unknown and inactive groups are explicit errors without auto-create.
	unknown := rows(t, importer.ProductsSpec, headers, []string{"C9", "ناموجود", "عدد", "ناموجود", ""})
	res, err = e.svc.ImportProducts(e.ctx, e.tn, unknown, false, importer.ProductOptions{})
	if err != nil || !hasErr(res, 2, "یافت نشد") {
		t.Fatalf("%+v %v", res, err)
	}
	_, err = e.db.Exec(e.ctx, `UPDATE product_categories SET is_active=false WHERE tenant_id=$1 AND id=$2`, e.tn, first)
	if err != nil {
		t.Fatal(err)
	}
	inactive := rows(t, importer.ProductsSpec, headers, []string{"C9", "غیرفعال", "عدد", "ابزار", "قطعات"})
	res, err = e.svc.ImportProducts(e.ctx, e.tn, inactive, false, opt)
	if err != nil || !hasErr(res, 2, "غیرفعال") {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestProductImportCreatesMissingUnitsAndCategories(t *testing.T) {
	e := setup(t)
	headers := []string{"کد کالا", "نام کالا", "واحد اصلی", "واحدهای فرعی", "گروه اصلی", "زیرگروه"}
	input := rows(t, importer.ProductsSpec, headers,
		[]string{"U1", "نخ", "کلاف ویژه", "کارتن ویژه=24", "مواد", "نخ"},
		[]string{"U2", "نخ دوم", "کلاف ویژه", "کارتن ویژه=12", "مواد", "نخ"},
		[]string{"U3", "واحد پیش‌فرض", "", "", "مواد", ""},
	)
	opt := importer.ProductOptions{CreateUnits: true, CreateCategories: true}
	check := func(res *x.Result, err error) {
		t.Helper()
		if err != nil || res == nil || len(res.Errors) > 0 {
			t.Fatalf("%+v %v", res, err)
		}
	}
	dry, err := e.svc.ImportProducts(e.ctx, e.tn, input, true, opt)
	check(dry, err)
	if len(dry.Info["units_created"].([]string)) != 2 || len(dry.Info["categories_created"].([]string)) != 2 {
		t.Fatalf("preview: %+v", dry.Info)
	}
	if e.n(`SELECT count(*) FROM units WHERE tenant_id=$1 AND name IN ('کلاف ویژه','کارتن ویژه')`, e.tn) != 0 || e.n(`SELECT count(*) FROM product_categories WHERE tenant_id=$1`, e.tn) != 0 {
		t.Fatal("preview persisted reference data")
	}
	res, err := e.svc.ImportProducts(e.ctx, e.tn, input, false, opt)
	check(res, err)
	if res.Created != 3 || e.n(`SELECT count(*) FROM units WHERE tenant_id=$1 AND name IN ('کلاف ویژه','کارتن ویژه')`, e.tn) != 2 {
		t.Fatalf("%+v", res)
	}
	if e.n(`SELECT count(*) FROM products p JOIN units u ON u.id=p.base_unit_id WHERE p.tenant_id=$1 AND p.code IN ('U1','U2') AND u.name='کلاف ویژه'`, e.tn) != 2 {
		t.Fatal("new base unit not linked")
	}
	if e.n(`SELECT count(*) FROM product_units pu JOIN products p ON p.id=pu.product_id JOIN units u ON u.id=pu.unit_id WHERE p.tenant_id=$1 AND u.name='کارتن ویژه' AND pu.conversion_factor IN (12,24)`, e.tn) != 2 {
		t.Fatal("secondary units not linked")
	}
	if e.n(`SELECT count(*) FROM products p JOIN units u ON u.id=p.base_unit_id WHERE p.tenant_id=$1 AND p.code='U3' AND u.name='عدد'`, e.tn) != 1 {
		t.Fatal("empty base unit should default to عدد")
	}
	// Existing normalized names are reused, including Arabic Persian letters.
	normalized := rows(t, importer.ProductsSpec, headers, []string{"U4", "نخ دیگر", "كلاف ویژه", "", "مواد", "نخ"})
	res, err = e.svc.ImportProducts(e.ctx, e.tn, normalized, false, opt)
	check(res, err)
	if len(res.Info["units_created"].([]string)) != 0 {
		t.Fatal("normalized unit duplicated")
	}
	// Turning auto-create off reports how to enable it, without persisting anything.
	unknown := rows(t, importer.ProductsSpec, headers, []string{"U5", "جدید", "واحد ناشناخته", "", "مواد", "نخ"})
	res, err = e.svc.ImportProducts(e.ctx, e.tn, unknown, false, importer.ProductOptions{})
	if err != nil || !hasErr(res, 2, "ساخت خودکار واحدهای ناموجود") {
		t.Fatalf("%+v %v", res, err)
	}
	// All product groups are atomic: an invalid later row rolls back the new units.
	invalid := rows(t, importer.ProductsSpec, headers,
		[]string{"U6", "معتبر", "واحد آزمایشی", "بسته آزمایشی=5", "گروه آزمایشی", "زیرگروه آزمایشی"},
		[]string{"U7", "نامعتبر", "واحد آزمایشی", "بسته آزمایشی=بد", "گروه آزمایشی", "زیرگروه آزمایشی"},
	)
	res, err = e.svc.ImportProducts(e.ctx, e.tn, invalid, false, opt)
	if err != nil || !hasErr(res, 3, "واحد فرعی") || res.Created != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if e.n(`SELECT count(*) FROM units WHERE tenant_id=$1 AND name IN ('واحد آزمایشی','بسته آزمایشی')`, e.tn) != 0 || e.n(`SELECT count(*) FROM product_categories WHERE tenant_id=$1 AND name='گروه آزمایشی'`, e.tn) != 0 {
		t.Fatal("failed import persisted units or categories")
	}
	// A failed first savepoint must not poison the next row's newly created unit ID.
	invalid = rows(t, importer.ProductsSpec, headers,
		[]string{"U6", "نامعتبر", "واحد مشترک تازه", "بسته مشترک تازه=بد", "", ""},
		[]string{"U7", "معتبر", "واحد مشترک تازه", "بسته مشترک تازه=6", "", ""},
	)
	res, err = e.svc.ImportProducts(e.ctx, e.tn, invalid, false, opt)
	if err != nil || len(res.Errors) != 1 || res.Errors[0].Row != 2 {
		t.Fatalf("savepoint: %+v %v", res, err)
	}
	if _, err = e.db.Exec(e.ctx, `UPDATE units SET is_active=false WHERE tenant_id=$1 AND name='کلاف ویژه'`, e.tn); err != nil {
		t.Fatal(err)
	}
	res, err = e.svc.ImportProducts(e.ctx, e.tn, rows(t, importer.ProductsSpec, headers, []string{"U8", "غیرفعال", "کلاف ویژه", "", "", ""}), false, opt)
	if err != nil || !hasErr(res, 2, "غیرفعال") {
		t.Fatalf("%+v %v", res, err)
	}
}
