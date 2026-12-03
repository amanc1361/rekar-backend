package purchase_test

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
	"github.com/shopspring/decimal"
)

type env struct {
	t                  *testing.T
	ctx                context.Context
	db                 *pgxpool.Pool
	m                  *purchase.Manager
	tn, user, fy       uuid.UUID
	party, partyDetail uuid.UUID
	w1, w2, unit       uuid.UUID
	p1, p2, svc        uuid.UUID
	seq                int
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
	e := &env{t: t, ctx: ctx, db: db, m: purchase.NewManager(db, transactions.NewService(db, engine), engine, detailactivity.NewReader(db))}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	e.tn = e.tenant()
	must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&e.fy))
	e.partyDetail, e.party = e.newParty(e.tn, "تأمین‌کننده‌ی نمونه")
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, 'W1', 'مرکزی', TRUE) RETURNING id`, e.tn).Scan(&e.w1))
	must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, 'W2', 'شعبه') RETURNING id`, e.tn).Scan(&e.w2))
	must(db.QueryRow(ctx, `SELECT id FROM units WHERE tenant_id = $1 AND name = 'عدد'`, e.tn).Scan(&e.unit))
	e.p1, e.p2 = e.product("P1", "کالای اول"), e.product("P2", "کالای دوم")
	must(db.QueryRow(ctx, `INSERT INTO services (tenant_id, code, description, unit_price, unit) VALUES ($1, '1', 'نصب و راه‌اندازی', 500000, 'مورد') RETURNING id`, e.tn).Scan(&e.svc))
	return e
}

func (e *env) tenant() uuid.UUID {
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('خرید', $1, $2) RETURNING id`, "pu"+uuid.NewString()[:8], e.user).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) newParty(tn uuid.UUID, name string) (detail, id uuid.UUID) {
	e.seq++
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, $2, $3) RETURNING id`,
		tn, fmt.Sprintf("11%05d", 50000+e.seq), name).Scan(&detail); err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id) VALUES ($1, $2, $3, 'buyer_seller', $4) RETURNING id`,
		tn, fmt.Sprint(e.seq), name, detail).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return
}

// product — کالای ساده (گونه‌ی پیش‌فرض) با واحد «عدد»
func (e *env) product(code, name string) uuid.UUID {
	var variant uuid.UUID
	err := e.db.QueryRow(e.ctx, `
		WITH p AS (INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active, tax_profile_id)
		           VALUES ($1, $2, $3, 'goods', $4, 'simple', 'none', TRUE,
		             (SELECT id FROM tax_profiles WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1)) RETURNING id),
		     u AS (INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active) SELECT $1, id, $4, 1, TRUE, TRUE FROM p RETURNING product_id)
		INSERT INTO product_variants (tenant_id, product_id, is_default, is_active) SELECT $1, product_id, TRUE, TRUE FROM u RETURNING id`,
		e.tn, code, name, e.unit).Scan(&variant)
	if err != nil {
		e.t.Fatal(err)
	}
	return variant
}

func (e *env) goods(v, wh uuid.UUID, qty, price string) purchase.LineInput {
	return purchase.LineInput{LineType: purchase.LineGoods, VariantID: &v, WarehouseID: &wh, Quantity: dec(qty), UnitPrice: dec(price)}
}

func (e *env) service(qty, price string) purchase.LineInput {
	s := e.svc
	return purchase.LineInput{LineType: purchase.LineService, ServiceID: &s, Quantity: dec(qty), UnitPrice: dec(price)}
}

func (e *env) input(vat bool, lines ...purchase.LineInput) *purchase.Input {
	return &purchase.Input{FiscalYearID: e.fy, InvoiceDate: "2026-06-01", PartyID: e.party, SettlementType: purchase.SettleCredit, VATEnabled: vat, Lines: lines}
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
	detail        bool
}

// voucher — ردیف‌های سند حسابداری فاکتور (فقط در آزمون از جدول Accounting)
func (e *env) voucher(id uuid.UUID) (status string, lines []vl) {
	var vid uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id, status::text FROM journal_entries WHERE tenant_id = $1 AND source_module = 'STORE' AND source_document_type = 'PURCHASE_INVOICE'
	                               AND source_document_id = $2 AND deleted_at IS NULL AND status <> 'voided'`, e.tn, id.String()).Scan(&vid, &status); err != nil {
		return "", nil
	}
	rows, _ := e.db.Query(e.ctx, `SELECT a.code, l.debit::bigint, l.credit::bigint, EXISTS (SELECT 1 FROM journal_line_tafsilis t WHERE t.line_id = l.id)
	                              FROM journal_lines l JOIN ledger_accounts a ON a.id = l.account_id WHERE l.entry_id = $1 ORDER BY l.line_no`, vid)
	defer rows.Close()
	for rows.Next() {
		var x vl
		_ = rows.Scan(&x.moen, &x.debit, &x.credit, &x.detail)
		lines = append(lines, x)
	}
	return
}

