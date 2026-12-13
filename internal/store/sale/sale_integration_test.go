package sale_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/internal/store/purchase"
	"github.com/saas-accounting/backend/internal/store/sale"
	taxmoadian "github.com/saas-accounting/backend/internal/taxsystem/moadian"
	"github.com/shopspring/decimal"
)

type env struct {
	t            *testing.T
	ctx          context.Context
	db           *pgxpool.Pool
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
	e := &env{t: t, ctx: ctx, db: db,
		s: sale.NewManager(db, inv, engine, detailactivity.NewReader(db), taxmoadian.NewRegistry()),
		p: purchase.NewManager(db, inv, engine, detailactivity.NewReader(db))}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('فروش', $1, $2) RETURNING id`, "sa"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&e.fy))
	var detail uuid.UUID
	must(db.QueryRow(ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, '1170001', 'مشتری') RETURNING id`, e.tn).Scan(&detail))
	must(db.QueryRow(ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id, national_id) VALUES ($1, '1', 'مشتری نمونه', 'buyer_seller', $2, '0012345678') RETURNING id`, e.tn, detail).Scan(&e.party))
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, 'W1', 'مرکزی', TRUE) RETURNING id`, e.tn).Scan(&e.w1))
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, 'W2', 'شعبه') RETURNING id`, e.tn).Scan(&e.w2))
	must(db.QueryRow(ctx, `SELECT id FROM units WHERE tenant_id = $1 AND name = 'عدد'`, e.tn).Scan(&e.unit))
	e.g1, e.g2 = e.product("G1", "کالای اول", "6260000000017"), e.product("G2", "کالای دوم", "")
	must(db.QueryRow(ctx, `INSERT INTO services (tenant_id, code, description, unit_price, unit) VALUES ($1, '1', 'نصب', 300000, 'مورد') RETURNING id`, e.tn).Scan(&e.svc))
	return e
}

func (e *env) product(code, name, barcode string) uuid.UUID {
	var variant uuid.UUID
	err := e.db.QueryRow(e.ctx, `
		WITH p AS (INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active, tax_profile_id)
		           VALUES ($1, $2, $3, 'goods', $4, 'simple', 'none', TRUE,
		             (SELECT id FROM tax_profiles WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1)) RETURNING id),
		     u AS (INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active) SELECT $1, id, $4, 1, TRUE, TRUE FROM p RETURNING id, product_id)
		INSERT INTO product_variants (tenant_id, product_id, is_default, is_active) SELECT $1, product_id, TRUE, TRUE FROM u RETURNING id`,
		e.tn, code, name, e.unit).Scan(&variant)
	if err != nil {
		e.t.Fatal(err)
	}
	if barcode != "" {
		if _, err := e.db.Exec(e.ctx, `INSERT INTO product_barcodes (tenant_id, variant_id, product_unit_id, barcode, is_primary, is_active)
		    SELECT $1, $2, pu.id, $3, TRUE, TRUE FROM product_units pu JOIN product_variants v ON v.product_id = pu.product_id WHERE v.id = $2`, e.tn, variant, barcode); err != nil {
			e.t.Fatal(err)
		}
	}
	return variant
}

func (e *env) goods(v, wh uuid.UUID, qty, price string) invoicing.LineInput {
	return invoicing.LineInput{LineType: invoicing.LineGoods, VariantID: &v, WarehouseID: &wh, Quantity: dec(qty), UnitPrice: dec(price)}
}

func (e *env) service(qty, price string) invoicing.LineInput {
	s := e.svc
	return invoicing.LineInput{LineType: invoicing.LineService, ServiceID: &s, Quantity: dec(qty), UnitPrice: dec(price)}
}

func (e *env) input(tax bool, lines ...invoicing.LineInput) *sale.Input {
	return &sale.Input{FiscalYearID: e.fy, InvoiceDate: "2026-07-01", PartyID: e.party, SettlementType: invoicing.SettleCredit, VATEnabled: true,
		SendToTaxpayerSystem: tax, Lines: lines}
}

func TestSaleMixedProductVAT(t *testing.T) {
	e := setup(t)
	var taxed, zero uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tax_profiles (tenant_id, title, rate) VALUES ($1, 'هفت درصد', 7) RETURNING id`, e.tn).Scan(&taxed); err != nil {
		t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tax_profiles (tenant_id, title, rate) VALUES ($1, 'صفر درصد', 0) RETURNING id`, e.tn).Scan(&zero); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(e.ctx, `UPDATE products SET tax_profile_id = CASE WHEN id = (SELECT product_id FROM product_variants WHERE id = $2) THEN $3::uuid ELSE NULL END WHERE tenant_id = $1`, e.tn, e.g1, taxed); err != nil {
		t.Fatal(err)
	}
	g3 := e.product("G3", "کالای صفر درصد", "")
	if _, err := e.db.Exec(e.ctx, `UPDATE products SET tax_profile_id = $2 WHERE id = (SELECT product_id FROM product_variants WHERE id = $1)`, g3, zero); err != nil {
		t.Fatal(err)
	}
	goods, err := e.s.SearchGoods(e.ctx, e.tn, "", 20, nil)
	if err != nil {
		t.Fatal(err)
	}
	rates := map[uuid.UUID]decimal.Decimal{}
	for _, g := range goods {
		rates[g.VariantID] = g.VATRate
	}
	for v, want := range map[uuid.UUID]string{e.g1: "7", e.g2: "0", g3: "0"} {
		if got, ok := rates[v]; !ok || !got.Equal(dec(want)) {
			t.Fatalf("search VAT for %s: got %s, want %s", v, got, want)
		}
	}
	in := e.input(false, e.goods(e.g1, e.w1, "1", "1000"), e.goods(e.g2, e.w1, "1", "1000"), e.goods(g3, e.w1, "1", "1000"))
	in.Charges = []invoicing.ChargeInput{{Kind: invoicing.Addition, CalcType: invoicing.Fixed, Amount: dec("300"), Description: "حمل"}}
	inv, err := e.s.Create(e.ctx, e.tn, e.user, in)
	if err != nil {
		t.Fatal(err)
	}
	if !inv.VATTotal.Equal(dec("77")) || !inv.FinalAmount.Equal(dec("3377")) {
		t.Fatalf("mixed invoice: VAT=%s final=%s", inv.VATTotal, inv.FinalAmount)
	}
	for _, l := range inv.Lines {
		if !l.VATRate.Equal(rates[*l.VariantID]) || (*l.VariantID != e.g1 && !l.VATAmount.IsZero()) {
			t.Fatalf("incorrect saved line VAT: %+v", l)
		}
	}
	// An invoice stores its original amounts; editing resolves current item rates.
	if _, err := e.db.Exec(e.ctx, `UPDATE tax_profiles SET rate = 20 WHERE id = $1`, taxed); err != nil {
		t.Fatal(err)
	}
	stored, err := e.s.Get(e.ctx, e.tn, inv.ID)
	if err != nil || !stored.VATTotal.Equal(dec("77")) {
		t.Fatalf("stored invoice changed: %v", err)
	}
	for _, l := range stored.Lines {
		if *l.VariantID == e.g1 && (!l.VATRate.Equal(dec("7")) || !l.CurrentVATRate.Equal(dec("20"))) {
			t.Fatalf("saved and current rates must be distinct: %+v", l)
		}
	}
	updated, err := e.s.Update(e.ctx, e.tn, e.user, inv.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.VATTotal.Equal(dec("220")) || !updated.FinalAmount.Equal(dec("3520")) {
		t.Fatalf("updated mixed invoice: VAT=%s final=%s", updated.VATTotal, updated.FinalAmount)
	}
	// Goods-only invoices do not require a default service tax profile.
	if _, err := e.db.Exec(e.ctx, `UPDATE tax_profiles SET is_active = FALSE WHERE tenant_id = $1 AND is_default`, e.tn); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.goods(e.g2, e.w1, "1", "1000"))); err != nil {
		t.Fatalf("tax-free product without a company default: %v", err)
	}
}

// buy — موجودی با فاکتور خرید واقعی (بهای میانگین از Inventory)
func (e *env) buy(v, wh uuid.UUID, qty, price string) {
	if _, err := e.p.Create(e.ctx, e.tn, e.user, &purchase.Input{FiscalYearID: e.fy, InvoiceDate: "2026-06-01", PartyID: e.party,
		SettlementType: purchase.SettleCredit, Lines: []purchase.LineInput{{LineType: purchase.LineGoods, VariantID: &v, WarehouseID: &wh, Quantity: dec(qty), UnitPrice: dec(price)}}}); err != nil {
		e.t.Fatalf("خرید: %v", code(err))
	}
}

func (e *env) count(q string, args ...any) (n int) {
	if err := e.db.QueryRow(e.ctx, q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return
}

func (e *env) stock(v, wh uuid.UUID) decimal.Decimal {
	var q decimal.Decimal
	_ = e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(quantity), 0) FROM stock_items WHERE variant_id = $1 AND warehouse_id = $2`, v, wh).Scan(&q)
	return q
}

