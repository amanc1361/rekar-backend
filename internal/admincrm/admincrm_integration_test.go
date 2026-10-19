package admincrm_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/admincrm"
	"github.com/saas-accounting/backend/internal/messaging"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	tenantrepo "github.com/saas-accounting/backend/internal/tenant/repository"
	tenantuc "github.com/saas-accounting/backend/internal/tenant/usecase"
)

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

type env struct {
	t     *testing.T
	ctx   context.Context
	db    *pgxpool.Pool
	svc   *admincrm.Service
	mark  string // پیشوند یکتای این اجرا برای جست‌وجو
	phone int
	mod   string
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
	e := &env{t: t, ctx: ctx, db: db, mark: "crm" + uuid.NewString()[:6], phone: int(time.Now().UnixNano()%9_000_000) + 1_000_000}
	_ = db.QueryRow(ctx, `SELECT code FROM modules LIMIT 1`).Scan(&e.mod)
	del := tenantuc.NewDeleteTenantUseCase(db, tenantrepo.NewTenantRepo(db), tenantrepo.NewMemberRepo(db))
	e.svc = admincrm.NewService(db, del)
	return e
}

func (e *env) user(name string, lastLogin *time.Time) uuid.UUID {
	e.phone++
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO users (phone, full_name, password_hash, last_login_at) VALUES ($1, $2, 'x', $3) RETURNING id`,
		fmt.Sprintf("0912%07d", e.phone), e.mark+" "+name, lastLogin).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) company(owner uuid.UUID, name string, subs ...[3]any) uuid.UUID { // [billing_type, is_trial, expires_at]
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ($1, $2, $3) RETURNING id`, name, "c"+uuid.NewString()[:8], owner).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	_, _ = e.db.Exec(e.ctx, `INSERT INTO tenant_users (tenant_id, user_id, is_active) VALUES ($1, $2, TRUE) ON CONFLICT DO NOTHING`, id, owner)
	if len(subs) > 0 { // ماژول‌های آزمایشی خودکار شرکت تازه کنار می‌روند تا اشتراک آزمون معلوم باشد
		_, _ = e.db.Exec(e.ctx, `DELETE FROM tenant_subscriptions WHERE tenant_id = $1`, id)
	}
	for _, s := range subs {
		if _, err := e.db.Exec(e.ctx, `INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, is_trial, expires_at, is_active)
		                              VALUES ($1, $2, $3, $4, $5, TRUE)`, id, e.mod, s[0], s[1], s[2]); err != nil {
			e.t.Fatal(err)
		}
	}
	return id
}

func (e *env) names(segment string, params ...string) []string {
	v := url.Values{"f.full_name": {e.mark}, "sort": {"full_name"}, "dir": {"asc"}}
	for i := 0; i+1 < len(params); i += 2 {
		v.Set(params[i], params[i+1])
	}
	q, err := listquery.Parse(v, admincrm.UsersSpec)
	if err != nil {
		e.t.Fatal(err)
	}
	list, _, err := e.svc.ListUsers(e.ctx, q, segment)
	if err != nil {
		e.t.Fatal(err)
	}
	out := []string{}
	for _, u := range list {
		out = append(out, strings.TrimPrefix(u.FullName, e.mark+" "))
	}
	return out
}

