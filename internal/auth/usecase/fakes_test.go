package usecase

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/config"
	jwtpkg "github.com/saas-accounting/backend/pkg/jwt"
	"golang.org/x/crypto/bcrypt"
)

// ── فیک مخزن کاربر با همان معنای SQL واقعی ─────────────────────────

type fakeUserRepo struct {
	mu    sync.Mutex
	users map[uuid.UUID]*domain.User
}

func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{users: map[uuid.UUID]*domain.User{}}
}

func cloneUser(u *domain.User) *domain.User {
	c := *u
	return &c
}

func (r *fakeUserRepo) add(u *domain.User) *domain.User {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now()
	}
	if u.UpdatedAt.IsZero() {
		u.UpdatedAt = u.CreatedAt
	}
	r.users[u.ID] = cloneUser(u)
	return cloneUser(u)
}

func (r *fakeUserRepo) Create(_ context.Context, in *domain.CreateUserInput) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if u.Phone == in.Phone {
			return nil, apperror.New("PHONE_EXISTS", "exists", 409)
		}
		if in.Email != "" && u.Email != nil && *u.Email == in.Email {
			return nil, apperror.ErrEmailExists
		}
	}
	u := &domain.User{
		ID: uuid.New(), Phone: in.Phone, FullName: in.FullName,
		PasswordHash: "", // مثل SQL واقعی: رمز ثبت تأییدنشده ذخیره نمی‌شود
		IsActive:     true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if in.Email != "" {
		email := in.Email
		u.Email = &email
	}
	r.users[u.ID] = cloneUser(u)
	return cloneUser(u), nil
}

func (r *fakeUserRepo) CreateVerified(_ context.Context, in *domain.CreateUserInput) (*domain.User, error) {
	now := time.Now()
	u := &domain.User{
		ID: uuid.New(), Phone: in.Phone, FullName: in.FullName,
		PasswordHash: in.PasswordHash, IsActive: true, IsVerified: true,
		PhoneVerifiedAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	if in.Email != "" {
		email := in.Email
		u.Email = &email
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users[u.ID] = cloneUser(u)
	return cloneUser(u), nil
}

func (r *fakeUserRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, apperror.ErrUserNotFound
	}
	return cloneUser(u), nil
}

func (r *fakeUserRepo) GetByPhone(_ context.Context, phone string) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if u.Phone == phone {
			return cloneUser(u), nil
		}
	}
	return nil, apperror.ErrUserNotFound
}

func (r *fakeUserRepo) GetByEmail(_ context.Context, email string) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if u.Email != nil && *u.Email == email {
			return cloneUser(u), nil
		}
	}
	return nil, apperror.ErrUserNotFound
}

func (r *fakeUserRepo) UpdateLastLogin(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.users[id]; ok {
		now := time.Now()
		u.LastLoginAt = &now
	}
	return nil
}

func (r *fakeUserRepo) UpdatePassword(_ context.Context, id uuid.UUID, newHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return apperror.ErrUserNotFound
	}
	u.PasswordHash = newHash
	u.UpdatedAt = time.Now()
	return nil
}

func (r *fakeUserRepo) UpdateProfile(_ context.Context, id uuid.UUID, fullName, email, avatarURL *string) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, apperror.ErrUserNotFound
	}
	if fullName != nil {
		u.FullName = *fullName
	}
	if email != nil {
		u.Email = email
	}
	if avatarURL != nil {
		u.AvatarURL = avatarURL
	}
	return cloneUser(u), nil
}

func (r *fakeUserRepo) UpdatePendingRegistration(_ context.Context, id uuid.UUID, fullName, email string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok || u.PhoneVerifiedAt != nil {
		return apperror.New("PHONE_ALREADY_VERIFIED", "verified", 409)
	}
	u.FullName = fullName
	if email == "" {
		u.Email = nil
	} else {
		e := email
		u.Email = &e
	}
	u.PasswordHash = ""
	u.UpdatedAt = time.Now()
	return nil
}

func (r *fakeUserRepo) CompletePhoneVerification(_ context.Context, id uuid.UUID, passwordHash, fullName, email string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok || u.PhoneVerifiedAt != nil {
		return apperror.New("REGISTRATION_ALREADY_COMPLETED", "done", 409)
	}
	now := time.Now()
	u.IsVerified = true
	u.PhoneVerifiedAt = &now
	u.PasswordHash = passwordHash
	if fullName != "" {
		u.FullName = fullName
	}
	if email != "" {
		e := email
		u.Email = &e
	}
	u.UpdatedAt = now
	return nil
}

func (r *fakeUserRepo) ReleaseUnverifiedEmail(_ context.Context, email string, except uuid.UUID) error {
	if email == "" {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if u.ID != except && u.PhoneVerifiedAt == nil && u.Email != nil && *u.Email == email {
			u.Email = nil
		}
	}
	return nil
}

// ── فیک OTP ─────────────────────────────────────────────────────────

type fakeOTPStore struct {
	mu       sync.Mutex
	codes    map[string]string
	attempts map[string]int
	cooldown map[string]time.Duration
}

func newFakeOTPStore() *fakeOTPStore {
	return &fakeOTPStore{
		codes: map[string]string{}, attempts: map[string]int{},
		cooldown: map[string]time.Duration{},
	}
}

func otpKey(ns domain.OTPNamespace, phone string) string { return string(ns) + ":" + phone }

func (s *fakeOTPStore) SaveOTP(_ context.Context, ns domain.OTPNamespace, phone, code string, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes[otpKey(ns, phone)] = code
	s.attempts[otpKey(ns, phone)] = 0
	return nil
}