type vl struct {
	moen          string
	debit, credit int64
}

func (e *env) voucher(id uuid.UUID) []vl {
	rows, _ := e.db.Query(e.ctx, `SELECT a.code, l.debit::bigint, l.credit::bigint FROM journal_lines l JOIN ledger_accounts a ON a.id = l.account_id
	    JOIN journal_entries j ON j.id = l.entry_id WHERE j.tenant_id = $1 AND j.source_document_type = 'SALE_INVOICE' AND j.source_document_id = $2
	     AND j.deleted_at IS NULL AND j.status <> 'voided' ORDER BY l.line_no`, e.tn, id.String())
	defer rows.Close()
	var out []vl
	for rows.Next() {
		var x vl
		_ = rows.Scan(&x.moen, &x.debit, &x.credit)
		out = append(out, x)
	}
	return out
}

func TestSaleGoodsServicesCOGSOnePosting(t *testing.T) {
	e := setup(t)
	e.buy(e.g1, e.w1, "10", "40000") // میانگین ۴۰٬۰۰۰
	if e.count(`SELECT count(*) FROM journal_entries WHERE tenant_id = $1`, e.tn) != 1 {
		t.Fatal("رسید ساخته‌ی خرید نباید سند حسابداری جدا داشته باشد (فقط سند خرید)")
	}
	inv, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.goods(e.g1, e.w1, "3", "100000"), e.service("1", "300000")))
	if err != nil {
		t.Fatalf("فروش: %v", code(err))
	}
	if len(inv.Issues) != 1 || !e.stock(e.g1, e.w1).Equal(dec("7")) || !inv.CostTotal.Equal(dec("120000")) {
		t.Fatalf("حواله و بها از Inventory: %+v stock=%s", inv.Issues, e.stock(e.g1, e.w1))
	}
	// دقیقاً یک سند برای فروش؛ حواله سند جدا ندارد
	if n := e.count(`SELECT count(*) FROM journal_entries WHERE tenant_id = $1`, e.tn); n != 2 {
		t.Errorf("سندها: خرید + فروش = ۲، اکنون %d", n)
	}
	want := []vl{{"10301", 660_000, 0}, {"60101", 0, 300_000}, {"60102", 0, 300_000}, {"30302", 0, 60_000}, {"70101", 120_000, 0}, {"10501", 0, 120_000}}
	if got := e.voucher(inv.ID); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("سند فروش: %v", got)
	}
}