func TestPurchaseGoods(t *testing.T) {
	e := setup(t)
	inv, err := e.m.Create(e.ctx, e.tn, e.user, e.input(true, e.goods(e.p1, e.w1, "10", "100000")))
	if err != nil {
		t.Fatalf("ثبت: %v", code(err))
	}
	if inv.InvoiceNumber != 1 || !inv.FinalAmount.Equal(dec("1100000")) || len(inv.Receipts) != 1 || inv.Voucher == nil || inv.Voucher.Status != "temp" {
		t.Fatalf("فاکتور، رسید و سند: %+v", inv)
	}
	if !e.stock(e.p1, e.w1).Equal(dec("10")) {
		t.Errorf("کالا وارد انبار: %s", e.stock(e.p1, e.w1))
	}
	var srcNo string
	if err := e.db.QueryRow(e.ctx, `SELECT source_document_number FROM inventory_transactions WHERE source_module = 'STORE' AND source_document_id = $1`,
		purchase.ReceiptSourceID(inv.ID, e.w1)).Scan(&srcNo); err != nil || srcNo != "1" || inv.Receipts[0].TransactionID == uuid.Nil {
		t.Errorf("رسید باید به فاکتور قابل ردیابی باشد: %v %q", err, srcNo)
	}
	// رسیدِ فاکتور از خود انبار ابطال نمی‌شود (فقط از فاکتور)
	invSvc := transactions.NewService(e.db, posting.NewEngine(accrepo.NewPostingRepo(e.db)))
	if err := invSvc.Cancel(e.ctx, e.tn, e.user, inv.Receipts[0].TransactionID, "آزمون"); code(err) != "SOURCE_OWNED" {
		t.Errorf("ابطال رسید خرید از انبار: %v", code(err))
	}
	_, lines := e.voucher(inv.ID)
	want := []vl{{"10501", 1_000_000, 0, false}, {"10603", 100_000, 0, false}, {"30101", 0, 1_100_000, true}}
	if fmt.Sprint(lines) != fmt.Sprint(want) {
		t.Errorf("سند خرید کالا: %v", lines)
	}
}

func TestPurchaseReceiptSpecificationIsSnapshottedAndPassedToInventory(t *testing.T) {
	e := setup(t)
	const definitions = `[{"id":"builtin-expiration-date","label":"تاریخ مصرف","kind":"date","scope":"receipt","unit":"","required":true,"options":[]}]`
	if _, err := e.db.Exec(e.ctx, `UPDATE products SET specification_definitions = $2::jsonb
		WHERE id = (SELECT product_id FROM product_variants WHERE id = $1)`, e.p1, definitions); err != nil {
		t.Fatal(err)
	}

	missing := e.goods(e.p1, e.w1, "1", "1000")
	if _, err := e.m.Create(e.ctx, e.tn, e.user, e.input(false, missing)); code(err) != "PURCHASE_LINE_INVALID" {
		t.Fatalf("تاریخ مصرف اجباری باید کنترل شود: %s", code(err))
	}

	line := e.goods(e.p1, e.w1, "1", "1000")
	line.ReceiptSpecificationValues = []byte(`{"builtin-expiration-date":"2027-01-15"}`)
	invoice, err := e.m.Create(e.ctx, e.tn, e.user, e.input(false, line))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(invoice.Lines[0].ReceiptSpecificationValues); got != `{"builtin-expiration-date": "2027-01-15"}` && got != `{"builtin-expiration-date":"2027-01-15"}` {
		t.Fatalf("مقدار ثبت‌شده روی فاکتور: %s", got)
	}
	var invoiceValue, receiptValue string
	if err := e.db.QueryRow(e.ctx, `SELECT receipt_specification_values->>'builtin-expiration-date'
		FROM purchase_invoice_lines WHERE invoice_id = $1`, invoice.ID).Scan(&invoiceValue); err != nil {
		t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `SELECT l.receipt_specification_values->>'builtin-expiration-date'
		FROM inventory_transaction_lines l JOIN purchase_invoice_receipts r ON r.transaction_id = l.transaction_id
		WHERE r.invoice_id = $1`, invoice.ID).Scan(&receiptValue); err != nil {
		t.Fatal(err)
	}
	if invoiceValue != "2027-01-15" || receiptValue != invoiceValue {
		t.Fatalf("انتقال تاریخ مصرف به رسید: invoice=%q receipt=%q", invoiceValue, receiptValue)
	}
}

