// Package visitorjwt — JWT utilities for visitor portal authentication
//
// تفاوت با pkg/jwt اصلی:
//   - claims شامل tenant_id + agent_id (نه فقط user_id) است
//   - role صریح "visitor" دارد
//   - JTI برای revoke ممکن می‌شود
//   - secret یکسان (همان JWTConfig)
package visitorjwt

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// VisitorClaims — payload JWT برای visitor session
type VisitorClaims struct {
	TenantID     uuid.UUID `json:"tid"`
	AgentID      uuid.UUID `json:"aid"`
	CredentialID uuid.UUID `json:"cid"`
	Role         string    `json:"role"` // همیشه "visitor"
	jwt.RegisteredClaims
}

type Service struct {
	secret []byte
	expiry time.Duration
	issuer string
}

func NewService(secret string, expiry time.Duration) *Service {
	return &Service{
		secret: []byte(secret),
		expiry: expiry,
		issuer: "rekar-visitor",
	}
}

// GenerateJTI — یک ID رندوم برای token (برای revoke)
func GenerateJTI() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Sign — ساخت token جدید
// خروجی: token string، JTI، expiresAt
func (s *Service) Sign(
	tenantID, agentID, credentialID uuid.UUID,
) (token string, jti string, expiresAt time.Time, err error) {
	jti = GenerateJTI()
	now := time.Now()
	expiresAt = now.Add(s.expiry)
	claims := &VisitorClaims{
		TenantID:     tenantID,
		AgentID:      agentID,
		CredentialID: credentialID,
		Role:         "visitor",
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			Issuer:    s.issuer,
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, signErr := t.SignedString(s.secret)
	if signErr != nil {
		return "", "", time.Time{}, fmt.Errorf("sign visitor token: %w", signErr)
	}
	return signed, jti, expiresAt, nil
}

// Parse — اعتبارسنجی token و استخراج claims
func (s *Service) Parse(tokenStr string) (*VisitorClaims, error) {
	parsed, err := jwt.ParseWithClaims(tokenStr, &VisitorClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("invalid visitor token: %w", err)
	}
	claims, ok := parsed.Claims.(*VisitorClaims)
	if !ok || !parsed.Valid {
		return nil, fmt.Errorf("invalid visitor token claims")
	}
	if claims.Role != "visitor" {
		return nil, fmt.Errorf("not a visitor token")
	}
	if claims.Issuer != s.issuer {
		return nil, fmt.Errorf("invalid issuer")
	}
	return claims, nil
}

// TTL
func (s *Service) TTL() time.Duration { return s.expiry }
