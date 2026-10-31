package party_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
	"github.com/saas-accounting/backend/internal/store/party"
)

//	REKAR_TEST_DB='postgres:///v14?host=/tmp&port=5433&user=postgres'

type env struct {
	ctx  context.Context
	db   *pgxpool.Pool
	tn   uuid.UUID
	user uuid.UUID
	svc  *party.Service
}

func customerRows(data [][]string) []x.Row {
	sh := &x.Sheet{Rows: data}
	return x.Rows(sh, x.Mapping{"code": 0, "name": 1, "legal_kind": 2, "mobile": 3, "active": 4})
}

func completeCustomerRows(data [][]string) []x.Row {
	sh := &x.Sheet{Rows: data}
	return x.Rows(sh, x.Mapping{"code": 0, "name": 1, "party_type": 2, "mobile": 3, "email": 4,
		"send_activity": 5, "opening_status": 6, "opening_amount": 7, "active": 8})
}

func TestImportCustomersCreatesLinkedDetailsAtomically(t *testing.T) {
	e := setup(t)
	rows := customerRows([][]string{{"7001", "مشتری اکسل حقیقی", "حقیقی", "09121234567", "بله"}, {"", "مشتری اکسل حقوقی", "حقوقی", "", "خیر"}})

	dry, err := e.svc.ImportCustomers(e.ctx, e.tn, e.user, rows, true)
	if err != nil || len(dry.Errors) != 0 || dry.Created != 0 || dry.Info["valid_customers"] != 2 {
		t.Fatalf("بررسی آزمایشی: result=%+v err=%v", dry, err)
	}
	var count int
	_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM parties WHERE tenant_id = $1`, e.tn).Scan(&count)
	if count != 0 {
		t.Fatalf("بررسی آزمایشی داده ثبت کرد: %d", count)
	}

	got, err := e.svc.ImportCustomers(e.ctx, e.tn, e.user, rows, false)
	if err != nil || len(got.Errors) != 0 || got.Created != 2 {
		t.Fatalf("ورود نهایی: result=%+v err=%v", got, err)
	}
	var linked, type11 int
	if err := e.db.QueryRow(e.ctx, `SELECT count(*), count(*) FILTER (WHERE t.type_id = 11)
		FROM parties p JOIN tafsili_accounts t ON t.id = p.accounting_detail_id
		WHERE p.tenant_id = $1`, e.tn).Scan(&linked, &type11); err != nil || linked != 2 || type11 != 2 {
		t.Fatalf("اتصال تفصیلی: linked=%d type11=%d err=%v", linked, type11, err)
	}

	// فیلدهای تکمیلی اکسل باید از همان مسیر فرم، نوع تفصیلی و سند مانده قبلی را بسازند.
	e.fy(t)
	complete := completeCustomerRows([][]string{
		{"7101", "بدهکار پیامکی", "خریدار/فروشنده", "09121111111", "", "پیامک", "بدهکار", "1250000", "بله"},
		{"7102", "بازاریاب بی حساب", "بازاریاب", "", "agent@example.com", "خیر", "بی حساب", "0", "بله"},
	})
	imported, err := e.svc.ImportCustomers(e.ctx, e.tn, e.user, complete, false)
	if err != nil || len(imported.Errors) != 0 || imported.Created != 2 {
		t.Fatalf("ورود فیلدهای تکمیلی: result=%+v err=%v", imported, err)
	}
	var sms bool
	var status string
	var amount int64
	var detailType int16
	var voucherCount int
	if err := e.db.QueryRow(e.ctx, `SELECT p.send_activity_sms, p.opening_status, p.opening_amount::bigint, t.type_id,
		(SELECT count(*) FROM journal_entries j WHERE j.tenant_id=p.tenant_id AND j.source_module='STORE' AND j.source_document_id=p.id::text)
		FROM parties p JOIN tafsili_accounts t ON t.id=p.accounting_detail_id WHERE p.tenant_id=$1 AND p.code='7101'`, e.tn).
		Scan(&sms, &status, &amount, &detailType, &voucherCount); err != nil || !sms || status != "debtor" || amount != 1_250_000 || detailType != 11 || voucherCount != 1 {
		t.Fatalf("ذخیره فیلدها/سند مانده: sms=%v status=%s amount=%d type=%d vouchers=%d err=%v", sms, status, amount, detailType, voucherCount, err)
	}
	if err := e.db.QueryRow(e.ctx, `SELECT t.type_id FROM parties p JOIN tafsili_accounts t ON t.id=p.accounting_detail_id
		WHERE p.tenant_id=$1 AND p.code='7102'`, e.tn).Scan(&detailType); err != nil || detailType != 12 {
		t.Fatalf("نوع بازاریاب: type=%d err=%v", detailType, err)
	}

	badRows := customerRows([][]string{{"7992", "ردیف سالم", "حقیقی", "", "بله"}, {"7993", "ردیف خراب", "نامعتبر", "", "بله"}})
	badResult, err := e.svc.ImportCustomers(e.ctx, e.tn, e.user, badRows, false)
	if err != nil || len(badResult.Errors) != 1 || badResult.Created != 0 {
		t.Fatalf("ورود دارای خطا: result=%+v err=%v", badResult, err)
	}
	_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM parties WHERE tenant_id = $1 AND code = '7992'`, e.tn).Scan(&count)
	if count != 0 {
		t.Fatal("در ورود دارای خطا، ردیف سالم نیز نباید ثبت شود")
	}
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
	e := &env{ctx: ctx, db: db}
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user)
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('طرف', $1, $2) RETURNING id`, "pt"+uuid.NewString()[:8], e.user).Scan(&e.tn); err != nil {
		t.Fatal(err)
	}
	e.svc = party.NewService(db, posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(db)), posting.NewEngine(accrepo.NewPostingRepo(db)))
	return e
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

// detail — رده و شرکتِ تفصیلی مرتبط، از خود جدول Accounting
func (e *env) detail(id uuid.UUID) (typeID int16, tenant uuid.UUID, name, code string) {
	_ = e.db.QueryRow(e.ctx, `SELECT type_id, tenant_id, name, code FROM tafsili_accounts WHERE id = $1`, id).Scan(&typeID, &tenant, &name, &code)
	return
}

func TestTypesAndAccountingDetail(t *testing.T) {
	e := setup(t)
	want := map[party.Type]int16{party.TypeBuyerSeller: 11, party.TypeMarketer: 12, party.TypeEmployee: 14}
	for typ, kind := range want {
		p, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "شرکت آرمان تجارت " + string(typ), Type: typ})
		if err != nil {
			t.Fatalf("%s: %s", typ, code(err))
		}
		tid, tenant, name, dcode := e.detail(p.AccountingDetailID)
		if p.AccountingDetailID == uuid.Nil || tid != kind || tenant != e.tn || name != p.Name || dcode != p.AccountingCode || len(dcode) != 7 {
			t.Errorf("%s ← تفصیلی رده %d (انتظار %d)، شرکت %v، نام %q، کد %q", typ, tid, kind, tenant == e.tn, name, dcode)
		}
	}
	if _, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "بی‌نوع"}); code(err) != "PARTY_TYPE_REQUIRED" {
		t.Errorf("نوع الزامی: %v", err)
	}
	if _, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "ناشناخته", Type: "supplier"}); code(err) != "PARTY_TYPE_INVALID" {
		t.Errorf("نوع ناشناخته: %v", err)
	}
	// شکست بعد از ساخت تفصیلی ← هیچ تفصیلی یتیمی نمی‌ماند (یک تراکنش)
	before := 0
	_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM tafsili_accounts WHERE tenant_id = $1`, e.tn).Scan(&before)
	p1, _ := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "اول", Type: party.TypeBuyerSeller})
	// شکست در آخرین گام (سند مانده‌ی قبلی با دوره‌ی ناموجود) پس از ساخت تفصیلی و طرف حساب
	if _, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "شکست‌خورده", Type: party.TypeBuyerSeller,
		OpeningStatus: party.OpeningDebtor, OpeningAmount: decimal.NewFromInt(1000), FiscalYearID: uuid.New()}); code(err) != "FISCAL_YEAR_NOT_FOUND" {
		t.Errorf("شکست پایانی: %v", code(err))
	}
	after := 0
	_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM tafsili_accounts WHERE tenant_id = $1`, e.tn).Scan(&after)
	if after != before+1 || p1 == nil {
		t.Errorf("تفصیلی یتیم پس از شکست: %d ← %d", before, after)
	}
}

func TestChangeType(t *testing.T) {
	e := setup(t)
	p, _ := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "پویا", Type: party.TypeBuyerSeller, Mobile: "09121234567", SendActivityBySMS: true})
	for _, step := range []struct {
		to   party.Type
		kind int16
	}{{party.TypeEmployee, 14}, {party.TypeMarketer, 12}, {party.TypeBuyerSeller, 11}} {
		u, err := e.svc.Update(e.ctx, e.tn, e.user, p.ID, &party.Input{Name: "پویا نو", Type: step.to, Mobile: "09121234567", SendActivityBySMS: true})
		if err != nil {
			t.Fatalf("← %s: %s", step.to, code(err))
		}
		tid, _, name, dcode := e.detail(u.AccountingDetailID)
		if tid != step.kind || name != "پویا نو" || u.AccountingDetailID != p.AccountingDetailID || dcode != u.AccountingCode {
			t.Errorf("← %s: رده %d (انتظار %d)، نام %q، همان تفصیلی %v", step.to, tid, step.kind, name, u.AccountingDetailID == p.AccountingDetailID)
		}
		if step.to != party.TypeBuyerSeller && (u.SendActivityBySMS || u.SendActivityByEmail) {
			t.Errorf("نوع غیر خریدار/فروشنده ← ارسال گردش خاموش")
		}
	}
	// تفصیلیِ دارای سند حسابداری رده عوض نمی‌کند
	var moen, other uuid.UUID
	_ = e.db.QueryRow(e.ctx, `SELECT a.id FROM ledger_accounts a JOIN moen_tafsili_types m ON m.moen_id = a.id AND m.type_id = 11 WHERE a.tenant_id = $1 LIMIT 1`, e.tn).Scan(&moen)
	_ = e.db.QueryRow(e.ctx, `SELECT a.id FROM ledger_accounts a WHERE a.tenant_id = $1 AND a.is_postable AND NOT EXISTS (SELECT 1 FROM moen_tafsili_types m WHERE m.moen_id = a.id) LIMIT 1`, e.tn).Scan(&other)
	var fy, entry, line uuid.UUID
	_ = e.db.QueryRow(e.ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, 'س', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&fy)
	if err := e.db.QueryRow(e.ctx, `INSERT INTO journal_entries (tenant_id, fiscal_year_id, document_number, entry_date, description, created_by)
	                               VALUES ($1, $2, 1, '2026-05-01', 'آزمون', $3) RETURNING id`, e.tn, fy, e.user).Scan(&entry); err != nil {
		t.Fatalf("ساخت سند آزمون: %v", err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO journal_lines (entry_id, line_no, account_id, debit, credit) VALUES ($1, 1, $2, 10, 0) RETURNING id`, entry, moen).Scan(&line); err != nil {
		t.Fatalf("ردیف سند آزمون: %v", err)
	}
	if _, err := e.db.Exec(e.ctx, `INSERT INTO journal_line_tafsilis (line_id, tafsili_id) VALUES ($1, $2)`, line, p.AccountingDetailID); err != nil {
		t.Fatalf("تفصیلی ردیف: %v", err)
	}
	if _, err := e.svc.Update(e.ctx, e.tn, e.user, p.ID, &party.Input{Name: "پویا", Type: party.TypeEmployee}); code(err) != "DETAIL_IN_USE" {
		t.Errorf("تغییر نوع طرف حساب دارای گردش: %v", err)
	}
	if err := e.svc.Delete(e.ctx, e.tn, p.ID); code(err) != "DETAIL_IN_USE" {
		t.Errorf("حذف طرف حساب دارای گردش: %v", err)
	}
	_ = other
}

