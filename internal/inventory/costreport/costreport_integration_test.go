package costreport_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/costreport"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/invtest"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/inventory/usecase/warehouses"
	"github.com/shopspring/decimal"
)

type env struct {
	t            *testing.T
	ctx          context.Context
	db           *pgxpool.Pool
	svc          *transactions.Service
	core         *costreport.Core
	tn, user, cp uuid.UUID
	w1, w2       uuid.UUID
	cc           *uuid.UUID
	cat          *catalog.Service
	catRepo      domain.CatalogRepository
}

func d(n int64) decimal.Decimal { return decimal.NewFromInt(n) }
func day(n int) time.Time       { return time.Date(2026, 6, n, 0, 0, 0, 0, time.UTC) }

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
	e := &env{t: t, ctx: ctx, db: db, svc: transactions.NewService(db, invtest.NoopPoster{}), core: costreport.New(db)}
	e.must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	e.must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('بهای انبار', $1, $2) RETURNING id`, "cr-"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	_, err = db.Exec(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20')`, e.tn)
	e.must(err)
	whUC := warehouses.NewCRUDUseCase(repository.NewWarehouseRepo(db))
	a, err := whUC.Create(ctx, &domain.CreateWarehouseInput{TenantID: e.tn, Name: "مرکزی"})
	e.must(err)
	b, err := whUC.Create(ctx, &domain.CreateWarehouseInput{TenantID: e.tn, Name: "شعبه"})
	e.must(err)
	e.w1, e.w2 = a.ID, b.ID
	var cc uuid.UUID
	if db.QueryRow(ctx, `SELECT id FROM cost_centers WHERE tenant_id = $1 AND center_type = 'non_production' ORDER BY name LIMIT 1`, e.tn).Scan(&cc) == nil {
		e.cc = &cc
	}
	e.must(db.QueryRow(ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, '1190001', 'طرف مقابل') RETURNING id`, e.tn).Scan(&e.cp))
	e.catRepo = repository.NewCatalogRepo(db)
	e.cat = catalog.NewService(e.catRepo)
	return e
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) product(code, name string) uuid.UUID {
	u, err := e.catRepo.UnitByName(e.ctx, e.tn, "عدد")
	e.must(err)
	pid, err := e.cat.CreateProduct(e.ctx, e.tn, &domain.SaveProductInput{Code: code, Name: name, ProductType: domain.ProductTypeGoods, BaseUnitID: u.ID,
		StructureType: domain.StructureSimple, TrackingType: domain.TrackingNone, IsActive: true})
	e.must(err)
	v, err := e.catRepo.DefaultVariantID(e.ctx, e.tn, pid)
	e.must(err)
	return v
}

type line struct {
	v          uuid.UUID
	qty, cost  int64
	costSource *uuid.UUID
}

// doc — سند قطعی واقعی از سرویس انبار؛ شناسه‌ی سند و شناسه‌ی ردیف‌ها
func (e *env) doc(code string, wh uuid.UUID, date time.Time, dest *uuid.UUID, draft bool, lines ...line) (uuid.UUID, []uuid.UUID) {
	e.t.Helper()
	typeID, err := e.svc.TypeID(e.ctx, code)
	e.must(err)
	in := &domain.SaveTransactionInput{TypeID: typeID, WarehouseID: wh, DocumentDate: date, DestinationWarehouseID: dest, CostCenterID: e.cc}
	if code == "INV_R_SALES_RETURN" || code == "INV_I_PURCHASE_RETURN" {
		in.CounterpartyDetailID = &e.cp
	}
	for _, l := range lines {
		in.Lines = append(in.Lines, domain.TransactionLineInput{VariantID: l.v, Quantity: d(l.qty), UnitCost: d(l.cost), CostSourceLineID: l.costSource})
	}
	id, err := e.svc.CreateDraft(e.ctx, e.tn, e.user, in)
	if err != nil {
		e.t.Fatalf("سند %s: %v", code, err)
	}
	if !draft {
		if err := e.svc.FinalizeDraft(e.ctx, e.tn, e.user, id); err != nil {
			e.t.Fatalf("قطعی‌سازی %s: %v", code, err)
		}
	}
	tx, err := e.svc.Get(e.ctx, e.tn, id)
	e.must(err)
	var ids []uuid.UUID
	for _, l := range tx.Lines {
		ids = append(ids, l.ID)
	}
	return id, ids
}

func (e *env) card(m costreport.Method, f costreport.Filter) map[uuid.UUID]*costreport.CardRow {
	e.t.Helper()
	rows, _, err := e.core.StockCard(e.ctx, e.tn, m, &f)
	e.must(err)
	out := map[uuid.UUID]*costreport.CardRow{}
	for _, r := range rows {
		out[r.ID] = r
	}
	return out
}

func (e *env) kardex(m costreport.Method, f costreport.Filter) []*costreport.KardexRow {
	e.t.Helper()
	var rows []*costreport.KardexRow
	_, _, err := e.core.Kardex(e.ctx, e.tn, m, &f, func(r *costreport.KardexRow) error { rows = append(rows, r); return nil })
	e.must(err)
	return rows
}

func eq(t *testing.T, what string, got decimal.Decimal, want int64) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Errorf("%s: %s (انتظار %d)", what, got, want)
	}
}

func rng(from, to int) costreport.Filter { return costreport.Filter{From: day(from), To: day(to)} }

// ۵۷: میانگین موزون — موجودی اول ۱۰×۱۰۰، ورود ۱۰×۲۰۰، خروج ۵ ← ۷۵۰؛ پایان ۱۵ × ۱۵۰ = ۲۲۵۰
func TestWeightedAverage(t *testing.T) {
	e := setup(t)
	v := e.product("100", "پیچ")
	e.doc("INV_R_OPENING", e.w1, day(1), nil, false, line{v: v, qty: 10, cost: 100})
	e.doc("INV_R_OTHER", e.w1, day(2), nil, false, line{v: v, qty: 10, cost: 200})
	e.doc("INV_I_CONSUMPTION", e.w1, day(3), nil, false, line{v: v, qty: 5})
	c := e.card(costreport.WeightedAverage, rng(1, 30))[v]
	eq(t, "ورود مقدار", c.InQty, 20)
	eq(t, "ورود مبلغ", c.InAmount, 3000)
	eq(t, "مبلغ خروج", c.OutAmount, 750)
	eq(t, "پایان مقدار", c.EndingQty, 15)
	eq(t, "پایان مبلغ", c.EndingAmount, 2250)
	ks := e.kardex(costreport.WeightedAverage, rng(1, 30))
	last := ks[len(ks)-1]
	eq(t, "فی خروج کاردکس", last.UnitCost, 150)
	if !last.BalanceAmount.Equal(c.EndingAmount) || !last.BalanceQty.Equal(c.EndingQty) {
		t.Errorf("مانده‌ی کاردکس ≠ کارت: %s/%s", last.BalanceQty, last.BalanceAmount)
	}
	// ۵۹: از روز ۳ ← مانده‌ی اول دوره از تاریخچه (۲۰ × ۱۵۰ = ۳۰۰۰)، فقط خروج در جدول
	c = e.card(costreport.WeightedAverage, rng(3, 30))[v]
	eq(t, "اول دوره مقدار", c.OpeningQty, 20)
	eq(t, "اول دوره مبلغ", c.OpeningAmount, 3000)
	eq(t, "ورود در بازه", c.InQty, 0)
	if ks = e.kardex(costreport.WeightedAverage, rng(3, 30)); len(ks) != 1 || !ks[0].BalanceAmount.Equal(d(2250)) {
		t.Errorf("کاردکس بازه: %d ردیف", len(ks))
	}
	// فزونی و کسری در کاردکس مالی با بهای موتور
	e.doc("INV_R_SURPLUS", e.w1, day(4), nil, false, line{v: v, qty: 3, cost: 150})
	e.doc("INV_I_SHORTAGE", e.w1, day(5), nil, false, line{v: v, qty: 2})
	ks = e.kardex(costreport.WeightedAverage, rng(4, 5))
	if len(ks) != 2 || ks[0].TypeCode != "INV_R_SURPLUS" || ks[1].TypeCode != "INV_I_SHORTAGE" {
		t.Fatalf("فزونی/کسری در کاردکس: %d", len(ks))
	}
	eq(t, "مبلغ کسری", ks[1].OutAmount, 300)
}

// ۵۸: FIFO — ۱۰×۱۰۰ و ۱۰×۲۰۰، خروج ۱۵ ← ۱۰۰۰ + ۱۰۰۰ = ۲۰۰۰؛ باقی ۵ × ۲۰۰
func TestFIFO(t *testing.T) {
	e := setup(t)
	v := e.product("200", "مهره")
	e.doc("INV_R_OPENING", e.w1, day(1), nil, false, line{v: v, qty: 10, cost: 100})
	e.doc("INV_R_OTHER", e.w1, day(2), nil, false, line{v: v, qty: 10, cost: 200})
	e.doc("INV_I_CONSUMPTION", e.w1, day(3), nil, false, line{v: v, qty: 15})
	c := e.card(costreport.FIFO, rng(1, 30))[v]
	eq(t, "خروج FIFO", c.OutAmount, 2000)
	eq(t, "پایان مقدار", c.EndingQty, 5)
	eq(t, "پایان مبلغ", c.EndingAmount, 1000)
	// میانگین موزون همان داده: ۱۵ × ۱۵۰ = ۲۲۵۰ (دو روش مستقل)
	eq(t, "خروج میانگین", e.card(costreport.WeightedAverage, rng(1, 30))[v].OutAmount, 2250)
	ks := e.kardex(costreport.FIFO, rng(1, 30))
	issue := ks[2]
	if issue.Layers != 2 {
		t.Fatalf("خروج از دو لایه: %d", issue.Layers)
	}
	eq(t, "فی مؤثر خروج", issue.UnitCost.Mul(d(3)).Round(0), 400) // ۲۰۰۰ ÷ ۱۵ = ۱۳۳٫۳۳
	pieces, err := e.core.FifoIssue(e.ctx, e.tn, issue.MovementID)
	e.must(err)
	if len(pieces) != 2 || !pieces[0].ConsumedQty.Equal(d(10)) || !pieces[0].UnitCost.Equal(d(100)) || !pieces[1].ConsumedQty.Equal(d(5)) ||
		!pieces[1].RemainingAfter.Equal(d(5)) || !pieces[1].Amount.Equal(d(1000)) {
		t.Errorf("لایه‌های مصرف‌شده: %+v", pieces)
	}
	layers, _, _, err := e.core.FifoLayers(e.ctx, e.tn, v, nil, day(30))
	e.must(err)
	if len(layers) != 1 || !layers[0].RemainingQty.Equal(d(5)) || !layers[0].UnitCost.Equal(d(200)) || !layers[0].RemainingValue.Equal(d(1000)) {
		t.Errorf("لایه‌ی باقی‌مانده: %+v", layers)
	}
	// ۵۹: بازه از روز ۳ ← اول دوره ۲۰ × (۱۰۰۰ + ۲۰۰۰)
	c = e.card(costreport.FIFO, rng(3, 30))[v]
	eq(t, "اول دوره FIFO", c.OpeningAmount, 3000)
}

// برگشت‌ها: برگشت از خرید اول از لایه‌ی رسید خودش؛ برگشت از فروش با فی FIFO خروج اصلی
func TestFIFOReturns(t *testing.T) {
	e := setup(t)
	v := e.product("300", "واشر")
	e.doc("INV_R_OTHER", e.w1, day(1), nil, false, line{v: v, qty: 10, cost: 100})
	_, rcpt2 := e.doc("INV_R_OTHER", e.w1, day(2), nil, false, line{v: v, qty: 10, cost: 200})
	e.doc("INV_I_PURCHASE_RETURN", e.w1, day(3), nil, false, line{v: v, qty: 4, costSource: &rcpt2[0]}) // از لایه‌ی ۲۰۰ (نه ۱۰۰)
	_, sale := e.doc("INV_I_CONSUMPTION", e.w1, day(4), nil, false, line{v: v, qty: 12})                // ۱۰×۱۰۰ + ۲×۲۰۰ = ۱۴۰۰
	e.doc("INV_R_SALES_RETURN", e.w1, day(5), nil, false, line{v: v, qty: 6, costSource: &sale[0]})     // فی FIFO خروج = ۱۴۰۰/۱۲
	ks := e.kardex(costreport.FIFO, rng(1, 30))
	eq(t, "برگشت از خرید از لایه‌ی خودش", ks[2].OutAmount, 800)
	eq(t, "خروج پس از برگشت", ks[3].OutAmount, 1400)
	eq(t, "برگشت از فروش با فی FIFO", ks[4].InAmount, 700)
	c := e.card(costreport.FIFO, rng(1, 30))[v]
	// پایان: ۴ × ۲۰۰ (لایه‌ی دوم) + ۶ × (۱۴۰۰/۱۲) = ۸۰۰ + ۷۰۰
	eq(t, "پایان مقدار", c.EndingQty, 10)
	eq(t, "پایان مبلغ", c.EndingAmount, 1500)
	if !c.OpeningAmount.Add(c.InAmount).Sub(c.OutAmount).Equal(c.EndingAmount) {
		t.Error("اول + ورود − خروج ≠ پایان")
	}
}

// ۷۲: انتقال — مبدأ کم، مقصد زیاد؛ گزارش کل شرکت ورود/خروج را دوبار نمی‌شمارد؛ FIFO لایه‌ها را با بهایشان می‌برد
func TestTransfer(t *testing.T) {
	e := setup(t)
	v := e.product("400", "لوله")
	e.doc("INV_R_OTHER", e.w1, day(1), nil, false, line{v: v, qty: 10, cost: 100})
	e.doc("INV_R_OTHER", e.w1, day(2), nil, false, line{v: v, qty: 10, cost: 200})
	e.doc("INV_I_TRANSFER", e.w1, day(3), &e.w2, false, line{v: v, qty: 12})
	for _, m := range []costreport.Method{costreport.WeightedAverage, costreport.FIFO} {
		src := e.card(m, costreport.Filter{From: day(1), To: day(30), WarehouseIDs: []uuid.UUID{e.w1}})[v]
		dst := e.card(m, costreport.Filter{From: day(1), To: day(30), WarehouseIDs: []uuid.UUID{e.w2}})[v]
		all := e.card(m, rng(1, 30))[v]
		eq(t, string(m)+" مبدأ خروج مقدار", src.OutQty, 12)
		eq(t, string(m)+" مقصد ورود مقدار", dst.InQty, 12)
		if !src.OutAmount.Equal(dst.InAmount) {
			t.Errorf("%s: ارزش خروج مبدأ %s ≠ ورود مقصد %s", m, src.OutAmount, dst.InAmount)
		}
		eq(t, string(m)+" کل شرکت: ورود فقط خرید", all.InQty, 20)
		eq(t, string(m)+" کل شرکت: بدون خروج", all.OutQty, 0)
		eq(t, string(m)+" کل شرکت: ارزش", all.EndingAmount, 3000)
		eq(t, string(m)+" مبدأ + مقصد = کل", src.EndingAmount.Add(dst.EndingAmount), 3000)
	}
	// FIFO: انتقال ۱۰×۱۰۰ + ۲×۲۰۰ را به مقصد برد
	eq(t, "FIFO مقصد", e.card(costreport.FIFO, costreport.Filter{From: day(1), To: day(30), WarehouseIDs: []uuid.UUID{e.w2}})[v].EndingAmount, 1400)
}

// ۷۳: پیش‌نویس بی‌اثر؛ سند ابطال‌شده با حرکت معکوس خالص صفر؛ ابطال خروج در FIFO به همان لایه برمی‌گردد
func TestDraftAndCancel(t *testing.T) {
	e := setup(t)
	v := e.product("500", "شیر")
	e.doc("INV_R_OTHER", e.w1, day(1), nil, false, line{v: v, qty: 10, cost: 100})
	e.doc("INV_R_OTHER", e.w1, day(2), nil, false, line{v: v, qty: 10, cost: 200})
	e.doc("INV_R_OTHER", e.w1, day(2), nil, true, line{v: v, qty: 99, cost: 999}) // پیش‌نویس
	issue, _ := e.doc("INV_I_CONSUMPTION", e.w1, day(3), nil, false, line{v: v, qty: 5})
	e.must(e.svc.Cancel(e.ctx, e.tn, e.user, issue, "آزمون"))
	e.doc("INV_I_CONSUMPTION", e.w1, day(4), nil, false, line{v: v, qty: 12})
	for _, m := range []costreport.Method{costreport.WeightedAverage, costreport.FIFO} {
		c := e.card(m, rng(1, 30))[v]
		eq(t, string(m)+" ورود (بدون پیش‌نویس)", c.InQty.Sub(d(5)), 20) // ۲۰ رسید + ۵ برگشت ابطال
		eq(t, string(m)+" پایان مقدار", c.EndingQty, 8)
	}
	// FIFO: خروج ابطال‌شده به لایه‌ی ۱۰۰ برگشت ← خروج تازه‌ی ۱۲ = ۱۰×۱۰۰ + ۲×۲۰۰
	ks := e.kardex(costreport.FIFO, rng(4, 4))
	eq(t, "FIFO خروج پس از ابطال", ks[0].OutAmount, 1400)
}

// ۶۰ و ۷۱: چند گونه و چند انبار — پایان کارت با آخرین مانده‌ی کاردکس برابر؛ اول + ورود − خروج = پایان
func TestConsistency(t *testing.T) {
	e := setup(t)
	a, b := e.product("600", "الف"), e.product("601", "ب")
	e.doc("INV_R_OPENING", e.w1, day(1), nil, false, line{v: a, qty: 7, cost: 130}, line{v: b, qty: 3, cost: 1000})
	e.doc("INV_R_OTHER", e.w2, day(2), nil, false, line{v: a, qty: 5, cost: 170})
	e.doc("INV_I_CONSUMPTION", e.w1, day(3), nil, false, line{v: a, qty: 4}, line{v: b, qty: 1})
	e.doc("INV_I_TRANSFER", e.w2, day(4), &e.w1, false, line{v: a, qty: 2})
	e.doc("INV_I_CONSUMPTION", e.w1, day(5), nil, false, line{v: a, qty: 4})
	for _, m := range []costreport.Method{costreport.WeightedAverage, costreport.FIFO} {
		for _, f := range []costreport.Filter{rng(1, 30), rng(3, 30), {From: day(2), To: day(30), WarehouseIDs: []uuid.UUID{e.w1}}} {
			card := e.card(m, f)
			ks := e.kardex(m, f)
			last := map[uuid.UUID]*costreport.KardexRow{}
			for _, r := range ks {
				last[r.ID] = r
			}
			for vid, c := range card {
				if !c.OpeningAmount.Add(c.InAmount).Sub(c.OutAmount).Equal(c.EndingAmount) && len(f.WarehouseIDs) == 0 {
					t.Errorf("%s: رابطه‌ی ارزش برای %s نادرست", m, c.Code)
				}
				if l := last[vid]; l != nil && (!l.BalanceQty.Equal(c.EndingQty) || !l.BalanceAmount.Equal(c.EndingAmount)) {
					t.Errorf("%s %v: کارت %s/%s ≠ کاردکس %s/%s", m, f.WarehouseIDs, c.EndingQty, c.EndingAmount, l.BalanceQty, l.BalanceAmount)
				}
			}
		}
	}
	// فیلتر نوع عملیات و جداسازی شرکت
	typeID, _ := e.svc.TypeID(e.ctx, "INV_I_CONSUMPTION")
	ks := e.kardex(costreport.WeightedAverage, costreport.Filter{From: day(1), To: day(30), TypeID: &typeID})
	if len(ks) != 3 {
		t.Errorf("فیلتر نوع عملیات: %d ردیف", len(ks))
	}
	rows, _, err := e.core.StockCard(e.ctx, uuid.New(), costreport.FIFO, &costreport.Filter{From: day(1), To: day(30)})
	if err != nil || len(rows) != 0 {
		t.Errorf("شرکت دیگر نباید داده ببیند: %d", len(rows))
	}
}
