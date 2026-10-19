package partynotify_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/store/partynotify"
)

type sent struct{ channel, to, text string }

type fakeSender struct {
	mu  sync.Mutex
	got []sent
}

func (f *fakeSender) SendSMS(_ context.Context, _, _ uuid.UUID, mobile, text, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, sent{"sms", mobile, text})
	return nil
}
func (f *fakeSender) SendEmail(_ context.Context, _, _ uuid.UUID, to, _, body, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, sent{"email", to, body})
	return nil
}
func (f *fakeSender) take() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := f.got
	f.got = nil
	return g
}

type env struct {
	t                *testing.T
	ctx              context.Context
	db               *pgxpool.Pool
	tn, user, fy, mn uuid.UUID
	n                *partynotify.Notifier
	s                *fakeSender
	clock            time.Time
	doc              int
}

var tehran, _ = time.LoadLocation("Asia/Tehran")

func setup(t *testing.T, mode string, hour int) *env {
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
	e := &env{t: t, ctx: ctx, db: db, s: &fakeSender{}}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('فروشگاه نمونه', $1, $2) RETURNING id`, "pn"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, 'س', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&e.fy))
	must(db.QueryRow(ctx, `SELECT a.id FROM ledger_accounts a JOIN moen_tafsili_types m ON m.moen_id = a.id AND m.type_id = 11 WHERE a.tenant_id = $1 LIMIT 1`, e.tn).Scan(&e.mn))
	_, err = db.Exec(ctx, `INSERT INTO tenant_messaging_settings (tenant_id, sms_enabled, sms_provider, sms_sender, sms_secret_enc, email_enabled, smtp_host, smtp_port, smtp_security, email_from, activity_mode, activity_hour)
	                       VALUES ($1, TRUE, 'kavenegar', '1000', 'x', TRUE, 'smtp.example.com', 587, 'starttls', 'info@example.com', $2, $3)`, e.tn, mode, hour)
	must(err)
	e.n = partynotify.New(db, detailactivity.NewReader(db), e.s)
	e.n.Now = func() time.Time { return e.clock }
	return e
}

func (e *env) party(name string, sms, email bool) uuid.UUID {
	var detail, id uuid.UUID
	e.doc++
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, $2, $3) RETURNING id`,
		e.tn, fmt.Sprintf("11%05d", 90000+e.doc), name).Scan(&detail); err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO parties (tenant_id, code, name, party_type, mobile, email, send_activity_sms, send_activity_email, accounting_detail_id)
	                               VALUES ($1, $2, $3, 'buyer_seller', '09121234567', 'p@example.com', $4, $5, $6) RETURNING accounting_detail_id`,
		e.tn, uuid.NewString()[:6], name, sms, email, detail).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return detail
}

// entry — سند با یک ردیف روی تفصیلی طرف حساب
func (e *env) entry(detail uuid.UUID, status string, date time.Time, debit, credit int64, updated time.Time) uuid.UUID {
	e.doc++
	var id, line uuid.UUID
	var journalNo *int // سند دائم شماره‌ی روزنامه لازم دارد
	if status == "final" {
		journalNo = &e.doc
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO journal_entries (tenant_id, fiscal_year_id, document_number, entry_date, description, created_by, status, updated_at, journal_number)
	                               VALUES ($1, $2, $3, $4, 'فروش', $5, $6, $7, $8) RETURNING id`, e.tn, e.fy, e.doc, date, e.user, status, updated, journalNo).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	_ = e.db.QueryRow(e.ctx, `INSERT INTO journal_lines (entry_id, line_no, account_id, debit, credit) VALUES ($1, 1, $2, $3, $4) RETURNING id`, id, e.mn, debit, credit).Scan(&line)
	_, _ = e.db.Exec(e.ctx, `INSERT INTO journal_line_tafsilis (line_id, tafsili_id) VALUES ($1, $2)`, line, detail)
	return id
}

func (e *env) run(at time.Time) []sent {
	e.clock = at
	if err := e.n.RunOnce(e.ctx); err != nil {
		e.t.Fatal(err)
	}
	return e.s.take()
}