func TestSaleMultiWarehouseAndNegativeStock(t *testing.T) {
	e := setup(t)
	e.buy(e.g1, e.w1, "3", "50000")
	// فروش بیش از موجودی مجاز است (فقط هشدار در فرم)؛ بها از میانگین
	inv, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.goods(e.g1, e.w1, "5", "90000"), e.goods(e.g2, e.w2, "1", "10000"), e.goods(e.g1, e.w1, "1", "90000")))
	if err != nil {
		t.Fatalf("فروش بیش از موجودی: %v", code(err))
	}
	if len(inv.Issues) != 2 || !e.stock(e.g1, e.w1).Equal(dec("-3")) || !e.stock(e.g2, e.w2).Equal(dec("-1")) {
		t.Errorf("چندانباره و موجودی منفی: issues=%d w1=%s w2=%s", len(inv.Issues), e.stock(e.g1, e.w1), e.stock(e.g2, e.w2))
	}
	if !inv.CostTotal.Equal(dec("300000")) { // ۶ × ۵۰٬۰۰۰؛ کالای بی‌سابقه‌ی بها: صفر
		t.Errorf("بهای فروش با موجودی منفی: %s", inv.CostTotal)
	}
	// فروش دوم در حالی که موجودی منفی است: آخرین میانگین (نه صفر)
	inv2, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.goods(e.g1, e.w1, "2", "90000")))
	if err != nil || !inv2.CostTotal.Equal(dec("100000")) {
		t.Errorf("بها با موجودی از قبل منفی: %v %s", code(err), inv2.CostTotal)
	}
	// موجودی همان (کالا، انبار)، نه کل
	lv, _ := e.s.StockLevels(e.ctx, e.tn, []invoicing.StockKey{{VariantID: e.g1, WarehouseID: e.w1}, {VariantID: e.g1, WarehouseID: e.w2}})
	if len(lv) != 2 || !lv[0].Quantity.Equal(dec("-5")) || !lv[1].Quantity.IsZero() {
		t.Errorf("موجودی هر انبار: %+v", lv)
	}
	// بارکد
	if g, err := e.s.FindByBarcode(e.ctx, e.tn, "6260000000017", nil); err != nil || g == nil || g.VariantID != e.g1 {
		t.Errorf("بارکد: %v %+v", err, g)
	}
	if g, _ := e.s.FindByBarcode(e.ctx, e.tn, "999", nil); g != nil {
		t.Error("بارکد ناموجود باید nil باشد")
	}
	// حذف: حواله‌ها و سند برمی‌گردند
	if _, err := e.s.Delete(e.ctx, e.tn, e.user, inv2.ID); err != nil || !e.stock(e.g1, e.w1).Equal(dec("-3")) || len(e.voucher(inv2.ID)) != 0 {
		t.Errorf("حذف: %v stock=%s", code(err), e.stock(e.g1, e.w1))
	}
}

