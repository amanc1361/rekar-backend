package stockcount_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/inventory/usecase/stockcount"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// آزمون‌های انبارگردانی (بند ۶۹–۷۷) با موتور ثبت سند واقعی و قالب‌های پیش‌فرض.
//
//	REKAR_TEST_DB='postgres:///v12?host=/tmp&port=5433&user=postgres'

type env struct {
	t      *testing.T
	ctx    context.Context
	db     *pgxpool.Pool
	tn     uuid.UUID
	user   uuid.UUID
	wh     uuid.UUID
	wh2    uuid.UUID
	cc     uuid.UUID
	engine *posting.Engine
	tx     *transactions.Service
	sc     *stockcount.Service
	cat    *catalog.Service
	unit   map[string]uuid.UUID
}

func code(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err != nil {
		return "OTHER:" + err.Error()
	}
	return ""
}

func d(n int64) decimal.Decimal { return decimal.NewFromInt(n) }
func dp(n int64) *decimal.Decimal {
	x := d(n)
	return &x
}

var day = time.Now().UTC().Truncate(24 * time.Hour)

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
	e := &env{t: t, ctx: ctx, db: db, unit: map[string]uuid.UUID{}}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('شمارش', $1, $2) RETURNING id`, "sc"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	y := day.Year()
	_, err = db.Exec(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, 'جاری', make_date($2, 1, 1), make_date($2 + 1, 12, 31))`, e.tn, y-1)
	must(err)
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, '1', 'مرکزی', TRUE) RETURNING id`, e.tn).Scan(&e.wh))
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, '2', 'شعبه') RETURNING id`, e.tn).Scan(&e.wh2))
	must(db.QueryRow(ctx, `SELECT id FROM cost_centers WHERE tenant_id = $1 AND center_type = 'non_production' LIMIT 1`, e.tn).Scan(&e.cc))
	rows, _ := db.Query(ctx, `SELECT name, id FROM units WHERE tenant_id = $1`, e.tn)
	for rows.Next() {
		var n string
		var id uuid.UUID
		_ = rows.Scan(&n, &id)
		e.unit[n] = id
	}
	rows.Close()
	e.engine = posting.NewEngine(accrepo.NewPostingRepo(db))
	e.tx = transactions.NewService(db, e.engine)
	e.sc = stockcount.NewService(db, e.tx)
	e.cat = catalog.NewService(repository.NewCatalogRepo(db))
	return e
}

func (e *env) product(code string, tracking domain.TrackingType) uuid.UUID {
	id, err := e.cat.CreateProduct(e.ctx, e.tn, &domain.SaveProductInput{Code: code, Name: "کالا " + code, ProductType: domain.ProductTypeGoods,
		BaseUnitID: e.unit["عدد"], StructureType: domain.StructureSimple, TrackingType: tracking, IsActive: true,
		Units: []domain.ProductUnitInput{{UnitID: e.unit["کارتن"], ConversionFactor: d(24), IsActive: true}}})
	if err != nil {
		e.t.Fatal(err)
	}
	v, _ := e.cat.Repo().DefaultVariantID(e.ctx, e.tn, id)
	return v
}

// post — رسید یا حواله‌ی قطعی (مسیر واقعی، با قالب‌های پیش‌فرض)
func (e *env) post(receipt bool, wh, v uuid.UUID, qty, cost int64, mut func(*domain.TransactionLineInput)) error {
	typ := "INV_I_CONSUMPTION"
	if receipt {
		typ = "INV_R_OPENING"
	}
	typeID, _ := e.tx.TypeID(e.ctx, typ)
	l := domain.TransactionLineInput{VariantID: v, Quantity: d(qty), UnitCost: d(cost)}
	if mut != nil {
		mut(&l)
	}
	id, err := e.tx.CreateDraft(e.ctx, e.tn, e.user, &domain.SaveTransactionInput{TypeID: typeID, WarehouseID: wh, DocumentDate: day, CostCenterID: &e.cc,
		Lines: []domain.TransactionLineInput{l}})
	if err != nil {
		return err
	}
	_, err = e.tx.Finalize(e.ctx, e.tn, e.user, id)
	return err
}

