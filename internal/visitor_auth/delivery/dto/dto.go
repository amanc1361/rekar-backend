package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/visitor_auth/domain"
)

// ════════════════════════════════════════════════════════════════
// Credential (مدیریت توسط مالک)
// ════════════════════════════════════════════════════════════════

type CredentialResponse struct {
	ID                uuid.UUID  `json:"id"`
	AgentID           uuid.UUID  `json:"agent_id"`
	AgentName         string     `json:"agent_name"`
	AgentCode         string     `json:"agent_code"`
	AgentType         string     `json:"agent_type"`
	Username          string     `json:"username"`
	IsActive          bool       `json:"is_active"`
	IsLocked          bool       `json:"is_locked"`
	LastLoginAt       *time.Time `json:"last_login_at"`
	LastLoginIP       string     `json:"last_login_ip"`
	FailedAttempts    int        `json:"failed_attempts"`
	LockedUntil       *time.Time `json:"locked_until"`
	CreatedAt         time.Time  `json:"created_at"`
	PasswordChangedAt time.Time  `json:"password_changed_at"`
}

func ToCredentialResponse(c *domain.AgentCredential) *CredentialResponse {
	return &CredentialResponse{
		ID:                c.ID,
		AgentID:           c.AgentID,
		AgentName:         c.AgentFullName,
		AgentCode:         c.AgentCode,
		AgentType:         c.AgentType,
		Username:          c.Username,
		IsActive:          c.IsActive,
		IsLocked:          c.IsLocked(),
		LastLoginAt:       c.LastLoginAt,
		LastLoginIP:       c.LastLoginIP,
		FailedAttempts:    c.FailedAttempts,
		LockedUntil:       c.LockedUntil,
		CreatedAt:         c.CreatedAt,
		PasswordChangedAt: c.PasswordChangedAt,
	}
}

type CreateCredentialRequest struct {
	AgentID  uuid.UUID `json:"agent_id"`
	Username string    `json:"username"`
	Password string    `json:"password"`
	IsActive bool      `json:"is_active"`
}

type UpdateCredentialRequest struct {
	Username string `json:"username"`
	Password string `json:"password"` // اگر خالی، رمز تغییر نمی‌کند
	IsActive bool   `json:"is_active"`
}

// ════════════════════════════════════════════════════════════════
// Auth (visitor login/logout)
// ════════════════════════════════════════════════════════════════

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	Agent     AgentInfo `json:"agent"`
}

type AgentInfo struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Code      string    `json:"code"`
	AgentType string    `json:"agent_type"`
	TenantID  uuid.UUID `json:"tenant_id"`
}

// ════════════════════════════════════════════════════════════════
// Sessions
// ════════════════════════════════════════════════════════════════

type SessionResponse struct {
	ID            uuid.UUID  `json:"id"`
	DeviceInfo    string     `json:"device_info"`
	IPAddress     string     `json:"ip_address"`
	ExpiresAt     time.Time  `json:"expires_at"`
	RevokedAt     *time.Time `json:"revoked_at"`
	RevokedReason string     `json:"revoked_reason"`
	CreatedAt     time.Time  `json:"created_at"`
	LastUsedAt    time.Time  `json:"last_used_at"`
	IsActive      bool       `json:"is_active"`
}

func ToSessionResponse(s *domain.AgentSession) *SessionResponse {
	return &SessionResponse{
		ID:            s.ID,
		DeviceInfo:    s.DeviceInfo,
		IPAddress:     s.IPAddress,
		ExpiresAt:     s.ExpiresAt,
		RevokedAt:     s.RevokedAt,
		RevokedReason: s.RevokedReason,
		CreatedAt:     s.CreatedAt,
		LastUsedAt:    s.LastUsedAt,
		IsActive:      s.IsActive(),
	}
}