func TestNotificationRules(t *testing.T) {
	e := setup(t)
	ok := func(in party.Input, want string) {
		t.Helper()
		_, err := e.svc.Create(e.ctx, e.tn, e.user, &in)
		if code(err) != want {
			t.Errorf("%+v ← %q (انتظار %q)", in, code(err), want)
		}
	}
	ok(party.Input{Name: "a", Type: party.TypeBuyerSeller, SendActivityBySMS: true, Mobile: "۰۹۱۲۱۲۳۴۵۶۷"}, "")
	ok(party.Input{Name: "b", Type: party.TypeBuyerSeller, SendActivityBySMS: true}, "SMS_NEEDS_MOBILE")
	ok(party.Input{Name: "c", Type: party.TypeBuyerSeller, SendActivityByEmail: true, Email: "info@example.com"}, "")
	ok(party.Input{Name: "d", Type: party.TypeBuyerSeller, SendActivityByEmail: true}, "EMAIL_NEEDS_EMAIL")
	ok(party.Input{Name: "e", Type: party.TypeBuyerSeller, Email: "نامعتبر"}, "EMAIL_INVALID")
	ok(party.Input{Name: "f", Type: party.TypeBuyerSeller, Mobile: "12345"}, "MOBILE_INVALID")
	// بازاریاب و کارکن: ترجیح ارسال نرمال‌سازی می‌شود (خاموش)
	m, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "g", Type: party.TypeMarketer, SendActivityBySMS: true})
	if err != nil || m.SendActivityBySMS {
		t.Errorf("بازاریاب + پیامک ← خاموش: %v %+v", err, m)
	}
	w, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "h", Type: party.TypeEmployee, SendActivityByEmail: true})
	if err != nil || w.SendActivityByEmail {
		t.Errorf("کارکن + ایمیل ← خاموش: %v", err)
	}
}