func TestPerTransaction(t *testing.T) {
	e := setup(t, "per_transaction", 20)
	p := e.party("شرکت آرمان", true, true)
	t0 := time.Date(2026, 10, 2, 10, 0, 0, 0, tehran)
	day := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	e.entry(p, "temp", day, 500000, 0, t0.Add(-time.Hour)) // پیش از فعال‌سازی
	if got := e.run(t0); len(got) != 0 {
		t.Fatalf("نخستین اجرا گذشته را نمی‌فرستد: %d", len(got))
	}
	e1 := e.entry(p, "temp", day, 1000000, 0, t0.Add(time.Minute))
	e.entry(p, "draft", day, 99, 0, t0.Add(time.Minute)) // پیش‌نویس نه
	got := e.run(t0.Add(5 * time.Minute))
	if len(got) != 2 || got[0].channel != "sms" || got[1].channel != "email" {
		t.Fatalf("یک پیامک و یک ایمیل: %+v", got)
	}
	if !strings.Contains(got[0].text, "۱٬۰۰۰٬۰۰۰ ریال") || !strings.Contains(got[0].text, "بدهکار") ||
		!strings.Contains(got[0].text, "مانده حساب: ۱٬۵۰۰٬۰۰۰ ریال بدهکار") || !strings.Contains(got[0].text, "۱۴۰۵/۰۷/۱۰") {
		t.Errorf("متن پیامک: %q", got[0].text)
	}
	if again := e.run(t0.Add(6 * time.Minute)); len(again) != 0 {
		t.Errorf("بدون تکرار: %d", len(again))
	}
	// ویرایش همان سند ← دوباره فرستاده نمی‌شود
	_, _ = e.db.Exec(e.ctx, `UPDATE journal_entries SET updated_at = $2 WHERE id = $1`, e1, t0.Add(7*time.Minute))
	if again := e.run(t0.Add(10 * time.Minute)); len(again) != 0 {
		t.Errorf("ویرایش سند پیام تکراری نمی‌سازد: %d", len(again))
	}
	// دریافت وجه: بستانکار
	e.entry(p, "temp", day, 0, 1500000, t0.Add(11*time.Minute))
	got = e.run(t0.Add(15 * time.Minute))
	if len(got) != 2 || !strings.Contains(got[0].text, "بستانکار ۱٬۵۰۰٬۰۰۰") || !strings.Contains(got[0].text, "مانده حساب: تسویه") {
		t.Errorf("دریافت و تسویه: %+v", got)
	}
}

func TestDailySummary(t *testing.T) {
	e := setup(t, "daily", 20)
	p := e.party("مشتری خلاصه", true, false)
	quiet := e.party("بی‌گردش", true, false)
	_ = quiet
	day := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	t19 := time.Date(2026, 10, 2, 19, 0, 0, 0, tehran)
	e.run(t19) // آغاز
	e.entry(p, "temp", day, 200000, 0, t19)
	e.entry(p, "temp", day, 300000, 0, t19)
	e.entry(p, "temp", day.AddDate(0, 0, -1), 50000, 0, t19) // دیروز: در خلاصه‌ی امروز نیست
	if got := e.run(t19.Add(30 * time.Minute)); len(got) != 0 {
		t.Fatalf("پیش از ساعت ارسال: %d", len(got))
	}
	got := e.run(time.Date(2026, 10, 2, 20, 5, 0, 0, tehran))
	if len(got) != 1 || !strings.Contains(got[0].text, "بدهکار ۵۰۰٬۰۰۰ ریال") || !strings.Contains(got[0].text, "مانده حساب: ۵۵۰٬۰۰۰ ریال بدهکار") ||
		!strings.Contains(got[0].text, "روز ۱۴۰۵/۰۷/۱۰") {
		t.Fatalf("یک خلاصه (فقط طرف حساب دارای گردش، فقط پیامک): %+v", got)
	}
	if again := e.run(time.Date(2026, 10, 2, 21, 0, 0, 0, tehran)); len(again) != 0 {
		t.Errorf("خلاصه‌ی یک روز یک بار: %d", len(again))
	}
}

func TestPeriods(t *testing.T) {
	at := func(s string, h int) time.Time {
		d, _ := time.Parse("2006-01-02", s)
		return time.Date(d.Year(), d.Month(), d.Day(), h, 0, 0, 0, tehran)
	}
	// ۲۰۲۶-۱۰-۰۲ جمعه است (۶ در هفته‌ی ایرانی)
	if _, _, _, _, due := partynotify.Period("weekly", at("2026-10-02", 21), 20, 6); !due {
		t.Error("هفتگی: جمعه پس از ساعت ← موعد")
	}
	if _, _, _, _, due := partynotify.Period("weekly", at("2026-10-01", 21), 20, 6); due {
		t.Error("هفتگی: پنجشنبه ← نه")
	}
	key, label, from, to, due := partynotify.Period("monthly", at("2026-10-23", 9), 8, 0) // ۱۴۰۵/۰۸/۰۱
	if !due || key != "M1405-07" || !strings.Contains(label, "مهر") || from.Format("2006-01-02") != "2026-09-23" || to.Format("2006-01-02") != "2026-10-23" {
		t.Errorf("ماهانه (ماه جلالی قبل): %v %s %s %s %s", due, key, label, from.Format("2006-01-02"), to.Format("2006-01-02"))
	}
	if _, _, _, _, due := partynotify.Period("monthly", at("2026-10-24", 9), 8, 0); due {
		t.Error("ماهانه: فقط یکم ماه جلالی")
	}
	if key, _, _, _, _ := partynotify.Period("monthly", at("2026-03-21", 9), 8, 0); key != "M1404-12" {
		t.Errorf("ماهانه در یکم فروردین ← اسفند سال قبل: %s", key)
	}
}