func (e *env) stock(v, wh uuid.UUID) decimal.Decimal {
	var q decimal.Decimal
	_ = e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(quantity), 0) FROM stock_items WHERE variant_id = $1 AND warehouse_id = $2`, v, wh).Scan(&q)
	return q
}

func (e *env) lineOf(countID, v uuid.UUID) *stockcount.Line {
	lines, _, err := e.sc.Lines(e.ctx, e.tn, countID, stockcount.LineFilter{Limit: 500})
	if err != nil {
		e.t.Fatal(err)
	}
	for _, l := range lines {
		if l.VariantID == v {
			return l
		}
	}
	e.t.Fatalf("ردیف گونه یافت نشد")
	return nil
}

func (e *env) count(countID, v uuid.UUID, qty *decimal.Decimal, unit *uuid.UUID) error {
	l := e.lineOf(countID, v)
	_, err := e.sc.SetCounts(e.ctx, e.tn, e.user, countID, []stockcount.CountInput{{LineID: l.ID, Quantity: qty, UnitID: unit, Version: l.Version}})
	return err
}

func (e *env) n(q string, args ...any) (x int) { _ = e.db.QueryRow(e.ctx, q, args...).Scan(&x); return }

// TestLifecycleAndLock — پیش‌نویس، افزودن، تکرار، کالاهای انبار، شروع، snapshot، قفل، لغو
func TestLifecycleAndLock(t *testing.T) {
	e := setup(t)
	a, b, z := e.product("A", domain.TrackingNone), e.product("B", domain.TrackingNone), e.product("Z", domain.TrackingNone)
	_ = e.post(true, e.wh, a, 100, 10, nil)
	_ = e.post(true, e.wh, b, 50, 20, nil)
	id, err := e.sc.Create(e.ctx, e.tn, e.user, e.wh, "شمارش پایان سال", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.sc.Start(e.ctx, e.tn, e.user, id); code(err) != "EMPTY_STOCK_COUNT" {
		t.Errorf("شروع بدون کالا: %v", err)
	}
	if n, err := e.sc.LoadWarehouseProducts(e.ctx, e.tn, id); err != nil || n != 2 {
		t.Errorf("کالاهای انبار: %d %v", n, err)
	}
	if _, err := e.sc.AddVariants(e.ctx, e.tn, id, []uuid.UUID{a}); code(err) != "DUPLICATE_COUNT_LINE" {
		t.Errorf("کالای تکراری: %v", err)
	}
	if n, _ := e.sc.AddVariants(e.ctx, e.tn, id, []uuid.UUID{z}); n != 1 {
		t.Error("افزودن دستی کالای بدون موجودی")
	}
	if l := e.lineOf(id, a); l.SystemQuantity != nil {
		t.Error("پیش از شروع، snapshot نباید باشد")
	}
	// پس از شروع: snapshot و قفل؛ ورود/خروج پس از شروع snapshot را عوض نمی‌کند
	if err := e.sc.Start(e.ctx, e.tn, e.user, id); err != nil {
		t.Fatal(code(err))
	}
	if l := e.lineOf(id, a); l.SystemQuantity == nil || !l.SystemQuantity.Equal(d(100)) {
		t.Errorf("snapshot موجودی A: %v", l.SystemQuantity)
	}
	if l := e.lineOf(id, z); l.SystemQuantity == nil || !l.SystemQuantity.IsZero() {
		t.Errorf("snapshot کالای بدون موجودی = صفر: %v", l.SystemQuantity)
	}
	if err := e.post(true, e.wh, a, 1, 10, nil); code(err) != "WAREHOUSE_UNDER_INVENTORY_COUNT" {
		t.Errorf("رسید در انبارِ در حال شمارش: %v", err)
	}
	if err := e.post(false, e.wh, a, 1, 0, nil); code(err) != "WAREHOUSE_UNDER_INVENTORY_COUNT" {
		t.Errorf("حواله در انبارِ در حال شمارش: %v", err)
	}
	if err := e.post(true, e.wh2, a, 1, 10, nil); err != nil {
		t.Errorf("انبار دیگر آزاد است: %v", code(err))
	}
	id2, _ := e.sc.Create(e.ctx, e.tn, e.user, e.wh, "دوم", "")
	_, _ = e.sc.AddVariants(e.ctx, e.tn, id2, []uuid.UUID{a})
	if err := e.sc.Start(e.ctx, e.tn, e.user, id2); code(err) != "INVENTORY_COUNT_ALREADY_ACTIVE" {
		t.Errorf("شمارش فعال دوم: %v", err)
	}
	if err := e.sc.Cancel(e.ctx, e.tn, e.user, id); err != nil {
		t.Fatal(code(err))
	}
	if err := e.post(true, e.wh, a, 1, 10, nil); err != nil {
		t.Errorf("پس از لغو، انبار آزاد: %v", code(err))
	}
	if e.n(`SELECT count(*) FROM inventory_transactions WHERE source_document_id = $1`, id) != 0 {
		t.Error("لغو نباید سند اصلاحی بسازد")
	}
}

// TestVarianceAndFinalize — بند ۷۰–۷۱ و ۶۰: مغایرت‌ها، NULL در برابر صفر، واحد فرعی،
// یک حواله‌ی کسری و یک رسید فزونی، موجودی نهایی = شمارش، idempotency
func TestVarianceAndFinalize(t *testing.T) {
	e := setup(t)
	a, b, c, z, k, w := e.product("A", domain.TrackingNone), e.product("B", domain.TrackingNone), e.product("C", domain.TrackingNone),
		e.product("Z", domain.TrackingNone), e.product("K", domain.TrackingNone), e.product("W", domain.TrackingNone)
	for _, x := range []struct {
		v    uuid.UUID
		q, c int64
	}{{a, 100, 10}, {b, 50, 20}, {c, 20, 5}, {k, 3, 7}, {w, 30, 2}} {
		if err := e.post(true, e.wh, x.v, x.q, x.c, nil); err != nil {
			t.Fatal(code(err))
		}
	}
	id, _ := e.sc.Create(e.ctx, e.tn, e.user, e.wh, "", "")
	_, _ = e.sc.LoadWarehouseProducts(e.ctx, e.tn, id)
	_, _ = e.sc.AddVariants(e.ctx, e.tn, id, []uuid.UUID{z})
	if err := e.sc.Start(e.ctx, e.tn, e.user, id); err != nil {
		t.Fatal(code(err))
	}
	carton := e.unit["کارتن"]
	_ = e.count(id, a, dp(95), nil)    // کسری ۵
	_ = e.count(id, b, dp(55), nil)    // فزونی ۵
	_ = e.count(id, c, dp(20), nil)    // بدون مغایرت
	_ = e.count(id, z, dp(5), nil)     // موجودی سیستم صفر ← فزونی ۵
	_ = e.count(id, w, dp(1), &carton) // ۱ کارتن = ۲۴ ← کسری ۶
	if _, err := e.sc.Finalize(e.ctx, e.tn, e.user, id); code(err) != "INVENTORY_COUNT_HAS_UNCOUNTED_ITEMS" {
		t.Errorf("K شمارش نشده (NULL): %v", err)
	}
	_ = e.count(id, k, dp(0), nil) // صفر = شمارش شد و صفر بود ← کسری ۳
	if l := e.lineOf(id, w); l.BaseCountedQuantity == nil || !l.BaseCountedQuantity.Equal(d(24)) || !l.Difference.Equal(d(-6)) {
		t.Errorf("تبدیل واحد: پایه %v اختلاف %v", l.BaseCountedQuantity, l.Difference)
	}
	// همزمانی خوش‌بینانه: نسخه‌ی کهنه رد می‌شود
	stale := e.lineOf(id, a)
	_ = e.count(id, a, dp(95), nil)
	if _, err := e.sc.SetCounts(e.ctx, e.tn, e.user, id, []stockcount.CountInput{{LineID: stale.ID, Quantity: dp(90), Version: stale.Version}}); code(err) != "COUNT_LINE_CHANGED" {
		t.Errorf("نسخه‌ی کهنه: %v", err)
	}
	cnt, _ := e.sc.Get(e.ctx, e.tn, id)
	if s := cnt.Summary; s.ShortageLines != 3 || s.SurplusLines != 2 || !s.ShortageQty.Equal(d(14)) || !s.SurplusQty.Equal(d(10)) || s.UncountedLines != 0 {
		t.Errorf("خلاصه: %+v", s)
	}
	res, err := e.sc.Finalize(e.ctx, e.tn, e.user, id)
	if err != nil {
		t.Fatal(code(err))
	}
	if res.ShortageID == nil || res.SurplusID == nil {
		t.Fatal("یک حواله‌ی کسری و یک رسید فزونی")
	}
	if e.n(`SELECT count(*) FROM inventory_transaction_lines WHERE transaction_id = $1`, *res.ShortageID) != 3 ||
		e.n(`SELECT count(*) FROM inventory_transaction_lines WHERE transaction_id = $1`, *res.SurplusID) != 2 {
		t.Error("همه‌ی کسری‌ها در یک سند و همه‌ی فزونی‌ها در یک سند")
	}
	for _, x := range []struct {
		v    uuid.UUID
		want int64
	}{{a, 95}, {b, 55}, {c, 20}, {z, 5}, {k, 0}, {w, 24}} {
		if q := e.stock(x.v, e.wh); !q.Equal(d(x.want)) {
			t.Errorf("موجودی نهایی = شمارش: %s ← %d", q, x.want)
		}
	}
	var src string
	_ = e.db.QueryRow(e.ctx, `SELECT source_module FROM inventory_transactions WHERE id = $1`, *res.ShortageID).Scan(&src)
	if src != "INVENTORY_COUNT" || e.n(`SELECT count(*) FROM journal_entries WHERE source_document_id IN ($1, $2)`, res.ShortageID.String(), res.SurplusID.String()) != 2 {
		t.Error("هویت مدرک مبدأ و دو سند حسابداری موقت")
	}
	// idempotent: دوباره (و هم‌زمان) بی‌اثر
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = e.sc.Finalize(e.ctx, e.tn, e.user, id) }()
	}
	wg.Wait()
	again, err := e.sc.Finalize(e.ctx, e.tn, e.user, id)
	if err != nil || !again.AlreadyFinalized || *again.ShortageID != *res.ShortageID ||
		e.n(`SELECT count(*) FROM inventory_transactions WHERE source_document_id = $1`, id) != 2 {
		t.Errorf("نهایی‌سازی تکراری: %v %+v", err, again)
	}
	if err := e.sc.Cancel(e.ctx, e.tn, e.user, id); code(err) != "STOCK_COUNT_FINALIZED" {
		t.Errorf("نهایی‌شده لغو نمی‌شود: %v", err)
	}
	if err := e.post(true, e.wh, a, 1, 10, nil); err != nil {
		t.Errorf("پس از نهایی‌سازی انبار آزاد: %v", code(err))
	}
}

// TestNoVariance — بدون مغایرت: هیچ سندی، مستقیم نهایی
func TestNoVariance(t *testing.T) {
	e := setup(t)
	a := e.product("A", domain.TrackingNone)
	_ = e.post(true, e.wh, a, 10, 10, nil)
	id, _ := e.sc.Create(e.ctx, e.tn, e.user, e.wh, "", "")
	_, _ = e.sc.LoadWarehouseProducts(e.ctx, e.tn, id)
	_ = e.sc.Start(e.ctx, e.tn, e.user, id)
	_ = e.count(id, a, dp(10), nil)
	res, err := e.sc.Finalize(e.ctx, e.tn, e.user, id)
	if err != nil || res.ShortageID != nil || res.SurplusID != nil {
		t.Errorf("بدون مغایرت: %v %+v", err, res)
	}
}

// TestAtomicRollback — بند ۷۲: شکست حسابداری فزونی ← هیچ چیز (حتی کسری) ثبت نمی‌شود
func TestAtomicRollback(t *testing.T) {
	e := setup(t)
	a, b := e.product("A", domain.TrackingNone), e.product("B", domain.TrackingNone)
	_ = e.post(true, e.wh, a, 10, 10, nil)
	_ = e.post(true, e.wh, b, 10, 10, nil)
	id, _ := e.sc.Create(e.ctx, e.tn, e.user, e.wh, "", "")
	_, _ = e.sc.LoadWarehouseProducts(e.ctx, e.tn, id)
	_ = e.sc.Start(e.ctx, e.tn, e.user, id)
	_ = e.count(id, a, dp(7), nil)  // کسری
	_ = e.count(id, b, dp(12), nil) // فزونی
	var doc string
	if err := e.db.QueryRow(e.ctx, `UPDATE posting_document_types d SET status = 'draft' FROM inventory_transaction_types t
	                                WHERE t.accounting_document_type_id = d.id AND t.code = 'INV_R_SURPLUS' RETURNING d.code`).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	e.engine.InvalidateTemplate(doc)
	defer func() {
		_, _ = e.db.Exec(e.ctx, `UPDATE posting_document_types SET status = 'active' WHERE code = $1`, doc)
		e.engine.InvalidateTemplate(doc)
	}()
	if _, err := e.sc.Finalize(e.ctx, e.tn, e.user, id); err == nil {
		t.Fatal("شکست حسابداری فزونی باید کل نهایی‌سازی را برگرداند")
	}
	cnt, _ := e.sc.Get(e.ctx, e.tn, id)
	if cnt.Status != stockcount.StatusCounting || !e.stock(a, e.wh).Equal(d(10)) || !e.stock(b, e.wh).Equal(d(10)) ||
		e.n(`SELECT count(*) FROM inventory_transactions WHERE source_document_id = $1`, id) != 0 ||
		e.n(`SELECT count(*) FROM journal_entries WHERE source_module = 'INVENTORY' AND created_at > NOW() - interval '1 minute' AND tenant_id = $1 AND description LIKE '%انبارگردانی%'`, e.tn) != 0 {
		t.Errorf("بازگشت کامل: وضعیت %s، موجودی %s/%s", cnt.Status, e.stock(a, e.wh), e.stock(b, e.wh))
	}
	if err := e.post(true, e.wh, a, 1, 10, nil); code(err) != "WAREHOUSE_UNDER_INVENTORY_COUNT" {
		t.Errorf("پس از شکست، انبار همچنان قفل: %v", err)
	}
}

// TestBatchAndSerial — بند ۷۶–۷۷
func TestBatchAndSerial(t *testing.T) {
	e := setup(t)
	bv, sv := e.product("BT", domain.TrackingBatch), e.product("SN", domain.TrackingSerial)
	exp := day.AddDate(1, 0, 0)
	if err := e.post(true, e.wh, bv, 10, 5, func(l *domain.TransactionLineInput) { l.BatchNumber, l.ExpirationDate = "A", &exp }); err != nil {
		t.Fatal(code(err))
	}
	if err := e.post(true, e.wh, bv, 5, 5, func(l *domain.TransactionLineInput) { l.BatchNumber = "B" }); err != nil {
		t.Fatal(code(err))
	}
	if err := e.post(true, e.wh, sv, 3, 100, func(l *domain.TransactionLineInput) { l.Serials = []string{"SN001", "SN002", "SN003"} }); err != nil {
		t.Fatal(code(err))
	}
	id, _ := e.sc.Create(e.ctx, e.tn, e.user, e.wh, "", "")
	_, _ = e.sc.LoadWarehouseProducts(e.ctx, e.tn, id)
	_ = e.sc.Start(e.ctx, e.tn, e.user, id)
	bl := e.lineOf(id, bv)
	batches, _, _ := e.sc.Tracking(e.ctx, e.tn, id, bl.ID)
	if len(batches) != 2 {
		t.Fatalf("snapshot بچ‌ها: %d", len(batches))
	}
	if _, err := e.sc.SetBatchCounts(e.ctx, e.tn, e.user, id, bl.ID, bl.Version, []stockcount.BatchCountInput{{BatchNumber: "A", Counted: d(8)}}); code(err) != "BATCH_UNCOUNTED" {
		t.Errorf("همه‌ی بچ‌ها باید شمرده شوند: %v", err)
	}
	if _, err := e.sc.SetBatchCounts(e.ctx, e.tn, e.user, id, bl.ID, bl.Version, []stockcount.BatchCountInput{{BatchNumber: "A", Counted: d(8)}, {BatchNumber: "B", Counted: d(6)}}); err != nil {
		t.Fatal(code(err))
	}
	sl := e.lineOf(id, sv)
	_, serials, _ := e.sc.Tracking(e.ctx, e.tn, id, sl.ID)
	if len(serials) != 3 {
		t.Fatalf("سریال‌های مورد انتظار: %d", len(serials))
	}
	if _, err := e.sc.SetSerialCounts(e.ctx, e.tn, e.user, id, sl.ID, sl.Version, []string{"SN001", "SN003", "SN004"}); err != nil {
		t.Fatal(code(err))
	}
	if l := e.lineOf(id, sv); !l.Difference.IsZero() {
		t.Errorf("تعداد سریال برابر (۳=۳): اختلاف %s", l.Difference)
	}
	res, err := e.sc.Finalize(e.ctx, e.tn, e.user, id)
	if err != nil {
		t.Fatal(code(err))
	}
	batchQty := func(n string) (q decimal.Decimal) {
		_ = e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(m.quantity), 0) FROM stock_movements m JOIN inventory_batches b ON b.id = m.batch_id
		                          WHERE b.variant_id = $1 AND b.batch_number = $2 AND m.warehouse_id = $3`, bv, n, e.wh).Scan(&q)
		return
	}
	if !batchQty("A").Equal(d(8)) || !batchQty("B").Equal(d(6)) || !e.stock(bv, e.wh).Equal(d(14)) {
		t.Errorf("بچ: A=%s (۸) B=%s (۶)", batchQty("A"), batchQty("B"))
	}
	status := func(sn string) (st string) {
		_ = e.db.QueryRow(e.ctx, `SELECT status::text || ':' || COALESCE((warehouse_id = $3)::text, 'null') FROM inventory_serials WHERE tenant_id = $1 AND serial_number = $2`, e.tn, sn, e.wh).Scan(&st)
		return
	}
	if status("SN002") != "issued:null" || status("SN004") != "available:true" || status("SN001") != "available:true" {
		t.Errorf("سریال: SN002=%s (کسری) SN004=%s (فزونی)", status("SN002"), status("SN004"))
	}
	var shortSerial string
	_ = e.db.QueryRow(e.ctx, `SELECT s.serial_number FROM inventory_transaction_line_serials s JOIN inventory_transaction_lines l ON l.id = s.line_id
	                          WHERE l.transaction_id = $1 AND l.variant_id = $2`, *res.ShortageID, sv).Scan(&shortSerial)
	if shortSerial != "SN002" {
		t.Errorf("سریال کسری در حواله: %q", shortSerial)
	}
}