func TestAddress(t *testing.T) {
	e := setup(t)
	var tehran, isfahan, tehranCity, isfahanCity int32
	_ = e.db.QueryRow(e.ctx, `SELECT id FROM geo_provinces WHERE name = 'تهران'`).Scan(&tehran)
	_ = e.db.QueryRow(e.ctx, `SELECT id FROM geo_provinces WHERE name = 'اصفهان'`).Scan(&isfahan)
	_ = e.db.QueryRow(e.ctx, `SELECT id FROM geo_cities WHERE province_id = $1 AND name = 'تهران'`, tehran).Scan(&tehranCity)
	_ = e.db.QueryRow(e.ctx, `SELECT id FROM geo_cities WHERE province_id = $1 AND name = 'اصفهان'`, isfahan).Scan(&isfahanCity)
	if tehran == 0 || tehranCity == 0 || isfahanCity == 0 {
		t.Fatal("داده‌ی جغرافیا")
	}
	ir := int16(1)
	bad := int16(99)
	cases := []struct {
		name string
		in   party.Input
		want string
	}{
		{"خالی", party.Input{}, ""},
		{"فقط کشور", party.Input{CountryID: &ir}, ""},
		{"کشور و استان", party.Input{CountryID: &ir, ProvinceID: &tehran}, ""},
		{"کامل", party.Input{CountryID: &ir, ProvinceID: &tehran, CityID: &tehranCity, Address: "خیابان آزادی", PostalCode: "۱۲۳۴۵۶۷۸۹۰"}, ""},
		{"استان بیرون از کشور", party.Input{CountryID: &bad, ProvinceID: &tehran}, "COUNTRY_INVALID"},
		{"شهر بیرون از استان", party.Input{CountryID: &ir, ProvinceID: &tehran, CityID: &isfahanCity}, "CITY_NOT_IN_PROVINCE"},
		{"شهر بی‌استان", party.Input{CountryID: &ir, CityID: &tehranCity}, "ADDRESS_INCOMPLETE"},
	}
	for _, c := range cases {
		c.in.Name, c.in.Type = "آدرس "+c.name, party.TypeBuyerSeller
		p, err := e.svc.Create(e.ctx, e.tn, e.user, &c.in)
		if code(err) != c.want {
			t.Errorf("%s: %q (انتظار %q)", c.name, code(err), c.want)
		}
		if c.name == "کامل" && err == nil && (p.CityName != "تهران" || p.ProvinceName != "تهران" || p.CountryName != "ایران" || p.PostalCode != "1234567890") {
			t.Errorf("آدرس کامل: %+v", p)
		}
	}
	// فهرست: فیلتر نوع، جست‌وجو، صفحه‌بندی، محدوده‌ی شرکت
	_, _ = e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "بازاریاب جست‌وجو", Type: party.TypeMarketer, Mobile: "09351112233"})
	list, total, err := e.svc.List(e.ctx, e.tn, party.Filter{Type: party.TypeMarketer})
	if err != nil || total != 1 || len(list) != 1 {
		t.Errorf("فیلتر نوع: %d %v", total, err)
	}
	if _, total, _ := e.svc.List(e.ctx, e.tn, party.Filter{Search: "۰۹۳۵۱"}); total != 1 {
		t.Errorf("جست‌وجوی موبایل با ارقام فارسی: %d", total)
	}
	other := setup(t)
	if _, total, _ := other.svc.List(other.ctx, other.tn, party.Filter{}); total != 0 {
		t.Errorf("محدوده‌ی شرکت: %d", total)
	}
	if _, err := other.svc.Get(other.ctx, other.tn, list[0].ID); code(err) != "PARTY_NOT_FOUND" {
		t.Errorf("خواندن طرف حساب شرکت دیگر: %v", err)
	}
}

