package http

import (
	"sync"
	"time"
)

// loginGuard — محدودیت تلاش ورود ادمین پلتفرم (درون‌حافظه‌ای، هر نمونه).
//
// کلید، ترکیب IP و نام کاربری است تا حمله از یک IP روی حساب ادمین قفل
// موقت بگیرد ولی صاحب سیستم از IP خودش برای همیشه قفل نشود: پس از
// maxFailures تلاش ناموفق در پنجره‌ی window، همان ترکیب به‌اندازه‌ی
// lockDuration قفل می‌شود و بعد خودبه‌خود باز می‌شود. ورود موفق شمارنده
// را پاک می‌کند. هر تلاش ناموفق هم تأخیر پلکانی دارد تا حدس رمز کند شود
// (به‌خصوص برای نام کاربری ناموجود که bcrypt ندارد و سریع برمی‌گردد).
//
// محدودیت شناخته‌شده: با چرخش IP یا چند نمونه‌ی سرور، شمارنده دور زده
// می‌شود؛ لایه‌ی اول همان RateLimit آی‌پی روی روت است و قفل حسابی سراسری
// عمداً نیست چون مهاجم می‌توانست صاحب سیستم را مدام قفل کند.
type loginGuard struct {
	mu           sync.Mutex
	entries      map[string]*loginFailure
	maxFailures  int
	window       time.Duration
	lockDuration time.Duration
	baseDelay    time.Duration
	maxDelay     time.Duration
	now          func() time.Time
	sleep        func(time.Duration)
}

type loginFailure struct {
	count       int
	firstAt     time.Time
	lockedUntil time.Time
}

func newLoginGuard() *loginGuard {
	return &loginGuard{
		entries:      map[string]*loginFailure{},
		maxFailures:  5,
		window:       15 * time.Minute,
		lockDuration: 15 * time.Minute,
		baseDelay:    300 * time.Millisecond,
		maxDelay:     2 * time.Second,
		now:          time.Now,
		sleep:        time.Sleep,
	}
}

// lockedFor — اگر کلید در قفل موقت است، مدت باقی‌مانده را برمی‌گرداند.
func (g *loginGuard) lockedFor(key string) (time.Duration, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	e := g.entries[key]
	if e == nil {
		return 0, false
	}
	if now.Before(e.lockedUntil) {
		return e.lockedUntil.Sub(now), true
	}
	if !e.lockedUntil.IsZero() || now.Sub(e.firstAt) >= g.window {
		delete(g.entries, key)
	}
	return 0, false
}

// recordFailure — یک تلاش ناموفق ثبت می‌کند و تأخیر پیش از پاسخ را
// برمی‌گرداند. با رسیدن به سقف، قفل موقت فعال می‌شود.
func (g *loginGuard) recordFailure(key string) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	if len(g.entries) > 4096 { // سقف حافظه: ورودی‌های تمام‌شده پاک می‌شوند
		for k, e := range g.entries {
			if now.After(e.lockedUntil) && now.Sub(e.firstAt) >= g.window {
				delete(g.entries, k)
			}
		}
	}
	e := g.entries[key]
	if e == nil || now.Sub(e.firstAt) >= g.window {
		e = &loginFailure{firstAt: now}
		g.entries[key] = e
	}
	e.count++
	if e.count >= g.maxFailures {
		e.lockedUntil = now.Add(g.lockDuration)
	}
	delay := g.baseDelay << (e.count - 1)
	if delay > g.maxDelay || delay <= 0 {
		delay = g.maxDelay
	}
	return delay
}

func (g *loginGuard) recordSuccess(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.entries, key)
}

// issuedBeforePasswordChange — توکنی که پیش از آخرین تغییر رمز (updated_at
// ادمین) صادر شده باطل است. iat توکن دقت ثانیه دارد، پس مقایسه با
// updated_at بریده‌شده به ثانیه انجام می‌شود تا توکنِ ورودِ بلافاصله پس
// از تغییر رمز رد نشود؛ لبه‌ی باقی‌مانده فقط توکن صادرشده در همان ثانیه‌ی
// تغییر رمز است.
func issuedBeforePasswordChange(issuedAt, updatedAt time.Time) bool {
	return issuedAt.Before(updatedAt.Truncate(time.Second))
}
