package returns_test

import (
	"context"
	"encoding/json"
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
	"github.com/saas-accounting/backend/internal/store/returns"
	"github.com/saas-accounting/backend/internal/store/sale"
	taxmoadian "github.com/saas-accounting/backend/internal/taxsystem/moadian"
	"github.com/shopspring/decimal"
)

type env struct {
	t            *testing.T
	ctx          context.Context
	db           *pgxpool.Pool
	p            *purchase.Manager
	s            *sale.Manager
	pr, sr       *returns.Manager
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
	reg := taxmoadian.NewRegistry()
	e := &env{t: t, ctx: ctx, db: db,
		p:  purchase.NewManager(db, inv, engine, detailactivity.NewReader(db)),
		s:  sale.NewManager(db, inv, engine, detailactivity.NewReader(db), reg),
		pr: returns.NewManager(returns.Purchase, db, inv, engine, reg),
		sr: returns.NewManager(returns.Sale, db, inv, engine, reg)}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('برگشت', $1, $2) RETURNING id`, "rt"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&e.fy))
	var detail uuid.UUID
	must(db.QueryRow(ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, '1180001', 'طرف حساب') RETURNING id`, e.tn).Scan(&detail))
	must(db.QueryRow(ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id, national_id) VALUES ($1, '1', 'طرف حساب نمونه', 'buyer_seller', $2, '0012345678') RETURNING id`, e.tn, detail).Scan(&e.party))
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, 'W1', 'مرکزی', TRUE) RETURNING id`, e.tn).Scan(&e.w1))
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, 'W2', 'شعبه') RETURNING id`, e.tn).Scan(&e.w2))
	must(db.QueryRow(ctx, `SELECT id FROM units WHERE tenant_id = $1 AND name = 'عدد'`, e.tn).Scan(&e.unit))
	e.g1, e.g2 = e.product("G1", "کالای اول"), e.product("G2", "کالای دوم")
	must(db.QueryRow(ctx, `INSERT INTO services (tenant_id, code, description, unit_price, unit) VALUES ($1, '1', 'نصب', 1000, 'مورد') RETURNING id`, e.tn).Scan(&e.svc))
	return e
}

func (e *env) product(code, name string) uuid.UUID {
	var variant uuid.UUID
	if err := e.db.QueryRow(e.ctx, `
		WITH p AS (INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active)
		           VALUES ($1, $2, $3, 'goods', $4, 'simple', 'none', TRUE) RETURNING id),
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

func (e *env) service() invoicing.LineInput {
	s := e.svc
	return invoicing.LineInput{LineType: invoicing.LineService, ServiceID: &s, Quantity: dec("1"), UnitPrice: dec("1000")}
}

func (e *env) buy(lines ...invoicing.LineInput) *purchase.Invoice {
	inv, err := e.p.Create(e.ctx, e.tn, e.user, &purchase.Input{FiscalYearID: e.fy, InvoiceDate: "2026-06-01", PartyID: e.party, SettlementType: invoicing.SettleCredit, Lines: lines})
	if err != nil {
		e.t.Fatalf("خرید: %v", code(err))
	}
	return inv
}

func (e *env) sell(lines ...invoicing.LineInput) *sale.Invoice {
	inv, err := e.s.Create(e.ctx, e.tn, e.user, &sale.Input{FiscalYearID: e.fy, InvoiceDate: "2026-06-10", PartyID: e.party, SettlementType: invoicing.SettleCredit, Lines: lines})
	if err != nil {
		e.t.Fatalf("فروش: %v", code(err))
	}
	return inv
}