// TestStartRace — بند ۱۷ و ۶۲: شروع شمارش و قطعی‌سازی حواله‌ی هم‌زمان؛ snapshot
// همیشه با موجودی واقعی لحظه‌ی شروع یکی است (هیچ حواله‌ای بین آن دو جا نمی‌افتد)
func TestStartRace(t *testing.T) {
	e := setup(t)
	a := e.product("A", domain.TrackingNone)
	_ = e.post(true, e.wh, a, 1000, 1, nil)
	for i := 0; i < 8; i++ {
		id, _ := e.sc.Create(e.ctx, e.tn, e.user, e.wh, "", "")
		_, _ = e.sc.AddVariants(e.ctx, e.tn, id, []uuid.UUID{a})
		typeID, _ := e.tx.TypeID(e.ctx, "INV_I_CONSUMPTION")
		issue, _ := e.tx.CreateDraft(e.ctx, e.tn, e.user, &domain.SaveTransactionInput{TypeID: typeID, WarehouseID: e.wh, DocumentDate: day, CostCenterID: &e.cc,
			Lines: []domain.TransactionLineInput{{VariantID: a, Quantity: d(1)}}})
		var wg sync.WaitGroup
		var startErr, issueErr error
		wg.Add(2)
		go func() { defer wg.Done(); startErr = e.sc.Start(e.ctx, e.tn, e.user, id) }()
		go func() { defer wg.Done(); _, issueErr = e.tx.Finalize(e.ctx, e.tn, e.user, issue) }()
		wg.Wait()
		if startErr != nil {
			t.Fatalf("شروع: %v", code(startErr))
		}
		snap := e.lineOf(id, a).SystemQuantity
		if issueErr != nil && code(issueErr) != "WAREHOUSE_UNDER_INVENTORY_COUNT" {
			t.Fatalf("خطای غیرمنتظره‌ی حواله: %v", issueErr)
		}
		if !snap.Equal(e.stock(a, e.wh)) {
			t.Fatalf("دور %d: snapshot %s ≠ موجودی واقعی %s (حواله: %v)", i, snap, e.stock(a, e.wh), code(issueErr))
		}
		_ = e.sc.Cancel(e.ctx, e.tn, e.user, id)
	}
}
