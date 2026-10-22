package partyreports_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"

	"context"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/xuri/excelize/v2"
	"io/fs"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/migrate"
	"github.com/saas-accounting/backend/internal/store/partyreports"
	"github.com/saas-accounting/backend/migrations"
	"github.com/shopspring/decimal"
)

type env struct {
	t                  *testing.T
	ctx                context.Context
	db                 *pgxpool.Pool
	svc                *partyreports.Service
	tn, user, fy, recv uuid.UUID
	n                  int
}

func d(n int64) decimal.Decimal { return decimal.NewFromInt(n) }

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
	e := &env{t: t, ctx: ctx, db: db, svc: partyreports.New(db, detailactivity.NewReader(db))}
	e.must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	e.must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('طرف حساب', $1, $2) RETURNING id`, "pr"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	e.must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&e.fy))
	e.must(db.QueryRow(ctx, `SELECT id FROM ledger_accounts WHERE tenant_id = $1 AND code = '10301'`, e.tn).Scan(&e.recv))
	return e
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

// party — طرف حساب با تفصیلی خودش
func (e *env) party(code, name, typ string) (uuid.UUID, uuid.UUID) {
	var det, id uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, $2, $3) RETURNING id`, e.tn, fmt.Sprintf("119%04s", code), name).Scan(&det))
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		e.tn, code, name, typ, det).Scan(&id))
	return id, det
}

// entry — سند دفتر (یک ردیف روی تفصیلی شخص) با منبع واقعی؛ module خالی = سند دستی
func (e *env) entry(detail uuid.UUID, date, status string, debit, credit int64, module, docType, ref string) uuid.UUID {
	e.n++
	var id, line uuid.UUID
	src := "auto"
	if module == "" {
		src = "manual"
	}
	var jn any
	if status == "final" {
		jn = e.n
	}
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO journal_entries (tenant_id, fiscal_year_id, document_number, journal_number, entry_date, description, status, total_debit, total_credit,
	       created_by, source, source_module, source_document_type, source_document_id, source_document_number, posted_at, posted_by)
	       VALUES ($1, $2, $3, $4, $5, 'سند', $6::text::journal_status_enum, $7, $7, $8, $9::journal_source_enum, NULLIF($10, ''), NULLIF($11, ''),
	               CASE WHEN $10 = '' THEN NULL ELSE gen_random_uuid()::text END, NULLIF($12, ''),
	               CASE WHEN $6::text = 'final' THEN NOW() END, CASE WHEN $6::text = 'final' THEN $8::uuid END) RETURNING id`,
		e.tn, e.fy, e.n, jn, date, status, debit+credit, e.user, src, module, docType, ref).Scan(&id))
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO journal_lines (entry_id, line_no, account_id, debit, credit) VALUES ($1, 1, $2, $3, $4) RETURNING id`, id, e.recv, debit, credit).Scan(&line))
	_, err := e.db.Exec(e.ctx, `INSERT INTO journal_line_tafsilis (line_id, tafsili_id, sort_order) VALUES ($1, $2, 0)`, line, detail)
	e.must(err)
	return id
}

func q(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return v
}

func codes[T any](rows []T, f func(T) string) map[string]bool {
	m := map[string]bool{}
	for _, r := range rows {
		m[f(r)] = true
	}
	return m
}

