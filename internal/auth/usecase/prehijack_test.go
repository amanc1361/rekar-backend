package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/saas-accounting/backend/internal/auth/domain"
)

// سناریوی پیش‌تصاحب: مهاجم شمارهٔ قربانی را با رمز خودش ثبت می‌کند و
// تأیید نمی‌کند؛ قربانی بعداً ثبت‌نام و تأیید می‌کند. رمز مهاجم نباید
// در حساب تأییدشده بماند و مشخصات مهاجم هم نباید بماند.
func TestPreHijackingAttackerPasswordDoesNotSurvive(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	otp := newFakeOTPStore()
	sms := newFakeSMS()
	tokens := newFakeTokenStore()
	jwtSvc := testJWT()
	register := NewRegisterUseCase(users, otp, sms, DefaultOTPConfig())
	verify := NewVerifyOTPUseCase(users, otp, tokens, jwtSvc)
	login := NewLoginUseCase(users, tokens, jwtSvc)

	const phone = "09120000001"
	// مهاجم
	if _, err := register.Execute(ctx, RegisterInput{
		Phone: phone, Password: "attacker-pass", FullName: "مهاجم", Email: "attacker@example.com",
	}); err != nil {
		t.Fatalf("register attacker: %v", err)
	}
	// ثبت تأییدنشده هیچ دسترسی‌ای نمی‌سازد
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "attacker-pass"}); errCode(err) != "PHONE_NOT_VERIFIED" {
		t.Fatalf("unverified login must be blocked, got %v", err)
	}
	stored, _ := users.GetByPhone(ctx, phone)
	if stored.HasPassword() {
		t.Fatal("unverified registration must not store a usable password")
	}

	// قربانی ثبت‌نام می‌کند (cooldown پیامک قبلی گذشته است)
	otp.clearCooldown()
	if _, err := register.Execute(ctx, RegisterInput{
		Phone: phone, Password: "victim-pass-1", FullName: "قربانی", Email: "victim@example.com",
	}); err != nil {
		t.Fatalf("register victim: %v", err)
	}
	code := otp.codeFor(domain.OTPNamespaceRegistration, phone)
	out, err := verify.Execute(ctx, VerifyOTPInput{Phone: phone, Code: code, Password: "victim-pass-1"})
	if err != nil {
		t.Fatalf("verify victim: %v", err)
	}
	if out.User.FullName != "قربانی" {
		t.Fatalf("attacker name survived: %q", out.User.FullName)
	}
	// رمز مهاجم کار نمی‌کند، رمز قربانی کار می‌کند
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "attacker-pass"}); errCode(err) != "INVALID_CREDENTIALS" {
		t.Fatalf("attacker password must not work, got %v", err)
	}
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "victim-pass-1"}); err != nil {
		t.Fatalf("victim password must work: %v", err)
	}
}

// کاربر تأییدنشدهٔ فعلی (پیش از اصلاح) که رمز کاشته‌شده در دیتابیس دارد:
// تأیید شماره بدون رمز تازه، آن رمز را پاک می‌کند و حساب بدون رمز می‌ماند.
func TestLegacyPlantedPasswordClearedOnVerifyWithoutPassword(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	otp := newFakeOTPStore()
	tokens := newFakeTokenStore()
	jwtSvc := testJWT()
	verify := NewVerifyOTPUseCase(users, otp, tokens, jwtSvc)
	login := NewLoginUseCase(users, tokens, jwtSvc)

	const phone = "09120000002"
	users.add(&domain.User{
		Phone: phone, FullName: "مهاجم", IsActive: true,
		PasswordHash: hashOf(t, "attacker-pass"),
		CreatedAt:    time.Now(), UpdatedAt: time.Now(),
	})
	_ = otp.SaveOTP(ctx, domain.OTPNamespaceRegistration, phone, "123456", time.Minute)

	out, err := verify.Execute(ctx, VerifyOTPInput{Phone: phone, Code: "123456"})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if out.User.HasPassword() {
		t.Fatal("planted password must be cleared, account stays passwordless")
	}
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "attacker-pass"}); errCode(err) != "PASSWORD_NOT_SET" {
		t.Fatalf("planted password must not log in, got %v", err)
	}
}

// ثبت‌نام ناتمام منقضی: ارسال مجدد رد می‌شود و ثبت‌نام تازه آن را
// با مشخصات تازه بازنویسی می‌کند.
func TestPendingRegistrationExpiry(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	otp := newFakeOTPStore()
	sms := newFakeSMS()
	register := NewRegisterUseCase(users, otp, sms, DefaultOTPConfig())
	resend := NewResendOTPUseCase(users, otp, sms, DefaultOTPConfig())

	const phone = "09120000003"
	old := time.Now().Add(-PendingRegistrationTTL - time.Hour)
	users.add(&domain.User{
		Phone: phone, FullName: "قدیمی", IsActive: true,
		PasswordHash: hashOf(t, "old-planted-pass"),
		CreatedAt:    old, UpdatedAt: old,
	})

	if _, err := resend.Execute(ctx, ResendOTPInput{Phone: phone}); errCode(err) != "REGISTRATION_EXPIRED" {
		t.Fatalf("resend for expired pending must be rejected, got %v", err)
	}
	if _, err := register.Execute(ctx, RegisterInput{
		Phone: phone, Password: "fresh-pass-1", FullName: "تازه",
	}); err != nil {
		t.Fatalf("fresh register: %v", err)
	}
	stored, _ := users.GetByPhone(ctx, phone)
	if stored.FullName != "تازه" || stored.HasPassword() {
		t.Fatalf("expired pending must be overwritten without password: %+v", stored)
	}
	if time.Since(stored.UpdatedAt) > time.Minute {
		t.Fatal("pending registration clock must restart on fresh register")
	}
}

// ایمیل ثبت تأییدنشده انحصاری نیست و شمارهٔ دیگری را قفل نمی‌کند؛
// ایمیل کاربر تأییدشده همچنان انحصاری است.
func TestUnverifiedEmailDoesNotSquat(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	otp := newFakeOTPStore()
	sms := newFakeSMS()
	register := NewRegisterUseCase(users, otp, sms, DefaultOTPConfig())

	if _, err := register.Execute(ctx, RegisterInput{
		Phone: "09120000004", Password: "attacker-pass", FullName: "مهاجم", Email: "victim@example.com",
	}); err != nil {
		t.Fatalf("attacker register: %v", err)
	}
	otp.clearCooldown()
	if _, err := register.Execute(ctx, RegisterInput{
		Phone: "09120000005", Password: "victim-pass-1", FullName: "قربانی", Email: "victim@example.com",
	}); err != nil {
		t.Fatalf("victim register with same email must succeed: %v", err)
	}
	attacker, _ := users.GetByPhone(ctx, "09120000004")
	if attacker.Email != nil {
		t.Fatal("unverified email claim must be released")
	}
}
