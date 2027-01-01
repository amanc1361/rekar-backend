package usecase

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
)

type fakeInvitationStore struct {
	mu       sync.Mutex
	inv      *Invitation
	accepted map[uuid.UUID]uuid.UUID
}

func (s *fakeInvitationStore) GetByToken(_ context.Context, _ string) (*Invitation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := *s.inv
	return &c, nil
}

func (s *fakeInvitationStore) MarkAccepted(_ context.Context, invitationID, userID uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.accepted == nil {
		s.accepted = map[uuid.UUID]uuid.UUID{}
	}
	s.accepted[invitationID] = userID
	return nil
}

type fakeTenantAdder struct {
	mu      sync.Mutex
	members map[uuid.UUID]bool
}

func (a *fakeTenantAdder) AddMember(_ context.Context, _, userID uuid.UUID) (uuid.UUID, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.members == nil {
		a.members = map[uuid.UUID]bool{}
	}
	a.members[userID] = true
	return uuid.New(), nil
}

func (a *fakeTenantAdder) AssignDefaultRole(_ context.Context, _, _ uuid.UUID) error { return nil }
func (a *fakeTenantAdder) AssignRoles(_ context.Context, _, _ uuid.UUID, _ []uuid.UUID) error {
	return nil
}

func newInvitation(phone, email, channel string) *Invitation {
	return &Invitation{
		ID: uuid.New(), TenantID: uuid.New(), Phone: phone, Email: email,
		FullName: "دعوت‌شده", Channel: channel, ExpiresAt: time.Now().Add(time.Hour),
	}
}

// دارندهٔ لینک بدون رمز حساب موجود وارد نمی‌شود، عضو نمی‌شود و
// دعوت هم مصرف نمی‌شود؛ با رمز درست همان حساب پذیرفته می‌شود.
func TestAcceptInvitationExistingUserNeedsOwnPassword(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	tokens := newFakeTokenStore()
	const phone = "09120000030"
	victim := users.add(verifiedUser(phone, "victim-pass-1", t))

	invStore := &fakeInvitationStore{inv: newInvitation(phone, "", "sms")}
	tenants := &fakeTenantAdder{}
	uc := NewAcceptInvitationUseCase(users, invStore, tenants, testJWT(),
		AcceptInvitationDeps{Tokens: tokens})

	// مهاجم لینک را دارد و رمز دلخواه خودش را می‌زند
	_, err := uc.Execute(ctx, AcceptInvitationInput{Token: "tok", Password: "attacker-pass"})
	if errCode(err) != "EXISTING_ACCOUNT_PASSWORD_MISMATCH" {
		t.Fatalf("link holder must not log in as existing user, got %v", err)
	}
	if tenants.members[victim.ID] {
		t.Fatal("membership must not be added on password mismatch")
	}
	if len(invStore.accepted) != 0 {
		t.Fatal("invitation must not be consumed on password mismatch")
	}

	// صاحب حساب با رمز خودش
	out, err := uc.Execute(ctx, AcceptInvitationInput{Token: "tok", Password: "victim-pass-1"})
	if err != nil {
		t.Fatalf("accept with own password: %v", err)
	}
	if out.UserID != victim.ID || !tenants.members[victim.ID] {
		t.Fatal("existing user must become member")
	}
	// refresh صادرشده ذخیره شده و قابل تمدید است
	refresh := NewRefreshUseCase(users, tokens, testJWT())
	if _, err := refresh.Execute(ctx, out.RefreshToken); err != nil {
		t.Fatalf("invitation refresh token must be stored: %v", err)
	}
}

// جریان دعوت کاربر تازه نشکند.
func TestAcceptInvitationNewUser(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	tokens := newFakeTokenStore()
	const phone = "09120000031"
	invStore := &fakeInvitationStore{inv: newInvitation(phone, "new@example.com", "sms")}
	tenants := &fakeTenantAdder{}
	uc := NewAcceptInvitationUseCase(users, invStore, tenants, testJWT(),
		AcceptInvitationDeps{Tokens: tokens})

	out, err := uc.Execute(ctx, AcceptInvitationInput{Token: "tok", Password: "fresh-pass-1"})
	if err != nil {
		t.Fatalf("accept new user: %v", err)
	}
	created, _ := users.GetByPhone(ctx, phone)
	if created == nil || !created.IsPhoneVerified() || created.ID != out.UserID {
		t.Fatalf("new verified user must be created: %+v", created)
	}
	login := NewLoginUseCase(users, tokens, testJWT())
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "fresh-pass-1"}); err != nil {
		t.Fatalf("new user login: %v", err)
	}
}