func TestPurchaseServiceAndMixed(t *testing.T) {
	e := setup(t)
	// فقط خدمت: بدون رسید، هزینه‌ی خدمات
	s, err := e.m.Create(e.ctx, e.tn, e.user, e.input(false, e.service("2", "500000")))
	if err != nil || len(s.Receipts) != 0 {
		t.Fatalf("خدمت: %v %+v", code(err), s)
	}
	if _, lines := e.voucher(s.ID); fmt.Sprint(lines) != fmt.Sprint([]vl{{"70406", 1_000_000, 0, false}, {"30101", 0, 1_000_000, true}}) {
		t.Errorf("سند خرید خدمت: %v", lines)
	}
	// ترکیبی در دو انبار: دو رسید، یک سند شامل کالا و خدمت
	mixed, err := e.m.Create(e.ctx, e.tn, e.user, e.input(false,
		e.goods(e.p1, e.w1, "3", "1000"), e.goods(e.p2, e.w2, "4", "2000"), e.goods(e.p2, e.w1, "1", "2000"), e.service("1", "5000")))
	if err != nil {
		t.Fatalf("ترکیبی: %v", code(err))
	}
	if len(mixed.Receipts) != 2 || !e.stock(e.p2, e.w2).Equal(dec("4")) || !e.stock(e.p2, e.w1).Equal(dec("1")) || mixed.GoodsLineCount != 3 {
		t.Errorf("رسید برای هر انبار: %+v", mixed.Receipts)
	}
	if e.count(`SELECT count(*) FROM inventory_transaction_lines l JOIN purchase_invoice_receipts r ON r.transaction_id = l.transaction_id WHERE r.invoice_id = $1`, mixed.ID) != 3 {
		t.Error("خدمت نباید وارد رسید شود")
	}
	if _, lines := e.voucher(mixed.ID); fmt.Sprint(lines) != fmt.Sprint([]vl{{"10501", 13_000, 0, false}, {"70406", 5_000, 0, false}, {"30101", 0, 18_000, true}}) {
		t.Errorf("سند ترکیبی: %v", lines)
	}
}

func TestPurchaseDiscountsChargesVAT(t *testing.T) {
	e := setup(t)
	g := e.goods(e.p1, e.w1, "10", "100000")
	g.DiscountMode, g.DiscountPercent = purchase.DiscountByPercent, dec("10")
	sv := e.service("2", "250000")
	sv.DiscountMode, sv.DiscountAmount = purchase.DiscountByAmount, dec("50000")
	in := e.input(true, g, sv)
	in.Charges = []purchase.ChargeInput{
		{Kind: purchase.Addition, Description: "حمل", CalcType: purchase.Fixed, Amount: dec("90000")},
		{Kind: purchase.Addition, Description: "بیمه", CalcType: purchase.Percentage, Percent: dec("2")},
		{Kind: purchase.Deduction, Description: "کسورات قراردادی", CalcType: purchase.Fixed, Amount: dec("27000")},
	}
	inv, err := e.m.Create(e.ctx, e.tn, e.user, in)
	if err != nil {
		t.Fatalf("ثبت: %v", code(err))
	}
	if !inv.FinalAmount.Equal(dec("1584000")) || !inv.VATTotal.Equal(dec("144000")) || !inv.AdditionsTotal.Equal(dec("117000")) || !inv.LineDiscountTotal.Equal(dec("150000")) {
		t.Errorf("جمع‌ها (محاسبه‌ی سرور): %+v", inv)
	}
	// بهای واحد رسید شامل سهم اضافات/کسورات (۹۶٬۰۰۰)
	var cost decimal.Decimal
	_ = e.db.QueryRow(e.ctx, `SELECT l.unit_cost FROM inventory_transaction_lines l JOIN purchase_invoice_receipts r ON r.transaction_id = l.transaction_id WHERE r.invoice_id = $1`, inv.ID).Scan(&cost)
	if !cost.Equal(dec("96000")) {
		t.Errorf("بهای واحد رسید: %s", cost)
	}
	if _, lines := e.voucher(inv.ID); fmt.Sprint(lines) != fmt.Sprint([]vl{{"10501", 960_000, 0, false}, {"70406", 480_000, 0, false}, {"10603", 144_000, 0, false}, {"30101", 0, 1_584_000, true}}) {
		t.Errorf("سند: %v", lines)
	}
	// فرانت نمی‌تواند جمع را تحمیل کند: ورودی جمع ندارد؛ کسورات بیش از حد رد می‌شود
	in.Charges = append(in.Charges, purchase.ChargeInput{Kind: purchase.Deduction, Description: "زیاد", CalcType: purchase.Fixed, Amount: dec("9999999")})
	in.ClientRequestID = nil
	if _, err := e.m.Create(e.ctx, e.tn, e.user, in); code(err) != "PURCHASE_DEDUCTIONS_TOO_LARGE" {
		t.Errorf("کسورات بیش از حد: %v", code(err))
	}
}