// TestPersianSortOrder — مرتب‌سازی الفبایی فارسی (collation «persian» روی ستون نام):
// «پ» بعد از «ب» و پیش از «ت»، «چ» بعد از «ج»، «گ» بعد از «ک» — نه ترتیب کد یونیکد
func TestPersianSortOrder(t *testing.T) {
	e := setup(t)
	var coll string
	_ = e.db.QueryRow(e.ctx, `SELECT COALESCE(collation_name, '') FROM information_schema.columns WHERE table_name = 'parties' AND column_name = 'name'`).Scan(&coll)
	if coll != "persian" {
		t.Fatalf("collation ستون نام: %q", coll)
	}
	var icu bool
	_ = e.db.QueryRow(e.ctx, `SELECT collprovider = 'i' FROM pg_collation WHERE collname = 'persian'`).Scan(&icu)
	if !icu {
		t.Skip("Postgres بدون ICU؛ ترتیب فارسی در دسترس نیست")
	}
	for _, n := range []string{"گلستان", "تهران", "پارس", "چابهار", "کرمان", "بابل", "جم", "ژاله", "زنجان"} {
		if _, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: n, Type: party.TypeBuyerSeller}); err != nil {
			t.Fatal(code(err))
		}
	}
	list, _, err := e.svc.List(e.ctx, e.tn, party.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(list))
	for i, p := range list {
		got[i] = p.Name
	}
	want := "بابل،پارس،تهران،جم،چابهار،زنجان،ژاله،کرمان،گلستان"
	if strings.Join(got, "،") != want {
		t.Errorf("ترتیب الفبایی فارسی:\n  %s\nانتظار:\n  %s", strings.Join(got, "،"), want)
	}
}