// ret — ورودی برگشت از ردیف‌های فاکتور اصلی (lineNo → مقدار/فی)
func (e *env) ret(m *returns.Manager, invoiceID uuid.UUID, picks map[int][2]string) *returns.Input {
	r, err := m.Returnable(e.ctx, e.tn, invoiceID, nil)
	if err != nil {
		e.t.Fatal(code(err))
	}
	in := &returns.Input{FiscalYearID: e.fy, ReturnDate: "2026-07-01", OriginalInvoiceID: invoiceID}
	for _, l := range r.Lines {
		if p, ok := picks[l.LineNo]; ok {
			in.Lines = append(in.Lines, returns.LineInput{OriginalLineID: l.OriginalLineID, Quantity: dec(p[0]), UnitPrice: dec(p[1])})
		}
	}
	return in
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

func (e *env) voucher(docType string, id uuid.UUID) []vl {
	rows, _ := e.db.Query(e.ctx, `SELECT a.code, l.debit::bigint, l.credit::bigint FROM journal_lines l JOIN ledger_accounts a ON a.id = l.account_id
	    JOIN journal_entries j ON j.id = l.entry_id WHERE j.tenant_id = $1 AND j.source_document_type = $2 AND j.source_document_id = $3
	     AND j.deleted_at IS NULL AND j.status <> 'voided' ORDER BY l.line_no`, e.tn, docType, id.String())
	defer rows.Close()
	var out []vl
	for rows.Next() {
		var x vl
		_ = rows.Scan(&x.moen, &x.debit, &x.credit)
		out = append(out, x)
	}
	return out
}

func TestPurchaseReturn(t *testing.T) {
	e := setup(t)
	orig := e.buy(goods(e.g1, e.w1, "10", "1000"), e.service(), goods(e.g2, e.w2, "4", "500"))
	e.buy(goods(e.g1, e.w1, "10", "3000")) // میانگین روز کالا ۲۰۰۰ می‌شود؛ برگشت باید با بهای رسید اصلی (۱۰۰۰) باشد
	r, _ := e.pr.Returnable(e.ctx, e.tn, orig.ID, nil)
	if len(r.Lines) != 2 || !r.HasReturnableGoods {
		t.Fatalf("فقط کالا قابل برگشت است (خدمت حذف): %+v", r.Lines)
	}
	journals := e.count(`SELECT count(*) FROM journal_entries WHERE tenant_id = $1`, e.tn)
	a, err := e.pr.Create(e.ctx, e.tn, e.user, e.ret(e.pr, orig.ID, map[int][2]string{1: {"3", "1000"}}))
	if err != nil {
		t.Fatalf("برگشت از خرید: %v", code(err))
	}
	if len(a.StockDocs) != 1 || !e.stock(e.g1, e.w1).Equal(dec("17")) || !a.CostTotal.Equal(dec("3000")) {
		t.Errorf("حواله‌ی برگشت از خرید در انبار اصلی با بهای رسید اصلی: %+v stock=%s cost=%s", a.StockDocs, e.stock(e.g1, e.w1), a.CostTotal)
	}
	if e.count(`SELECT count(*) FROM inventory_transactions t JOIN inventory_transaction_types y ON y.id = t.transaction_type_id WHERE t.id = $1 AND y.code = 'INV_I_PURCHASE_RETURN'`, a.StockDocs[0].TransactionID) != 1 {
		t.Error("باید نوع موجود «برگشت از خرید» استفاده شود")
	}
	if n := e.count(`SELECT count(*) FROM journal_entries WHERE tenant_id = $1`, e.tn); n != journals+1 {
		t.Errorf("فقط یک سند حسابداری (حواله سند جدا ندارد): %d", n-journals)
	}
	if got := e.voucher("PURCHASE_RETURN", a.ID); fmt.Sprint(got) != fmt.Sprint([]vl{{"30101", 3000, 0}, {"10501", 0, 3000}}) {
		t.Errorf("سند برگشت از خرید: %v", got)
	}
	// فی ویرایش‌شده: مبلغ تجاری ۱٬۸۰۰ در برابر بهای ۲٬۰۰۰ ← زیان تفاوت
	b, err := e.pr.Create(e.ctx, e.tn, e.user, e.ret(e.pr, orig.ID, map[int][2]string{1: {"2", "900"}}))
	if err != nil {
		t.Fatalf("فی ویرایش‌شده: %v", code(err))
	}
	if got := e.voucher("PURCHASE_RETURN", b.ID); fmt.Sprint(got) != fmt.Sprint([]vl{{"30101", 1800, 0}, {"10501", 0, 2000}, {"70601", 200, 0}}) {
		t.Errorf("سند با تفاوت بها: %v", got)
	}
	// باقی‌مانده = ۱۰ − ۳ − ۲ = ۵
	if _, err := e.pr.Create(e.ctx, e.tn, e.user, e.ret(e.pr, orig.ID, map[int][2]string{1: {"6", "1000"}})); code(err) != "RETURN_QUANTITY_EXCEEDED" {
		t.Errorf("بیش از باقی‌مانده: %v", code(err))
	}
	// چندانباره: دو حواله
	c, err := e.pr.Create(e.ctx, e.tn, e.user, e.ret(e.pr, orig.ID, map[int][2]string{1: {"1", "1000"}, 3: {"1", "500"}}))
	if err != nil || len(c.StockDocs) != 2 || !e.stock(e.g2, e.w2).Equal(dec("3")) {
		t.Errorf("چندانباره: %v %+v", code(err), c)
	}
	// فاکتور اصلی دارای برگشت ویرایش/حذف نمی‌شود
	if _, err := e.p.Delete(e.ctx, e.tn, e.user, orig.ID); code(err) != "INVOICE_HAS_RETURNS" {
		t.Errorf("حذف فاکتور دارای برگشت: %v", code(err))
	}
	// حذف برگشت ← مقدار به باقی‌مانده برمی‌گردد، موجودی برمی‌گردد، سند حذف
	if _, err := e.pr.Delete(e.ctx, e.tn, e.user, a.ID); err != nil {
		t.Fatalf("حذف برگشت: %v", code(err))
	}
	r, _ = e.pr.Returnable(e.ctx, e.tn, orig.ID, nil)
	if !r.Lines[0].RemainingReturnable.Equal(dec("7")) || !e.stock(e.g1, e.w1).Equal(dec("17")) || len(e.voucher("PURCHASE_RETURN", a.ID)) != 0 {
		t.Errorf("پس از حذف: باقی‌مانده=%s stock=%s", r.Lines[0].RemainingReturnable, e.stock(e.g1, e.w1))
	}
	// سند قطعی ← حذف رد
	_, _ = e.db.Exec(e.ctx, `UPDATE journal_entries SET status = 'final', journal_number = 1 WHERE source_document_id = $1`, b.ID.String())
	if _, err := e.pr.Delete(e.ctx, e.tn, e.user, b.ID); code(err) != "RETURN_VOUCHER_FINAL" {
		t.Errorf("حذف با سند قطعی: %v", code(err))
	}
	// فاکتور فقط خدمت ← برگشت ممکن نیست
	svcOnly := e.buy(e.service())
	if _, err := e.pr.Create(e.ctx, e.tn, e.user, &returns.Input{FiscalYearID: e.fy, ReturnDate: "2026-07-01", OriginalInvoiceID: svcOnly.ID,
		Lines: []returns.LineInput{{OriginalLineID: uuid.New(), Quantity: dec("1")}}}); code(err) != "RETURN_NO_GOODS" {
		t.Errorf("فاکتور فقط خدمت: %v", code(err))
	}
}

func TestSaleReturn(t *testing.T) {
	e := setup(t)
	e.buy(goods(e.g1, e.w1, "10", "800"))
	orig, err := e.s.Create(e.ctx, e.tn, e.user, &sale.Input{FiscalYearID: e.fy, InvoiceDate: "2026-06-10", PartyID: e.party,
		SettlementType: invoicing.SettleCredit, SendToTaxpayerSystem: true, Lines: []invoicing.LineInput{goods(e.g1, e.w1, "10", "1200"), e.service()}})
	if err != nil {
		t.Fatalf("فروش مبدأ مودیان: %v", code(err))
	}
	e.buy(goods(e.g1, e.w1, "5", "950")) // بهای روز کالا ۹۵۰؛ برگشت باید بهای فروش اصلی (۸۰۰) را بازگرداند
	journals := e.count(`SELECT count(*) FROM journal_entries WHERE tenant_id = $1`, e.tn)
	in := e.ret(e.sr, orig.ID, map[int][2]string{1: {"2", "1200"}})
	a, err := e.sr.Create(e.ctx, e.tn, e.user, in)
	if err != nil {
		t.Fatalf("برگشت از فروش: %v", code(err))
	}
	if !a.CostTotal.Equal(dec("1600")) || !e.stock(e.g1, e.w1).Equal(dec("7")) || len(a.StockDocs) != 1 {
		t.Errorf("رسید برگشت با بهای فروش اصلی (۱۶۰۰ نه ۱۹۰۰): cost=%s stock=%s", a.CostTotal, e.stock(e.g1, e.w1))
	}
	if e.count(`SELECT count(*) FROM inventory_transactions t JOIN inventory_transaction_types y ON y.id = t.transaction_type_id WHERE t.id = $1 AND y.code = 'INV_R_SALES_RETURN'`, a.StockDocs[0].TransactionID) != 1 {
		t.Error("باید نوع موجود «برگشت از فروش» استفاده شود")
	}
	if n := e.count(`SELECT count(*) FROM journal_entries WHERE tenant_id = $1`, e.tn); n != journals+1 {
		t.Errorf("فقط یک سند حسابداری (رسید سند جدا ندارد): %d", n-journals)
	}
	if got := e.voucher("SALE_RETURN", a.ID); fmt.Sprint(got) != fmt.Sprint([]vl{{"60104", 2400, 0}, {"10301", 0, 2400}, {"10501", 1600, 0}, {"70101", 0, 1600}}) {
		t.Errorf("سند برگشت از فروش: %v", got)
	}
	// چندمرحله‌ای: ۲ + ۳ ← باقی‌مانده ۵؛ بیشتر رد
	b, err := e.sr.Create(e.ctx, e.tn, e.user, e.ret(e.sr, orig.ID, map[int][2]string{1: {"3", "1200"}}))
	if err != nil {
		t.Fatal(code(err))
	}
	if _, err := e.sr.Create(e.ctx, e.tn, e.user, e.ret(e.sr, orig.ID, map[int][2]string{1: {"6", "1200"}})); code(err) != "RETURN_QUANTITY_EXCEEDED" {
		t.Errorf("بیش از باقی‌مانده: %v", code(err))
	}
	// ویرایش: سقف = باقی‌مانده + مقدار خودش (۵ + ۳ = ۸)؛ آثار هم‌سو و همان سند
	v0 := b.Voucher.ID
	edit := e.ret(e.sr, orig.ID, map[int][2]string{1: {"8", "1100"}})
	edit.Lines[0].OriginalLineID = in.Lines[0].OriginalLineID
	if _, err := e.sr.Update(e.ctx, e.tn, e.user, b.ID, edit); err != nil {
		t.Fatalf("ویرایش تا سقف خودش: %v", code(err))
	}
	got, _ := e.sr.Get(e.ctx, e.tn, b.ID)
	if !e.stock(e.g1, e.w1).Equal(dec("15")) || got.Voucher.ID != v0 || !got.FinalAmount.Equal(dec("8800")) {
		t.Errorf("ویرایش: stock=%s %+v", e.stock(e.g1, e.w1), got)
	}
	edit.Lines[0].Quantity = dec("9")
	if _, err := e.sr.Update(e.ctx, e.tn, e.user, b.ID, edit); code(err) != "RETURN_QUANTITY_EXCEEDED" {
		t.Errorf("ویرایش بیش از سقف: %v", code(err))
	}
	// اضافات/کسورات: پیش‌فرض صفر؛ درصدی از خالص ردیف‌ها، بدون مرکب
	if !a.AdditionsTotal.IsZero() || !a.DeductionsTotal.IsZero() {
		t.Error("اضافات/کسورات پیش‌فرض باید صفر باشند")
	}
	_, _ = e.sr.Delete(e.ctx, e.tn, e.user, b.ID)
	x := e.ret(e.sr, orig.ID, map[int][2]string{1: {"1", "1000"}})
	x.Charges = []invoicing.ChargeInput{{Kind: invoicing.Addition, CalcType: invoicing.Percentage, Percent: dec("10")}, {Kind: invoicing.Deduction, CalcType: invoicing.Fixed, Amount: dec("50")}}
	c, err := e.sr.Create(e.ctx, e.tn, e.user, x)
	if err != nil || !c.FinalAmount.Equal(dec("1050")) {
		t.Errorf("اضافات/کسورات: %v %s", code(err), c.FinalAmount)
	}
	// سامانه مودیان: تیک ← آماده در صف با مرجع فاکتور اصلی؛ بدون ارسال
	y := e.ret(e.sr, orig.ID, map[int][2]string{1: {"1", "1200"}})
	y.SendToTaxpayerSystem = true
	d, err := e.sr.Create(e.ctx, e.tn, e.user, y)
	if err != nil {
		t.Fatal(code(err))
	}
	var status string
	var doc []byte
	_ = e.db.QueryRow(e.ctx, `SELECT status, document FROM tax_submissions WHERE source_type = 'SALE_RETURN' AND source_id = $1`, d.ID).Scan(&status, &doc)
	var cand struct {
		OriginalSourceID string `json:"original_source_id"`
		Lines            []struct {
			Quantity decimal.Decimal `json:"quantity"`
		} `json:"lines"`
	}
	_ = json.Unmarshal(doc, &cand)
	if status != "ready" || cand.OriginalSourceID != orig.ID.String() || d.TaxStatus != "ready" || len(cand.Lines) != 2 || !cand.Lines[0].Quantity.Equal(dec("6")) {
		t.Errorf("صف مالیاتی برگشت از فروش: %s %s", status, cand.OriginalSourceID)
	}
	_, _ = e.db.Exec(e.ctx, `UPDATE tax_submissions SET status = 'submitted' WHERE source_id = $1`, d.ID)
	if _, err := e.sr.Delete(e.ctx, e.tn, e.user, d.ID); code(err) != "RETURN_TAX_SUBMITTED" {
		t.Errorf("حذف برگشت ارسال‌شده: %v", code(err))
	}
	// ارسال تکراری فرم ← یک برگشت
	req := uuid.New()
	z := e.ret(e.sr, orig.ID, map[int][2]string{1: {"1", "1200"}})
	z.ClientRequestID = &req
	z1, _ := e.sr.Create(e.ctx, e.tn, e.user, z)
	z2, _ := e.sr.Create(e.ctx, e.tn, e.user, z)
	if z1 == nil || z2 == nil || z1.ID != z2.ID {
		t.Error("ارسال تکراری باید همان برگشت را برگرداند")
	}
}