// ۳۹: بدهکار، بستانکار و بی‌حساب — هرکدام فقط در گزارش خودش
func TestBalances(t *testing.T) {
	e := setup(t)
	_, a := e.party("1", "بدهکار", "buyer_seller")
	_, b := e.party("2", "بستانکار", "buyer_seller")
	_, c := e.party("3", "تسویه‌شده", "marketer")
	e.party("4", "بی‌گردش", "employee")
	e.entry(a, "2026-07-01", "temp", 900, 0, "STORE", "SALE_INVOICE", "1")
	e.entry(b, "2026-07-01", "final", 0, 400, "STORE", "PURCHASE_INVOICE", "1")
	e.entry(c, "2026-07-01", "final", 1000, 0, "STORE", "SALE_INVOICE", "2")
	e.entry(c, "2026-07-05", "temp", 0, 1000, "TREASURY", "RECEIPT", "1")
	e.entry(a, "2026-07-06", "voided", 0, 900, "TREASURY", "RECEIPT", "2") // باطل ← بی‌اثر
	get := func(nature string, v url.Values) map[string]bool {
		rows, _, _, err := e.svc.Balances(e.ctx, e.tn, nature, v)
		if err != nil {
			t.Fatal(err)
		}
		return codes(rows, func(r partyreports.BalanceRow) string { return r.Code })
	}
	if m := get("debtors", q()); len(m) != 1 || !m["1"] {
		t.Errorf("بدهکاران: %v", m)
	}
	if m := get("creditors", q()); len(m) != 1 || !m["2"] {
		t.Errorf("بستانکاران: %v", m)
	}
	if m := get("zero", q()); len(m) != 1 || !m["3"] {
		t.Errorf("بی‌حساب (گردش‌دار با مانده‌ی صفر): %v", m)
	}
	if m := get("zero", q("include_idle", "1")); len(m) != 2 || !m["4"] {
		t.Errorf("بی‌حساب با بی‌گردش‌ها: %v", m)
	}
	// تا ۲ تیر: «تسویه‌شده» هنوز بدهکار بود
	if m := get("debtors", q("as_of", "2026-07-02")); !m["3"] {
		t.Errorf("مانده در تاریخ: %v", m)
	}
	rows, tot, _, _ := e.svc.Balances(e.ctx, e.tn, "zero", q())
	if !rows[0].Debit.Equal(d(1000)) || !rows[0].Credit.Equal(d(1000)) || !tot.Balance.IsZero() {
		t.Errorf("جمع بدهکار/بستانکار بی‌حساب: %+v", rows[0])
	}
	// فیلتر نوع طرف حساب
	if m := get("zero", q("include_idle", "1", "f.party_type.in", "employee")); len(m) != 1 || !m["4"] {
		t.Errorf("فیلتر نوع: %v", m)
	}
}

// ۴۰ و ۴۱: گردش و صورت‌حساب — افتتاحیه، فروش، دریافت، سند دستی؛ ترتیب، مانده‌ی جاری و برابری با دفتر
func TestLedgerAndStatement(t *testing.T) {
	e := setup(t)
	pid, det := e.party("10", "مشتری", "buyer_seller")
	e.entry(det, "2026-06-01", "final", 500, 0, "STORE", "PARTY_OPENING", "10") // افتتاحیه (پیش از دوره)
	e.entry(det, "2026-07-02", "temp", 2000, 0, "STORE", "SALE_INVOICE", "7")
	e.entry(det, "2026-07-04", "temp", 0, 1500, "TREASURY", "RECEIPT", "3")
	e.entry(det, "2026-07-06", "final", 0, 100, "", "", "") // سند دستی
	l, err := e.svc.PartyLedger(e.ctx, e.tn, pid, detailactivity.TurnoverFilter{From: mustDate("2026-07-01"), To: mustDate("2026-07-31")})
	if err != nil {
		t.Fatal(err)
	}
	if !l.Opening.Equal(d(500)) || l.Total != 3 || !l.TotalDebit.Equal(d(2000)) || !l.TotalCredit.Equal(d(1600)) || !l.Closing.Equal(d(900)) {
		t.Fatalf("گردش: اول=%s تعداد=%d بدهکار=%s بستانکار=%s پایان=%s", l.Opening, l.Total, l.TotalDebit, l.TotalCredit, l.Closing)
	}
	want := []struct {
		mod string
		bal int64
	}{{"STORE", 2500}, {"TREASURY", 1000}, {"", 900}}
	for i, w := range want {
		if l.Rows[i].SourceModule != w.mod || !l.Rows[i].Balance.Equal(d(w.bal)) {
			t.Errorf("ردیف %d: %s %s", i, l.Rows[i].SourceModule, l.Rows[i].Balance)
		}
	}
	// صورت‌حساب = همان داده؛ مانده‌ی پایان با مانده‌ی دفتر (فرم‌ها) برابر
	bal, _ := detailactivity.NewReader(e.db).Balances(e.ctx, e.tn, []uuid.UUID{det})
	if !l.Closing.Equal(bal[det]) {
		t.Errorf("صورت‌حساب ≠ دفتر: %s ≠ %s", l.Closing, bal[det])
	}
	if _, err := e.svc.PartyLedger(e.ctx, uuid.New(), pid, detailactivity.TurnoverFilter{From: mustDate("2026-07-01"), To: mustDate("2026-07-31")}); err == nil {
		t.Error("شخص شرکت دیگر نباید پیدا شود")
	}
}

