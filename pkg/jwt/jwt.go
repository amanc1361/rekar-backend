package jwt

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/pkg/config"
)

type TokenType string

const (
	AccessToken  TokenType = "access"
	RefreshToken TokenType = "refresh"
	CashierToken TokenType = "cashier"
	SupportToken TokenType = "support"
)

type Claims struct {
	SupportSessionID uuid.UUID `json:"sid,omitempty"`
	ActorID          uuid.UUID `json:"actor,omitempty"`
	// SupportMode فقط برای SupportToken: "read_only" (پیش‌فرض، شامل
	// توکن‌های قدیمی بدون این فیلد) یا "write".
	SupportMode string    `json:"smode,omitempty"`
	UserID      uuid.UUID `json:"uid"`
	TokenType   TokenType `json:"type"`
	// IssuedAtMs زمان صدور با دقت میلی‌ثانیه؛ iat استاندارد ثانیه‌ای است و
	// برای مقایسه با epoch ابطال نشست (تغییر رمز) دقت کافی ندارد.
	// توکن‌های قدیمی این فیلد را ندارند و از iat استفاده می‌شود.
	IssuedAtMs int64 `json:"iat_ms,omitempty"`
	// CashierID و TenantID فقط برای CashierToken استفاده می‌شوند
	CashierID *uuid.UUID `json:"cid,omitempty"`
	TenantID  *uuid.UUID `json:"tid,omitempty"`
	jwt.RegisteredClaims
}

// IssuedAtTime زمان صدور توکن؛ برای توکن‌های قدیمی بدون iat_ms از iat.
func (c *Claims) IssuedAtTime() time.Time {
	if c.IssuedAtMs > 0 {
		return time.UnixMilli(c.IssuedAtMs)
	}
	if c.IssuedAt != nil {
		return c.IssuedAt.Time
	}
	return time.Time{}
}

type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    int64
}

type Service struct {
	secret        []byte
	accessExpiry  time.Duration
	refreshExpiry time.Duration
}

func NewService(cfg config.JWTConfig) *Service {
	return &Service{
		secret:        []byte(cfg.Secret),
		accessExpiry:  cfg.AccessExpiry,
		refreshExpiry: cfg.RefreshExpiry,
	}
}

func (s *Service) GeneratePair(userID uuid.UUID) (*TokenPair, error) {
	access, expiresAt, err := s.sign(userID, AccessToken, s.accessExpiry)
	if err != nil {
		return nil, fmt.Errorf("sign access token: %w", err)
	}
	refresh, _, err := s.sign(userID, RefreshToken, s.refreshExpiry)
	if err != nil {
		return nil, fmt.Errorf("sign refresh token: %w", err)
	}
	return &TokenPair{AccessToken: access, RefreshToken: refresh, ExpiresAt: expiresAt}, nil
}

func (s *Service) ValidateAccess(token string) (*Claims, error) {
	return s.parse(token, AccessToken)
}

func (s *Service) ValidateRefresh(token string) (*Claims, error) {
	return s.parse(token, RefreshToken)
}

func (s *Service) RefreshExpiry() time.Duration {
	return s.refreshExpiry
}

func (s *Service) sign(userID uuid.UUID, t TokenType, expiry time.Duration) (string, int64, error) {
	now := time.Now()
	exp := now.Add(expiry)
	claims := &Claims{
		UserID:     userID,
		TokenType:  t,
		IssuedAtMs: now.UnixMilli(),
		RegisteredClaims: jwt.RegisteredClaims{
			// jti یکتا: بدون آن دو توکن هم‌نوعِ صادرشده در یک ثانیه
			// رشتهٔ یکسان می‌شدند و چرخش refresh همان توکن را برمی‌گرداند.
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "saas-accounting",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.secret)
	return signed, exp.Unix(), err
}

func (s *Service) parse(tokenStr string, expected TokenType) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("invalid token: %w", err)
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token claims")
	}
	if claims.TokenType != expected {
		return nil, fmt.Errorf("wrong token type")
	}
	return claims, nil
}

// AccessTTL مدت اعتبار access token
func (s *Service) AccessTTL() time.Duration { return s.accessExpiry }

// RefreshTTL مدت اعتبار refresh token (alias for RefreshExpiry برای هم‌خوانی)
func (s *Service) RefreshTTL() time.Duration { return s.refreshExpiry }

// GenerateAccess فقط access token
func (s *Service) GenerateAccess(userIDStr string) (string, error) {
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return "", err
	}
	tok, _, err := s.sign(userID, AccessToken, s.accessExpiry)
	return tok, err
}

// GenerateRefresh فقط refresh token
func (s *Service) GenerateRefresh(userIDStr string) (string, error) {
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return "", err
	}
	tok, _, err := s.sign(userID, RefreshToken, s.refreshExpiry)
	return tok, err
}

// ─── Cashier Token (Phase A — POS) ─────────────────────────────────

// GenerateCashierToken برای login صندوقدار با PIN.
// در tokenType=cashier، UserID اختیاری است (می‌تواند uuid.Nil باشد).
// CashierID و TenantID پر می‌شوند.
func (s *Service) GenerateCashierToken(
	cashierID, tenantID uuid.UUID, ttl time.Duration,
) (string, error) {
	now := time.Now()
	exp := now.Add(ttl)
	claims := &Claims{
		UserID:    uuid.Nil, // cashier might not have a user
		TokenType: CashierToken,
		CashierID: &cashierID,
		TenantID:  &tenantID,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "saas-accounting",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

// ValidateCashier
func (s *Service) ValidateCashier(token string) (*Claims, error) {
	return s.parse(token, CashierToken)
}

const (
	SupportModeReadOnly = "read_only"
	SupportModeWrite    = "write"
)

func (s *Service) GenerateSupport(userID, actorID, sessionID uuid.UUID, expires time.Time) (string, error) {
	return s.GenerateSupportMode(userID, actorID, sessionID, SupportModeReadOnly, expires)
}

func (s *Service) GenerateSupportMode(userID, actorID, sessionID uuid.UUID, mode string, expires time.Time) (string, error) {
	if mode != SupportModeWrite {
		mode = SupportModeReadOnly
	}
	claims := &Claims{UserID: userID, ActorID: actorID, SupportSessionID: sessionID, SupportMode: mode, TokenType: SupportToken,
		RegisteredClaims: jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(expires), ID: sessionID.String(), Issuer: "saas-accounting"}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}
func (s *Service) ValidateSupport(token string) (*Claims, error) { return s.parse(token, SupportToken) }
