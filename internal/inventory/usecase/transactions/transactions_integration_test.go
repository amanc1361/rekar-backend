package transactions_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// آزمون‌های رسید و حواله (بند ۴۲ و ۴۳) با موتور ثبت سند واقعی.
//
//	REKAR_TEST_DB='postgres:///m109f?host=/tmp&port=5433&user=postgres'

type env struct {
	t       *testing.T
	ctx     context.Context
	db      *pgxpool.Pool
	tn      uuid.UUID
	user    uuid.UUID
	wh      uuid.UUID
	svc     *transactions.Service
	engine  *posting.Engine
	cat     *catalog.Service
	types   map[string]uuid.UUID
	cc      uuid.UUID // نخستین مرکز هزینه‌ی پیش‌فرض شرکت
	unitIDs map[string]uuid.UUID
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

var day = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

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
	e := &env{t: t, ctx: ctx, db: db, types: map[string]uuid.UUID{}, unitIDs: map[string]uuid.UUID{}}
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user)
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('انبار', $1, $2) RETURNING id`, "tx"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	_, err = db.Exec(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20')`, e.tn)
	must(err)
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, '1', 'مرکزی', TRUE) RETURNING id`, e.tn).Scan(&e.wh))
	must(db.QueryRow(ctx, `SELECT id FROM cost_centers WHERE tenant_id = $1 AND center_type = 'non_production' ORDER BY name LIMIT 1`, e.tn).Scan(&e.cc))
	rows, _ := db.Query(ctx, `SELECT code, id FROM inventory_transaction_types`)
	for rows.Next() {
		var c string
		var id uuid.UUID
		_ = rows.Scan(&c, &id)
		e.types[c] = id
	}
	rows.Close()
	rows, _ = db.Query(ctx, `SELECT name, id FROM units WHERE tenant_id = $1`, e.tn)
	for rows.Next() {
		var n string
		var id uuid.UUID
		_ = rows.Scan(&n, &id)
		e.unitIDs[n] = id
	}
	rows.Close()
	e.engine = posting.NewEngine(accrepo.NewPostingRepo(db))
	e.svc = transactions.NewService(db, e.engine)
	e.cat = catalog.NewService(repository.NewCatalogRepo(db))
	return e
}

// activate — قالب نوع سند را مثل حسابدار تعریف و فعال می‌کند (فقط برای آزمون)
func (e *env) activate(codes ...string) {
	for _, c := range codes {
		_, err := e.db.Exec(e.ctx, `
			WITH dt AS (SELECT d.id FROM inventory_transaction_types t JOIN posting_document_types d ON d.id = t.accounting_document_type_id WHERE t.code = $1),
			     f AS (SELECT id FROM posting_field_definitions WHERE key = 'INVENTORY_VALUE')
			INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source, is_active)
			SELECT dt.id, x.seq, x.title, f.id, x.side, x.moen, 'none', TRUE
			  FROM dt, f, (VALUES (1, 'آزمون بدهکار', 'debit', '10506'), (2, 'آزمون بستانکار', 'credit', '10511')) AS x(seq, title, side, moen)
			 WHERE NOT EXISTS (SELECT 1 FROM posting_template_lines WHERE document_type_id = dt.id)`, c)
		if err != nil {
			e.t.Fatal(err)
		}
		var docCode string
		if err := e.db.QueryRow(e.ctx, `UPDATE posting_document_types d SET status = 'active', revision = revision + 1
		                                FROM inventory_transaction_types t WHERE t.accounting_document_type_id = d.id AND t.code = $1 RETURNING d.code`, c).Scan(&docCode); err != nil {
			e.t.Fatal(err)
		}
		e.engine.InvalidateTemplate(docCode)
	}
}

func (e *env) product(code string, tracking domain.TrackingType) uuid.UUID {
	id, err := e.cat.CreateProduct(e.ctx, e.tn, &domain.SaveProductInput{Code: code, Name: "کالا " + code, ProductType: domain.ProductTypeGoods,
		BaseUnitID: e.unitIDs["عدد"], StructureType: domain.StructureSimple, TrackingType: tracking, IsActive: true,
		Units: []domain.ProductUnitInput{{UnitID: e.unitIDs["کارتن"], ConversionFactor: d(24), IsActive: true}}})
	if err != nil {
		e.t.Fatal(err)
	}
	vid, _ := e.cat.Repo().DefaultVariantID(e.ctx, e.tn, id)
	return vid
}

func (e *env) stock(v uuid.UUID) (qty, value decimal.Decimal) {
	_ = e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(quantity), 0), COALESCE(SUM(total_value), 0) FROM stock_items WHERE variant_id = $1`, v).Scan(&qty, &value)
	return
}

func (e *env) count(q string, args ...any) (n int) {
	_ = e.db.QueryRow(e.ctx, q, args...).Scan(&n)
	return
}

func (e *env) draft(typeCode string, lines ...domain.TransactionLineInput) (uuid.UUID, error) {
	return e.svc.CreateDraft(e.ctx, e.tn, e.user, &domain.SaveTransactionInput{TypeID: e.types[typeCode], WarehouseID: e.wh, DocumentDate: day,
		CostCenterID: &e.cc, Lines: lines})
}