func TestPurchaseEditDeleteCopy(t *testing.T) {
	e := setup(t)
	in := e.input(false, e.goods(e.p1, e.w1, "5", "1000"))
	inv, err := e.m.Create(e.ctx, e.tn, e.user, in)
	if err != nil {
		t.Fatal(code(err))
	}
	v0 := inv.Voucher.ID
	// ویرایش: مقدار و انبار عوض ← رسید انبار قبلی حذف، رسید انبار تازه؛ همان سند بازنویسی
	in.Lines = []purchase.LineInput{e.goods(e.p1, e.w2, "7", "1000")}
	up, err := e.m.Update(e.ctx, e.tn, e.user, inv.ID, in)
	if err != nil {
		t.Fatalf("ویرایش: %v", code(err))
	}
	if !e.stock(e.p1, e.w1).IsZero() || !e.stock(e.p1, e.w2).Equal(dec("7")) || len(up.Receipts) != 1 || up.Voucher.ID != v0 || !up.FinalAmount.Equal(dec("7000")) {
		t.Errorf("ویرایش آثار را هم‌سو کند: w1=%s w2=%s %+v", e.stock(e.p1, e.w1), e.stock(e.p1, e.w2), up)
	}
	// کپی: فاکتور تازه (شناسه، شماره، رسید و سند تازه)
	cp := e.input(false, in.Lines...)
	copied, err := e.m.Create(e.ctx, e.tn, e.user, cp)
	if err != nil || copied.ID == inv.ID || copied.InvoiceNumber == inv.InvoiceNumber || copied.Voucher.ID == v0 || copied.Receipts[0].TransactionID == up.Receipts[0].TransactionID {
		t.Errorf("کپی: %v %+v", code(err), copied)
	}
	// حذف (سند موقت): رسید، سند و فاکتور حذف؛ موجودی برمی‌گردد
	if _, err := e.m.Delete(e.ctx, e.tn, e.user, inv.ID); err != nil {
		t.Fatalf("حذف: %v", code(err))
	}
	if st, _ := e.voucher(inv.ID); st != "" || e.count(`SELECT count(*) FROM inventory_transactions WHERE id = $1`, up.Receipts[0].TransactionID) != 0 ||
		!e.stock(e.p1, e.w2).Equal(dec("7")) { // فقط کپی مانده
		t.Errorf("آثار حذف: سند=%q w2=%s", st, e.stock(e.p1, e.w2))
	}
	// سند قطعی: حذف و ویرایش رد (حتی با فراخوانی مستقیم سرویس)
	_, _ = e.db.Exec(e.ctx, `UPDATE journal_entries SET status = 'final', journal_number = 1 WHERE id = $1`, copied.Voucher.ID)
	if _, err := e.m.Delete(e.ctx, e.tn, e.user, copied.ID); code(err) != "PURCHASE_VOUCHER_FINAL" {
		t.Errorf("حذف با سند قطعی: %v", code(err))
	}
	if _, err := e.m.Update(e.ctx, e.tn, e.user, copied.ID, cp); code(err) != "PURCHASE_VOUCHER_FINAL" {
		t.Errorf("ویرایش با سند قطعی: %v", code(err))
	}
	if _, err := e.m.Get(e.ctx, e.tn, copied.ID); err != nil {
		t.Error("فاکتور با سند قطعی باید بماند")
	}
}

