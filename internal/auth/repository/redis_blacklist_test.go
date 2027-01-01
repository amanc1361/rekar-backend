package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/saas-accounting/backend/pkg/config"
	jwtpkg "github.com/saas-accounting/backend/pkg/jwt"
)

// مخزن با Redis دسترس‌ناپذیر: خطای اتصال سریع برمی‌گردد.
func unreachableStore() *redisTokenStore {
	client := redis.NewClient(&redis.Options{
		Addr: "127.0.0.1:1", DialTimeout: 100 * time.Millisecond,
		ReadTimeout: 100 * time.Millisecond, WriteTimeout: 100 * time.Millisecond,
		MaxRetries: -1,
	})
	return &redisTokenStore{
		client: client, now: time.Now,
		blacklisted: map[string]time.Time{}, revokedEpoch: map[uuid.UUID]int64{},
	}
}

func accessToken(t *testing.T, userID uuid.UUID) string {
	t.Helper()
	svc := jwtpkg.NewService(config.JWTConfig{
		Secret: "test-secret", AccessExpiry: 15 * time.Minute, RefreshExpiry: time.Hour,
	})
	token, err := svc.GenerateAccess(userID.String())
	if err != nil {
		t.Fatalf("generate access: %v", err)
	}
	return token
}

// قطعی Redis از ابتدا (هیچ تماس موفقی نبوده): fail-closed.
func TestBlacklistRedisDownFromStartFailsClosed(t *testing.T) {
	store := unreachableStore()
	token := accessToken(t, uuid.New())
	if !store.IsBlacklisted(context.Background(), token) {
		t.Fatal("unknown token must be rejected when Redis was never reachable")
	}
}

// قطعی گذرا پس از تماس موفق: نشست موجود زنده می‌ماند؛ قطعی طولانی:
// fail-closed تا ابطال دور زده نشود.
func TestBlacklistRedisOutageGraceThenFailClosed(t *testing.T) {
	store := unreachableStore()
	now := time.Now()
	store.now = func() time.Time { return now }
	store.lastRedisOK = now
	token := accessToken(t, uuid.New())

	if store.IsBlacklisted(context.Background(), token) {
		t.Fatal("transient outage within grace must not kick existing sessions")
	}
	now = now.Add(blacklistGrace + time.Second)
	if !store.IsBlacklisted(context.Background(), token) {
		t.Fatal("long outage must fail closed")
	}
}

// ابطال دیده‌شده در کش حافظه در تمام قطعی اعمال می‌شود، حتی در grace.
func TestBlacklistCachedRevocationEnforcedDuringOutage(t *testing.T) {
	ctx := context.Background()
	store := unreachableStore()
	now := time.Now()
	store.now = func() time.Time { return now }
	store.lastRedisOK = now

	userID := uuid.New()
	token := accessToken(t, userID)
	// خروج کاربر هنگام قطعی: نوشتن Redis شکست می‌خورد ولی کش محلی دارد
	_ = store.BlacklistToken(ctx, token, 15*time.Minute)
	if !store.IsBlacklisted(ctx, token) {
		t.Fatal("locally blacklisted token must stay blocked during outage")
	}

	// ابطال کلی نشست‌ها (تغییر رمز) هم در کش محلی می‌نشیند
	other := accessToken(t, userID)
	_ = store.RevokeAllUserSessions(ctx, userID, time.Hour)
	if !store.IsBlacklisted(ctx, other) {
		t.Fatal("token issued before revocation epoch must be blocked during outage")
	}
}

// epoch ابطال فقط access token کاربر عادی را می‌بندد؛ توکن پشتیبانی
// چرخهٔ ابطال خودش را دارد.
func TestRevocationEpochDoesNotBlockSupportToken(t *testing.T) {
	store := unreachableStore()
	now := time.Now()
	store.now = func() time.Time { return now }
	store.lastRedisOK = now

	userID := uuid.New()
	svc := jwtpkg.NewService(config.JWTConfig{
		Secret: "test-secret", AccessExpiry: 15 * time.Minute, RefreshExpiry: time.Hour,
	})
	support, err := svc.GenerateSupport(userID, uuid.New(), uuid.New(), now.Add(30*time.Minute))
	if err != nil {
		t.Fatalf("generate support: %v", err)
	}
	_ = store.RevokeAllUserSessions(context.Background(), userID, time.Hour)
	if store.IsBlacklisted(context.Background(), support) {
		t.Fatal("support token must not be blocked by user session revocation epoch")
	}
}