func TestReceiptIssueAtomic(t *testing.T) {
	e := setup(t)
	e.activate("INV_R_OPENING", "INV_I_CONSUMPTION")
	v := e.product("100", domain.TrackingNone)
	carton := e.unitIDs["کارتن"]

	// پیش‌نویس رسید با واحد فرعی: ۲ کارتن × ۲۴ = ۴۸ عدد، بهای هر کارتن ۲۴۰٬۰۰۰
	rid, err := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, UnitID: &carton, Quantity: d(2), UnitCost: d(240000)})
	if err != nil {
		t.Fatal(err)
	}
	if q, _ := e.stock(v); !q.IsZero() || e.count(`SELECT count(*) FROM journal_entries WHERE source_document_id = $1`, rid.String()) != 0 {
		t.Fatal("پیش‌نویس نباید اثر موجودی یا حسابداری داشته باشد")
	}
	tx, _ := e.svc.Get(e.ctx, e.tn, rid)
	if !tx.Lines[0].BaseQuantity.Equal(d(48)) || !tx.TotalCost.Equal(d(480000)) {
		t.Errorf("تبدیل واحد: مقدار پایه ۴۸ و جمع ۴۸۰٬۰۰۰: %s %s", tx.Lines[0].BaseQuantity, tx.TotalCost)
	}

	// قطعی‌سازی رسید: حرکت + موجودی + سند حسابداری موقت
	res, err := e.svc.Finalize(e.ctx, e.tn, e.user, rid)
	if err != nil {
		t.Fatal(code(err))
	}
	q, val := e.stock(v)
	if !q.Equal(d(48)) || !val.Equal(d(480000)) || res.VoucherID == nil {
		t.Fatalf("رسید باید موجودی ۴۸ و ارزش ۴۸۰٬۰۰۰ و سند حسابداری بسازد: %s %s %v", q, val, res.VoucherID)
	}
	var st string
	_ = e.db.QueryRow(e.ctx, `SELECT status::text FROM journal_entries WHERE id = $1`, *res.VoucherID).Scan(&st)
	if st == "final" || st == "posted" || st == "" {
		t.Errorf("سند حسابداری باید موقت باشد، نه قطعی: %q", st)
	}

	// قطعی‌سازی تکراری: بدون حرکت و سند تکراری
	again, err := e.svc.Finalize(e.ctx, e.tn, e.user, rid)
	if err != nil || !again.AlreadyFinalized ||
		e.count(`SELECT count(*) FROM stock_movements WHERE transaction_id = $1`, rid) != 1 ||
		e.count(`SELECT count(*) FROM journal_entries WHERE source_document_id = $1`, rid.String()) != 1 {
		t.Errorf("قطعی‌سازی تکراری باید بی‌اثر باشد: %v %+v", err, again)
	}
	if err := e.svc.UpdateDraft(e.ctx, e.tn, e.user, rid, &domain.SaveTransactionInput{TypeID: e.types["INV_R_OPENING"], WarehouseID: e.wh, DocumentDate: day,
		Lines: []domain.TransactionLineInput{{VariantID: v, Quantity: d(1)}}}); code(err) != "NOT_DRAFT" {
		t.Errorf("سند قطعی ویرایش نمی‌شود: %v", err)
	}

	// حواله: ۱۰ عدد به بهای میانگین (۱۰٬۰۰۰) ← موجودی ۳۸
	iid, err := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: v, Quantity: d(10)})
	if err != nil {
		t.Fatal(err)
	}
	if res, err = e.svc.Finalize(e.ctx, e.tn, e.user, iid); err != nil {
		t.Fatal(code(err))
	}
	q, val = e.stock(v)
	if !q.Equal(d(38)) || !val.Equal(d(380000)) || !res.TotalCost.Equal(d(100000)) {
		t.Errorf("حواله: موجودی ۳۸، ارزش ۳۸۰٬۰۰۰، بهای ۱۰۰٬۰۰۰: %s %s %s", q, val, res.TotalCost)
	}

	// موجودی ناکافی: رد، بدون هیچ اثری
	big, _ := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: v, UnitID: &carton, Quantity: d(2)}) // ۴۸ > ۳۸
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, big); code(err) != "INSUFFICIENT_STOCK" {
		t.Errorf("موجودی ناکافی: %v", err)
	}
	if q, _ := e.stock(v); !q.Equal(d(38)) || e.count(`SELECT count(*) FROM stock_movements WHERE transaction_id = $1`, big) != 0 {
		t.Error("رد موجودی ناکافی نباید اثری بگذارد")
	}
}

// TestAccountingFailureRollsBackEverything — بند ۴۳: شکست حسابداری ← هیچ اثری
func TestAccountingFailureRollsBackEverything(t *testing.T) {
	e := setup(t)
	e.activate("INV_R_OPENING")
	v := e.product("200", domain.TrackingNone)
	// INV_R_SURPLUS را عمداً غیرفعال می‌کنیم ← موتور ثبت رد می‌کند
	var surplusDoc string
	if err := e.db.QueryRow(e.ctx, `UPDATE posting_document_types d SET status = 'draft' FROM inventory_transaction_types t
	                                WHERE t.accounting_document_type_id = d.id AND t.code = 'INV_R_SURPLUS' RETURNING d.code`).Scan(&surplusDoc); err != nil {
		t.Fatal(err)
	}
	e.engine.InvalidateTemplate(surplusDoc)
	id, err := e.draft("INV_R_SURPLUS", domain.TransactionLineInput{VariantID: v, Quantity: d(5), UnitCost: d(1000)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.Finalize(e.ctx, e.tn, e.user, id)
	if c := code(err); c != pc.ErrTemplateNotActive && c != "POSTING_TEMPLATE_NOT_FOUND" {
		t.Fatalf("انتظار خطای دقیق موتور ثبت: %v", err)
	}
	var status string
	_ = e.db.QueryRow(e.ctx, `SELECT status::text FROM inventory_transactions WHERE id = $1`, id).Scan(&status)
	q, _ := e.stock(v)
	if status != "draft" || !q.IsZero() ||
		e.count(`SELECT count(*) FROM stock_movements WHERE transaction_id = $1`, id) != 0 ||
		e.count(`SELECT count(*) FROM journal_entries WHERE source_document_id = $1`, id.String()) != 0 {
		t.Errorf("شکست حسابداری باید همه چیز را برگرداند: وضعیت=%s موجودی=%s", status, q)
	}
	// پس از فعال شدن قالب، همان سند قطعی می‌شود
	e.activate("INV_R_SURPLUS")
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, id); err != nil {
		t.Errorf("پس از فعال‌سازی قالب: %v", code(err))
	}
}

func TestBatchAndSerial(t *testing.T) {
	e := setup(t)
	e.activate("INV_R_OPENING", "INV_I_CONSUMPTION")
	bv := e.product("300", domain.TrackingBatch)
	sv := e.product("400", domain.TrackingSerial)

	if _, err := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: bv, Quantity: d(10), UnitCost: d(500)}); code(err) != "BATCH_REQUIRED" {
		t.Errorf("بچ الزامی: %v", err)
	}
	exp := day.AddDate(1, 0, 0)
	rid, err := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: bv, Quantity: d(10), UnitCost: d(500), BatchNumber: "B1", ProductionDate: &day, ExpirationDate: &exp})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, rid); err != nil {
		t.Fatal(code(err))
	}
	var batch uuid.UUID
	_ = e.db.QueryRow(e.ctx, `SELECT id FROM inventory_batches WHERE variant_id = $1 AND batch_number = 'B1'`, bv).Scan(&batch)
	if batch == uuid.Nil {
		t.Fatal("رسید باید بچ را بسازد")
	}
	over, _ := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: bv, Quantity: d(11), BatchID: &batch})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, over); code(err) != "INSUFFICIENT_STOCK" && code(err) != "INSUFFICIENT_BATCH_STOCK" {
		t.Errorf("بیش از موجودی بچ: %v", err)
	}

	if _, err := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: sv, Quantity: d(2), UnitCost: d(1000), Serials: []string{"S1"}}); code(err) != "SERIAL_COUNT_MISMATCH" {
		t.Errorf("تعداد سریال: %v", err)
	}
	sid, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: sv, Quantity: d(2), UnitCost: d(1000), Serials: []string{"S1", "S2"}})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, sid); err != nil {
		t.Fatal(code(err))
	}
	bad, _ := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: sv, Quantity: d(1), Serials: []string{"S9"}})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, bad); code(err) != "SERIAL_NOT_AVAILABLE" {
		t.Errorf("سریال ناموجود: %v", err)
	}
	if q, _ := e.stock(sv); !q.Equal(d(2)) {
		t.Errorf("رد سریال باید موجودی را دست نزند: %s", q)
	}
	ok, _ := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: sv, Quantity: d(1), Serials: []string{"S1"}})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, ok); err != nil {
		t.Fatal(code(err))
	}
	var status string
	_ = e.db.QueryRow(e.ctx, `SELECT status::text FROM inventory_serials WHERE tenant_id = $1 AND serial_number = 'S1'`, e.tn).Scan(&status)
	if status != "issued" {
		t.Errorf("سریال خارج‌شده: %s", status)
	}
}