func TestSaleRespectsOpenOnlineOrderReservations(t *testing.T) {
	e := setup(t)
	e.buy(e.g1, e.w1, "5", "50000")
	if _, err := e.db.Exec(e.ctx, `INSERT INTO storefront_settings (tenant_id, warehouse_id, is_enabled) VALUES ($1, $2, TRUE)
		ON CONFLICT (tenant_id) DO UPDATE SET warehouse_id = EXCLUDED.warehouse_id, is_enabled = TRUE`, e.tn, e.w1); err != nil {
		t.Fatal(err)
	}
	orderID := uuid.New()
	if _, err := e.db.Exec(e.ctx, `INSERT INTO shop_orders
		(id, tenant_id, order_number, status, customer_name, mobile, city, address, subtotal, total, payment_method, expires_at)
		VALUES ($1, $2, 1, 'pending_payment', 'مشتری سایت', '09120000000', 'تهران', 'نشانی', 400000, 400000, 'online', NOW() + INTERVAL '1 hour')`, orderID, e.tn); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(e.ctx, `INSERT INTO shop_order_lines (tenant_id, order_id, variant_id, item_name, quantity, unit_price, line_total)
		VALUES ($1, $2, $3, 'کالای اول', 4, 100000, 400000)`, e.tn, orderID, e.g1); err != nil {
		t.Fatal(err)
	}

	if _, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.goods(e.g1, e.w1, "2", "100000"))); code(err) != "SALE_STOCK_RESERVED" {
		t.Fatalf("فروش بیش از موجودی پس از رزرو باید رد شود: %v", code(err))
	}
	if _, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.goods(e.g1, e.w1, "1", "100000"))); err != nil {
		t.Fatalf("یک واحد باقی مانده باید قابل فروش باشد: %v", code(err))
	}

	shopInvoice := e.input(false, e.goods(e.g1, e.w1, "4", "100000"))
	shopInvoice.ClientRequestID = &orderID
	shopInvoice.ReservationOrderID = &orderID
	if _, err := e.s.Create(e.ctx, e.tn, e.user, shopInvoice); err != nil {
		t.Fatalf("خود سفارش آنلاین باید بتواند رزرو خودش را فاکتور کند: %v", code(err))
	}
	if got := e.stock(e.g1, e.w1); !got.IsZero() {
		t.Fatalf("موجودی پس از فروش ریکار و تکمیل سفارش سایت = %s، want 0", got)
	}
}

