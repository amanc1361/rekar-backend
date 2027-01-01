package usecase

import (
	"context"
	"sync"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
)

// memoryLoginGuard — قفل ورود در حافظهٔ همین نمونهٔ سرور.
// پیش‌فرض است تا قفل حسابی حتی بدون سیم‌کشی Redis هم کار کند؛
// با چند نمونهٔ سرور باید نسخهٔ Redis (repository.NewRedisLoginGuard)
// تزریق شود تا شمارنده بین نمونه‌ها مشترک باشد.
type memoryLoginGuard struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]*loginGuardEntry
}

type loginGuardEntry struct {
	failures    int
	windowStart time.Time
	lockedUntil time.Time
}

func NewMemoryLoginGuard() domain.LoginGuard {
	return &memoryLoginGuard{now: time.Now, entries: map[string]*loginGuardEntry{}}
}

func (g *memoryLoginGuard) CheckLocked(_ context.Context, phone string) (time.Duration, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	e := g.entries[phone]
	if e == nil {
		return 0, nil
	}
	if remaining := e.lockedUntil.Sub(g.now()); remaining > 0 {
		return remaining, nil
	}
	return 0, nil
}

func (g *memoryLoginGuard) RecordFailure(_ context.Context, phone string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	// پاک‌سازی گاه‌به‌گاه ورودی‌های کهنه تا نقشه بی‌نهایت رشد نکند
	if len(g.entries) > 10000 {
		for k, e := range g.entries {
			if now.After(e.lockedUntil) && now.Sub(e.windowStart) > domain.LoginFailureWindow {
				delete(g.entries, k)
			}
		}
	}
	e := g.entries[phone]
	if e == nil || now.Sub(e.windowStart) > domain.LoginFailureWindow {
		e = &loginGuardEntry{windowStart: now}
		g.entries[phone] = e
	}
	e.failures++
	if e.failures >= domain.LoginMaxFailures {
		e.lockedUntil = now.Add(domain.LoginLockDuration)
		e.failures = 0
		e.windowStart = now
	}
	return nil
}

func (g *memoryLoginGuard) RecordSuccess(_ context.Context, phone string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.entries, phone)
	return nil
}
