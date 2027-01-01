package middleware

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/pkg/logger"
	"go.uber.org/zap"
)

// ── مشاهده‌ی فقط‌لاگ گیت ماژول (فاز ۲) ──────────────────────────────────────
//
// چند بخش هنوز گیت ماژول ندارند (حسابداری، قیمت‌گذاری/بازاریاب قدیمی،
// credential ویزیتور، ورود اکسل، جستجو) و بررسی اشتراک هنگام خطا fail-open
// است. پیش از بستن هر مسیر باید معلوم شود کدام شرکت‌ها واقعاً بدون ماژول
// مربوط به آن بخش می‌رسند تا هیچ مشتری فعالی قطع نشود؛ پس فعلاً فقط لاگ
// ساخت‌یافته ثبت می‌شود و رفتار درخواست اصلاً تغییر نمی‌کند.
//
// ضد سیل لاگ: برای هر ترکیب (نتیجه، شرکت، ماژول‌های مورد انتظار، متد،
// الگوی مسیر) در هر پنجره فقط یک لاگ ثبت می‌شود و حافظه‌ی محدودکننده سقف
// دارد. در لاگ داده‌ی حساس نیست: فقط شناسه‌ی شرکت، کد ماژول‌ها، متد و
// الگوی مسیر (نه مسیر خام با شناسه‌ها، نه بدنه/هدر درخواست).

const (
	// moduleAuditWindow — فاصله‌ی حداقلی بین دو لاگ یکسان.
	moduleAuditWindow = 10 * time.Minute
	// moduleAuditMaxKeys — سقف کلیدهای محدودکننده؛ با رسیدن به سقف،
	// کلیدهای منقضی پاک و در بدترین حالت کل نقشه خالی می‌شود (فقط لاگ
	// اضافه، هرگز رشد بی‌سقف حافظه).
	moduleAuditMaxKeys = 8192
)

// moduleAuditSink — مقصد لاگ مشاهده؛ در تست جایگزین می‌شود. خطای لاگ‌کردن
// (مثلاً logger مقداردهی‌نشده) هرگز نباید رفتار درخواست را عوض کند.
var moduleAuditSink = func(msg string, fields ...zap.Field) {
	defer func() { _ = recover() }()
	logger.Warn(msg, fields...)
}

type moduleAuditLimiter struct {
	mu     sync.Mutex
	seen   map[string]time.Time
	window time.Duration
	now    func() time.Time
}

var auditLimiter = &moduleAuditLimiter{
	seen:   make(map[string]time.Time),
	window: moduleAuditWindow,
	now:    time.Now,
}

// allow — آیا برای این کلید در پنجره‌ی جاری لاگ ثبت شود؟
func (l *moduleAuditLimiter) allow(key string) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if last, ok := l.seen[key]; ok && now.Sub(last) < l.window {
		return false
	}
	if len(l.seen) >= moduleAuditMaxKeys {
		for k, t := range l.seen {
			if now.Sub(t) >= l.window {
				delete(l.seen, k)
			}
		}
		if len(l.seen) >= moduleAuditMaxKeys {
			l.seen = make(map[string]time.Time)
		}
	}
	l.seen[key] = now
	return true
}

// auditRoute — الگوی مسیر ثبت‌شده (مثل /sales/agents/{id})؛ اگر در دسترس
// نبود، مسیر خام با شناسه‌های جایگزین‌شده تا هم داده‌ی اضافی وارد لاگ نشود
// و هم کاردینالیتی کلید محدودکننده منفجر نشود.
func auditRoute(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		if p := rc.RoutePattern(); p != "" {
			return p
		}
	}
	parts := strings.Split(r.URL.Path, "/")
	for i, p := range parts {
		if isIDLikeSegment(p) {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}

func isIDLikeSegment(s string) bool {
	if s == "" {
		return false
	}
	if len(s) == 36 && strings.Count(s, "-") == 4 { // UUID
		return true
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// logModuleGate — ثبت یک مشاهده‌ی گیت ماژول با محدودسازی نرخ.
// result: missing_module_observed | missing_module_blocked | subscription_check_error
func logModuleGate(r *http.Request, result string, expected []string, err error) {
	tenantID := contextkey.TenantID(r.Context())
	route := auditRoute(r)
	key := strings.Join([]string{result, tenantID.String(), strings.Join(expected, ","), r.Method, route}, "|")
	if !auditLimiter.allow(key) {
		return
	}
	fields := []zap.Field{
		zap.String("event", "module_gate_observation"),
		zap.String("result", result),
		zap.String("tenant_id", tenantID.String()),
		zap.Strings("expected_modules", expected),
		zap.Strings("active_modules", contextkey.ActiveModules(r.Context())),
		zap.String("method", r.Method),
		zap.String("route", route),
	}
	if err != nil {
		fields = append(fields, zap.Error(err))
	}
	moduleAuditSink("module gate observation", fields...)
}

// ObserveModule — نسخه‌ی فقط‌لاگ RequireAnyModule برای بخش‌های بدون گیت:
// اگر شرکت هیچ‌یک از ماژول‌ها را ندارد مشاهده ثبت می‌شود، ولی درخواست
// همیشه عبور می‌کند و پاسخ هیچ تغییری نمی‌کند.
func ObserveModule(codes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			LogMissingModule(r, codes...)
			next.ServeHTTP(w, r)
		})
	}
}

// LogMissingModule — همان مشاهده برای جاهایی که ماژول مورد انتظار داخل
// handler معلوم می‌شود (نوع ورود اکسل، نوع نتیجه‌ی جستجو). فقط لاگ؛
// تصمیم ادامه‌ی درخواست با خود handler است و اینجا عوض نمی‌شود.
func LogMissingModule(r *http.Request, codes ...string) {
	for _, code := range codes {
		if contextkey.HasModule(r.Context(), code) {
			return
		}
	}
	logModuleGate(r, "missing_module_observed", codes, nil)
}

// LogSubscriptionCheckError — مشاهده‌ی fail-open بررسی اشتراک: خطای بررسی
// ثبت می‌شود و درخواست طبق رفتار فعلی عبور می‌کند.
func LogSubscriptionCheckError(r *http.Request, err error) {
	logModuleGate(r, "subscription_check_error", nil, err)
}