func TestPurchaseRules(t *testing.T) {
	e := setup(t)
	// ارسال تکراری: یک فاکتور، یک رسید، یک سند
	req := uuid.New()
	in := e.input(false, e.goods(e.p1, e.w1, "1", "1000"))
	in.ClientRequestID = &req
	a, err1 := e.m.Create(e.ctx, e.tn, e.user, in)
	b, err2 := e.m.Create(e.ctx, e.tn, e.user, in)
	if err1 != nil || err2 != nil || a.ID != b.ID || e.count(`SELECT count(*) FROM purchase_invoices WHERE tenant_id = $1`, e.tn) != 1 ||
		e.count(`SELECT count(*) FROM inventory_transactions WHERE tenant_id = $1`, e.tn) != 1 {
		t.Errorf("ارسال تکراری: %v %v", code(err1), code(err2))
	}
	// نوع تسویه
	for _, st := range []purchase.Settlement{purchase.SettleCash, purchase.SettleCredit, purchase.SettleMixed} {
		x := e.input(false, e.service("1", "100"))
		x.SettlementType = st
		if _, err := e.m.Create(e.ctx, e.tn, e.user, x); err != nil {
			t.Errorf("تسویه‌ی %s: %v", st, code(err))
		}
	}
	other := e.tenant()
	_, foreignParty := e.newParty(other, "شرکت دیگر")
	foreignWH := uuid.New()
	_ = e.db.QueryRow(e.ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, 'X', 'بیگانه') RETURNING id`, other).Scan(&foreignWH)
	cases := []struct {
		name string
		mut  func(*purchase.Input)
		want string
	}{
		{"بدون ردیف", func(x *purchase.Input) { x.Lines = nil }, "PURCHASE_LINES_REQUIRED"},
		{"بدون طرف حساب", func(x *purchase.Input) { x.PartyID = uuid.Nil }, "PURCHASE_PARTY_REQUIRED"},
		{"تسویه‌ی نامعتبر", func(x *purchase.Input) { x.SettlementType = "x" }, "PURCHASE_SETTLEMENT_REQUIRED"},
		{"طرف حساب شرکت دیگر", func(x *purchase.Input) { x.PartyID = foreignParty }, "PURCHASE_PARTY_INVALID"},
		{"انبار شرکت دیگر", func(x *purchase.Input) { x.Lines[0].WarehouseID = &foreignWH }, "PURCHASE_LINE_INVALID"},
		{"کالا بدون انبار", func(x *purchase.Input) { x.Lines[0].WarehouseID = nil }, "PURCHASE_LINE_INVALID"},
		{"مقدار صفر", func(x *purchase.Input) { x.Lines[0].Quantity = dec("0") }, "PURCHASE_LINE_INVALID"},
		{"فی منفی", func(x *purchase.Input) { x.Lines[0].UnitPrice = dec("-1") }, "PURCHASE_LINE_INVALID"},
		{"تاریخ بیرون از دوره", func(x *purchase.Input) { x.InvoiceDate = "2025-06-01" }, "DATE_OUTSIDE_FISCAL_YEAR"},
		{"اضافه بی‌شرح (مجاز)", func(x *purchase.Input) {
			x.Charges = []purchase.ChargeInput{{Kind: purchase.Addition, CalcType: purchase.Fixed, Amount: dec("1")}}
		}, ""},
		{"اضافه بی‌مبلغ", func(x *purchase.Input) {
			x.Charges = []purchase.ChargeInput{{Kind: purchase.Addition, CalcType: purchase.Fixed}}
		}, "PURCHASE_CHARGE_INVALID"},
	}
	for _, c := range cases {
		x := e.input(false, e.goods(e.p1, e.w1, "1", "1000"))
		c.mut(x)
		if _, err := e.m.Create(e.ctx, e.tn, e.user, x); code(err) != c.want {
			t.Errorf("%s: %v (انتظار %s)", c.name, code(err), c.want)
		}
	}
	// اطلاعات طرف حساب: مانده از Accounting (پس از خریدها بستانکار)
	if info, err := e.m.PartyInfo(e.ctx, e.tn, e.party); err != nil || !info.Balance.IsNegative() {
		t.Errorf("مانده‌ی طرف حساب از Accounting: %v %+v", code(err), info)
	}
	if goods, err := e.m.SearchGoods(e.ctx, e.tn, "P1", 10, nil); err != nil || len(goods) != 1 || len(goods[0].Units) != 1 || !goods[0].DefaultPrice.Equal(dec("1000")) {
		t.Errorf("جست‌وجوی کالا (واحدها و فی آخرین خرید): %v %+v", err, goods)
	}
}

// Services must not require inventory type setup, including goods-to-services edits.
type serviceInventory struct{ invoicing.Inventory }

func (s serviceInventory) TypeID(context.Context, string) (uuid.UUID, error) {
	return uuid.Nil, fmt.Errorf("inventory type must not be requested for services")
}
func TestServiceOnlyWithoutInventoryType(t *testing.T) {
	e := setup(t)
	engine := posting.NewEngine(accrepo.NewPostingRepo(e.db))
	manager := purchase.NewManager(e.db, serviceInventory{transactions.NewService(e.db, engine)}, engine, detailactivity.NewReader(e.db))
	invoice, err := manager.Create(e.ctx, e.tn, e.user, e.input(false, e.service("2", "1000")))
	if err != nil {
		t.Fatal(err)
	}
	if len(invoice.Receipts) != 0 || invoice.GoodsLineCount != 0 || invoice.Voucher == nil {
		t.Fatalf("invalid service invoice: %+v", invoice)
	}
	goods, err := e.m.Create(e.ctx, e.tn, e.user, e.input(false, e.goods(e.p1, e.w1, "3", "1000")))
	if err != nil {
		t.Fatal(err)
	}
	edited, err := manager.Update(e.ctx, e.tn, e.user, goods.ID, e.input(false, e.service("1", "3000")))
	if err != nil {
		t.Fatal(err)
	}
	if len(edited.Receipts) != 0 || !e.stock(e.p1, e.w1).IsZero() {
		t.Fatal("old stock effect was not removed")
	}
}

func TestImportedPurchaseReconcilesTotalsAndSavesMappingAtomically(t *testing.T) {
	e := setup(t)
	var snapshot uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tax_official_catalog_imports(source_file,source_sha256) VALUES('purchase-import-test',$1) RETURNING id`, uuid.NewString()).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	taxCode := fmt.Sprintf("9%012d", uint64(uuid.New().ID()))
	_, err := e.db.Exec(e.ctx, `INSERT INTO tax_official_items(code,run_date,description,search_text,vat_rate,taxable,taxable_label,last_seen_import_id)
 VALUES($1,14000101,'کاغذ','کاغذ',0,false,'معاف',$2)`, taxCode, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		e.db.Exec(e.ctx, "DELETE FROM tax_official_items WHERE last_seen_import_id=$1", snapshot)
		e.db.Exec(e.ctx, "DELETE FROM tax_official_catalog_imports WHERE id=$1", snapshot)
	})
	in := e.input(false, e.goods(e.p1, e.w1, "2", "1000"))
	in.TaxMappings = []purchase.TaxMapping{{LineIndex: 0, ItemCode: taxCode, UnitCode: "1627"}}
	wrong := dec("2001")
	in.ImportTotal = &wrong
	if _, err := e.m.Create(e.ctx, e.tn, e.user, in); code(err) != "IMPORT_TOTAL_MISMATCH" {
		t.Fatalf("mismatch: %v", err)
	}
	correct := dec("2000")
	in.ImportTotal = &correct
	inv, err := e.m.Create(e.ctx, e.tn, e.user, in)
	if err != nil {
		t.Fatal(err)
	}
	if !inv.FinalAmount.Equal(correct) || !e.stock(e.p1, e.w1).Equal(dec("2")) {
		t.Fatal("incorrect purchase amount or stock")
	}
	if e.count("SELECT COUNT(*) FROM tax_item_codes WHERE tenant_id=$1 AND item_id=$2 AND tax_item_code=$3", e.tn, e.p1, taxCode) != 1 {
		t.Fatal("missing verified item mapping")
	}
	in.TaxMappings[0].ItemCode = "0000000000000"
	if _, err := e.m.Create(e.ctx, e.tn, e.user, in); err == nil {
		t.Fatal("conflict accepted")
	}
	if e.count("SELECT COUNT(*) FROM purchase_invoices WHERE tenant_id=$1", e.tn) != 1 || !e.stock(e.p1, e.w1).Equal(dec("2")) {
		t.Fatal("failed import modified invoice or stock")
	}
}
