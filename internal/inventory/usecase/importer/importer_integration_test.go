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
