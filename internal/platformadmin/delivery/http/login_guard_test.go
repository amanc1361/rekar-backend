package http

import (
	"testing"
	"time"
)

func testGuard(now *time.Time) *loginGuard {
	g := newLoginGuard()
	g.now = func() time.Time { return *now }
	g.sleep = func(time.Duration) {}
	return g
}

func TestLoginGuardLocksAfterMaxFailuresAndUnlocks(t *testing.T) {
	now := time.Now()
	g := testGuard(&now)
	key := "1.2.3.4|admin"

	for i := 0; i < g.maxFailures-1; i++ {
		g.recordFailure(key)
		if _, locked := g.lockedFor(key); locked {
			t.Fatalf("locked after %d failures, want lock at %d", i+1, g.maxFailures)
		}
	}
	g.recordFailure(key)
	wait, locked := g.lockedFor(key)
	if !locked || wait <= 0 || wait > g.lockDuration {
		t.Fatalf("after %d failures locked=%v wait=%v", g.maxFailures, locked, wait)
	}
	// ترکیب دیگر (IP دیگر) قفل نیست: صاحب سیستم برای همیشه قفل نمی‌شود.
	if _, locked := g.lockedFor("5.6.7.8|admin"); locked {
		t.Error("different IP locked too")
	}
	// پس از مدت قفل، خودبه‌خود باز می‌شود.
	now = now.Add(g.lockDuration + time.Second)
	if _, locked := g.lockedFor(key); locked {
		t.Error("still locked after lock duration")
	}
}

func TestLoginGuardSuccessResetsAndDelayGrows(t *testing.T) {
	now := time.Now()
	g := testGuard(&now)
	key := "1.2.3.4|admin"

	d1 := g.recordFailure(key)
	d2 := g.recordFailure(key)
	if d1 != g.baseDelay || d2 != 2*g.baseDelay {
		t.Errorf("delays = %v, %v; want %v, %v", d1, d2, g.baseDelay, 2*g.baseDelay)
	}
	g.recordSuccess(key)
	if d := g.recordFailure(key); d != g.baseDelay {
		t.Errorf("delay after success = %v, want reset to %v", d, g.baseDelay)
	}
	// تأخیر سقف دارد.
	for i := 0; i < 20; i++ {
		if d := g.recordFailure(key); d > g.maxDelay {
			t.Fatalf("delay %v exceeds cap %v", d, g.maxDelay)
		}
	}
}

func TestLoginGuardWindowExpiry(t *testing.T) {
	now := time.Now()
	g := testGuard(&now)
	key := "1.2.3.4|admin"
	for i := 0; i < g.maxFailures-1; i++ {
		g.recordFailure(key)
	}
	now = now.Add(g.window + time.Second)
	g.recordFailure(key) // پنجره‌ی تازه: نباید قفل شود
	if _, locked := g.lockedFor(key); locked {
		t.Error("locked from failures outside the window")
	}
}

func TestIssuedBeforePasswordChange(t *testing.T) {
	changed := time.Date(2027, 1, 1, 10, 0, 0, 500_000_000, time.UTC)
	if !issuedBeforePasswordChange(changed.Add(-time.Minute), changed) {
		t.Error("token issued before password change not flagged")
	}
	if issuedBeforePasswordChange(changed.Add(time.Minute), changed) {
		t.Error("token issued after password change flagged")
	}
	// ورود در همان ثانیه‌ی تغییر رمز (iat دقت ثانیه دارد) رد نمی‌شود.
	if issuedBeforePasswordChange(changed.Truncate(time.Second), changed) {
		t.Error("token issued in the change second flagged")
	}
}
