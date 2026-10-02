package services_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/store/services"
	"github.com/shopspring/decimal"
)

type env struct {
	t    *testing.T
	ctx  context.Context
	db   *pgxpool.Pool
	m    *services.Manager
	user uuid.UUID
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
	e := &env{t: t, ctx: ctx, db: db, m: services.NewManager(db)}
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user)
	return e
}

func (e *env) tenant() uuid.UUID {
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('خدمات', $1, $2) RETURNING id`, "sv"+uuid.NewString()[:8], e.user).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// unit — واحد registry مشترک (همان واحدهای کالا)
func (e *env) unit(tn uuid.UUID, name string) uuid.UUID {
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM units WHERE tenant_id = $1 AND name = $2`, tn, name).Scan(&id); err != nil {
		e.t.Fatalf("واحد %s: %v", name, err)
	}
	return id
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

func price(n int64) decimal.Decimal { return decimal.NewFromInt(n) }

func TestServiceDefinition(t *testing.T) {
	e := setup(t)
	tn, other := e.tenant(), e.tenant()
	unit := e.unit(tn, "عدد")
	count := func(table string) (n int) {
		_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM `+table+` WHERE tenant_id = $1`, tn).Scan(&n)
		return
	}
	journals, invTx, stock := count("journal_entries"), count("inventory_transactions"), count("stock_items")

	// کد اتوماتیک
	a, err := e.m.Create(e.ctx, tn, e.user, &services.Input{CodeMode: services.CodeAuto, Description: "نصب و راه‌اندازی دستگاه", UnitPrice: price(5_000_000), UnitID: unit})
	if err != nil || a.Code == "" || a.CodeMode != services.CodeAuto || !a.IsActive || a.UnitName != "عدد" || !a.UnitPrice.Equal(price(5_000_000)) {
		t.Fatalf("کد اتوماتیک: %v %+v", code(err), a)
	}
	b, _ := e.m.Create(e.ctx, tn, e.user, &services.Input{CodeMode: services.CodeAuto, Description: "دوم", UnitID: unit})
	if b == nil || b.Code == a.Code {
		t.Errorf("کد اتوماتیک پشت‌سرهم و یکتا: %v %v", a.Code, b)
	}
	// کد دستی (ارقام فارسی یکسان‌سازی)
	m, err := e.m.Create(e.ctx, tn, e.user, &services.Input{CodeMode: services.CodeManual, Code: "SRV-۰۰۲", Description: "مشاوره فنی", UnitPrice: price(2_500_000), UnitID: unit})
	if err != nil || m.Code != "SRV-002" || m.CodeMode != services.CodeManual {
		t.Fatalf("کد دستی: %v %+v", code(err), m)
	}
	cases := []struct {
		name string
		tn   uuid.UUID
		in   services.Input
		want string
	}{
		{"دستی بدون کد", tn, services.Input{CodeMode: services.CodeManual, Description: "x", UnitID: unit}, "SERVICE_CODE_REQUIRED"},
		{"کد تکراری در همان شرکت", tn, services.Input{CodeMode: services.CodeManual, Code: "SRV-002", Description: "x", UnitID: unit}, "SERVICE_CODE_DUPLICATE"},
		{"واحد ناموجود", tn, services.Input{CodeMode: services.CodeAuto, Description: "x", UnitID: uuid.New()}, "SERVICE_UNIT_INVALID"},
		{"واحد شرکت دیگر", tn, services.Input{CodeMode: services.CodeAuto, Description: "x", UnitID: e.unit(other, "عدد")}, "SERVICE_UNIT_INVALID"},
		{"فی منفی", tn, services.Input{CodeMode: services.CodeAuto, Description: "x", UnitPrice: price(-1), UnitID: unit}, "SERVICE_PRICE_NEGATIVE"},
		{"بدون شرح", tn, services.Input{CodeMode: services.CodeAuto, Description: "  ", UnitID: unit}, "SERVICE_DESCRIPTION_REQUIRED"},
		{"بدون واحد", tn, services.Input{CodeMode: services.CodeAuto, Description: "x"}, "SERVICE_UNIT_REQUIRED"},
		{"نوع کد نامعتبر", tn, services.Input{CodeMode: "x", Description: "x", UnitID: unit}, "SERVICE_CODE_MODE_INVALID"},
	}
	for _, c := range cases {
		c := c
		if _, err := e.m.Create(e.ctx, c.tn, e.user, &c.in); code(err) != c.want {
			t.Errorf("%s: %v (انتظار %s)", c.name, code(err), c.want)
		}
	}
	// همان کد در شرکت دیگر ← مجاز (یکتایی در محدوده‌ی شرکت)
	if _, err := e.m.Create(e.ctx, other, e.user, &services.Input{CodeMode: services.CodeManual, Code: "SRV-002", Description: "x", UnitID: e.unit(other, "عدد")}); err != nil {
		t.Errorf("همان کد در شرکت دیگر: %v", code(err))
	}
	// کد اتوماتیک از کد دستیِ هم‌شماره عبور می‌کند
	_, _ = e.m.Create(e.ctx, tn, e.user, &services.Input{CodeMode: services.CodeManual, Code: "3", Description: "دستیِ عددی", UnitID: unit})
	if c, err := e.m.Create(e.ctx, tn, e.user, &services.Input{CodeMode: services.CodeAuto, Description: "سوم", UnitID: unit}); err != nil || c.Code == "3" {
		t.Errorf("کد اتوماتیک نباید با کد دستی موجود تداخل کند: %v %v", code(err), c)
	}
	// غیرفعال‌سازی؛ کد اتوماتیک در ویرایش ثابت می‌ماند
	inactive := false
	got, err := e.m.Update(e.ctx, tn, e.user, a.ID, &services.Input{CodeMode: services.CodeAuto, Description: "نصب", UnitPrice: price(6_000_000), UnitID: unit, IsActive: &inactive})
	if err != nil || got.IsActive || got.Code != a.Code || got.Description != "نصب" {
		t.Errorf("غیرفعال‌سازی: %v %+v", code(err), got)
	}
	// دستی ← اتوماتیک: کد تازه
	if got, err := e.m.Update(e.ctx, tn, e.user, m.ID, &services.Input{CodeMode: services.CodeAuto, Description: "مشاوره فنی", UnitID: unit}); err != nil || got.Code == "SRV-002" || got.CodeMode != services.CodeAuto {
		t.Errorf("دستی ← اتوماتیک: %v %+v", code(err), got)
	}
	// شرکت دیگر خدمت این شرکت را نمی‌بیند و ویرایش/حذف نمی‌کند
	if _, err := e.m.Get(e.ctx, other, a.ID); code(err) != "SERVICE_NOT_FOUND" {
		t.Errorf("خواندن از شرکت دیگر: %v", code(err))
	}
	if err := e.m.Delete(e.ctx, other, a.ID); code(err) != "SERVICE_NOT_FOUND" {
		t.Errorf("حذف از شرکت دیگر: %v", code(err))
	}
	// تعریف خدمت داده‌ی پایه است: نه سند حسابداری، نه حرکت/موجودی انبار
	if count("journal_entries") != journals || count("inventory_transactions") != invTx || count("stock_items") != stock {
		t.Error("تعریف خدمت نباید سند حسابداری یا حرکت انبار بسازد")
	}
	// حذف
	if err := e.m.Delete(e.ctx, tn, b.ID); err != nil {
		t.Errorf("حذف: %v", code(err))
	}
}

func TestServiceList(t *testing.T) {
	e := setup(t)
	tn := e.tenant()
	unit := e.unit(tn, "عدد")
	inactive := false
	for i, d := range []string{"نصب دستگاه", "مشاوره فنی", "تعمیر دستگاه"} {
		in := &services.Input{CodeMode: services.CodeAuto, Description: d, UnitPrice: price(int64(i+1) * 1000), UnitID: unit}
		if i == 2 {
			in.IsActive = &inactive
		}
		if _, err := e.m.Create(e.ctx, tn, e.user, in); err != nil {
			t.Fatal(code(err))
		}
	}
	list := func(f services.ListFilter, params ...string) []string {
		v := url.Values{"sort": {"description"}, "dir": {"asc"}}
		for i := 0; i+1 < len(params); i += 2 {
			v.Set(params[i], params[i+1])
		}
		q, err := listquery.Parse(v, services.ListSpec)
		if err != nil {
			t.Fatal(err)
		}
		rows, total, err := e.m.List(e.ctx, tn, q, f)
		if err != nil {
			t.Fatal(code(err))
		}
		out := []string{}
		for _, r := range rows {
			if r.UnitName != "عدد" {
				t.Errorf("نام واحد در فهرست: %q", r.UnitName)
			}
			out = append(out, r.Description)
		}
		if int(total) < len(out) {
			t.Errorf("تعداد کل")
		}
		return out
	}
	if got := list(services.ListFilter{}); len(got) != 3 {
		t.Errorf("همه: %v", got)
	}
	if got := list(services.ListFilter{Status: "active"}); len(got) != 2 {
		t.Errorf("فعال: %v", got)
	}
	if got := list(services.ListFilter{Status: "inactive"}); len(got) != 1 || got[0] != "تعمیر دستگاه" {
		t.Errorf("غیرفعال: %v", got)
	}
	if got := list(services.ListFilter{Search: "دستگاه"}); len(got) != 2 {
		t.Errorf("جست‌وجوی شرح: %v", got)
	}
	if got := list(services.ListFilter{Search: "۱"}); len(got) != 1 { // کد خودکار «1»
		t.Errorf("جست‌وجوی کد با رقم فارسی: %v", got)
	}
	if got := list(services.ListFilter{}, "page_size", "2"); len(got) != 2 {
		t.Errorf("صفحه‌بندی: %v", got)
	}
	if units, err := e.m.Units(e.ctx, tn); err != nil || len(units) == 0 {
		t.Errorf("واحدهای registry مشترک: %v %d", err, len(units))
	}
}
