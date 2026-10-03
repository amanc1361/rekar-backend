package detailactivity_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/shopspring/decimal"
)

func d(n int64) decimal.Decimal { return decimal.NewFromInt(n) }
func day(s string) time.Time    { t, _ := time.Parse("2006-01-02", s); return t }

// گردش تفصیلی از دفتر: مانده‌ی اول دوره، مانده‌ی جاری به ترتیب ثبت، فیلتر و صفحه‌بندی، جمع کل،
// سند باطل و شرکت دیگر بیرون، مانده‌ی پایان = اول دوره + گردش کامل دوره
func TestTurnover(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var user, tn, other, fy, ofy, acc, oacc, det, odet uuid.UUID
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user))
	for _, x := range []struct{ tn, fy, acc, det *uuid.UUID }{{&tn, &fy, &acc, &det}, {&other, &ofy, &oacc, &odet}} {
		must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('گردش', $1, $2) RETURNING id`, "tu"+uuid.NewString()[:8], user).Scan(x.tn))
		must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, *x.tn).Scan(x.fy))
		must(db.QueryRow(ctx, `SELECT id FROM ledger_accounts WHERE tenant_id = $1 AND code = '10301'`, *x.tn).Scan(x.acc))
		must(db.QueryRow(ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, '1170001', 'شخص') RETURNING id`, *x.tn).Scan(x.det))
	}
	n := 0
	entry := func(tenant, year, account, detail uuid.UUID, date, status string, debit, credit int64, module, ref string) {
		n++
		var e, l uuid.UUID
		jn := any(nil)
		if status == "final" {
			jn = n
		}
		must(db.QueryRow(ctx, `INSERT INTO journal_entries (tenant_id, fiscal_year_id, document_number, journal_number, entry_date, description, status, total_debit, total_credit,
		       created_by, source_module, source_document_number, posted_at, posted_by, source)
		       VALUES ($1, $2, $3, $4, $5, 'سند', $6::text::journal_status_enum, $7, $7, $8, NULLIF($9, ''), NULLIF($10, ''), CASE WHEN $6::text = 'final' THEN NOW() END, CASE WHEN $6::text = 'final' THEN $8::uuid END, CASE WHEN $9 = '' THEN 'manual' ELSE 'auto' END::journal_source_enum) RETURNING id`,
			tenant, year, n, jn, date, status, debit+credit, user, module, ref).Scan(&e))
		must(db.QueryRow(ctx, `INSERT INTO journal_lines (entry_id, line_no, account_id, debit, credit) VALUES ($1, 1, $2, $3, $4) RETURNING id`, e, account, debit, credit).Scan(&l))
		_, err := db.Exec(ctx, `INSERT INTO journal_line_tafsilis (line_id, tafsili_id, sort_order) VALUES ($1, $2, 0)`, l, detail)
		must(err)
	}
	entry(tn, fy, acc, det, "2026-06-10", "final", 1000, 0, "STORE", "فاکتور 1")   // پیش از دوره
	entry(tn, fy, acc, det, "2026-06-20", "temp", 0, 300, "TREASURY", "دریافت 1")  // پیش از دوره (موقت هم حساب است)
	entry(tn, fy, acc, det, "2026-07-01", "final", 500, 0, "STORE", "فاکتور 2")    // دوره
	entry(tn, fy, acc, det, "2026-07-05", "temp", 0, 200, "TREASURY", "دریافت 2")  // دوره
	entry(tn, fy, acc, det, "2026-07-06", "voided", 9999, 0, "STORE", "باطل")      // باطل ← بیرون
	entry(tn, fy, acc, det, "2026-07-09", "temp", 0, 100, "", "")                  // سند دستی
	entry(tn, fy, acc, det, "2026-08-01", "final", 7000, 0, "STORE", "پس از دوره") // پس از دوره
	entry(other, ofy, oacc, odet, "2026-07-02", "final", 5555, 0, "STORE", "دیگر") // شرکت دیگر

	r := detailactivity.NewReader(db)
	f := detailactivity.TurnoverFilter{From: day("2026-07-01"), To: day("2026-07-31")}
	tv, err := r.Turnover(ctx, tn, det, f)
	must(err)
	if !tv.Opening.Equal(d(700)) || tv.Total != 3 || !tv.Closing.Equal(d(900)) || !tv.TotalDebit.Equal(d(500)) || !tv.TotalCredit.Equal(d(300)) {
		t.Fatalf("گردش: اول=%s تعداد=%d پایان=%s بدهکار=%s بستانکار=%s", tv.Opening, tv.Total, tv.Closing, tv.TotalDebit, tv.TotalCredit)
	}
	if !tv.Rows[0].Balance.Equal(d(1200)) || !tv.Rows[1].Balance.Equal(d(1000)) || !tv.Rows[2].Balance.Equal(d(900)) {
		t.Errorf("مانده‌ی جاری: %s %s %s", tv.Rows[0].Balance, tv.Rows[1].Balance, tv.Rows[2].Balance)
	}
	// صفحه‌بندی: صفحه‌ی ۲ با اندازه‌ی ۲ ← ردیف سوم با همان مانده‌ی جاری؛ جمع‌ها از کل
	f.Page, f.PageSize = 2, 2
	tv, _ = r.Turnover(ctx, tn, det, f)
	if len(tv.Rows) != 1 || !tv.Rows[0].Balance.Equal(d(900)) || !tv.TotalDebit.Equal(d(500)) {
		t.Errorf("صفحه‌ی ۲: %+v", tv.Rows)
	}
	// فیلتر ماژول: مانده‌ی جاری همچنان از کل دفتر
	f.Page, f.PageSize, f.SourceModule = 0, 0, "TREASURY"
	tv, _ = r.Turnover(ctx, tn, det, f)
	if tv.Total != 1 || !tv.Rows[0].Balance.Equal(d(1000)) || !tv.Closing.Equal(d(900)) {
		t.Errorf("فیلتر ماژول: %+v پایان=%s", tv.Rows, tv.Closing)
	}
	// سند دستی و فیلتر بدهکار
	f.SourceModule, f.DocumentTypeCode = "", "MANUAL"
	if tv, _ = r.Turnover(ctx, tn, det, f); tv.Total != 1 || !tv.Rows[0].Credit.Equal(d(100)) {
		t.Errorf("سند دستی: %+v", tv.Rows)
	}
	f.DocumentTypeCode, f.Side = "", "debit"
	if tv, _ = r.Turnover(ctx, tn, det, f); tv.Total != 1 {
		t.Errorf("فقط بدهکار: %d", tv.Total)
	}
	// مانده‌ی پایان گزارش با مانده‌ی فرم‌ها (Balances) تا همان تاریخ یکی است
	f = detailactivity.TurnoverFilter{From: day("2026-01-01"), To: day("2027-12-31")}
	tv, _ = r.Turnover(ctx, tn, det, f)
	bal, _ := r.Balances(ctx, tn, []uuid.UUID{det})
	if !tv.Closing.Equal(bal[det]) {
		t.Errorf("ناسازگار با مانده‌ی فرم‌ها: گزارش %s، فرم %s", tv.Closing, bal[det])
	}
}
