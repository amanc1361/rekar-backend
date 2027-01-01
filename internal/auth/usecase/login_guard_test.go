package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
)

// قفل حسابی: پس از سقف شکست، حتی رمز درست هم تا پایان قفل رد می‌شود؛
// پس از پایان قفل ورود موفق شمارنده را پاک می‌کند.
func TestLoginAccountLockout(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	tokens := newFakeTokenStore()
	jwtSvc := testJWT()
	guard := &memoryLoginGuard{now: time.Now, entries: map[string]*loginGuardEntry{}}
	now := time.Now()
	guard.now = func() time.Time { return now }
	login := NewLoginUseCase(users, tokens, jwtSvc, guard)

	const phone = "09120000010"
	users.add(verifiedUser(phone, "correct-pass", t))

	for i := 0; i < domain.LoginMaxFailures; i++ {
		if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "wrong-pass"}); errCode(err) != "INVALID_CREDENTIALS" {
			t.Fatalf("failure %d: got %v", i, err)
		}
	}
	// حالا قفل است؛ رمز درست هم رد می‌شود
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "correct-pass"}); errCode(err) != "ACCOUNT_TEMPORARILY_LOCKED" {
		t.Fatalf("locked account must reject even correct password, got %v", err)
	}
	// حساب دیگر قفل نیست
	users.add(verifiedUser("09120000011", "correct-pass", t))
	if _, err := login.Execute(ctx, LoginInput{Phone: "09120000011", Password: "correct-pass"}); err != nil {
		t.Fatalf("other account must not be locked: %v", err)
	}
	// پس از پایان قفل، ورود موفق ممکن است و شمارنده پاک می‌شود
	now = now.Add(domain.LoginLockDuration + time.Second)
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "correct-pass"}); err != nil {
		t.Fatalf("login after lock expiry: %v", err)
	}
	for i := 0; i < domain.LoginMaxFailures-1; i++ {
		_, _ = login.Execute(ctx, LoginInput{Phone: phone, Password: "wrong-pass"})
	}
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "correct-pass"}); err != nil {
		t.Fatalf("counter must reset after success: %v", err)
	}
}

// شمارهٔ ناشناخته هم قفل می‌شود تا وضعیت قفل وجود حساب را لو ندهد.
func TestLoginLockoutForUnknownPhone(t *testing.T) {
	ctx := context.Background()
	login := NewLoginUseCase(newFakeUserRepo(), newFakeTokenStore(), testJWT())
	for i := 0; i < domain.LoginMaxFailures; i++ {
		_, _ = login.Execute(ctx, LoginInput{Phone: "09120000012", Password: "whatever-1"})
	}
	if _, err := login.Execute(ctx, LoginInput{Phone: "09120000012", Password: "whatever-1"}); errCode(err) != "ACCOUNT_TEMPORARILY_LOCKED" {
		t.Fatalf("unknown phone must lock too, got %v", err)
	}
}