func TestUserListFilters(t *testing.T) {
	e := setup(t)
	now := time.Now()
	ago := func(d int) *time.Time { x := now.AddDate(0, 0, -d); return &x }
	in := func(d int) time.Time { return now.AddDate(0, 0, d) }
	e.user("1 هرگز", nil)
	e.company(e.user("2 فعال", ago(2)), "شرکت فعال", [3]any{"monthly", false, in(5)}, [3]any{"annual", false, in(200)})
	e.company(e.user("3 آزمایشی", ago(40)), "شرکت آزمایشی", [3]any{"trial", true, in(10)})
	e.company(e.user("4 منقضی", ago(100)), "شرکت منقضی", [3]any{"monthly", false, in(-3)})
	e.company(e.user("5 دائمی", ago(10)), "شرکت دائمی", [3]any{"lifetime", false, nil})
	check := func(label string, got []string, want ...string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: %v، انتظار %v", label, got, want)
		}
	}
	// بخش‌های بازاریابی
	check("هرگز وارد نشده", e.names("never_login"), "1 هرگز")
	check("فعال ۷ روز", e.names("active_7"), "2 فعال")
	check("بی‌ورود ۳۰ روز", e.names("inactive_30"), "1 هرگز", "3 آزمایشی", "4 منقضی")
	check("انقضا تا ۷ روز", e.names("expiring_7"), "2 فعال")
	check("منقضی", e.names("expired"), "4 منقضی")
	check("آزمایشی", e.names("trial"), "3 آزمایشی")
	check("هرگز پرداخت نکرده", e.names("never_paid"), "1 هرگز", "3 آزمایشی")
	check("بدون شرکت", e.names("no_company"), "1 هرگز")
	// فیلتر و مرتب‌سازی ستون‌ها (پروتکل مشترک)
	check("وضعیت = دائمی یا فعال", e.names("", "f.subscription.in", "lifetime,active"), "2 فعال", "5 دائمی")
	check("مرتب: آخرین ورود نزولی", e.names("", "sort", "last_login_at", "dir", "desc"), "2 فعال", "5 دائمی", "3 آزمایشی", "4 منقضی", "1 هرگز")
	check("روز از آخرین ورود ۳۰ تا ۲۰۰", e.names("", "f.days_since_login.min", "30", "f.days_since_login.max", "200"), "3 آزمایشی", "4 منقضی")
	check("روز باقی‌مانده دست‌کم ۱۰۰", e.names("", "f.days_left.min", "100"), "2 فعال")
	check("پرداخت داشته", e.names("", "f.has_paid.in", "yes"), "2 فعال", "4 منقضی", "5 دائمی")
	sum, err := e.svc.Summary(e.ctx)
	if err != nil || len(sum) != 9 || sum[0].Key != "all" || sum[0].Count < 5 {
		t.Errorf("خلاصه‌ی بخش‌ها: %v %+v", err, sum)
	}
	if _, _, err := e.svc.ListUsers(e.ctx, &listquery.Query{}, "x"); code(err) != "SEGMENT_INVALID" {
		t.Errorf("بخش نامعتبر: %v", err)
	}
}

func TestDeleteUserAndTenant(t *testing.T) {
	e := setup(t)
	// مالک شرکت: بدون اجازه رد؛ با اجازه، شرکت هم حذف
	owner := e.user("مالک", nil)
	c := e.company(owner, "شرکت قابل حذف")
	if _, err := e.svc.DeleteUser(e.ctx, owner, false); code(err) != "USER_OWNS_COMPANIES" || !strings.Contains(err.Error(), "شرکت قابل حذف") {
		t.Errorf("مالک بدون اجازه: %v", err)
	}
	res, err := e.svc.DeleteUser(e.ctx, owner, true)
	var left int
	_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM tenants WHERE id = $1`, c).Scan(&left)
	if err != nil || res.Mode != "deleted" || len(res.DeletedCompanies) != 1 || left != 0 {
		t.Errorf("حذف همراه شرکت: %v %+v (شرکت باقی: %d)", err, res, left)
	}
	// کاربری که در شرکت دیگری سند ثبت کرده ← ناشناس، موبایل آزاد برای ثبت‌نام دوباره
	host := e.company(e.user("میزبان", nil), "شرکت میزبان")
	member := e.user("کارمند", nil)
	_, _ = e.db.Exec(e.ctx, `INSERT INTO tenant_users (tenant_id, user_id, is_active) VALUES ($1, $2, TRUE)`, host, member)
	var fy uuid.UUID
	_ = e.db.QueryRow(e.ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, 'س', '2026-03-21', '2027-03-20') RETURNING id`, host).Scan(&fy)
	if _, err := e.db.Exec(e.ctx, `INSERT INTO journal_entries (tenant_id, fiscal_year_id, document_number, entry_date, description, created_by) VALUES ($1, $2, 1, '2026-05-01', 'x', $3)`, host, fy, member); err != nil {
		t.Fatal(err)
	}
	var phone string
	_ = e.db.QueryRow(e.ctx, `SELECT phone FROM users WHERE id = $1`, member).Scan(&phone)
	res, err = e.svc.DeleteUser(e.ctx, member, false)
	if err != nil || res.Mode != "anonymized" {
		t.Fatalf("کاربر دارای سابقه ← ناشناس: %v %+v", err, res)
	}
	var active bool
	var deleted *time.Time
	var memberships int
	_ = e.db.QueryRow(e.ctx, `SELECT is_active, deleted_at, (SELECT count(*) FROM tenant_users WHERE user_id = $1) FROM users WHERE id = $1`, member).Scan(&active, &deleted, &memberships)
	if active || deleted == nil || memberships != 0 {
		t.Errorf("ناشناس‌سازی: فعال=%v حذف=%v عضویت=%d", active, deleted, memberships)
	}
	if _, err := e.db.Exec(e.ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ($1, 'ثبت‌نام دوباره', 'x')`, phone); err != nil {
		t.Errorf("موبایل کاربر حذف‌شده باید آزاد باشد: %v", err)
	}
	if got := e.names("", "f.full_name", e.mark+" کارمند"); len(got) != 0 {
		t.Error("کاربر حذف‌شده در فهرست نمی‌آید")
	}
	if _, err := e.svc.DeleteUser(e.ctx, member, false); code(err) != "USER_NOT_FOUND" {
		t.Errorf("حذف دوباره: %v", err)
	}
	// حذف شرکت: نام نادرست رد؛ نام درست حذف
	if err := e.svc.DeleteTenant(e.ctx, host, "نام اشتباه"); code(err) != "CONFIRM_NAME_MISMATCH" {
		t.Errorf("تأیید نام: %v", err)
	}
	if err := e.svc.DeleteTenant(e.ctx, host, "شرکت میزبان"); err != nil {
		t.Fatalf("حذف شرکت: %v", code(err))
	}
	_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM tenants WHERE id = $1`, host).Scan(&left)
	if left != 0 {
		t.Error("شرکت باید حذف شود")
	}
}

