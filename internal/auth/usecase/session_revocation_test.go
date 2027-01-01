package usecase

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// چرخش refresh: یک توکن فقط یک بار مصرف می‌شود، حتی هم‌زمان.
func TestRefreshTokenSingleUseConcurrent(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	tokens := newFakeTokenStore()
	jwtSvc := testJWT()
	login := NewLoginUseCase(users, tokens, jwtSvc)
	refresh := NewRefreshUseCase(users, tokens, jwtSvc)

	const phone = "09120000020"
	users.add(verifiedUser(phone, "correct-pass", t))
	out, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "correct-pass"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = refresh.Execute(ctx, out.Tokens.RefreshToken)
		}(i)
	}
	wg.Wait()
	success := 0
	for _, err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("exactly one concurrent refresh must succeed, got %d (%v)", success, results)
	}
}

// تغییر رمز همهٔ نشست‌ها را باطل می‌کند: refresh قبلی می‌میرد.
func TestChangePasswordRevokesSessions(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	tokens := newFakeTokenStore()
	jwtSvc := testJWT()
	login := NewLoginUseCase(users, tokens, jwtSvc)
	refresh := NewRefreshUseCase(users, tokens, jwtSvc)
	change := NewChangePasswordUseCase(users, ChangePasswordDeps{Tokens: tokens, SessionTTL: time.Hour})

	const phone = "09120000021"
	user := users.add(verifiedUser(phone, "old-pass-123", t))
	out, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "old-pass-123"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if err := change.Execute(ctx, user.ID, ChangePasswordInput{
		OldPassword: "old-pass-123", NewPassword: "new-pass-123",
	}); err != nil {
		t.Fatalf("change password: %v", err)
	}
	if tokens.revokeCalls != 1 {
		t.Fatalf("sessions must be revoked once, got %d", tokens.revokeCalls)
	}
	if _, err := refresh.Execute(ctx, out.Tokens.RefreshToken); err == nil {
		t.Fatal("refresh token from before password change must be dead")
	}
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "old-pass-123"}); err == nil {
		t.Fatal("old password must not work")
	}
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "new-pass-123"}); err != nil {
		t.Fatalf("new password must work: %v", err)
	}
}

// اگر ابطال نشست شکست بخورد، رمز عوض نمی‌شود.
func TestChangePasswordAbortsWhenRevocationFails(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	tokens := newFakeTokenStore()
	tokens.revokeErr = errors.New("redis down")
	change := NewChangePasswordUseCase(users, ChangePasswordDeps{Tokens: tokens, SessionTTL: time.Hour})
	login := NewLoginUseCase(users, tokens, testJWT())

	const phone = "09120000022"
	user := users.add(verifiedUser(phone, "old-pass-123", t))
	if err := change.Execute(ctx, user.ID, ChangePasswordInput{
		OldPassword: "old-pass-123", NewPassword: "new-pass-123",
	}); err == nil {
		t.Fatal("change must fail when revocation fails")
	}
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "old-pass-123"}); err != nil {
		t.Fatalf("old password must still work: %v", err)
	}
}

// بازیابی رمز نشست‌های قبلی را باطل می‌کند.
func TestResetPasswordRevokesSessions(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	tokens := newFakeTokenStore()
	jwtSvc := testJWT()
	login := NewLoginUseCase(users, tokens, jwtSvc)
	refresh := NewRefreshUseCase(users, tokens, jwtSvc)

	const phone = "09120000023"
	user := users.add(verifiedUser(phone, "old-pass-123", t))
	out, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "old-pass-123"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	reset := NewResetPasswordUseCase(users, &staticResetStore{userID: user.ID}, tokens, time.Hour)
	if err := reset.Execute(ctx, ResetPasswordInput{ResetToken: "tok", NewPassword: "reset-pass-1"}); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if _, err := refresh.Execute(ctx, out.Tokens.RefreshToken); err == nil {
		t.Fatal("refresh token from before reset must be dead")
	}
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "reset-pass-1"}); err != nil {
		t.Fatalf("login with reset password: %v", err)
	}
}