// spyPoster — درخواست ساخته‌شده را ثبت می‌کند (آزمون نگاشت و ساخت درخواست)
type spyPoster struct{ last *pc.Request }

func (s *spyPoster) Unpost(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, string, string, string, string) error {
	return nil
}
func (s *spyPoster) Discard(context.Context, pgx.Tx, uuid.UUID, string, string, string) error {
	return nil
}

func (s *spyPoster) Post(_ context.Context, _ pgx.Tx, _, _ uuid.UUID, req *pc.Request) (*pc.Result, error) {
	s.last = req
	return &pc.Result{VoucherID: uuid.New(), DocumentNumber: 1}, nil
}

func TestPostingRequestFromMapping(t *testing.T) {
	e := setup(t)
	spy := &spyPoster{}
	svc := transactions.NewService(e.db, spy)
	v := e.product("500", domain.TrackingNone)
	// موجودی برای حواله‌ی پروژه
	rid, _ := svc.CreateDraft(e.ctx, e.tn, e.user, &domain.SaveTransactionInput{TypeID: e.types["INV_R_OPENING"], WarehouseID: e.wh, DocumentDate: day,
		Lines: []domain.TransactionLineInput{{VariantID: v, Quantity: d(4), UnitCost: d(2500)}}})
	if _, err := svc.Finalize(e.ctx, e.tn, e.user, rid); err != nil {
		t.Fatal(code(err))
	}
	var project uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 51, '5100001', 'پروژه‌ی برج') RETURNING id`, e.tn).Scan(&project); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateDraft(e.ctx, e.tn, e.user, &domain.SaveTransactionInput{TypeID: e.types["INV_I_PROJECT_CONSUMPTION"], WarehouseID: e.wh,
		DocumentDate: day, Lines: []domain.TransactionLineInput{{VariantID: v, Quantity: d(1)}}}); code(err) != "PROJECT_REQUIRED" {
		t.Errorf("پروژه الزامی (از متادیتای نوع): %v", err)
	}
	id, err := svc.CreateDraft(e.ctx, e.tn, e.user, &domain.SaveTransactionInput{TypeID: e.types["INV_I_PROJECT_CONSUMPTION"], WarehouseID: e.wh,
		DocumentDate: day, ProjectDetailID: &project, Lines: []domain.TransactionLineInput{{VariantID: v, Quantity: d(3)}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Finalize(e.ctx, e.tn, e.user, id); err != nil {
		t.Fatal(code(err))
	}
	r := spy.last
	if r.DocumentTypeCode != "PROJECT_CONSUMPTION_ISSUE" || r.SourceModule != "INVENTORY" || r.SourceDocumentType != "INV_I_PROJECT_CONSUMPTION" ||
		r.SourceDocumentID != id.String() || !r.Amounts["GOODS_AMOUNT"].Equal(d(7500)) || r.Details["PROJECT_TAFS"] != project {
		t.Errorf("درخواست ثبت از نوع و نگاشت: %+v", r)
	}
}

// TestConcurrentIssues — بند ۲۸: دو حواله‌ی هم‌زمان نباید یک موجودی را دو بار مصرف کنند
func TestConcurrentIssues(t *testing.T) {
	e := setup(t)
	e.activate("INV_R_OPENING", "INV_I_CONSUMPTION")
	v := e.product("600", domain.TrackingNone)
	rid, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, Quantity: d(10), UnitCost: d(100)})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, rid); err != nil {
		t.Fatal(code(err))
	}
	a, _ := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: v, Quantity: d(7)})
	b, _ := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: v, Quantity: d(7)})
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, id := range []uuid.UUID{a, b} {
		wg.Add(1)
		go func(i int, id uuid.UUID) {
			defer wg.Done()
			_, errs[i] = e.svc.Finalize(e.ctx, e.tn, e.user, id)
		}(i, id)
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if code(err) != "INSUFFICIENT_STOCK" {
			t.Errorf("خطای غیرمنتظره: %v", err)
		}
	}
	if q, _ := e.stock(v); ok != 1 || !q.Equal(d(3)) {
		t.Errorf("دقیقاً یکی موفق و موجودی ۳: موفق=%d موجودی=%s", ok, q)
	}
	// قطعی‌سازی هم‌زمانِ یک سند (دابل‌کلیک): یک حرکت و یک سند حسابداری
	c, _ := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: v, Quantity: d(1)})
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = e.svc.Finalize(e.ctx, e.tn, e.user, c) }()
	}
	wg.Wait()
	if e.count(`SELECT count(*) FROM stock_movements WHERE transaction_id = $1`, c) != 1 ||
		e.count(`SELECT count(*) FROM journal_entries WHERE source_document_id = $1`, c.String()) != 1 {
		t.Error("قطعی‌سازی هم‌زمان یک سند نباید حرکت یا سند تکراری بسازد")
	}
}

// TestCancel — ابطال: حرکت معکوس، موجودی و ارزش دقیقاً برمی‌گردد، سند حسابداری باطل؛
// سند حسابداری قطعی ← ابطال رد و هیچ اثری نمی‌ماند
func TestCancel(t *testing.T) {
	e := setup(t)
	e.activate("INV_R_OPENING", "INV_I_CONSUMPTION")
	v := e.product("700", domain.TrackingNone)
	rid, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, Quantity: d(10), UnitCost: d(300)})
	r1, err := e.svc.Finalize(e.ctx, e.tn, e.user, rid)
	if err != nil {
		t.Fatal(code(err))
	}
	iid, _ := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: v, Quantity: d(4)})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, iid); err != nil {
		t.Fatal(code(err))
	}
	if err := e.svc.Cancel(e.ctx, e.tn, e.user, iid, ""); code(err) != "CANCEL_REASON_REQUIRED" {
		t.Errorf("دلیل ابطال: %v", err)
	}
	if err := e.svc.Cancel(e.ctx, e.tn, e.user, iid, "اشتباه ثبت"); err != nil {
		t.Fatal(code(err))
	}
	q, val := e.stock(v)
	var st string
	_ = e.db.QueryRow(e.ctx, `SELECT status::text FROM journal_entries WHERE source_document_id = $1`, iid.String()).Scan(&st)
	if !q.Equal(d(10)) || !val.Equal(d(3000)) || st != "voided" {
		t.Errorf("ابطال حواله: موجودی ۱۰، ارزش ۳۰۰۰، سند باطل: %s %s %s", q, val, st)
	}
	if err := e.svc.Cancel(e.ctx, e.tn, e.user, iid, "دوباره"); err != nil {
		t.Errorf("ابطال تکراری بی‌اثر: %v", err)
	}
	// سند حسابداری رسید را حسابدار قطعی کرده ← ابطال رد، بدون اثر
	if _, err := e.db.Exec(e.ctx, `UPDATE journal_entries SET status = 'final', journal_number = 900001 WHERE id = $1`, *r1.VoucherID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Cancel(e.ctx, e.tn, e.user, rid, "اصلاح"); code(err) != pc.ErrVoucherFinal {
		t.Errorf("سند حسابداری قطعی: %v", err)
	}
	var txs string
	_ = e.db.QueryRow(e.ctx, `SELECT status::text FROM inventory_transactions WHERE id = $1`, rid).Scan(&txs)
	if q, _ := e.stock(v); !q.Equal(d(10)) || txs != "finalized" || e.count(`SELECT count(*) FROM stock_movements WHERE transaction_id = $1`, rid) != 1 {
		t.Errorf("رد ابطال نباید اثری بگذارد: موجودی=%s وضعیت=%s", q, txs)
	}
}

func TestDeleteManualReceiptAndIssue(t *testing.T) {
	e := setup(t)
	e.activate("INV_R_OPENING", "INV_I_CONSUMPTION")
	v := e.product("701", domain.TrackingNone)

	receipt, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, Quantity: d(10), UnitCost: d(300)})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, receipt); err != nil {
		t.Fatal(code(err))
	}
	issue, _ := e.draft("INV_I_CONSUMPTION", domain.TransactionLineInput{VariantID: v, Quantity: d(4)})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, issue); err != nil {
		t.Fatal(code(err))
	}
	if err := e.svc.DeleteManual(e.ctx, e.tn, e.user, issue); err != nil {
		t.Fatal(code(err))
	}
	if q, _ := e.stock(v); !q.Equal(d(10)) ||
		e.count(`SELECT count(*) FROM inventory_transactions WHERE id = $1`, issue) != 0 ||
		e.count(`SELECT count(*) FROM journal_entries WHERE source_document_id = $1`, issue.String()) != 0 {
		t.Fatalf("حذف حواله باید موجودی را برگرداند و حواله و سند حسابداری را پاک کند: %s", q)
	}
	if err := e.svc.DeleteManual(e.ctx, e.tn, e.user, receipt); err != nil {
		t.Fatal(code(err))
	}
	if q, val := e.stock(v); !q.IsZero() || !val.IsZero() ||
		e.count(`SELECT count(*) FROM inventory_transactions WHERE id = $1`, receipt) != 0 ||
		e.count(`SELECT count(*) FROM journal_entries WHERE source_document_id = $1`, receipt.String()) != 0 {
		t.Fatalf("حذف رسید باید موجودی و ارزش را برگرداند و رسید و سند حسابداری را پاک کند: %s/%s", q, val)
	}
}

func TestDeleteManualGuardsAndCancelledVoucher(t *testing.T) {
	e := setup(t)
	e.activate("INV_R_OPENING")
	v := e.product("702", domain.TrackingNone)

	foreign, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, Quantity: d(1), UnitCost: d(100)})
	_, _ = e.db.Exec(e.ctx, `UPDATE inventory_transactions SET source_module = 'STORE', source_document_id = gen_random_uuid() WHERE id = $1`, foreign)
	if err := e.svc.DeleteManual(e.ctx, e.tn, e.user, foreign); code(err) != "SOURCE_OWNED" ||
		e.count(`SELECT count(*) FROM inventory_transactions WHERE id = $1`, foreign) != 1 {
		t.Fatalf("سند خودکار نباید حذف شود: %v", err)
	}

	permanent, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, Quantity: d(2), UnitCost: d(100)})
	res, err := e.svc.Finalize(e.ctx, e.tn, e.user, permanent)
	if err != nil {
		t.Fatal(code(err))
	}
	_, _ = e.db.Exec(e.ctx, `UPDATE journal_entries SET status = 'final', journal_number = 900002 WHERE id = $1`, *res.VoucherID)
	if err := e.svc.DeleteManual(e.ctx, e.tn, e.user, permanent); code(err) != pc.ErrVoucherFinal {
		t.Fatalf("سند حسابداری دائم باید حذف را متوقف کند: %v", err)
	}
	if q, _ := e.stock(v); !q.Equal(d(2)) || e.count(`SELECT count(*) FROM inventory_transactions WHERE id = $1`, permanent) != 1 {
		t.Fatalf("رد حذف سند دائم نباید اثر انبار را تغییر دهد: %s", q)
	}

	cancelled, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, Quantity: d(1), UnitCost: d(100)})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, cancelled); err != nil {
		t.Fatal(code(err))
	}
	if err := e.svc.Cancel(e.ctx, e.tn, e.user, cancelled, "آزمون"); err != nil {
		t.Fatal(code(err))
	}
	if err := e.svc.DeleteManual(e.ctx, e.tn, e.user, cancelled); err != nil {
		t.Fatal(code(err))
	}
	if e.count(`SELECT count(*) FROM inventory_transactions WHERE id = $1`, cancelled) != 0 ||
		e.count(`SELECT count(*) FROM journal_entries WHERE source_document_id = $1`, cancelled.String()) != 0 {
		t.Fatal("سند باطل‌شده و سند حسابداری باطل‌شده‌ی مرتبط باید کامل حذف شوند")
	}
}

// TestTransfer — انتقال: یک سند برای کاربر، دو سند و یک تراکنش در سیستم
func TestTransfer(t *testing.T) {
	e := setup(t)
	e.activate("INV_R_OPENING")
	var dest uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, '2', 'شعبه') RETURNING id`, e.tn).Scan(&dest); err != nil {
		t.Fatal(err)
	}
	v := e.product("800", domain.TrackingNone)
	sv := e.product("801", domain.TrackingSerial)
	// موجودی مبدأ با میانگین غیرگرد: (۳×۱۰۰ + ۳×۲۰۰) / ۶ = ۱۵۰ ؛ سپس ۱ عدد به ۱۰۱ ← میانگین ۱۴۳٫۰۰…
	for _, x := range []struct{ q, c int64 }{{3, 100}, {3, 200}, {1, 101}} {
		id, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, Quantity: d(x.q), UnitCost: d(x.c)})
		if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, id); err != nil {
			t.Fatal(code(err))
		}
	}
	sid, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: sv, Quantity: d(2), UnitCost: d(5000), Serials: []string{"T1", "T2"}})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, sid); err != nil {
		t.Fatal(code(err))
	}
	srcQ, srcV := e.stockAt(v, e.wh)

	transfer := func(dst *uuid.UUID, lines ...domain.TransactionLineInput) (uuid.UUID, error) {
		return e.svc.CreateDraft(e.ctx, e.tn, e.user, &domain.SaveTransactionInput{TypeID: e.types["INV_I_TRANSFER"], WarehouseID: e.wh,
			DestinationWarehouseID: dst, DocumentDate: day, Lines: lines})
	}
	if _, err := transfer(nil, domain.TransactionLineInput{VariantID: v, Quantity: d(1)}); code(err) != "DESTINATION_REQUIRED" {
		t.Errorf("انبار مقصد الزامی: %v", err)
	}
	if _, err := transfer(&e.wh, domain.TransactionLineInput{VariantID: v, Quantity: d(1)}); code(err) != "SAME_WAREHOUSE" {
		t.Errorf("مقصد = مبدأ: %v", err)
	}
	if _, err := e.draft("INV_R_TRANSFER_IN", domain.TransactionLineInput{VariantID: v, Quantity: d(1)}); code(err) != "SYSTEM_TRANSACTION_TYPE" {
		t.Errorf("رسید انتقال دستی ساخته نمی‌شود: %v", err)
	}
	id, err := transfer(&dest, domain.TransactionLineInput{VariantID: v, Quantity: d(4)}, domain.TransactionLineInput{VariantID: sv, Quantity: d(1), Serials: []string{"T2"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, id); err != nil {
		t.Fatal(code(err))
	}
	issue, _ := e.svc.Get(e.ctx, e.tn, id)
	if issue.PairedTransactionID == nil {
		t.Fatal("حواله‌ی انتقال باید رسید جفت داشته باشد")
	}
	rec, _ := e.svc.Get(e.ctx, e.tn, *issue.PairedTransactionID)
	aQ, aV := e.stockAt(v, e.wh)
	bQ, bV := e.stockAt(v, dest)
	moved := issue.Lines[0].TotalCost
	if rec.Status != domain.TxFinalized || rec.WarehouseID != dest || !rec.Lines[0].TotalCost.Equal(moved) ||
		!bQ.Equal(d(4)) || !bV.Equal(moved) || !aQ.Equal(srcQ.Sub(d(4))) || !aV.Add(bV).Equal(srcV) {
		t.Errorf("ارزش باید دقیقاً منتقل شود: مبدأ %s/%s مقصد %s/%s منتقل %s کل قبل %s", aQ, aV, bQ, bV, moved, srcV)
	}
	var st string
	var whOK bool
	_ = e.db.QueryRow(e.ctx, `SELECT status::text, warehouse_id = $2 FROM inventory_serials WHERE tenant_id = $1 AND serial_number = 'T2'`, e.tn, dest).Scan(&st, &whOK)
	if st != "available" || !whOK {
		t.Errorf("سریال باید به مقصد جابه‌جا شود: %s %v", st, whOK)
	}
	if err := e.svc.Cancel(e.ctx, e.tn, e.user, rec.ID, "x"); code(err) != "CANCEL_VIA_TRANSFER" {
		t.Errorf("رسید انتقال جدا باطل نمی‌شود: %v", err)
	}
	if err := e.svc.Cancel(e.ctx, e.tn, e.user, id, "اشتباه"); err != nil {
		t.Fatal(code(err))
	}
	aQ2, aV2 := e.stockAt(v, e.wh)
	bQ2, _ := e.stockAt(v, dest)
	_ = e.db.QueryRow(e.ctx, `SELECT status::text, warehouse_id = $2 FROM inventory_serials WHERE tenant_id = $1 AND serial_number = 'T2'`, e.tn, e.wh).Scan(&st, &whOK)
	rec, _ = e.svc.Get(e.ctx, e.tn, rec.ID)
	if !aQ2.Equal(srcQ) || !aV2.Equal(srcV) || !bQ2.IsZero() || st != "available" || !whOK || rec.Status != domain.TxCancelled {
		t.Errorf("ابطال انتقال هر دو سند را برمی‌گرداند: مبدأ %s/%s مقصد %s سریال %s/%v رسید %s", aQ2, aV2, bQ2, st, whOK, rec.Status)
	}
	if err := e.svc.DeleteManual(e.ctx, e.tn, e.user, id); err != nil {
		t.Fatal(code(err))
	}
	if e.count(`SELECT count(*) FROM inventory_transactions WHERE id IN ($1, $2)`, id, rec.ID) != 0 ||
		e.count(`SELECT count(*) FROM journal_entries WHERE source_document_id IN ($1, $2)`, id.String(), rec.ID.String()) != 0 {
		t.Fatal("حذف انتقال دستی باید حواله، رسید مقصد و اسناد حسابداری هر دو را حذف کند")
	}
}

func (e *env) stockAt(v, wh uuid.UUID) (qty, value decimal.Decimal) {
	_ = e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(quantity), 0), COALESCE(SUM(total_value), 0) FROM stock_items WHERE variant_id = $1 AND warehouse_id = $2`, v, wh).Scan(&qty, &value)
	return
}

// TestEveryTypePosts — هر نوع عملیات دارای حسابداری، با شرایط درست، سند معتبر
// می‌سازد؛ و همه‌ی قالب‌های فعال از اعتبارسنج خود موتور می‌گذرند. پیش‌فرض‌های
// سیستم باید بی‌نقص قابل استفاده باشند، نه فقط «ساخته شده».
func TestEveryTypePosts(t *testing.T) {
	e := setup(t)
	admin := posting.NewAdmin(accrepo.NewPostingRepo(e.db), e.engine)
	rows, _ := e.db.Query(e.ctx, `SELECT d.id, d.code FROM posting_document_types d WHERE d.status = 'active'`)
	type dt struct {
		id   uuid.UUID
		code string
	}
	var active []dt
	for rows.Next() {
		var x dt
		_ = rows.Scan(&x.id, &x.code)
		active = append(active, x)
	}
	rows.Close()
	for _, x := range active {
		if issues, err := admin.Validate(e.ctx, x.id); err != nil || len(issues) > 0 {
			t.Errorf("قالب %s نامعتبر: %v %+v", x.code, err, issues)
		}
	}

	// طرف مقابل: تفصیلی شخص (Inventory → Accounting)؛ پروژه؛ مراکز هزینه‌ی تولیدی و غیرتولیدی
	var partyDetail, project, prodCC, adminCC uuid.UUID
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.db.QueryRow(e.ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, '1100099', 'تأمین‌کننده‌ی آزمون') RETURNING id`, e.tn).Scan(&partyDetail))
	must(e.db.QueryRow(e.ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 51, '5100099', 'پروژه‌ی آزمون') RETURNING id`, e.tn).Scan(&project))
	must(e.db.QueryRow(e.ctx, `SELECT id FROM cost_centers WHERE tenant_id = $1 AND center_type = 'production' LIMIT 1`, e.tn).Scan(&prodCC))
	must(e.db.QueryRow(e.ctx, `SELECT id FROM cost_centers WHERE tenant_id = $1 AND center_type = 'non_production' LIMIT 1`, e.tn).Scan(&adminCC))

	v := e.product("900", domain.TrackingNone)
	stock, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, Quantity: d(1000), UnitCost: d(100)})
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, stock); err != nil {
		t.Fatalf("موجودی اول دوره: %s", code(err))
	}
	trows, _ := e.db.Query(e.ctx, `SELECT t.code, t.title, t.requires_counterparty, t.requires_project, t.requires_cost_center, d.code
	                               FROM inventory_transaction_types t JOIN posting_document_types d ON d.id = t.accounting_document_type_id
	                              WHERE t.requires_accounting AND t.is_active AND NOT t.is_system AND NOT t.requires_destination_warehouse ORDER BY t.code`)
	type it struct {
		code, title, doc string
		cp, prj, cc      bool
	}
	var types []it
	for trows.Next() {
		var x it
		_ = trows.Scan(&x.code, &x.title, &x.cp, &x.prj, &x.cc, &x.doc)
		types = append(types, x)
	}
	trows.Close()
	if len(types) < 20 {
		t.Fatalf("انواع دارای حسابداری کمتر از انتظار: %d", len(types))
	}
	for _, x := range types {
		in := &domain.SaveTransactionInput{TypeID: e.types[x.code], WarehouseID: e.wh, DocumentDate: day,
			Lines: []domain.TransactionLineInput{{VariantID: v, Quantity: d(1), UnitCost: d(100)}}}
		if x.cp {
			in.CounterpartyDetailID = &partyDetail
		}
		if x.prj {
			in.ProjectDetailID = &project
		}
		if x.cc {
			// قالب‌های نیمه‌ساخته روی حساب‌های تولیدی‌اند؛ بقیه هر نوع مرکز
			in.CostCenterID = &adminCC
			if x.doc == "SEMIFINISHED_RECEIPT" || x.doc == "SEMIFINISHED_ISSUE" {
				in.CostCenterID = &prodCC
			}
		}
		id, err := e.svc.CreateDraft(e.ctx, e.tn, e.user, in)
		if err != nil {
			t.Errorf("%s «%s»: پیش‌نویس: %s", x.code, x.title, code(err))
			continue
		}
		res, err := e.svc.Finalize(e.ctx, e.tn, e.user, id)
		if err != nil {
			t.Errorf("%s «%s» ← %s: %s", x.code, x.title, x.doc, code(err))
			continue
		}
		var lines int
		var debit, credit decimal.Decimal
		_ = e.db.QueryRow(e.ctx, `SELECT count(*), COALESCE(SUM(debit), 0), COALESCE(SUM(credit), 0) FROM journal_lines WHERE entry_id = $1`, *res.VoucherID).Scan(&lines, &debit, &credit)
		if lines < 2 || !debit.Equal(credit) || !debit.Equal(d(100)) {
			t.Errorf("%s: سند نامتوازن یا ناقص: ردیف=%d بدهکار=%s بستانکار=%s", x.code, lines, debit, credit)
		}
	}
	// فروش، برگشت از فروش، برگشت از خرید: بدون سند انبار
	for _, c := range []string{"INV_I_SALE", "INV_R_SALES_RETURN", "INV_I_PURCHASE_RETURN"} {
		id, err := e.svc.CreateDraft(e.ctx, e.tn, e.user, &domain.SaveTransactionInput{TypeID: e.types[c], WarehouseID: e.wh, DocumentDate: day,
			CounterpartyDetailID: &partyDetail, Lines: []domain.TransactionLineInput{{VariantID: v, Quantity: d(1), UnitCost: d(100)}}})
		if err != nil {
			t.Errorf("%s: %s", c, code(err))
			continue
		}
		if res, err := e.svc.Finalize(e.ctx, e.tn, e.user, id); err != nil || res.VoucherID != nil {
			t.Errorf("%s باید بدون سند حسابداری قطعی شود: %v %v", c, code(err), res)
		}
	}
}

// TestVoucherVisibleInJournal — سند حسابداری رسید و حواله در فهرست و جزئیات
// اسناد حسابداری (همان مسیرهای API حسابداری) دیده می‌شود
func TestVoucherVisibleInJournal(t *testing.T) {
	e := setup(t)
	v := e.product("950", domain.TrackingNone)
	id, _ := e.draft("INV_R_OPENING", domain.TransactionLineInput{VariantID: v, Quantity: d(5), UnitCost: d(400)})
	res, err := e.svc.Finalize(e.ctx, e.tn, e.user, id)
	if err != nil || res.VoucherID == nil {
		t.Fatalf("قطعی‌سازی: %v", code(err))
	}
	jr := accrepo.NewJournalRepo(e.db)
	got, err := journal.NewGetUseCase(jr).Execute(e.ctx, e.tn, *res.VoucherID)
	if err != nil || got == nil || len(got.Lines) < 2 {
		t.Errorf("جزئیات سند حسابداری: %v %+v", err, got)
	}
	if got != nil && (!got.IsEngineGenerated() || got.PostingDocumentTypeTitle == "" || got.SourceModule != "INVENTORY" || got.SourceDocumentID != id.String()) {
		t.Errorf("هویت سند خودکار در جزئیات: خودکار=%v عنوان=%q ماژول=%q مدرک=%q", got.IsEngineGenerated(), got.PostingDocumentTypeTitle, got.SourceModule, got.SourceDocumentID)
	}
	var fy uuid.UUID
	_ = e.db.QueryRow(e.ctx, `SELECT fiscal_year_id FROM journal_entries WHERE id = $1`, *res.VoucherID).Scan(&fy)
	list, total, err := journal.NewListUseCase(jr).Execute(e.ctx, e.tn, accdomain.JournalFilter{FiscalYearID: &fy}, 1, 50)
	found := false
	for _, j := range list {
		if j.ID == *res.VoucherID {
			found = true
		}
	}
	if err != nil || !found {
		t.Errorf("سند در فهرست اسناد حسابداری نیست: err=%v total=%d", err, total)
	}
}

// TestReviseAndJournalEdits — ویرایش رسید/حواله‌ی قطعی با ثبت مجدد سند حسابداری
// (همان سند، همان شماره، نسخه‌ی بالاتر)، کنترل موجودی روی وضعیت نهایی، و
// ویرایش/حذف سند خودکار در حسابداری فقط با تأیید صریح
func TestReviseAndJournalEdits(t *testing.T) {
	e := setup(t)
	v := e.product("960", domain.TrackingNone)
	in := func(typ string, qty, cost int64) *domain.SaveTransactionInput {
		return &domain.SaveTransactionInput{TypeID: e.types[typ], WarehouseID: e.wh, DocumentDate: day, CostCenterID: &e.cc,
			Lines: []domain.TransactionLineInput{{VariantID: v, Quantity: d(qty), UnitCost: d(cost)}}}
	}
	voucher := func(id uuid.UUID) (vid uuid.UUID, num int, total decimal.Decimal, rev int64, status string) {
		_ = e.db.QueryRow(e.ctx, `SELECT id, document_number, total_debit, COALESCE(source_revision, 0), status::text FROM journal_entries
		                          WHERE source_document_id = $1 AND deleted_at IS NULL AND status <> 'voided'`, id.String()).Scan(&vid, &num, &total, &rev, &status)
		return
	}
	rid, _ := e.svc.CreateDraft(e.ctx, e.tn, e.user, in("INV_R_OPENING", 10, 100))
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, rid); err != nil {
		t.Fatal(code(err))
	}
	iid, _ := e.svc.CreateDraft(e.ctx, e.tn, e.user, in("INV_I_CONSUMPTION", 4, 0))
	if _, err := e.svc.Finalize(e.ctx, e.tn, e.user, iid); err != nil {
		t.Fatal(code(err))
	}
	v1, n1, _, _, _ := voucher(rid)

	// رسید ۱۰ ← ۱۲ (۴ تا قبلاً خارج شده): موقتاً منفی، نهایی ۸ ✓؛ همان سند حسابداری با نسخه‌ی ۲
	if err := e.svc.Save(e.ctx, e.tn, e.user, rid, in("INV_R_OPENING", 12, 100)); err != nil {
		t.Fatalf("ویرایش رسید قطعی: %s", code(err))
	}
	q, _ := e.stock(v)
	v2, n2, total, rev, st := voucher(rid)
	if !q.Equal(d(8)) || v2 != v1 || n2 != n1 || !total.Equal(d(1200)) || rev != 2 || st != "temp" {
		t.Errorf("ثبت مجدد: موجودی %s (۸)، سند %v=%v شماره %d=%d، مبلغ %s (۱۲۰۰)، نسخه %d (۲)، وضعیت %s", q, v2, v1, n2, n1, total, rev, st)
	}
	if c := e.count(`SELECT count(*) FROM stock_movements WHERE transaction_id = $1`, rid); c != 1 {
		t.Errorf("کاردکس فقط نسخه‌ی جاری رسید را دارد: %d حرکت", c)
	}
	// رسید ← ۲: نهایی ۲ − ۴ = منفی ← رد، بدون هیچ اثر
	if err := e.svc.Save(e.ctx, e.tn, e.user, rid, in("INV_R_OPENING", 2, 100)); code(err) != "INSUFFICIENT_STOCK" {
		t.Errorf("ویرایشی که موجودی نهایی را منفی کند: %v", err)
	}
	if q, _ := e.stock(v); !q.Equal(d(8)) {
		t.Errorf("رد ویرایش نباید اثری بگذارد: %s", q)
	}
	if _, _, total, _, _ := voucher(rid); !total.Equal(d(1200)) {
		t.Errorf("سند حسابداری پس از رد ویرایش دست نخورد: %s", total)
	}

	// حسابداری: بدون تأیید ← رد با پیام سند اتوماتیک؛ با تأیید ← حذف
	jr := accrepo.NewJournalRepo(e.db)
	del := journal.NewSoftDeleteUseCase(jr, accrepo.NewFiscalYearRepo(e.db), accrepo.NewAuditLogRepo(e.db))
	if err := del.Execute(e.ctx, journal.SoftDeleteInput{TenantID: e.tn, EntryID: v1, UserID: e.user, Reason: "حذف آزمایشی سند"}); code(err) != journal.ErrAutoVoucherConfirm {
		t.Errorf("حذف سند خودکار بدون تأیید: %v", err)
	}
	if err := del.Execute(journal.WithAutoVoucherConfirmed(e.ctx), journal.SoftDeleteInput{TenantID: e.tn, EntryID: v1, UserID: e.user, Reason: "حذف آزمایشی سند"}); err != nil {
		t.Fatalf("حذف سند خودکار با تأیید: %v", err)
	}
	// سند حذف‌شده: ویرایش رسید سند تازه می‌سازد
	if err := e.svc.Save(e.ctx, e.tn, e.user, rid, in("INV_R_OPENING", 11, 100)); err != nil {
		t.Fatalf("ویرایش پس از حذف سند حسابداری: %s", code(err))
	}
	if v3, _, total, _, _ := voucher(rid); v3 == uuid.Nil || v3 == v1 || !total.Equal(d(1100)) {
		t.Errorf("پس از حذف دستی، ثبت مجدد سند تازه می‌سازد: %v %s", v3, total)
	}
	// سند دائم‌شده: ویرایش رد، بدون اثر
	v4, _, _, _, _ := voucher(rid)
	_, _ = e.db.Exec(e.ctx, `UPDATE journal_entries SET status = 'final', journal_number = 900002 WHERE id = $1`, v4)
	if err := e.svc.Save(e.ctx, e.tn, e.user, rid, in("INV_R_OPENING", 13, 100)); err == nil {
		t.Error("ویرایش با سند حسابداری دائم باید رد شود")
	}
	if q, _ := e.stock(v); !q.Equal(d(7)) {
		t.Errorf("رد ویرایش (سند دائم) نباید اثری بگذارد: موجودی %s (۷)", q)
	}
}

// TestActiveFiscalYearDate — برگه‌ی انبار فقط با تاریخی در محدوده‌ی دوره مالی فعال
// ثبت می‌شود؛ سندش هم در همان دوره و در فهرست اسناد حسابداری همان دوره است.
func TestActiveFiscalYearDate(t *testing.T) {
	e := setup(t)
	var fy1405, fy1404 uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM fiscal_years WHERE tenant_id = $1 AND $2::date BETWEEN start_date AND end_date`, e.tn, day).Scan(&fy1405); err != nil {
		t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۴', '2025-03-21', '2026-03-20') RETURNING id`, e.tn).Scan(&fy1404); err != nil {
		t.Fatal(err)
	}
	v := e.product("960", domain.TrackingNone)
	in := func(fy uuid.UUID, date time.Time) *domain.SaveTransactionInput {
		return &domain.SaveTransactionInput{TypeID: e.types["INV_R_OPENING"], WarehouseID: e.wh, DocumentDate: date, FiscalYearID: fy, CostCenterID: &e.cc,
			Lines: []domain.TransactionLineInput{{VariantID: v, Quantity: d(2), UnitCost: d(100)}}}
	}
	outside := time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC) // در ۱۴۰۴
	if _, err := e.svc.CreateDraft(e.ctx, e.tn, e.user, in(fy1405, outside)); code(err) != "DATE_OUTSIDE_FISCAL_YEAR" {
		t.Errorf("تاریخ بیرون از دوره مالی فعال باید رد شود: %v", code(err))
	}
	id, err := e.svc.CreateDraft(e.ctx, e.tn, e.user, in(fy1405, day))
	if err != nil {
		t.Fatalf("تاریخ درون دوره: %v", code(err))
	}
	if err := e.svc.UpdateDraft(e.ctx, e.tn, e.user, id, in(fy1405, outside)); code(err) != "DATE_OUTSIDE_FISCAL_YEAR" {
		t.Errorf("ویرایش به تاریخ بیرون از دوره باید رد شود: %v", code(err))
	}
	res, err := e.svc.Finalize(e.ctx, e.tn, e.user, id)
	if err != nil || res.VoucherID == nil {
		t.Fatalf("قطعی‌سازی: %v", code(err))
	}
	// سند در فهرست اسناد حسابداری همان دوره مالی فعال
	list, _, err := accrepo.NewJournalRepo(e.db).List(e.ctx, e.tn, accdomain.JournalFilter{FiscalYearID: &fy1405}, 1, 100)
	found := false
	for _, j := range list {
		found = found || j.ID == *res.VoucherID
	}
	if err != nil || !found {
		t.Errorf("سند برگه باید در فهرست اسناد دوره‌ی فعال باشد: %v", err)
	}
	_, _ = e.db.Exec(e.ctx, `UPDATE fiscal_years SET status = 'closed' WHERE id = $1`, fy1404)
	if _, err := e.svc.CreateDraft(e.ctx, e.tn, e.user, in(fy1404, outside)); code(err) != "FISCAL_YEAR_CLOSED" {
		t.Errorf("دوره مالی بسته: %v", code(err))
	}
}
