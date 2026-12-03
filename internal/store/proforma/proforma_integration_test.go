package proforma_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/internal/store/proforma"
	"github.com/saas-accounting/backend/internal/store/purchase"
	"github.com/saas-accounting/backend/internal/store/sale"
	taxmoadian "github.com/saas-accounting/backend/internal/taxsystem/moadian"
	"github.com/shopspring/decimal"
)

type env struct {
	t            *testing.T
	ctx          context.Context
	db           *pgxpool.Pool
	pf           *proforma.Manager
	s            *sale.Manager
	p            *purchase.Manager
	tn, user, fy uuid.UUID
	party        uuid.UUID
	w1, w2, unit uuid.UUID
	g1, g2, svc  uuid.UUID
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

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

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
	engine := posting.NewEngine(accrepo.NewPostingRepo(db))
	inv := transactions.NewService(db, engine)
	e := &env{t: t, ctx: ctx, db: db, pf: proforma.NewManager(db, detailactivity.NewReader(db)),
		s: sale.NewManager(db, inv, engine, detailactivity.NewReader(db), taxmoadian.NewRegistry()),
		p: purchase.NewManager(db, inv, engine, detailactivity.NewReader(db))}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('پیش‌فاکتور', $1, $2) RETURNING id`, "pf"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&e.fy))
	var detail uuid.UUID
	must(db.QueryRow(ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, '1190001', 'مشتری') RETURNING id`, e.tn).Scan(&detail))
	must(db.QueryRow(ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id) VALUES ($1, '1', 'مشتری A', 'buyer_seller', $2) RETURNING id`, e.tn, detail).Scan(&e.party))
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, 'A', 'انبار A', TRUE) RETURNING id`, e.tn).Scan(&e.w1))
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, 'B', 'انبار B') RETURNING id`, e.tn).Scan(&e.w2))
	must(db.QueryRow(ctx, `SELECT id FROM units WHERE tenant_id = $1 AND name = 'عدد'`, e.tn).Scan(&e.unit))
	e.g1, e.g2 = e.product("G1", "کالای A"), e.product("G2", "کالای B")
	must(db.QueryRow(ctx, `INSERT INTO services (tenant_id, code, description, unit_price, unit) VALUES ($1, '1', 'خدمت C', 1000, 'مورد') RETURNING id`, e.tn).Scan(&e.svc))
	return e
}

func (e *env) product(code, name string) uuid.UUID {
	var variant uuid.UUID
	if err := e.db.QueryRow(e.ctx, `
		WITH p AS (INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active, tax_profile_id)
		           VALUES ($1, $2, $3, 'goods', $4, 'simple', 'none', TRUE,
		             (SELECT id FROM tax_profiles WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1)) RETURNING id),
		     u AS (INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active) SELECT $1, id, $4, 1, TRUE, TRUE FROM p RETURNING product_id)
		INSERT INTO product_variants (tenant_id, product_id, is_default, is_active) SELECT $1, product_id, TRUE, TRUE FROM u RETURNING id`,
		e.tn, code, name, e.unit).Scan(&variant); err != nil {
		e.t.Fatal(err)
	}
	return variant
}

func goods(v, wh uuid.UUID, qty, price string) invoicing.LineInput {
	return invoicing.LineInput{LineType: invoicing.LineGoods, VariantID: &v, WarehouseID: &wh, Quantity: dec(qty), UnitPrice: dec(price)}
}

func (e *env) service(qty, price string) invoicing.LineInput {
	s := e.svc
	return invoicing.LineInput{LineType: invoicing.LineService, ServiceID: &s, Quantity: dec(qty), UnitPrice: dec(price)}
}

func (e *env) input(vat bool, lines ...invoicing.LineInput) *proforma.Input {
	return &proforma.Input{InvoiceDate: "2026-07-01", ValidUntil: "2099-01-01", PartyID: e.party, SettlementType: invoicing.SettleMixed,
		VATEnabled: vat, Lines: lines}
}

// effects — شمار اثرهای عملیاتی شرکت: اسناد حسابداری، اسناد انبار، حرکت موجودی، صف مالیاتی
func (e *env) effects() [4]int {
	var out [4]int
	for i, q := range []string{
		`SELECT count(*) FROM journal_entries WHERE tenant_id = $1`,
		`SELECT count(*) FROM inventory_transactions WHERE tenant_id = $1`,
		`SELECT count(*) FROM stock_movements WHERE tenant_id = $1`,
		`SELECT count(*) FROM tax_submissions WHERE tenant_id = $1`,
	} {
		if err := e.db.QueryRow(e.ctx, q, e.tn).Scan(&out[i]); err != nil {
			e.t.Fatal(err)
		}
	}
	return out
}

func (e *env) saleFrom(pf *proforma.Proforma) *sale.Input {
	in := &sale.Input{FiscalYearID: e.fy, InvoiceDate: "2026-07-05", PartyID: pf.PartyID, SettlementType: pf.SettlementType,
		DefaultWarehouseID: &e.w1, VATEnabled: pf.VATEnabled, SourceProformaID: &pf.ID}
	for i, l := range pf.Lines {
		var wh *uuid.UUID
		if l.LineType == invoicing.LineGoods { // انبار در فاکتور فروش: پیش‌فرض فروش، ردیف دوم انبار B
			wh = &e.w1
			if i == 1 {
				wh = &e.w2
			}
		}
		in.Lines = append(in.Lines, invoicing.LineInput{LineType: l.LineType, VariantID: l.VariantID, WarehouseID: wh, UnitID: l.UnitID,
			ServiceID: l.ServiceID, Quantity: l.Quantity, UnitPrice: l.UnitPrice, DiscountMode: invoicing.DiscountByAmount, DiscountAmount: l.DiscountAmount})
	}
	return in
}

func TestProformaNoEffectsAndCalculations(t *testing.T) {
	e := setup(t)
	e.p.Create(e.ctx, e.tn, e.user, &purchase.Input{FiscalYearID: e.fy, InvoiceDate: "2026-06-01", PartyID: e.party, SettlementType: invoicing.SettleCredit,
		Lines: []invoicing.LineInput{goods(e.g1, e.w1, "2", "100")}}) // موجودی ۲
	before := e.effects()
	// کالا در A، کالا در B (پیش‌فرض عوض شده)، خدمت؛ مقدار ۱۰ با موجودی ۲ ← مجاز
	pf, err := e.pf.Create(e.ctx, e.tn, e.user, e.input(true, goods(e.g1, e.w1, "10", "1000"), goods(e.g2, e.w2, "1", "500"), e.service("1", "1000")))
	if err != nil {
		t.Fatalf("ثبت پیش‌فاکتور: %v", code(err))
	}
	if after := e.effects(); after != before {
		t.Errorf("پیش‌فاکتور نباید اثری داشته باشد (سند/انبار/حرکت/مالیات): پیش %v پس %v", before, after)
	}
	if pf.Lines[0].WarehouseID != nil || pf.Lines[1].WarehouseID != nil || pf.Lines[2].WarehouseID != nil {
		t.Error("پیش‌فاکتور انبار ندارد (حتی اگر ارسال شود، نادیده گرفته می‌شود)")
	}
	// مالیات از پیکربندی (پروفایل پیش‌فرض ۱۰٪) — فقط محاسبه
	if !pf.VATTotal.Equal(dec("1150")) || !pf.FinalAmount.Equal(dec("12650")) {
		t.Errorf("مالیات پیشنهادی: vat=%s final=%s", pf.VATTotal, pf.FinalAmount)
	}
	nov, _ := e.pf.Create(e.ctx, e.tn, e.user, e.input(false, e.service("1", "1000")))
	if !nov.VATTotal.IsZero() {
		t.Error("بدون مالیات ← صفر")
	}
	// اضافات/کسورات درصدی از خالص ردیف‌ها (بدون مرکب)
	x := e.input(false, e.service("2", "1000"))
	x.Charges = []invoicing.ChargeInput{{Kind: invoicing.Addition, CalcType: invoicing.Percentage, Percent: dec("10")},
		{Kind: invoicing.Addition, CalcType: invoicing.Percentage, Percent: dec("10")}, {Kind: invoicing.Deduction, CalcType: invoicing.Fixed, Amount: dec("100")}}
	if c, err := e.pf.Create(e.ctx, e.tn, e.user, x); err != nil || !c.FinalAmount.Equal(dec("2300")) {
		t.Errorf("اضافات/کسورات: %v %v", code(err), c)
	}
	// تاریخ اعتبار پیش از تاریخ پیش‌فاکتور
	bad := e.input(false, e.service("1", "1"))
	bad.ValidUntil = "2026-06-30"
	if _, err := e.pf.Create(e.ctx, e.tn, e.user, bad); code(err) != "PROFORMA_VALID_UNTIL_BEFORE_DATE" {
		t.Errorf("اعتبار پیش از تاریخ: %v", code(err))
	}
	// ویرایش و حذف هم بی‌اثر
	in := e.input(true, goods(e.g1, e.w2, "3", "900"))
	if _, err := e.pf.Update(e.ctx, e.tn, e.user, pf.ID, in); err != nil {
		t.Fatal(code(err))
	}
	if _, err := e.pf.Delete(e.ctx, e.tn, pf.ID); err != nil {
		t.Fatal(code(err))
	}
	if after := e.effects(); after != before {
		t.Errorf("ویرایش/حذف پیش‌فاکتور اثر داشت: %v → %v", before, after)
	}
	// انقضا محاسباتی + فیلتر
	old := e.input(false, e.service("1", "1"))
	old.InvoiceDate, old.ValidUntil = "2026-04-01", "2026-04-10"
	exp, _ := e.pf.Create(e.ctx, e.tn, e.user, old)
	if !exp.Expired || nov.Expired {
		t.Error("انقضا: valid_until < امروز ← منقضی")
	}
	q, err := listquery.Parse(map[string][]string{"f.validity.in": {"expired"}}, proforma.ListSpec)
	if err != nil {
		t.Fatal(code(err))
	}
	if list, total, err := e.pf.List(e.ctx, e.tn, q, "", nil); err != nil || total != 1 || list[0].ID != exp.ID {
		t.Errorf("فیلتر منقضی: %v total=%d", err, total)
	}
}

func TestProformaConversion(t *testing.T) {
	e := setup(t)
	pf, err := e.pf.Create(e.ctx, e.tn, e.user, e.input(true, goods(e.g1, e.w1, "2", "1000"), goods(e.g2, e.w2, "1", "500"), e.service("1", "1000")))
	if err != nil {
		t.Fatal(code(err))
	}
	before := e.effects()
	// تبدیل = ثبت فاکتور فروش با روند عادی فروش (حواله‌ها، یک سند)؛ تاریخ فروش جدا از پیش‌فاکتور
	s, err := e.s.Create(e.ctx, e.tn, e.user, e.saleFrom(pf))
	if err != nil {
		t.Fatalf("تبدیل: %v", code(err))
	}
	after := e.effects()
	if after[0] != before[0]+1 || after[1] != before[1]+2 || s.SourceProformaID == nil || *s.SourceProformaID != pf.ID {
		t.Errorf("فروش تبدیل‌شده باید روند عادی فروش را داشته باشد (۱ سند، ۲ حواله): %v → %v", before, after)
	}
	if s.InvoiceDate.Format("2006-01-02") != "2026-07-05" || len(s.Lines) != 3 || !s.VATTotal.Equal(dec("350")) {
		t.Errorf("داده‌ی منتقل‌شده: %+v", s)
	}
	got, _ := e.pf.Get(e.ctx, e.tn, pf.ID)
	if got.ConvertedSaleID == nil || *got.ConvertedSaleID != s.ID {
		t.Error("پیوند پیش‌فاکتور ← فاکتور فروش (از رابطه)")
	}
	// تبدیل دوم رد
	if _, err := e.s.Create(e.ctx, e.tn, e.user, e.saleFrom(pf)); code(err) != "SALE_PROFORMA_ALREADY_CONVERTED" {
		t.Errorf("تبدیل دوم: %v", code(err))
	}
	// تبدیل‌شده: ویرایش و حذف رد (فقط مشاهده/چاپ)
	if _, err := e.pf.Update(e.ctx, e.tn, e.user, pf.ID, e.input(false, e.service("1", "1"))); code(err) != "PROFORMA_CONVERTED" {
		t.Errorf("ویرایش تبدیل‌شده: %v", code(err))
	}
	if _, err := e.pf.Delete(e.ctx, e.tn, pf.ID); code(err) != "PROFORMA_CONVERTED" {
		t.Errorf("حذف تبدیل‌شده: %v", code(err))
	}
	// تبدیل هم‌زمان (دو درخواست موازی) ← فقط یک فاکتور فروش
	pf2, _ := e.pf.Create(e.ctx, e.tn, e.user, e.input(false, e.service("1", "1000")))
	var wg sync.WaitGroup
	var ok, conflict int
	var mu sync.Mutex
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.s.Create(e.ctx, e.tn, e.user, e.saleFrom(pf2))
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				ok++
			} else if code(err) == "SALE_PROFORMA_ALREADY_CONVERTED" {
				conflict++
			} else {
				t.Errorf("خطای غیرمنتظره: %v", code(err))
			}
		}()
	}
	wg.Wait()
	if ok != 1 || conflict != 1 || e.count(pf2.ID) != 1 {
		t.Errorf("تبدیل هم‌زمان: موفق=%d رد=%d", ok, conflict)
	}
	// منقضی هم قابل تبدیل (فقط هشدار در رابط)
	old := e.input(false, e.service("1", "1000"))
	old.InvoiceDate, old.ValidUntil = "2026-04-01", "2026-04-02"
	pf3, _ := e.pf.Create(e.ctx, e.tn, e.user, old)
	if _, err := e.s.Create(e.ctx, e.tn, e.user, e.saleFrom(pf3)); err != nil {
		t.Errorf("تبدیل منقضی: %v", code(err))
	}
	// پیش‌فاکتور شرکت دیگر ← رد
	var other uuid.UUID
	_ = e.db.QueryRow(e.ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('دیگر', $1, $2) RETURNING id`, "po"+uuid.NewString()[:8], e.user).Scan(&other)
	foreign := e.saleFrom(pf3)
	f := uuid.New()
	foreign.SourceProformaID = &f
	if _, err := e.s.Create(e.ctx, e.tn, e.user, foreign); code(err) != "SALE_PROFORMA_INVALID" {
		t.Errorf("پیش‌فاکتور ناموجود/شرکت دیگر: %v", code(err))
	}
}

func (e *env) count(pfID uuid.UUID) (n int) {
	_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM sale_invoices WHERE source_proforma_id = $1`, pfID).Scan(&n)
	return
}