// ── وضعیت قبلی و کد خودکار ──────────────────────────────────────────────

func (e *env) fy(t *testing.T) uuid.UUID {
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

type vline struct {
	moen          string
	debit, credit int64
	detail        bool
}

// voucher — سند مانده‌ی قبلی طرف حساب: وضعیت، تاریخ و ردیف‌ها (از جدول Accounting، فقط در آزمون)
func (e *env) voucher(partyID uuid.UUID) (id uuid.UUID, status, date string, lines []vline) {
	err := e.db.QueryRow(e.ctx, `SELECT id, status::text, entry_date::text FROM journal_entries WHERE tenant_id = $1 AND source_module = 'STORE'
	                             AND source_document_id = $2 AND deleted_at IS NULL AND status <> 'voided'`, e.tn, partyID.String()).Scan(&id, &status, &date)
	if err != nil {
		return uuid.Nil, "", "", nil
	}
	rows, _ := e.db.Query(e.ctx, `SELECT a.code, l.debit::bigint, l.credit::bigint, EXISTS (SELECT 1 FROM journal_line_tafsilis t WHERE t.line_id = l.id)
	                              FROM journal_lines l JOIN ledger_accounts a ON a.id = l.account_id WHERE l.entry_id = $1 ORDER BY l.line_no`, id)
	defer rows.Close()
	for rows.Next() {
		var v vline
		_ = rows.Scan(&v.moen, &v.debit, &v.credit, &v.detail)
		lines = append(lines, v)
	}
	return
}

func TestOpeningBalance(t *testing.T) {
	e := setup(t)
	fy := e.fy(t)
	amt := func(n int64) decimal.Decimal { return decimal.NewFromInt(n) }
	// بی‌حساب (پیش‌فرض): سندی نیست؛ کد خودکار و پشت‌سرهم
	a, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "الف", Type: party.TypeBuyerSeller})
	b, _ := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "ب", Type: party.TypeBuyerSeller})
	if err != nil || a.OpeningStatus != party.OpeningNone || a.OpeningVoucherID != nil || a.Code == "" || b.Code == a.Code {
		t.Fatalf("بی‌حساب و کد خودکار: %v %+v %+v", code(err), a, b)
	}
	if id, _, _, _ := e.voucher(a.ID); id != uuid.Nil {
		t.Error("بی‌حساب نباید سند داشته باشد")
	}
	// بدهکار: بدهکاران تجاری (با تفصیلی) ← تراز افتتاحیه، به تاریخ آغاز دوره
	p, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "بدهکار", Type: party.TypeBuyerSeller,
		OpeningStatus: party.OpeningDebtor, OpeningAmount: amt(1_000_000), FiscalYearID: fy})
	if err != nil {
		t.Fatalf("بدهکار: %v", code(err))
	}
	vid, status, date, lines := e.voucher(p.ID)
	want := []vline{{"10301", 1_000_000, 0, true}, {"80901", 0, 1_000_000, false}}
	if vid == uuid.Nil || p.OpeningVoucherID == nil || *p.OpeningVoucherID != vid || status != "temp" || date != "2026-03-21" || fmt.Sprint(lines) != fmt.Sprint(want) {
		t.Fatalf("سند بدهکار: %v %s %s %v", vid, status, date, lines)
	}
	// بستانکار: همان سند بازنویسی می‌شود — تراز افتتاحیه ← بستانکاران تجاری (با تفصیلی)
	in := &party.Input{Name: "بدهکار", Type: party.TypeBuyerSeller, OpeningStatus: party.OpeningCreditor, OpeningAmount: amt(500_000), FiscalYearID: fy}
	if _, err := e.svc.Update(e.ctx, e.tn, e.user, p.ID, in); err != nil {
		t.Fatalf("بستانکار: %v", code(err))
	}
	vid2, _, _, lines := e.voucher(p.ID)
	if want := []vline{{"80901", 500_000, 0, false}, {"30101", 0, 500_000, true}}; vid2 != vid || fmt.Sprint(lines) != fmt.Sprint(want) {
		t.Errorf("سند بستانکار (همان سند): %v→%v %v", vid, vid2, lines)
	}
	// تغییر نوع با سند مانده: سند کنار، تفصیلی بازطبقه‌بندی، سند دوباره
	in.Type = party.TypeMarketer
	if _, err := e.svc.Update(e.ctx, e.tn, e.user, p.ID, in); err != nil {
		t.Fatalf("تغییر نوع با مانده‌ی قبلی: %v", code(err))
	}
	if typeID, _, _, _ := e.detail(p.AccountingDetailID); typeID != 12 {
		t.Errorf("رده‌ی تفصیلی پس از تغییر نوع: %d", typeID)
	}
	if id, _, _, _ := e.voucher(p.ID); id == uuid.Nil {
		t.Error("پس از تغییر نوع، سند مانده‌ی قبلی باید دوباره ثبت شود")
	}
	// بی‌حساب: سند حذف کامل (نه باطل) — تفصیلی بی‌گردش می‌ماند
	in.OpeningStatus, in.OpeningAmount = party.OpeningNone, decimal.Zero
	got, err := e.svc.Update(e.ctx, e.tn, e.user, p.ID, in)
	var left int
	_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM journal_line_tafsilis WHERE tafsili_id = $1`, p.AccountingDetailID).Scan(&left)
	if err != nil || got.OpeningVoucherID != nil || left != 0 {
		t.Errorf("بی‌حساب: %v ردیف باقی=%d", code(err), left)
	}
	// حذف طرف حساب دارای مانده‌ی قبلی (سند موقت): سند و تفصیلی هم حذف
	q, _ := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "حذفی", Type: party.TypeBuyerSeller, OpeningStatus: party.OpeningDebtor, OpeningAmount: amt(7), FiscalYearID: fy})
	if err := e.svc.Delete(e.ctx, e.tn, q.ID); err != nil {
		t.Fatalf("حذف با مانده‌ی قبلی: %v", code(err))
	}
	if id, _, _, _ := e.voucher(q.ID); id != uuid.Nil {
		t.Error("سند مانده‌ی قبلی پس از حذف طرف حساب نباید بماند")
	}
	// سند قطعی‌شده دست نمی‌خورد
	r, _ := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "قطعی", Type: party.TypeBuyerSeller, OpeningStatus: party.OpeningDebtor, OpeningAmount: amt(9), FiscalYearID: fy})
	_, _ = e.db.Exec(e.ctx, `UPDATE journal_entries SET status = 'final', journal_number = 1 WHERE id = $1`, *r.OpeningVoucherID)
	if err := e.svc.Delete(e.ctx, e.tn, r.ID); code(err) != "ACCOUNTING_VOUCHER_FINAL" {
		t.Errorf("حذف با سند قطعی: %v", code(err))
	}
	// اعتبارسنجی
	if _, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "x", Type: party.TypeBuyerSeller, OpeningStatus: party.OpeningDebtor, FiscalYearID: fy}); code(err) != "OPENING_AMOUNT_REQUIRED" {
		t.Errorf("مبلغ الزامی: %v", code(err))
	}
	if _, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "x", Type: party.TypeBuyerSeller, OpeningStatus: party.OpeningCreditor, OpeningAmount: amt(5)}); code(err) != "FISCAL_YEAR_REQUIRED" {
		t.Errorf("دوره مالی الزامی: %v", code(err))
	}
}

// TestPartyCode — پیشنهاد خودکار (بیشترین کد عددی + ۱) و قابل ویرایش
func TestPartyCode(t *testing.T) {
	e := setup(t)
	// سناریوی خطای گزارش‌شده: طرف حسابی با کد دستی «1» از قبل هست
	if _, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Code: "1", Name: "قدیمی", Type: party.TypeBuyerSeller}); err != nil {
		t.Fatal(code(err))
	}
	if next, err := e.svc.NextCode(e.ctx, e.tn); err != nil || next != "2" {
		t.Errorf("پیشنهاد کد: %q %v", next, err)
	}
	auto, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Name: "خودکار", Type: party.TypeBuyerSeller})
	if err != nil || auto.Code != "2" {
		t.Fatalf("کد خودکار پس از کد دستی موجود: %v %+v", code(err), auto)
	}
	manual, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Code: "۵۰۰", Name: "دستی", Type: party.TypeBuyerSeller})
	if err != nil || manual.Code != "500" {
		t.Fatalf("کد دستی (ارقام فارسی): %v %+v", code(err), manual)
	}
	_, _ = e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Code: "A-900", Name: "غیرعددی", Type: party.TypeBuyerSeller})
	if next, _ := e.svc.NextCode(e.ctx, e.tn); next != "501" {
		t.Errorf("پیشنهاد = بیشترین کد عددی + ۱ (کد غیرعددی بی‌اثر): %q", next)
	}
	if _, err := e.svc.Create(e.ctx, e.tn, e.user, &party.Input{Code: "500", Name: "تکراری", Type: party.TypeBuyerSeller}); code(err) != "PARTY_CODE_DUPLICATE" {
		t.Errorf("کد تکراری: %v", code(err))
	}
	// ویرایش کد؛ خالی = همان کد قبلی
	got, err := e.svc.Update(e.ctx, e.tn, e.user, manual.ID, &party.Input{Code: "600", Name: "دستی", Type: party.TypeBuyerSeller})
	if err != nil || got.Code != "600" {
		t.Errorf("ویرایش کد: %v %+v", code(err), got)
	}
	if got, err := e.svc.Update(e.ctx, e.tn, e.user, manual.ID, &party.Input{Name: "دستی", Type: party.TypeBuyerSeller}); err != nil || got.Code != "600" {
		t.Errorf("کد خالی در ویرایش باید همان بماند: %v %+v", code(err), got)
	}
	if _, err := e.svc.Update(e.ctx, e.tn, e.user, manual.ID, &party.Input{Code: "1", Name: "دستی", Type: party.TypeBuyerSeller}); code(err) != "PARTY_CODE_DUPLICATE" {
		t.Errorf("ویرایش به کد تکراری: %v", code(err))
	}
}

func TestImportCustomerAddress(t *testing.T) {
	e := setup(t)
	makeRows := func(data [][]string) []x.Row {
		return x.Rows(&x.Sheet{Rows: data}, x.Mapping{"code": 0, "name": 1, "country": 2, "province": 3, "city": 4, "address": 5, "postal_code": 6})
	}
	rows := makeRows([][]string{
		{"8501", "آدرس کامل", "", "تهران", "تهران", "خیابان نمونه، پلاک ۱۲", "1234567890"},
		{"8502", "استان از شهر", "ايران", "", "تبريز", "خیابان دوم", ""},
		{"8503", "بدون تقسیمات", "IR", "", "", "نشانی متنی", ""},
	})
	preview, err := e.svc.ImportCustomers(e.ctx, e.tn, e.user, rows, true)
	if err != nil || len(preview.Errors) != 0 || preview.Info["valid_customers"] != 3 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	var count int
	if err := e.db.QueryRow(e.ctx, `SELECT count(*) FROM parties WHERE tenant_id=$1`, e.tn).Scan(&count); err != nil || count != 0 {
		t.Fatalf("dry run persisted data: %d %v", count, err)
	}
	result, err := e.svc.ImportCustomers(e.ctx, e.tn, e.user, rows, false)
	if err != nil || len(result.Errors) != 0 || result.Created != 3 {
		t.Fatalf("import=%+v err=%v", result, err)
	}
	var country, province, city, address, postal string
	err = e.db.QueryRow(e.ctx, `SELECT co.name,pr.name,ci.name,p.address,p.postal_code FROM parties p
 JOIN geo_countries co ON co.id=p.country_id JOIN geo_provinces pr ON pr.id=p.province_id JOIN geo_cities ci ON ci.id=p.city_id
 WHERE p.tenant_id=$1 AND p.code='8501'`, e.tn).Scan(&country, &province, &city, &address, &postal)
	if err != nil || country != "ایران" || province != "تهران" || city != "تهران" || address != "خیابان نمونه، پلاک 12" || postal != "1234567890" {
		t.Fatalf("stored address: %q %q %q %q %q %v", country, province, city, address, postal, err)
	}
	err = e.db.QueryRow(e.ctx, `SELECT pr.name,ci.name FROM parties p JOIN geo_provinces pr ON pr.id=p.province_id JOIN geo_cities ci ON ci.id=p.city_id WHERE p.tenant_id=$1 AND p.code='8502'`, e.tn).Scan(&province, &city)
	if err != nil || province != "آذربایجان شرقی" || city != "تبریز" {
		t.Fatalf("inferred province: %s %s %v", province, city, err)
	}
	bad := makeRows([][]string{{"8590", "سالم", "", "تهران", "تهران", "", ""}, {"8591", "شهر ناسازگار", "", "تهران", "تبریز", "", ""}})
	result, err = e.svc.ImportCustomers(e.ctx, e.tn, e.user, bad, false)
	if err != nil || len(result.Errors) != 1 || result.Errors[0].Field != "city" || result.Created != 0 {
		t.Fatalf("invalid hierarchy: %+v %v", result, err)
	}
	if err := e.db.QueryRow(e.ctx, `SELECT count(*) FROM parties WHERE tenant_id=$1 AND code IN ('8590','8591')`, e.tn).Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid batch persisted data: %d %v", count, err)
	}
}

func TestCustomerTemplateAddressRoundTrip(t *testing.T) {
	e := setup(t)
	e.fy(t)
	data, err := x.Template(party.CustomersSpec)
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := x.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := x.PickSheet(sheets, "")
	if err != nil {
		t.Fatal(err)
	}
	mapping := x.AutoMap(party.CustomersSpec, sheet.Headers)
	for _, key := range []string{"country", "province", "city", "address", "postal_code"} {
		if _, ok := mapping[key]; !ok {
			t.Fatalf("missing template address mapping: %s", key)
		}
	}
	result, err := e.svc.ImportCustomers(e.ctx, e.tn, e.user, x.Rows(sheet, mapping), false)
	if err != nil || len(result.Errors) != 0 || result.Created != 1 {
		t.Fatalf("template import=%+v err=%v", result, err)
	}
	var country, province, city string
	err = e.db.QueryRow(e.ctx, `SELECT co.name,pr.name,ci.name FROM parties p
 JOIN geo_countries co ON co.id=p.country_id JOIN geo_provinces pr ON pr.id=p.province_id JOIN geo_cities ci ON ci.id=p.city_id
 WHERE p.tenant_id=$1`, e.tn).Scan(&country, &province, &city)
	if err != nil || country != "ایران" || province != "تهران" || city != "تهران" {
		t.Fatalf("template address=%s/%s/%s err=%v", country, province, city, err)
	}
}