func TestSaleTaxQueueAndPreference(t *testing.T) {
	e := setup(t)
	qcount := func(status string) int {
		return e.count(`SELECT count(*) FROM tax_submissions WHERE tenant_id = $1 AND status = $2`, e.tn, status)
	}
	// تیک خاموش ← رکوردی در صف نیست
	a, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.service("1", "1000")))
	if err != nil || e.count(`SELECT count(*) FROM tax_submissions WHERE tenant_id = $1`, e.tn) != 0 {
		t.Fatalf("بدون تیک: %v", code(err))
	}
	if e.s.SendToTaxpayerDefault(e.ctx, e.tn, e.user) {
		t.Error("ترجیح پس از انتخاب خاموش باید خاموش باشد")
	}
	// تیک روشن ← آماده در صف (بدون ارسال)، ترجیح کاربر روشن
	b, err := e.s.Create(e.ctx, e.tn, e.user, e.input(true, e.service("2", "1000")))
	if err != nil || qcount("ready") != 1 || !e.s.SendToTaxpayerDefault(e.ctx, e.tn, e.user) || b.TaxStatus != "ready" {
		t.Fatalf("با تیک: %v ready=%d", code(err), qcount("ready"))
	}
	// ترجیح مستقل در شرکت دیگر
	var other uuid.UUID
	_ = e.db.QueryRow(e.ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('دیگر', $1, $2) RETURNING id`, "so"+uuid.NewString()[:8], e.user).Scan(&other)
	if e.s.SendToTaxpayerDefault(e.ctx, other, e.user) {
		t.Error("ترجیح شرکت دیگر باید مستقل باشد")
	}
	// ویرایش پیش از ارسال: همان یک نامزد به‌روز
	in := e.input(true, e.service("5", "1000"))
	if _, err := e.s.Update(e.ctx, e.tn, e.user, b.ID, in); err != nil || qcount("ready") != 1 ||
		e.count(`SELECT count(*) FROM tax_submissions WHERE source_id = $1 AND total_amount = 5500`, b.ID) != 1 {
		t.Errorf("به‌روزرسانی نامزد: %v", code(err))
	}
	// تیک خاموش پیش از ارسال ← خروج از صف با حفظ تاریخچه
	in.SendToTaxpayerSystem = false
	if _, err := e.s.Update(e.ctx, e.tn, e.user, b.ID, in); err != nil || qcount("ready") != 0 || qcount("withdrawn") != 1 {
		t.Errorf("خروج از صف: %v", code(err))
	}
	if e.s.SendToTaxpayerDefault(e.ctx, e.tn, e.user) {
		t.Error("خاموش کردن تیک در ویرایش باید ترجیح فاکتور بعدی را خاموش کند")
	}
	// ارسال‌شده ← ویرایش و حذف عادی ممنوع؛ خاموش کردن تیک ارسال را لغو نمی‌کند
	in.SendToTaxpayerSystem = true
	_, _ = e.s.Update(e.ctx, e.tn, e.user, b.ID, in)
	if !e.s.SendToTaxpayerDefault(e.ctx, e.tn, e.user) {
		t.Error("روشن کردن تیک در ویرایش باید ترجیح فاکتور بعدی را روشن کند")
	}
	_, _ = e.db.Exec(e.ctx, `UPDATE tax_submissions SET status = 'submitted' WHERE source_id = $1`, b.ID)
	if _, err := e.s.Update(e.ctx, e.tn, e.user, b.ID, in); code(err) != "SALE_TAX_SUBMITTED" {
		t.Errorf("ویرایش ارسال‌شده: %v", code(err))
	}
	if _, err := e.s.Delete(e.ctx, e.tn, e.user, b.ID); code(err) != "SALE_TAX_SUBMITTED" {
		t.Errorf("حذف ارسال‌شده: %v", code(err))
	}
	// سند قطعی ← حذف ممنوع (سرور)
	_, _ = e.db.Exec(e.ctx, `UPDATE journal_entries SET status = 'final', journal_number = 1 WHERE source_document_id = $1`, a.ID.String())
	if _, err := e.s.Delete(e.ctx, e.tn, e.user, a.ID); code(err) != "SALE_VOUCHER_FINAL" {
		t.Errorf("حذف با سند قطعی: %v", code(err))
	}
	// ارسال تکراری فرم ← یک فاکتور
	req := uuid.New()
	x := e.input(false, e.service("1", "1"))
	x.ClientRequestID = &req
	c1, _ := e.s.Create(e.ctx, e.tn, e.user, x)
	c2, _ := e.s.Create(e.ctx, e.tn, e.user, x)
	if c1 == nil || c2 == nil || c1.ID != c2.ID {
		t.Error("ارسال تکراری باید همان فاکتور را برگرداند")
	}
}

// TestGoodsSearch — جست‌وجوی نام کالا در ردیف: حروف عربی/فارسی، چند واژه، کالای چندگونه، موجودی انبار ردیف
func TestGoodsSearch(t *testing.T) {
	e := setup(t)
	// نام با «ي» عربی (مثل ورود از اکسل)
	arabic := e.product("A1", "پيچ گوشتي دوسو", "")
	// کالای دوگونه: رنگ آبی/قرمز
	var prod, attr, blue, red, v1, v2 uuid.UUID
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.db.QueryRow(e.ctx, `INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active)
	    VALUES ($1, 'SH', 'پیراهن مردانه', 'goods', $2, 'variable', 'none', TRUE) RETURNING id`, e.tn, e.unit).Scan(&prod))
	must(e.db.QueryRow(e.ctx, `INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active) VALUES ($1, $2, $3, 1, TRUE, TRUE) RETURNING product_id`, e.tn, prod, e.unit).Scan(&prod))
	must(e.db.QueryRow(e.ctx, `INSERT INTO product_attributes (tenant_id, code, name) VALUES ($1, 'COLOR', 'رنگ') RETURNING id`, e.tn).Scan(&attr))
	if _, err := e.db.Exec(e.ctx, `INSERT INTO product_attribute_assignments (product_id, attribute_id, sequence) VALUES ($1, $2, 1)`, prod, attr); err != nil {
		t.Fatal(err)
	}
	must(e.db.QueryRow(e.ctx, `INSERT INTO product_attribute_values (attribute_id, code, value) VALUES ($1, 'BLUE', 'آبی') RETURNING id`, attr).Scan(&blue))
	must(e.db.QueryRow(e.ctx, `INSERT INTO product_attribute_values (attribute_id, code, value) VALUES ($1, 'RED', 'قرمز') RETURNING id`, attr).Scan(&red))
	for _, x := range []struct {
		v   *uuid.UUID
		val uuid.UUID
		def bool
	}{{&v1, blue, true}, {&v2, red, false}} {
		must(e.db.QueryRow(e.ctx, `INSERT INTO product_variants (tenant_id, product_id, is_default, is_active, combination_key) VALUES ($1, $2, $3, TRUE, $4) RETURNING id`, e.tn, prod, x.def, x.val.String()).Scan(x.v))
		_, err := e.db.Exec(e.ctx, `INSERT INTO product_variant_attribute_values (variant_id, product_id, attribute_id, value_id) VALUES ($1, $2, $3, $4)`, *x.v, prod, attr, x.val)
		must(err)
	}
	e.buy(v2, e.w1, "4", "100")
	names := func(q string, wh *uuid.UUID) (out []string, stock map[string]string) {
		g, err := e.s.SearchGoods(e.ctx, e.tn, q, 20, wh)
		if err != nil {
			t.Fatalf("جست‌وجوی %q: %v", q, err)
		}
		stock = map[string]string{}
		for _, x := range g {
			out = append(out, x.Name)
			stock[x.Name] = x.Stock.String()
		}
		return
	}
	cases := map[string][]string{
		"پیچ":         {"پيچ گوشتي دوسو"},                              // ی فارسی، نام با ي عربی
		"گوشتی":       {"پيچ گوشتي دوسو"},                              // واژه‌ی میانی
		"دوسو پیچ":    {"پيچ گوشتي دوسو"},                              // ترتیب واژه‌ها مهم نیست
		"پیراهن":      {"پیراهن مردانه (آبی)", "پیراهن مردانه (قرمز)"}, // هر دو گونه
		"پیراهن قرمز": {"پیراهن مردانه (قرمز)"},                        // گونه با ویژگی
		"مردانه آبی":  {"پیراهن مردانه (آبی)"},
		"sh":          {"پیراهن مردانه (آبی)", "پیراهن مردانه (قرمز)"}, // کد
	}
	for q, want := range cases {
		if got, _ := names(q, nil); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("جست‌وجوی %q: %v (انتظار %v)", q, got, want)
		}
	}
	// موجودی انبار ردیف در نتیجه
	if _, st := names("پیراهن", &e.w1); st["پیراهن مردانه (قرمز)"] != "4" || st["پیراهن مردانه (آبی)"] != "0" {
		t.Errorf("موجودی انبار در نتایج: %v", st)
	}
	_ = arabic
}

func TestSaleReissueAfterVoid(t *testing.T) {
	e := setup(t)
	in := e.input(true, e.service("1", "1000"))
	sale, err := e.s.Create(e.ctx, e.tn, e.user, in)
	if err != nil {
		t.Fatal(code(err))
	}
	for cycle := 1; cycle <= 2; cycle++ {
		exec := func(query string) {
			t.Helper()
			tag, err := e.db.Exec(e.ctx, query, sale.ID)
			if err != nil || tag.RowsAffected() != 1 {
				t.Fatal(tag, err)
			}
		}
		exec(`UPDATE tax_submissions SET status='accepted',official_tax_id=id::text WHERE source_id=$1 AND source_type='SALE_INVOICE'`)
		exec(`INSERT INTO tax_submissions(tenant_id,source_type,source_id,source_number,source_date,party_name,total_amount,tax_amount,document,invoice_subject,status)
 SELECT tenant_id,'SALE_VOID',source_id,source_number,current_date,party_name,total_amount,tax_amount,jsonb_build_object('original_source_id',source_id,'original_source_type',source_type),3,'submitted' FROM tax_submissions WHERE source_id=$1 AND source_type='SALE_INVOICE'`)
		if _, err = e.s.Update(e.ctx, e.tn, e.user, sale.ID, in); code(err) != "SALE_TAX_SUBMITTED" {
			t.Fatal(code(err))
		}
		exec(`UPDATE tax_submissions SET status='accepted' WHERE source_id=$1 AND source_type='SALE_VOID'`)
		v, err := e.s.Get(e.ctx, e.tn, sale.ID)
		if err != nil || v.TaxStatus != "voided" {
			t.Fatal(v, err)
		}
		in = e.input(true, e.service(fmt.Sprint(cycle+1), "1000"))
		v, err = e.s.Update(e.ctx, e.tn, e.user, sale.ID, in)
		if err != nil || v.TaxStatus != "ready" || v.InvoiceNumber != sale.InvoiceNumber {
			t.Fatal(v, code(err), err)
		}
		if e.count(`SELECT count(*) FROM tax_submissions WHERE tenant_id=$1 AND status='accepted'`, e.tn) != 2*cycle || e.count(`SELECT count(*) FROM tax_submissions WHERE source_id=$1 AND status='ready' AND official_tax_id IS NULL AND invoice_serial IS NULL AND total_amount=$2`, sale.ID, 1100*(cycle+1)) != 1 {
			t.Fatal("incorrect history or replacement")
		}
	}
}