// ۴۲ و ۴۳: عملکرد و رده‌بندی — فروش ۱۰۰، برگشت ۲۰ ← خالص ۸۰؛ رتبه طبق معیار انتخابی
func TestCustomerAnalytics(t *testing.T) {
	e := setup(t)
	a, _ := e.party("21", "الف", "buyer_seller")
	b, _ := e.party("22", "ب", "buyer_seller")
	c, _ := e.party("23", "ج", "buyer_seller")
	emp, _ := e.party("24", "کارکن", "employee")
	inv := func(party uuid.UUID, date string, net, vat, cost int64) uuid.UUID {
		e.n++
		var id uuid.UUID
		e.must(e.db.QueryRow(e.ctx, `INSERT INTO sale_invoices (tenant_id, fiscal_year_id, invoice_number, invoice_date, party_id, settlement_type, final_amount, vat_total, cost_total)
		       VALUES ($1, $2, $3, $4, $5, 'credit', $6, $7, $8) RETURNING id`, e.tn, e.fy, e.n, date, party, net+vat, vat, cost).Scan(&id))
		return id
	}
	ret := func(party, orig uuid.UUID, date string, net, cost int64) {
		e.n++
		_, err := e.db.Exec(e.ctx, `INSERT INTO sale_returns (tenant_id, fiscal_year_id, return_number, return_date, original_invoice_id, party_id, final_amount, vat_total, cost_total)
		       VALUES ($1, $2, $3, $4, $5, $6, $7, 0, $8)`, e.tn, e.fy, e.n, date, orig, party, net, cost)
		e.must(err)
	}
	i1 := inv(a, "2026-07-01", 60, 6, 30)
	inv(a, "2026-07-03", 40, 4, 20)  // الف: فروش ۱۰۰ (بدون مالیات)، بهای تمام‌شده ۵۰
	ret(a, i1, "2026-07-04", 20, 10) // برگشت ۲۰ (بهای ۱۰) ← خالص ۸۰، سود ۴۰
	inv(b, "2026-07-02", 90, 9, 45)  // ب: یک فاکتور ۹۰
	for _, day := range []string{"2026-07-05", "2026-07-06", "2026-07-07"} {
		inv(c, day, 10, 0, 5) // ج: سه فاکتور، خالص ۳۰
	}
	inv(emp, "2026-07-02", 999, 0, 0) // کارکن ← بیرون از تحلیل مشتری
	inv(a, "2026-08-10", 1000, 0, 0)  // خارج از بازه
	rng := func(kv ...string) url.Values {
		return q(append([]string{"from", "2026-07-01", "to", "2026-07-31"}, kv...)...)
	}
	rows, tot, _, err := e.svc.Customers(e.ctx, e.tn, rng("sort", "net_sales", "dir", "desc"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || tot.Count != 3 {
		t.Fatalf("فقط خریدار/فروشنده‌ها در بازه: %d", len(rows))
	}
	ra := rows[0]
	if ra.Code != "22" || rows[1].Code != "21" || rows[2].Code != "23" || ra.Rank != 1 || rows[2].Rank != 3 {
		t.Errorf("رتبه بر اساس فروش خالص: %v %v %v", ra.Code, rows[1].Code, rows[2].Code)
	}
	al := rows[1]
	if !al.Sales.Equal(d(100)) || !al.Returns.Equal(d(20)) || !al.NetSales.Equal(d(80)) || al.InvoiceCount != 2 || al.ReturnCount != 1 ||
		!al.AvgInvoice.Equal(d(40)) || !al.GrossProfit.Equal(d(40)) || !al.Margin.Equal(d(50)) {
		t.Errorf("عملکرد «الف»: %+v", al)
	}
	// رتبه بر اساس تعداد فاکتور: ج اول
	if rows, _, _, _ = e.svc.Customers(e.ctx, e.tn, rng("sort", "invoice_count", "dir", "desc")); rows[0].Code != "23" || rows[0].Rank != 1 {
		t.Errorf("رتبه بر اساس تعداد: %v", rows[0].Code)
	}
	// رتبه روی کل نتیجه، نه صفحه: صفحه‌ی دوم با اندازه‌ی ۱ ← رتبه ۲
	if rows, _, _, _ = e.svc.Customers(e.ctx, e.tn, rng("sort", "net_sales", "dir", "desc", "page", "2", "page_size", "1")); rows[0].Rank != 2 {
		t.Errorf("رتبه در صفحه‌ی دوم: %d", rows[0].Rank)
	}
	// بازه‌ی فروش خالص
	if rows, _, _, _ = e.svc.Customers(e.ctx, e.tn, rng("f.net_sales.min", "50", "f.net_sales.max", "85")); len(rows) != 1 || rows[0].Code != "21" {
		t.Errorf("فیلتر بازه‌ی فروش: %d", len(rows))
	}
}

func TestInvoiceAgingUsesDueDateAndOpenAmount(t *testing.T) {
	testInvoiceAging(t)
}

func TestFreshDatabaseInvoiceAging(t *testing.T) {
	adminDSN := os.Getenv("MIGRATE_TEST_ADMIN")
	if adminDSN == "" {
		t.Skip("MIGRATE_TEST_ADMIN تنظیم نشده")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	database := "aging_" + uuid.NewString()[:8]
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+database); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(ctx, `DROP DATABASE `+database+` WITH (FORCE)`) }()
	config, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Database = database
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	sqlFS, err := fs.Sub(migrations.FS, "sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.New(db, sqlFS).Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ('09120000001','کاربر تست','x')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	t.Setenv("REKAR_TEST_DB", adminDSN+" dbname="+database)
	testInvoiceAging(t)
}

func testInvoiceAging(t *testing.T) {
	e := setup(t)
	party, _ := e.party("25", "مشتری سررسید", "buyer_seller")
	today := time.Now().In(time.FixedZone("IRST", 3*3600+1800)).Format("2006-01-02")
	invoiceDate := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	overdue := time.Now().AddDate(0, 0, -10).Format("2006-01-02")
	future := time.Now().AddDate(0, 0, 10).Format("2006-01-02")
	insertSale := func(no int, due any, amount int64) uuid.UUID {
		var id uuid.UUID
		e.must(e.db.QueryRow(e.ctx, `INSERT INTO sale_invoices (tenant_id,fiscal_year_id,invoice_number,invoice_date,due_date,party_id,settlement_type,final_amount)
			VALUES ($1,$2,$3,$4,$5,$6,'credit',$7) RETURNING id`, e.tn, e.fy, no, invoiceDate, due, party, amount).Scan(&id))
		return id
	}
	a := insertSale(1, overdue, 1000)
	insertSale(2, future, 2000)
	insertSale(3, nil, 3000)
	_, err := e.db.Exec(e.ctx, `INSERT INTO sale_returns (tenant_id,fiscal_year_id,return_number,return_date,original_invoice_id,party_id,final_amount)
	 VALUES ($1,$2,1,$3,$4,$5,400)`, e.tn, e.fy, today, a, party)
	e.must(err)
	rows, totals, err := e.svc.Aging(e.ctx, e.tn, "receivable")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || totals.Count != 3 || !totals.Outstanding.Equal(d(5600)) || !totals.Overdue1To30.Equal(d(600)) || !totals.Future.Equal(d(2000)) || !totals.NoDue.Equal(d(3000)) {
		t.Fatalf("گزارش سررسید مطالبات: rows=%d totals=%+v", len(rows), totals)
	}
	_, err = e.db.Exec(e.ctx, `INSERT INTO purchase_invoices (tenant_id,fiscal_year_id,invoice_number,invoice_date,due_date,party_id,settlement_type,final_amount)
	 VALUES ($1,$2,1,$3,$3,$4,'credit',700)`, e.tn, e.fy, today, party)
	e.must(err)
	_, payable, err := e.svc.Aging(e.ctx, e.tn, "payable")
	if err != nil || !payable.DueToday.Equal(d(700)) {
		t.Fatalf("گزارش سررسید بدهی: %+v err=%v", payable, err)
	}
}

// ۴۴: آخرین معامله — فروش روز ۱ و دریافت روز ۵ ← روز ۵؛ سند دستی و سند ابطال‌شده آخرین معامله نیستند
func TestLastTransactions(t *testing.T) {
	e := setup(t)
	_, a := e.party("31", "فعال", "buyer_seller")
	_, b := e.party("32", "قدیمی", "buyer_seller")
	e.party("33", "بی‌معامله", "buyer_seller")
	e.entry(a, "2026-07-01", "temp", 1000, 0, "STORE", "SALE_INVOICE", "41")
	e.entry(a, "2026-07-05", "temp", 0, 1000, "TREASURY", "RECEIPT", "9")
	e.entry(a, "2026-07-09", "final", 0, 50, "", "", "") // سند دستی ← معامله نیست
	e.entry(b, "2026-01-10", "final", 300, 0, "STORE", "SALE_INVOICE", "2")
	cancelled := e.entry(b, "2026-07-20", "final", 0, 300, "TREASURY", "RECEIPT", "5")
	_, err := e.db.Exec(e.ctx, `INSERT INTO journal_entries (tenant_id, fiscal_year_id, document_number, entry_date, description, status, source, source_ref, total_debit, total_credit, created_by)
	       VALUES ($1, $2, 999, '2026-07-21', 'معکوس', 'temp', 'reversal', $3, 300, 300, $4)`, e.tn, e.fy, cancelled, e.user)
	e.must(err)
	rows, total, _, err := e.svc.LastTransactions(e.ctx, e.tn, q("sort", "code"))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]partyreports.LastRow{}
	for _, r := range rows {
		by[r.Code] = r
	}
	if total != 2 || by["31"].Date == nil || by["31"].Date.Format("2006-01-02") != "2026-07-05" || by["31"].Module != "TREASURY" || !by["31"].Amount.Equal(d(1000)) {
		t.Errorf("آخرین معامله‌ی «فعال»: %+v (total=%d)", by["31"], total)
	}
	if by["32"].Date == nil || by["32"].Date.Format("2006-01-02") != "2026-01-10" {
		t.Errorf("دریافت ابطال‌شده نباید آخرین معامله باشد: %+v", by["32"])
	}
	// بی‌فعالیت از ۱ فروردین تا ۱ تیر: آخرین معامله پیش از ۱ تیر
	if rows, _, _, _ = e.svc.LastTransactions(e.ctx, e.tn, q("f.last_date.max", "2026-06-21")); len(rows) != 1 || rows[0].Code != "32" {
		t.Errorf("فیلتر «پیش از»: %d", len(rows))
	}
	if _, total, _, _ = e.svc.LastTransactions(e.ctx, e.tn, q("include_none", "1")); total != 3 {
		t.Errorf("با اشخاص بی‌معامله: %d", total)
	}
}

func mustDate(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

// خروجی‌ها: صورت‌حساب HTML رسمی، Excel گردش، نگهبان ماژول/زیرمجموعه/دسترسی
func TestOutputsAndGuards(t *testing.T) {
	e := setup(t)
	pid, det := e.party("50", "مشتری چاپی", "buyer_seller")
	e.entry(det, "2026-06-01", "final", 700, 0, "STORE", "PARTY_OPENING", "50")
	e.entry(det, "2026-07-02", "temp", 1200, 0, "STORE", "SALE_INVOICE", "88")
	router := chi.NewRouter()
	perms := []string{"store:party_report:read"}
	mods := []string{"SAL"}
	partyreports.NewHandler(e.svc).RegisterRoutes(router, func(n http.Handler) http.Handler { return n }, func(n http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := contextkey.WithActiveModules(contextkey.WithTenantID(r.Context(), e.tn), mods)
			n.ServeHTTP(w, r.WithContext(contextkey.WithPermissions(ctx, perms)))
		})
	})
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	w := get("/store/party-reports/statement/" + pid.String() + "/print?from=2026-07-01&to=2026-07-31&auto=0")
	body := w.Body.String()
	// سند خودکار بی‌نوع سند ← «سند خودکار فروشگاه 88»، نه «سند دستی»
	for _, want := range []string{"صورت‌حساب شخص", "مشتری چاپی", "مانده‌ی ابتدای دوره", "700", "1,900", "سند خودکار فروشگاه 88"} {
		if !strings.Contains(body, want) {
			t.Errorf("صورت‌حساب HTML فاقد %q (%d)", want, w.Code)
		}
	}
	if strings.Contains(body, "سند دستی") {
		t.Error("سند خودکار نباید «سند دستی» نمایش داده شود")
	}
	w = get("/store/party-reports/ledger/" + pid.String() + "?from=2026-07-01&to=2026-07-31&format=xlsx&statement=1")
	f, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if w.Code != 200 || err != nil {
		t.Fatalf("Excel صورت‌حساب: %d %v", w.Code, err)
	}
	rows, _ := f.GetRows("Sheet1")
	if last := rows[len(rows)-1]; last[0] != "جمع و مانده‌ی نهایی" {
		t.Errorf("ردیف پایانی Excel: %v", last)
	}
	// بدون دسترسی تحلیل مشتری ← رد؛ بدون ماژول فروشگاه ← رد
	if w = get("/store/party-reports/customers?from=2026-07-01&to=2026-07-31"); w.Code != 403 {
		t.Errorf("دسترسی تحلیل مشتری: %d", w.Code)
	}
	mods = []string{"ACC"}
	if w = get("/store/party-reports/balances/debtors"); w.Code == 200 {
		t.Errorf("بدون ماژول فروشگاه باید بسته باشد")
	}
}
