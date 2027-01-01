package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"go.uber.org/zap"
)

type capturedLog struct {
	msg    string
	fields map[string]zap.Field
}

// captureAuditLogs — sink و محدودکننده را برای تست تازه می‌کند و لاگ‌های
// گرفته‌شده را برمی‌گرداند.
func captureAuditLogs(t *testing.T) *[]capturedLog {
	t.Helper()
	logs := &[]capturedLog{}
	oldSink, oldLimiter := moduleAuditSink, auditLimiter
	moduleAuditSink = func(msg string, fields ...zap.Field) {
		entry := capturedLog{msg: msg, fields: map[string]zap.Field{}}
		for _, f := range fields {
			entry.fields[f.Key] = f
		}
		*logs = append(*logs, entry)
	}
	auditLimiter = &moduleAuditLimiter{seen: map[string]time.Time{}, window: moduleAuditWindow, now: time.Now}
	t.Cleanup(func() { moduleAuditSink, auditLimiter = oldSink, oldLimiter })
	return logs
}

func auditCtx(tenant uuid.UUID, modules ...string) context.Context {
	ctx := contextkey.WithTenantID(context.Background(), tenant)
	return contextkey.WithActiveModules(ctx, modules)
}

func okHandler(called *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*called = true
		w.WriteHeader(http.StatusNoContent)
	})
}

// شرکت بدون ماژول: درخواست عبور می‌کند و دقیقاً یک لاگ ساخت‌یافته ثبت می‌شود؛
// تکرار همان درخواست در پنجره لاگ تازه نمی‌سازد (ضد سیل).
func TestObserveModuleLogsMissingAndPassesThrough(t *testing.T) {
	logs := captureAuditLogs(t)
	tenant := uuid.New()
	called := false
	h := ObserveModule("ACC")(okHandler(&called))

	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/accounting/journal", nil).WithContext(auditCtx(tenant, "SAL"))
		h.ServeHTTP(w, req)
		if w.Code != http.StatusNoContent || !called {
			t.Fatalf("request %d: status %d called %v, want pass-through 204", i, w.Code, called)
		}
	}
	if len(*logs) != 1 {
		t.Fatalf("logs = %d, want 1 (rate limited)", len(*logs))
	}
	f := (*logs)[0].fields
	if f["event"].String != "module_gate_observation" || f["result"].String != "missing_module_observed" {
		t.Fatalf("event/result = %q/%q", f["event"].String, f["result"].String)
	}
	if f["tenant_id"].String != tenant.String() || f["method"].String != "GET" || f["route"].String != "/api/v1/accounting/journal" {
		t.Fatalf("tenant/method/route = %q/%q/%q", f["tenant_id"].String, f["method"].String, f["route"].String)
	}
	if got := fmt.Sprint(f["expected_modules"].Interface); got != "[ACC]" {
		t.Fatalf("expected_modules = %v", got)
	}
	if got := fmt.Sprint(f["active_modules"].Interface); got != "[SAL]" {
		t.Fatalf("active_modules = %v", got)
	}

	// شرکت دیگر همان مسیر: کلید جدا، لاگ جدا.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/accounting/journal", nil).WithContext(auditCtx(uuid.New(), "SAL")))
	if len(*logs) != 2 {
		t.Fatalf("logs after other tenant = %d, want 2", len(*logs))
	}
}

// شرکت دارای ماژول (یا یکی از چند ماژول): هیچ لاگی ثبت نمی‌شود.
func TestObserveModuleSilentWhenSubscribed(t *testing.T) {
	logs := captureAuditLogs(t)
	called := false
	h := ObserveModule("ACC", "SAL")(okHandler(&called))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/x", nil).WithContext(auditCtx(uuid.New(), "SAL")))
	if w.Code != http.StatusNoContent || len(*logs) != 0 {
		t.Fatalf("status %d logs %d, want 204 and no log", w.Code, len(*logs))
	}
}

// گیت موجود: پاسخ رد شدن عوض نمی‌شود و مشاهده‌ی blocked ثبت می‌شود؛
// با ماژول، عبور بدون لاگ.
func TestRequireModuleBlockedStillLogsAndRejects(t *testing.T) {
	logs := captureAuditLogs(t)
	called := false
	h := RequireModule("INV")(okHandler(&called))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/inventory/products", nil).WithContext(auditCtx(uuid.New(), "SAL")))
	if w.Code != http.StatusPaymentRequired || called {
		t.Fatalf("status %d called %v, want 402 blocked", w.Code, called)
	}
	if len(*logs) != 1 || (*logs)[0].fields["result"].String != "missing_module_blocked" {
		t.Fatalf("logs = %+v, want one missing_module_blocked", *logs)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/inventory/products", nil).WithContext(auditCtx(uuid.New(), "INV")))
	if w.Code != http.StatusNoContent || len(*logs) != 1 {
		t.Fatalf("status %d logs %d, want 204 and no new log", w.Code, len(*logs))
	}
}

// خطای بررسی اشتراک: مشاهده با خطا ثبت و در پنجره محدود می‌شود.
func TestLogSubscriptionCheckErrorRateLimited(t *testing.T) {
	logs := captureAuditLogs(t)
	req := httptest.NewRequest("POST", "/api/v1/accounting/journal", nil).WithContext(auditCtx(uuid.New(), "ACC"))
	for i := 0; i < 5; i++ {
		LogSubscriptionCheckError(req, errors.New("db down"))
	}
	if len(*logs) != 1 {
		t.Fatalf("logs = %d, want 1", len(*logs))
	}
	f := (*logs)[0].fields
	if f["result"].String != "subscription_check_error" {
		t.Fatalf("result = %q", f["result"].String)
	}
	if errField, ok := f["error"]; !ok || errField.Interface.(error).Error() != "db down" {
		t.Fatalf("error field = %+v", f["error"])
	}
}

// مسیر در لاگ الگوی ثبت‌شده است، نه مسیر خام با شناسه.
func TestObserveModuleLogsRoutePattern(t *testing.T) {
	logs := captureAuditLogs(t)
	r := chi.NewRouter()
	r.With(ObserveModule("SAL")).Get("/sales/agents/{id}", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	// tenant context بیرون روتر تزریق می‌شود، مثل زنجیره‌ی واقعی.
	h := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.ServeHTTP(w, req.WithContext(auditCtx(uuid.New(), "ACC")))
	})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/sales/agents/"+uuid.NewString(), nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", w.Code)
	}
	if len(*logs) != 1 || (*logs)[0].fields["route"].String != "/sales/agents/{id}" {
		t.Fatalf("logs = %+v, want route pattern", *logs)
	}
}

// محدودکننده: پس از پنجره دوباره اجازه می‌دهد و حافظه‌اش سقف دارد.
func TestAuditLimiterWindowAndCap(t *testing.T) {
	now := time.Now()
	l := &moduleAuditLimiter{seen: map[string]time.Time{}, window: time.Minute, now: func() time.Time { return now }}
	if !l.allow("k") || l.allow("k") {
		t.Fatal("second allow inside window must be false")
	}
	now = now.Add(2 * time.Minute)
	if !l.allow("k") {
		t.Fatal("allow after window must be true")
	}
	for i := 0; i < moduleAuditMaxKeys+100; i++ {
		l.allow(uuid.NewString())
	}
	if len(l.seen) > moduleAuditMaxKeys {
		t.Fatalf("limiter keys = %d, cap %d", len(l.seen), moduleAuditMaxKeys)
	}
}