func (s *fakeOTPStore) GetOTP(_ context.Context, ns domain.OTPNamespace, phone string) (*domain.OTPRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	code, ok := s.codes[otpKey(ns, phone)]
	if !ok {
		return nil, nil
	}
	return &domain.OTPRecord{Code: code, Attempts: s.attempts[otpKey(ns, phone)]}, nil
}

func (s *fakeOTPStore) IncrementAttempts(_ context.Context, ns domain.OTPNamespace, phone string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempts[otpKey(ns, phone)]++
	return s.attempts[otpKey(ns, phone)], nil
}

func (s *fakeOTPStore) DeleteOTP(_ context.Context, ns domain.OTPNamespace, phone string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.codes, otpKey(ns, phone))
	return nil
}

func (s *fakeOTPStore) CheckResendCooldown(_ context.Context, ns domain.OTPNamespace, phone string) (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cooldown[otpKey(ns, phone)], nil
}

func (s *fakeOTPStore) SetResendCooldown(_ context.Context, ns domain.OTPNamespace, phone string, d time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cooldown[otpKey(ns, phone)] = d
	return nil
}

func (s *fakeOTPStore) CheckHourlyLimit(_ context.Context, _ domain.OTPNamespace, _ string, _ int) error {
	return nil
}

func (s *fakeOTPStore) codeFor(ns domain.OTPNamespace, phone string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.codes[otpKey(ns, phone)]
}

func (s *fakeOTPStore) clearCooldown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cooldown = map[string]time.Duration{}
}

// ── فیک پیامک ───────────────────────────────────────────────────────

type fakeSMS struct {
	mu   sync.Mutex
	sent map[string]string
}

func newFakeSMS() *fakeSMS { return &fakeSMS{sent: map[string]string{}} }

func (s *fakeSMS) SendOTP(_ context.Context, mobile, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent[mobile] = code
	return nil
}

func (s *fakeSMS) SendText(_ context.Context, _, _ string) error { return nil }

// ── فیک مخزن توکن با معنای اتمیک Redis ─────────────────────────────

type fakeTokenStore struct {
	mu          sync.Mutex
	refresh     map[string]uuid.UUID
	blacklisted map[string]bool
	revokedAt   map[uuid.UUID]time.Time
	revokeErr   error
	revokeCalls int
}

func newFakeTokenStore() *fakeTokenStore {
	return &fakeTokenStore{
		refresh: map[string]uuid.UUID{}, blacklisted: map[string]bool{},
		revokedAt: map[uuid.UUID]time.Time{},
	}
}

func (s *fakeTokenStore) SaveRefreshToken(_ context.Context, token string, userID uuid.UUID, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh[token] = userID
	return nil
}

func (s *fakeTokenStore) GetRefreshToken(_ context.Context, token string) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.refresh[token]
	if !ok {
		return uuid.Nil, apperror.ErrInvalidToken
	}
	return id, nil
}

func (s *fakeTokenStore) DeleteRefreshToken(_ context.Context, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.refresh, token)
	return nil
}

func (s *fakeTokenStore) ConsumeRefreshToken(_ context.Context, token string) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.refresh[token]
	if !ok {
		return uuid.Nil, apperror.ErrInvalidToken
	}
	delete(s.refresh, token) // GETDEL
	return id, nil
}

func (s *fakeTokenStore) RevokeAllUserSessions(_ context.Context, userID uuid.UUID, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revokeCalls++
	if s.revokeErr != nil {
		return s.revokeErr
	}
	s.revokedAt[userID] = time.Now()
	for token, id := range s.refresh {
		if id == userID {
			delete(s.refresh, token)
		}
	}
	return nil
}

func (s *fakeTokenStore) SessionsRevokedAt(_ context.Context, userID uuid.UUID) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revokedAt[userID], nil
}

func (s *fakeTokenStore) BlacklistToken(_ context.Context, token string, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blacklisted[token] = true
	return nil
}

func (s *fakeTokenStore) IsBlacklisted(_ context.Context, token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.blacklisted[token]
}

// ── کمکی‌ها ─────────────────────────────────────────────────────────

func testJWT() *jwtpkg.Service {
	return jwtpkg.NewService(config.JWTConfig{
		Secret: "test-secret", AccessExpiry: 15 * time.Minute, RefreshExpiry: 7 * 24 * time.Hour,
	})
}

func hashOf(t interface{ Helper() }, password string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	return string(h)
}

func verifiedUser(phone, password string, t interface{ Helper() }) *domain.User {
	now := time.Now()
	return &domain.User{
		Phone: phone, FullName: "کاربر", IsActive: true, IsVerified: true,
		PhoneVerifiedAt: &now, PasswordHash: hashOf(t, password),
		CreatedAt: now, UpdatedAt: now,
	}
}

func errCode(err error) string {
	var appErr *apperror.AppError
	if err != nil && errorAs(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func errorAs(err error, target **apperror.AppError) bool {
	for err != nil {
		if e, ok := err.(*apperror.AppError); ok {
			*target = e
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// ── فیک توکن بازیابی ────────────────────────────────────────────────

type staticResetStore struct{ userID uuid.UUID }

func (s *staticResetStore) CreateResetToken(_ context.Context, _ uuid.UUID, _ time.Duration) (string, error) {
	return "tok", nil
}

func (s *staticResetStore) ConsumeResetToken(_ context.Context, token string) (uuid.UUID, error) {
	if token != "tok" {
		return uuid.Nil, apperror.New("RESET_TOKEN_EXPIRED", "expired", 400)
	}
	return s.userID, nil
}