type platformSender struct{ sent []string }

func (p *platformSender) SendOTP(context.Context, string, string) error { return nil }
func (p *platformSender) SendText(_ context.Context, mobile, _ string) error {
	p.sent = append(p.sent, mobile)
	return nil
}

func TestSMSSource(t *testing.T) {
	e := setup(t)
	owner := e.user("پیامک", nil)
	tn := e.company(owner, "شرکت پیامک")
	if i, err := e.svc.TenantSMS(e.ctx, tn); err != nil || i.Source != "platform" {
		t.Fatalf("پیش‌فرض: از طرف ریکار %v %+v", err, i)
	}
	ps := &platformSender{}
	msg := messaging.NewService(e.db, ps)
	// منبع ریکار: شرکت فقط روشن می‌کند؛ provider لازم نیست
	if _, err := msg.Save(e.ctx, tn, owner, &messaging.Input{Settings: messaging.Settings{SMSEnabled: true}}); err != nil {
		t.Fatalf("روشن کردن پیامک با منبع ریکار: %v", code(err))
	}
	if err := msg.SendSMS(e.ctx, tn, owner, "09121234567", "سلام", "test"); err != nil || len(ps.sent) != 1 {
		t.Fatalf("ارسال از خط ریکار: %v %v", code(err), ps.sent)
	}
	var provider string
	_ = e.db.QueryRow(e.ctx, `SELECT provider FROM message_deliveries WHERE tenant_id = $1`, tn).Scan(&provider)
	if i, _ := e.svc.TenantSMS(e.ctx, tn); provider != "platform" || i.Sent30 != 1 {
		t.Errorf("گزارش و شمارش ارسال: %q %+v", provider, i)
	}
	// منبع خود شرکت: بدون تنظیم provider ارسال ممکن نیست
	if err := e.svc.SetTenantSMSSource(e.ctx, tn, "own"); err != nil {
		t.Fatal(err)
	}
	if err := msg.SendSMS(e.ctx, tn, owner, "09121234567", "سلام", "test"); code(err) != "SMS_NOT_CONFIGURED" || len(ps.sent) != 1 {
		t.Errorf("منبع خود شرکت بی‌تنظیم: %v", err)
	}
	if err := e.svc.SetTenantSMSSource(e.ctx, tn, "x"); code(err) != "SMS_SOURCE_INVALID" {
		t.Errorf("منبع نامعتبر: %v", err)
	}
}
