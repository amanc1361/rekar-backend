package jwt

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/pkg/config"
)

// دو refresh token صادرشده در یک ثانیه نباید رشتهٔ یکسان شوند،
// وگرنه چرخش همان توکن مصرف‌شده را برمی‌گرداند.
func TestRefreshTokensAreUniqueWithinSameSecond(t *testing.T) {
	svc := NewService(config.JWTConfig{
		Secret: "test-secret", AccessExpiry: 15 * time.Minute, RefreshExpiry: 7 * 24 * time.Hour,
	})
	userID := uuid.New()
	a, err := svc.GenerateRefresh(userID.String())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	b, err := svc.GenerateRefresh(userID.String())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if a == b {
		t.Fatal("refresh tokens issued in the same second must differ")
	}
	claims, err := svc.ValidateRefresh(b)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if claims.IssuedAtMs == 0 || claims.ID == "" {
		t.Fatal("token must carry iat_ms and jti")
	}
	if claims.IssuedAtTime().IsZero() {
		t.Fatal("IssuedAtTime must be set")
	}
}