// ثبت‌نام تأییدنشدهٔ همان شماره با دعوت پیامکی کامل می‌شود و رمز
// کاشته‌شدهٔ قبلی نمی‌ماند.
func TestAcceptInvitationCompletesPendingRegistration(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	tokens := newFakeTokenStore()
	const phone = "09120000032"
	users.add(&domain.User{
		Phone: phone, FullName: "مهاجم", IsActive: true,
		PasswordHash: hashOf(t, "attacker-pass"),
		CreatedAt:    time.Now(), UpdatedAt: time.Now(),
	})
	invStore := &fakeInvitationStore{inv: newInvitation(phone, "", "sms")}
	uc := NewAcceptInvitationUseCase(users, invStore, &fakeTenantAdder{}, testJWT(),
		AcceptInvitationDeps{Tokens: tokens})

	if _, err := uc.Execute(ctx, AcceptInvitationInput{Token: "tok", Password: "owner-pass-1"}); err != nil {
		t.Fatalf("accept pending: %v", err)
	}
	login := NewLoginUseCase(users, tokens, testJWT())
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "attacker-pass"}); err == nil {
		t.Fatal("planted password must not survive invitation acceptance")
	}
	if _, err := login.Execute(ctx, LoginInput{Phone: phone, Password: "owner-pass-1"}); err != nil {
		t.Fatalf("owner password must work: %v", err)
	}
}

// تطابق ایمیلیِ تنها با ثبت‌نام تأییدنشده کافی نیست؛ شماره ثابت نشده.
func TestAcceptInvitationEmailOnlyMatchUnverifiedRejected(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	email := "pending@example.com"
	users.add(&domain.User{
		Phone: "09120000033", Email: &email, FullName: "در انتظار", IsActive: true,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})
	invStore := &fakeInvitationStore{inv: newInvitation("", email, "email")}
	tenants := &fakeTenantAdder{}
	uc := NewAcceptInvitationUseCase(users, invStore, tenants, testJWT(),
		AcceptInvitationDeps{Tokens: newFakeTokenStore()})

	_, err := uc.Execute(ctx, AcceptInvitationInput{Token: "tok", Password: "whatever-123"})
	if errCode(err) != "INVITATION_PHONE_VERIFICATION_REQUIRED" {
		t.Fatalf("email-only match with unverified account must be rejected, got %v", err)
	}
	if len(tenants.members) != 0 {
		t.Fatal("no membership may be added")
	}
}

// شماره و ایمیل دعوت به دو حساب متفاوت می‌رسند: هیچ‌کدام عضو نمی‌شوند.
func TestAcceptInvitationIdentityMismatch(t *testing.T) {
	ctx := context.Background()
	users := newFakeUserRepo()
	const phone = "09120000034"
	users.add(verifiedUser(phone, "victim-pass-1", t))
	other := verifiedUser("09120000035", "other-pass-1", t)
	email := "other@example.com"
	other.Email = &email
	users.add(other)

	invStore := &fakeInvitationStore{inv: newInvitation(phone, email, "sms")}
	tenants := &fakeTenantAdder{}
	uc := NewAcceptInvitationUseCase(users, invStore, tenants, testJWT(),
		AcceptInvitationDeps{Tokens: newFakeTokenStore()})

	_, err := uc.Execute(ctx, AcceptInvitationInput{Token: "tok", Password: "victim-pass-1"})
	if errCode(err) != "INVITATION_IDENTITY_MISMATCH" {
		t.Fatalf("dual-identifier mismatch must be rejected, got %v", err)
	}
	if len(tenants.members) != 0 {
		t.Fatal("no membership may be added on mismatch")
	}
}
