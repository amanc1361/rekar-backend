package importer_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/accounting/usecase/importer"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
)

type env struct {
	t    *testing.T
	ctx  context.Context
	db   *pgxpool.Pool
	tn   uuid.UUID
	user uuid.UUID
	svc  *importer.Service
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
	e := &env{t: t, ctx: ctx, db: db}
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user)
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('ورود', $1, $2) RETURNING id`, "im"+uuid.NewString()[:8], e.user).Scan(&e.tn); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20')`, e.tn); err != nil {
		t.Fatal(err)
	}
	e.svc = importer.NewService(db, accrepo.NewAccountRepo(db), accrepo.NewTafsiliRepo(db), accrepo.NewJournalRepo(db))
	return e
}

// sheet — فایل با سرستون فارسی؛ نگاشت خودکار همان مسیر واقعی
func sheet(t *testing.T, spec x.Spec, headers []string, rows ...[]string) []x.Row {
	sh := &x.Sheet{Headers: headers, Rows: rows}
	m := x.AutoMap(spec, headers)
	if err := x.CheckMapping(spec, m, headers); err != nil {
		t.Fatalf("نگاشت خودکار: %v", err)
	}
	return x.Rows(sh, m)
}

func (e *env) n(q string, args ...any) (v int) { _ = e.db.QueryRow(e.ctx, q, args...).Scan(&v); return }

func hasErr(res *x.Result, row int, part string) bool {
	for _, er := range res.Errors {
		if er.Row == row && strings.Contains(er.Message, part) {
			return true
		}
	}
	return false
}

