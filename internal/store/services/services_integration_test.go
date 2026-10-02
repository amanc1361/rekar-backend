package services_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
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
	count := func(table string) (n int) {
		_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM `+table+` WHERE tenant_id = $1`, tn).Scan(&n)
		return
	}
	journals, invTx, stock := count("journal_entries"), count("inventory_transactions"), count("stock_items")

	// کد خالی ← خودکار (بیشترین کد عددی + ۱)
	if next, err := e.m.NextCode(e.ctx, tn); err != nil || next != "1" {
		t.Errorf("پیشنهاد کد اول: %q %v", next, err)
	}
	a, err := e.m.Create(e.ctx, tn, e.user, &services.Input{Description: "نصب و راه‌اندازی دستگاه", UnitPrice: price(5_000_000), Unit: "مورد"})
	if err != nil || a.Code != "1" || !a.IsActive || a.Unit != "مورد" || !a.UnitPrice.Equal(price(5_000_000)) {
		t.Fatalf("کد خودکار: %v %+v", code(err), a)
	}
	// کد واردشده (ارقام فارسی) و واحد آزاد (ی/ک عربی یکسان‌سازی)
	m, err := e.m.Create(e.ctx, tn, e.user, &services.Input{Code: "۱۰۰", Description: "مشاوره فنی", UnitPrice: price(2_500_000), Unit: "  ساعت "})
	if err != nil || m.Code != "100" || m.Unit != "ساعت" {
		t.Fatalf("کد دستی و واحد آزاد: %v %+v", code(err), m)
	}
	_, _ = e.m.Create(e.ctx, tn, e.user, &services.Input{Code: "SRV-X", Description: "غیرعددی", Unit: "ساعت"})
	if next, _ := e.m.NextCode(e.ctx, tn); next != "101" {
		t.Errorf("پیشنهاد = بیشترین کد عددی + ۱ (کد غیرعددی بی‌اثر): %q", next)
	}
	if b, err := e.m.Create(e.ctx, tn, e.user, &services.Input{Description: "سوم", Unit: "نفر-ساعت"}); err != nil || b.Code != "101" {
		t.Errorf("خودکار پس از کد دستی عددی: %v %+v", code(err), b)
	}
	cases := []struct {
		name string
		in   services.Input
		want string
	}{
		{"کد تکراری در همان شرکت", services.Input{Code: "100", Description: "x", Unit: "عدد"}, "SERVICE_CODE_DUPLICATE"},
		{"فی منفی", services.Input{Description: "x", UnitPrice: price(-1), Unit: "عدد"}, "SERVICE_PRICE_NEGATIVE"},
		{"بدون شرح", services.Input{Description: "  ", Unit: "عدد"}, "SERVICE_DESCRIPTION_REQUIRED"},
		{"بدون واحد", services.Input{Description: "x", Unit: " "}, "SERVICE_UNIT_REQUIRED"},
		{"واحد بلند", services.Input{Description: "x", Unit: strings.Repeat("و", 51)}, "SERVICE_UNIT_TOO_LONG"},
	}
	for _, c := range cases {
		c := c
		if _, err := e.m.Create(e.ctx, tn, e.user, &c.in); code(err) != c.want {
			t.Errorf("%s: %v (انتظار %s)", c.name, code(err), c.want)
		}
	}
	// همان کد در شرکت دیگر ← مجاز
	if _, err := e.m.Create(e.ctx, other, e.user, &services.Input{Code: "100", Description: "x", Unit: "عدد"}); err != nil {
		t.Errorf("همان کد در شرکت دیگر: %v", code(err))
	}
	// ویرایش: کد قابل تغییر، خالی = همان؛ غیرفعال‌سازی
	inactive := false
	got, err := e.m.Update(e.ctx, tn, e.user, a.ID, &services.Input{Code: "7", Description: "نصب", UnitPrice: price(6_000_000), Unit: "مورد", IsActive: &inactive})
	if err != nil || got.IsActive || got.Code != "7" || got.Description != "نصب" {
		t.Errorf("ویرایش و غیرفعال‌سازی: %v %+v", code(err), got)
	}
	if got, err := e.m.Update(e.ctx, tn, e.user, a.ID, &services.Input{Description: "نصب", Unit: "مورد"}); err != nil || got.Code != "7" {
		t.Errorf("کد خالی در ویرایش باید همان بماند: %v %+v", code(err), got)
	}
	if _, err := e.m.Update(e.ctx, tn, e.user, a.ID, &services.Input{Code: "100", Description: "نصب", Unit: "مورد"}); code(err) != "SERVICE_CODE_DUPLICATE" {
		t.Errorf("ویرایش به کد تکراری: %v", code(err))
	}
	// پیشنهاد واحد: واحدهای ثبت‌شده‌ی قبلی این شرکت (پرکاربردتر اول)
	if units, err := e.m.Units(e.ctx, tn); err != nil || len(units) != 3 || units[0] != "ساعت" {
		t.Errorf("پیشنهاد واحد: %v %v", err, units)
	}
	// شرکت دیگر خدمت این شرکت را نمی‌بیند و حذف نمی‌کند
	if _, err := e.m.Get(e.ctx, other, a.ID); code(err) != "SERVICE_NOT_FOUND" {
		t.Errorf("خواندن از شرکت دیگر: %v", code(err))
	}
	if err := e.m.Delete(e.ctx, other, a.ID); code(err) != "SERVICE_NOT_FOUND" {
		t.Errorf("حذف از شرکت دیگر: %v", code(err))
	}
	// داده‌ی پایه: نه سند حسابداری، نه حرکت/موجودی انبار
	if count("journal_entries") != journals || count("inventory_transactions") != invTx || count("stock_items") != stock {
		t.Error("تعریف خدمت نباید سند حسابداری یا حرکت انبار بسازد")
	}
	if err := e.m.Delete(e.ctx, tn, m.ID); err != nil {
		t.Errorf("حذف: %v", code(err))
	}
}

func TestServiceList(t *testing.T) {
	e := setup(t)
	tn := e.tenant()
	inactive := false
	for i, d := range []string{"نصب دستگاه", "مشاوره فنی", "تعمیر دستگاه"} {
		in := &services.Input{Description: d, UnitPrice: price(int64(i+1) * 1000), Unit: "ساعت"}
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
		rows, _, err := e.m.List(e.ctx, tn, q, f)
		if err != nil {
			t.Fatal(code(err))
		}
		out := []string{}
		for _, r := range rows {
			out = append(out, r.Description)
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
	if got := list(services.ListFilter{Search: "۱"}); len(got) != 1 {
		t.Errorf("جست‌وجوی کد با رقم فارسی: %v", got)
	}
	if got := list(services.ListFilter{}, "f.unit", "ساعت"); len(got) != 3 {
		t.Errorf("فیلتر ستون واحد: %v", got)
	}
	if got := list(services.ListFilter{}, "page_size", "2"); len(got) != 2 {
		t.Errorf("صفحه‌بندی: %v", got)
	}
}
