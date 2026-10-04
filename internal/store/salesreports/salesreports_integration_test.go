package salesreports_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/internal/store/purchase"
	"github.com/saas-accounting/backend/internal/store/returns"
	"github.com/saas-accounting/backend/internal/store/sale"
	"github.com/saas-accounting/backend/internal/store/salesreports"
	taxmoadian "github.com/saas-accounting/backend/internal/taxsystem/moadian"
	"github.com/shopspring/decimal"
)

type env struct {
	t                  *testing.T
	ctx                context.Context
	db                 *pgxpool.Pool
	s                  *sale.Manager
	p                  *purchase.Manager
	sr, pr             *returns.Manager
	eng                *salesreports.Engine
	tn, user, fy       uuid.UUID
	cust, supp, w1, w2 uuid.UUID
	g1, g2, svc        uuid.UUID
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
	e := &env{t: t, ctx: ctx, db: db, eng: salesreports.NewEngine(db),
		s:  sale.NewManager(db, inv, engine, detailactivity.NewReader(db), taxmoadian.NewRegistry()),
		p:  purchase.NewManager(db, inv, engine, detailactivity.NewReader(db)),
		sr: returns.NewManager(returns.Sale, db, inv, engine, taxmoadian.NewRegistry()),
		pr: returns.NewManager(returns.Purchase, db, inv, engine, taxmoadian.NewRegistry())}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('گزارش فروش', $1, $2) RETURNING id`, "srp"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&e.fy))
	e.cust = e.party("1", "مشتری", "buyer_seller")
	e.supp = e.party("2", "تأمین‌کننده", "buyer_seller")
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, 'W1', 'مرکزی', TRUE) RETURNING id`, e.tn).Scan(&e.w1))
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, 'W2', 'شعبه') RETURNING id`, e.tn).Scan(&e.w2))
	e.g1, e.g2 = e.product("G1", "کالای اول"), e.product("G2", "کالای دوم")
	must(db.QueryRow(ctx, `INSERT INTO services (tenant_id, code, description, unit_price, unit) VALUES ($1, '1', 'نصب', 1000000, 'مورد') RETURNING id`, e.tn).Scan(&e.svc))
	return e
}

func (e *env) party(code, name, typ string) uuid.UUID {
	var detail, id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, $2, $3) RETURNING id`, e.tn, "11800"+code+"0", name).Scan(&detail); err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		e.tn, code, name, typ, detail).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) product(code, name string) uuid.UUID {
	var unit, pid, vid uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM units WHERE tenant_id = $1 AND name = 'عدد'`, e.tn).Scan(&unit); err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active)
	      VALUES ($1, $2, $3, 'goods', $4, 'simple', 'none', TRUE) RETURNING id`, e.tn, code, name, unit).Scan(&pid); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.db.Exec(e.ctx, `INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active) VALUES ($1, $2, $3, 1, TRUE, TRUE)`, e.tn, pid, unit); err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO product_variants (tenant_id, product_id, sku, combination_key, is_default, is_active) VALUES ($1, $2, $3, '', TRUE, TRUE) RETURNING id`,
		e.tn, pid, code).Scan(&vid); err != nil {
		e.t.Fatal(err)
	}
	return vid
}

func goods(v, wh uuid.UUID, qty, price string) invoicing.LineInput {
	return invoicing.LineInput{LineType: invoicing.LineGoods, VariantID: &v, WarehouseID: &wh, Quantity: dec(qty), UnitPrice: dec(price)}
}

func (e *env) buy(date string, lines ...purchase.LineInput) uuid.UUID {
	inv, err := e.p.Create(e.ctx, e.tn, e.user, &purchase.Input{FiscalYearID: e.fy, InvoiceDate: date, PartyID: e.supp, SettlementType: purchase.SettleCredit, Lines: lines})
	if err != nil {
		e.t.Fatalf("خرید: %v", err)
	}
	return inv.ID
}

func pgoods(v, wh uuid.UUID, qty, price string) purchase.LineInput {
	return purchase.LineInput{LineType: purchase.LineGoods, VariantID: &v, WarehouseID: &wh, Quantity: dec(qty), UnitPrice: dec(price)}
}

func (e *env) sell(date string, party uuid.UUID, lines ...invoicing.LineInput) uuid.UUID {
	inv, err := e.s.Create(e.ctx, e.tn, e.user, &sale.Input{FiscalYearID: e.fy, InvoiceDate: date, PartyID: party, SettlementType: invoicing.SettleCredit, Lines: lines})
	if err != nil {
		e.t.Fatalf("فروش: %v", err)
	}
	return inv.ID
}

func (e *env) lineID(table string, invoice uuid.UUID, no int) uuid.UUID {
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM `+table+` WHERE invoice_id = $1 AND line_no = $2`, invoice, no).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) run(key string, kv ...string) *salesreports.Result {
	e.t.Helper()
	v := url.Values{"from": {"2026-06-01"}, "to": {"2026-12-31"}, "page_size": {"200"}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	rep := salesreports.Find(key)
	p, err := salesreports.ParseParams(rep, v)
	if err != nil {
		e.t.Fatalf("%s: %v", key, err)
	}
	res, err := e.eng.Run(e.ctx, e.tn, rep, p, v)
	if err != nil {
		e.t.Fatalf("%s: %v", key, err)
	}
	return res
}

func eq(t *testing.T, what string, got any, want string) {
	t.Helper()
	d, ok := got.(decimal.Decimal)
	if n, isInt := got.(int64); isInt {
		d, ok = decimal.NewFromInt(n), true
	}
	if !ok || !d.Equal(dec(want)) {
		t.Errorf("%s: %v (انتظار %s)", what, got, want)
	}
}

// ۵۱ و ۵۲: سود = فروش خالص − بهای واقعی خروج انبار؛ برگشت درآمد و بهای بازگشتی را معکوس می‌کند
func TestProfitFromInventoryCost(t *testing.T) {
	e := setup(t)
	e.buy("2026-06-01", pgoods(e.g1, e.w1, "10", "110000"))
	inv := e.sell("2026-07-01", e.cust, goods(e.g1, e.w1, "10", "150000"))
	row := e.run("profit-summary").Rows[0]
	eq(t, "فروش", row["net_sales"], "1500000")
	eq(t, "بهای واقعی", row["cogs"], "1100000")
	eq(t, "سود", row["profit"], "400000")
	// برگشت ۲ عدد: درآمد ۳۰۰٬۰۰۰ و بهای بازگشتی ۲۲۰٬۰۰۰
	if _, err := e.sr.Create(e.ctx, e.tn, e.user, &returns.Input{FiscalYearID: e.fy, ReturnDate: "2026-07-05", OriginalInvoiceID: inv,
		Lines: []returns.LineInput{{OriginalLineID: e.lineID("sale_invoice_lines", inv, 1), Quantity: dec("2"), UnitPrice: dec("150000")}}}); err != nil {
		t.Fatalf("برگشت: %v", err)
	}
	res := e.run("profit-summary")
	row = res.Rows[0]
	eq(t, "فروش خالص", row["net_sales"], "1200000")
	eq(t, "بهای برگشتی", row["restored_cost"], "220000")
	eq(t, "بهای خالص", row["net_cogs"], "880000")
	eq(t, "سود پس از برگشت", row["profit"], "320000")
	line := e.run("profit-detail").Rows[0]
	eq(t, "سود ردیف پیش از برگشت", line["profit"], "400000")
	eq(t, "سود ردیف پس از برگشت", line["net_profit"], "320000")
	if line["cost_status"] != "final" {
		t.Errorf("وضعیت بها: %v", line["cost_status"])
	}
	// ۳۳: سند انبار قطعی نیست ← بها نامعلوم؛ سود ساخته نمی‌شود
	if _, err := e.db.Exec(e.ctx, `UPDATE inventory_transactions SET status = 'draft' WHERE id IN (SELECT transaction_id FROM sale_invoice_issues WHERE invoice_id = $1)`, inv); err != nil {
		t.Fatal(err)
	}
	res = e.run("profit-summary")
	if res.Rows[0]["profit"] != nil || !res.Totals["unresolved_lines"].IsPositive() {
		t.Errorf("بهای نامعلوم نباید سود جعلی بسازد: %v", res.Rows[0]["profit"])
	}
	if l := e.run("profit-detail").Rows[0]; l["cost"] != nil || l["cost_status"] != "unresolved" {
		t.Errorf("ردیف بی‌بها: %v %v", l["cost"], l["cost_status"])
	}
}

// ۳۲: فاکتور چندانباره با ردیف‌های درهم ← بهای هر ردیف از سند انبار همان انبار و همان ردیف
func TestProfitTraceMultiWarehouse(t *testing.T) {
	e := setup(t)
	e.buy("2026-06-01", pgoods(e.g1, e.w1, "10", "100000"), pgoods(e.g1, e.w2, "10", "300000"), pgoods(e.g2, e.w1, "10", "50000"))
	e.sell("2026-07-01", e.cust, goods(e.g1, e.w2, "1", "400000"), goods(e.g2, e.w1, "2", "80000"), goods(e.g1, e.w1, "3", "150000"))
	costs := map[string]string{}
	for _, r := range e.run("profit-detail", "sort", "net_amount").Rows {
		costs[r["warehouse_name"].(string)+"/"+r["product_code"].(string)] = r["cost"].(decimal.Decimal).String()
	}
	want := map[string]string{"شعبه/G1": "300000", "مرکزی/G2": "100000", "مرکزی/G1": "300000"}
	for k, w := range want {
		if costs[k] != w {
			t.Errorf("بهای %s: %s (انتظار %s)", k, costs[k], w)
		}
	}
}

// ۴۳ و ۳۶: فروش ۱۰۰ و برگشت ۲۰ ← خالص ۸۰؛ برگشت از خرید در گزارش فروشندگان
func TestSalesAndPurchaseAggregates(t *testing.T) {
	e := setup(t)
	pinv := e.buy("2026-06-01", pgoods(e.g1, e.w1, "10", "10"))
	inv := e.sell("2026-07-01", e.cust, goods(e.g1, e.w1, "10", "10"))
	if _, err := e.sr.Create(e.ctx, e.tn, e.user, &returns.Input{FiscalYearID: e.fy, ReturnDate: "2026-07-02", OriginalInvoiceID: inv,
		Lines: []returns.LineInput{{OriginalLineID: e.lineID("sale_invoice_lines", inv, 1), Quantity: dec("2"), UnitPrice: dec("10")}}}); err != nil {
		t.Fatal(err)
	}
	p := e.run("sold-products").Rows[0]
	eq(t, "فروش", p["sales_amount"], "100")
	eq(t, "برگشت", p["return_amount"], "20")
	eq(t, "فروش خالص", p["net_sales"], "80")
	eq(t, "مقدار خالص", p["net_qty"], "8")
	b := e.run("buyers").Rows[0]
	eq(t, "خرید خالص مشتری", b["net_amount"], "80")
	d := e.run("sold-products-detail").Rows[0]
	eq(t, "برگشت مرتبط با ردیف", d["returned_amount"], "20")
	if _, err := e.pr.Create(e.ctx, e.tn, e.user, &returns.Input{FiscalYearID: e.fy, ReturnDate: "2026-06-10", OriginalInvoiceID: pinv,
		Lines: []returns.LineInput{{OriginalLineID: e.lineID("purchase_invoice_lines", pinv, 1), Quantity: dec("1"), UnitPrice: dec("10")}}}); err != nil {
		t.Fatal(err)
	}
	s := e.run("suppliers").Rows[0]
	eq(t, "خرید", s["purchase_amount"], "100")
	eq(t, "برگشت از خرید", s["return_amount"], "10")
	eq(t, "خرید خالص", s["net_amount"], "90")
	pp := e.run("purchased-products").Rows[0]
	eq(t, "مقدار خالص خرید", pp["net_qty"], "9")
	// فیلتر انبار پیش از گروه‌بندی: انبار دیگر ← خالی
	if n := len(e.run("sold-products", "warehouse_id", e.w2.String()).Rows); n != 0 {
		t.Errorf("فیلتر انبار: %d", n)
	}
	// فاکتورها
	if r := e.run("sale-invoices").Rows; len(r) != 1 || r[0]["settlement_type"] != "credit" {
		t.Errorf("صورت فاکتورهای فروش: %v", r)
	}
	if r := e.run("purchase-invoices").Rows; len(r) != 1 {
		t.Errorf("صورت فاکتورهای خرید: %d", len(r))
	}
}

// ۵۰: کارکن الف سه خدمت ← تعداد ۳، مبلغ خالص و جمع سهم درست؛ دریافت‌کنندگان یک خدمت
func TestServiceReports(t *testing.T) {
	e := setup(t)
	a := e.party("9", "کارکن الف", "employee")
	svc := func(price, pct string) invoicing.LineInput {
		s := e.svc
		return invoicing.LineInput{LineType: invoicing.LineService, ServiceID: &s, Quantity: dec("1"), UnitPrice: dec(price),
			PerformedByPartyID: &a, EmployeeShareType: sale.SharePercentage, EmployeeSharePercent: dec(pct)}
	}
	e.sell("2026-07-01", e.cust, svc("1000000", "20"), svc("500000", "10"))
	e.sell("2026-07-02", e.supp, svc("300000", "50"))
	emp := e.run("employee-services").Rows
	if len(emp) != 1 {
		t.Fatalf("گزارش کارکن: %d", len(emp))
	}
	eq(t, "تعداد خدمات", emp[0]["times"], "3")
	eq(t, "مبلغ خالص", emp[0]["net_amount"], "1800000")
	eq(t, "جمع سهم", emp[0]["share_amount"], "400000") // ۲۰۰٬۰۰۰ + ۵۰٬۰۰۰ + ۱۵۰٬۰۰۰
	s := e.run("services-performed").Rows[0]
	eq(t, "دفعات ارائه", s["times"], "3")
	eq(t, "جمع سهم خدمت", s["share_amount"], "400000")
	rec := e.run("service-recipients", "service_id", e.svc.String()).Rows
	if len(rec) != 2 {
		t.Errorf("دریافت‌کنندگان خدمت: %d", len(rec))
	}
	lines := e.run("party-services", "party_id", e.cust.String()).Rows
	if len(lines) != 2 || lines[0]["employee_name"] != "کارکن الف" {
		t.Errorf("خدمات یک شخص: %v", lines)
	}
	// الزام فیلتر
	if _, err := salesreports.ParseParams(salesreports.Find("party-services"), url.Values{"from": {"2026-06-01"}, "to": {"2026-12-31"}}); err == nil {
		t.Error("گزارش خدمات یک شخص بدون شخص باید رد شود")
	}
}

// ۴۴ و ۴۵: بدون دسترسی سود ← ۴۰۳ و فهرست بدون سود؛ گزارش‌های فروش فیلد بها ندارند؛ شرکت دیگر داده نمی‌بیند
func TestPermissionsAndIsolation(t *testing.T) {
	e := setup(t)
	e.buy("2026-06-01", pgoods(e.g1, e.w1, "10", "110000"))
	e.sell("2026-07-01", e.cust, goods(e.g1, e.w1, "10", "150000"))
	var perms []string
	router := chi.NewRouter()
	salesreports.NewHandler(e.eng).RegisterRoutes(router, func(n http.Handler) http.Handler { return n }, func(n http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := contextkey.WithActiveModules(contextkey.WithTenantID(r.Context(), e.tn), []string{"SAL"})
			n.ServeHTTP(w, r.WithContext(contextkey.WithPermissions(ctx, perms)))
		})
	})
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	q := "?from=2026-06-01&to=2026-12-31"
	perms = []string{salesreports.PermSales}
	if w := get("/store/sales-reports/profit-summary" + q); w.Code != http.StatusForbidden {
		t.Errorf("سود بدون دسترسی: %d", w.Code)
	}
	if w := get("/store/sales-reports/profit-detail" + q + "&format=xlsx"); w.Code != http.StatusForbidden {
		t.Errorf("Excel سود بدون دسترسی: %d", w.Code)
	}
	if body := get("/store/sales-reports").Body.String(); strings.Contains(body, "profit") || !strings.Contains(body, "sold-products") {
		t.Errorf("فهرست گزارش‌ها برای کاربر فروش: %s", body[:min(200, len(body))])
	}
	for _, k := range []string{"sold-products", "sold-products-detail", "buyers", "product-sales-volume"} {
		if body := get("/store/sales-reports/" + k + q).Body.String(); strings.Contains(body, `"cost"`) || strings.Contains(body, "cogs") {
			t.Errorf("%s نباید بها داشته باشد", k)
		}
	}
	if w := get("/store/sales-reports/suppliers" + q); w.Code != http.StatusForbidden {
		t.Errorf("گزارش خرید بدون دسترسی خرید: %d", w.Code)
	}
	perms = []string{salesreports.PermProfit}
	if w := get("/store/sales-reports/profit-summary" + q); w.Code != 200 || !strings.Contains(w.Body.String(), `"profit":"400000"`) {
		t.Errorf("سود با دسترسی: %d %s", w.Code, w.Body.String()[:min(300, w.Body.Len())])
	}
	if w := get("/store/sales-reports/profit-summary" + q + "&format=xlsx"); w.Code != 200 {
		t.Errorf("Excel سود: %d", w.Code)
	}
	other := setup(t)
	if r := other.run("sold-products").Rows; len(r) != 0 {
		t.Errorf("شرکت دیگر: %d ردیف", len(r))
	}
}