func TestAccountsAndTafsilisAndVouchers(t *testing.T) {
	e := setup(t)
	acc := func(rows ...[]string) []x.Row {
		return sheet(t, importer.AccountsSpec, []string{"كد", "عنوان حساب", "ماهيت", "انواع تفصیلی"}, rows...) // ی/ک عربی
	}

	// ── کدینگ: فایل با خطا ← هیچ چیز ساخته نمی‌شود، همه‌ی خطاها با ردیف ──
	bad, err := e.svc.ImportAccounts(e.ctx, e.tn, acc(
		[]string{"199", "حساب‌های آزمون", "بدهکار", ""},
		[]string{"1990", "چهار رقمی", "", ""},
		[]string{"29901", "بی‌والد", "", ""},
		[]string{"198", "کل بی‌ماهیت", "", ""},
		[]string{"19901", "معین آزمون", "بدهکار", ""},
	), false)
	if err != nil {
		t.Fatal(err)
	}
	if !hasErr(bad, 3, "۳ رقم") || !hasErr(bad, 4, "والد 299") || !hasErr(bad, 5, "ماهیت کل") || !hasErr(bad, 6, "معین ماهیت ندارد") {
		t.Errorf("همه‌ی خطاها با شماره‌ی ردیف: %+v", bad.Errors)
	}
	if e.n(`SELECT count(*) FROM ledger_accounts WHERE tenant_id = $1 AND code = '199'`, e.tn) != 0 {
		t.Fatal("فایل دارای خطا نباید چیزی بسازد")
	}

	// ── کدینگ: آزمایشی، سپس واقعی ──
	good := acc(
		[]string{"1", "دارایی‌های جاری", "", ""},
		[]string{"199", "حساب‌های آزمون", "مانده بدهکار", ""},
		[]string{"19901", "طرف‌حساب‌های آزمون", "", "خریدار/فروشنده، کارکنان"},
		[]string{"19902", "حساب آزمون بی‌تفصیلی", "", ""},
	)
	dry, _ := e.svc.ImportAccounts(e.ctx, e.tn, good, true)
	if len(dry.Errors) != 0 || dry.Created != 3 || e.n(`SELECT count(*) FROM ledger_accounts WHERE tenant_id = $1 AND code LIKE '199%'`, e.tn) != 0 {
		t.Fatalf("آزمایشی: %+v", dry)
	}
	res, err := e.svc.ImportAccounts(e.ctx, e.tn, good, false)
	if err != nil || len(res.Errors) != 0 || res.Created != 3 || res.Skipped != 1 {
		t.Fatalf("کدینگ: %v %+v", err, res)
	}
	var kolNature string
	var kolPostable, moenPostable bool
	_ = e.db.QueryRow(e.ctx, `SELECT nature::text, is_postable FROM ledger_accounts WHERE tenant_id = $1 AND code = '199'`, e.tn).Scan(&kolNature, &kolPostable)
	_ = e.db.QueryRow(e.ctx, `SELECT is_postable FROM ledger_accounts WHERE tenant_id = $1 AND code = '19901'`, e.tn).Scan(&moenPostable)
	types := e.n(`SELECT count(*) FROM moen_tafsili_types t JOIN ledger_accounts a ON a.id = t.moen_id WHERE a.tenant_id = $1 AND a.code = '19901'`, e.tn)
	if kolNature != "debit" || kolPostable || !moenPostable || types != 2 {
		t.Errorf("قواعد فرم: کل ماهیت %s ثبت‌پذیر %v؛ معین ثبت‌پذیر %v؛ انواع تفصیلی %d", kolNature, kolPostable, moenPostable, types)
	}
	// دوباره: فقط به‌روزرسانی، نه ساخت تکراری
	again, _ := e.svc.ImportAccounts(e.ctx, e.tn, acc([]string{"19902", "حساب آزمون (ویرایش)", "", ""}), false)
	if again.Created != 0 || again.Updated != 1 {
		t.Errorf("حساب موجود به‌روز می‌شود: %+v", again)
	}

	// ── تفصیلی‌ها ──
	taf := func(rows ...[]string) []x.Row {
		return sheet(t, importer.TafsilisSpec, []string{"نوع", "کد تفصیلی", "نام", "معین"}, rows...)
	}
	tbad, _ := e.svc.ImportTafsilis(e.ctx, e.tn, taf(
		[]string{"خریدار/فروشنده", "123", "کوتاه", ""},
		[]string{"خریدار/فروشنده", "", "با معین", "19901"},
		[]string{"وابسته به معین", "", "بی‌معین", ""},
		[]string{"نوع ناموجود", "", "x", ""},
	), false)
	if !hasErr(tbad, 2, "هفت رقم") || !hasErr(tbad, 3, "معین ندارد") || !hasErr(tbad, 4, "کد معین معتبر") || !hasErr(tbad, 5, "ناشناخته") {
		t.Errorf("خطاهای تفصیلی: %+v", tbad.Errors)
	}
	tres, err := e.svc.ImportTafsilis(e.ctx, e.tn, taf(
		[]string{"خریدار/فروشنده", "1100099", "شرکت نمونه", ""},
		[]string{"11", "", "شخص خودکار", ""},
		[]string{"کارکنان", "1400099", "کارمند نمونه", ""},
		[]string{"وابسته به معین", "", "زیرحساب آزمون", "19902"},
	), false)
	if err != nil || len(tres.Errors) != 0 || tres.Created != 4 {
		t.Fatalf("تفصیلی‌ها: %v %+v", err, tres)
	}

	// ── اسناد ──
	vh := []string{"شماره سند", "تاریخ", "شرح سند", "کد معین", "تفصیلی", "بدهکار", "بستانکار"}
	vbad, _ := e.svc.ImportVouchers(e.ctx, e.tn, e.user, sheet(t, importer.VouchersSpec, vh,
		[]string{"1", "1405/01/15", "", "19901", "", "500", ""},              // تفصیلی الزامی
		[]string{"1", "1405/01/15", "", "19902", "", "", "400"},              // ناتراز
		[]string{"2", "1405/01/16", "", "19901", "1100099,1100099", "1", ""}, // تکراری از یک نوع
		[]string{"2", "1405/01/16", "", "19902", "", "1", "1"},               // هر دو طرف
		[]string{"3", "1400/01/01", "", "19902", "", "1", ""},                // بیرون از سال مالی
		[]string{"3", "1400/01/01", "", "19902", "", "", "1"},
	), domain.StatusTemp, false)
	if !hasErr(vbad, 2, "تفصیلی می‌خواهد") || !hasErr(vbad, 4, "حداکثر یکی") || !hasErr(vbad, 5, "فقط یکی") || !hasErr(vbad, 6, "سال مالی") {
		t.Errorf("خطاهای سند: %+v", vbad.Errors)
	}
	vres, err := e.svc.ImportVouchers(e.ctx, e.tn, e.user, sheet(t, importer.VouchersSpec, vh,
		[]string{"1", "1405/01/15", "افتتاحیه", "19901", "1100099، 1400099", "1000", ""},
		[]string{"1", "1405/01/15", "", "19902", "", "", "1000"},
		[]string{"2", "۱۴۰۵/۰۱/۱۶", "", "199010000000", "", "250", ""}, // معین + تفصیلی وابسته؟ نه — کد ۱۲ رقمی
		[]string{"2", "۱۴۰۵/۰۱/۱۶", "", "19902", "", "", "250"},
	), domain.StatusTemp, false)
	// ردیف ۴: «۱۹۹۰۱ + ۰۰۰۰۰۰۰» — تفصیلی ۰۰۰۰۰۰۰ وجود ندارد ← خطا؛ پس کل فایل نوشته نمی‌شود
	if err != nil || !hasErr(vres, 4, "یافت نشد") || e.n(`SELECT count(*) FROM journal_entries WHERE tenant_id = $1`, e.tn) != 0 {
		t.Fatalf("یک ردیف خطا ← هیچ سندی: %v %+v", err, vres)
	}
	vres, err = e.svc.ImportVouchers(e.ctx, e.tn, e.user, sheet(t, importer.VouchersSpec, vh,
		[]string{"1", "1405/01/15", "افتتاحیه", "19901", "1100099، 1400099", "1000", ""},
		[]string{"1", "1405/01/15", "", "19902", "", "", "1000"},
		[]string{"2", "۱۴۰۵/۰۱/۱۶", "", "199011100099", "", "250", ""}, // «معین + تفصیلی» در یک خانه
		[]string{"2", "۱۴۰۵/۰۱/۱۶", "", "19902", "", "", "250"},
	), domain.StatusTemp, false)
	if err != nil || len(vres.Errors) != 0 || vres.Created != 2 {
		t.Fatalf("اسناد: %v %+v", err, vres)
	}
	if e.n(`SELECT count(*) FROM journal_entries WHERE tenant_id = $1 AND status = 'temp' AND import_batch_id::text = $2`, e.tn, vres.Info["batch_id"]) != 2 ||
		e.n(`SELECT count(*) FROM journal_line_tafsilis x JOIN journal_lines l ON l.id = x.line_id JOIN journal_entries j ON j.id = l.entry_id WHERE j.tenant_id = $1`, e.tn) != 3 {
		t.Error("دو سند موقت در یک دسته با سه تفصیلی ردیف")
	}
}
