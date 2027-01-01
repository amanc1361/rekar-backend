package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/jwt"
)

type fakeSupportStore struct{ saved *SupportSession }

func (f *fakeSupportStore) StartSupport(_ context.Context, s *SupportSession) error {
	f.saved = s
	return nil
}
func (f *fakeSupportStore) EndSupport(context.Context, uuid.UUID, uuid.UUID) error { return nil }

func newSupportUC(store SupportStore) *AdminUseCase {
	uc := &AdminUseCase{jwtSvc: jwt.NewService(config.JWTConfig{
		Secret: "support-test", AccessExpiry: time.Hour, RefreshExpiry: time.Hour})}
	uc.SetSupportStore(store)
	return uc
}

func TestStartSupportDefaultsReadOnly(t *testing.T) {
	store := &fakeSupportStore{}
	uc := newSupportUC(store)
	admin, user := uuid.New(), uuid.New()
	tok, s, err := uc.StartSupport(context.Background(), admin, user, "بررسی تیکت مشتری", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if s.Mode != SupportModeReadOnly || store.saved.Mode != SupportModeReadOnly {
		t.Fatalf("default mode must be read_only, got %q", s.Mode)
	}
	claims, err := uc.jwtSvc.ValidateSupport(tok)
	if err != nil || claims.SupportMode != SupportModeReadOnly {
		t.Fatalf("token mode: %v %+v", err, claims)
	}
	if ttl := time.Until(s.ExpiresAt); ttl > 30*time.Minute || ttl < 29*time.Minute {
		t.Fatalf("read-only ttl ~30m, got %v", ttl)
	}
}

func TestStartSupportWriteNeedsSeparateReason(t *testing.T) {
	store := &fakeSupportStore{}
	uc := newSupportUC(store)
	admin, user := uuid.New(), uuid.New()
	if _, _, err := uc.StartSupport(context.Background(), admin, user, "بررسی تیکت مشتری", "write", ""); err == nil {
		t.Fatal("write mode without write_reason must be rejected")
	}
	if store.saved != nil {
		t.Fatal("rejected write session must not be stored")
	}
	_, s, err := uc.StartSupport(context.Background(), admin, user,
		"بررسی تیکت مشتری", "write", "اصلاح سند اشتباه ثبت‌شده")
	if err != nil {
		t.Fatal(err)
	}
	if s.Mode != SupportModeWrite || s.WriteReason == "" {
		t.Fatalf("write session not recorded: %+v", s)
	}
	if ttl := time.Until(s.ExpiresAt); ttl > 15*time.Minute || ttl < 14*time.Minute {
		t.Fatalf("write ttl ~15m, got %v", ttl)
	}
	if _, _, err := uc.StartSupport(context.Background(), admin, user, "بررسی تیکت مشتری", "bogus", ""); err == nil {
		t.Fatal("unknown mode must be rejected")
	}
}
