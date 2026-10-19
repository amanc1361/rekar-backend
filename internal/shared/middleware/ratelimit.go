package middleware

// محدودیت تعداد درخواست (پنجره‌ی ثابت، در حافظه‌ی هر نمونه‌ی سرور) — برای مسیرهای عمومی و ورود.
// IP از RemoteAddr (chimw.RealIP آن را از X-Forwarded-For/X-Real-IP درست کرده است).

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type window struct {
	start time.Time
	count int
}

type limiter struct {
	mu      sync.Mutex
	limit   int
	period  time.Duration
	buckets map[string]*window
	sweep   time.Time
}

func (l *limiter) allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.sweep) > l.period { // پاک‌سازی پنجره‌های تمام‌شده
		for k, w := range l.buckets {
			if now.Sub(w.start) >= l.period {
				delete(l.buckets, k)
			}
		}
		l.sweep = now
	}
	w := l.buckets[key]
	if w == nil || now.Sub(w.start) >= l.period {
		l.buckets[key] = &window{start: now, count: 1}
		return true, 0
	}
	if w.count >= l.limit {
		return false, l.period - now.Sub(w.start)
	}
	w.count++
	return true, 0
}

// ClientIP — IP مشتری (پس از chimw.RealIP)
func ClientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// RateLimit — حداکثر limit درخواست در هر period برای هر IP (جدا برای هر name)؛ بیش از آن ← ۴۲۹
func RateLimit(name string, limit int, period time.Duration) func(http.Handler) http.Handler {
	l := &limiter{limit: limit, period: period, buckets: map[string]*window{}, sweep: time.Now()}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ok, wait := l.allow(name+"|"+ClientIP(r), time.Now())
			if !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
				response.Error(w, apperror.New("TOO_MANY_REQUESTS", "تعداد درخواست‌ها زیاد است؛ کمی بعد دوباره تلاش کنید", http.StatusTooManyRequests))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
