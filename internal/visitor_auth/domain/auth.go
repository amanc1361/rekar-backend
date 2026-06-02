// Package domain — entities and repository interface for visitor authentication
package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ════════════════════════════════════════════════════════════════
// Agent Credential
// ════════════════════════════════════════════════════════════════

type AgentCredential struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	AgentID           uuid.UUID
	Username          string
	PasswordHash      string
	IsActive          bool
	LastLoginAt       *time.Time
	LastLoginIP       string
	FailedAttempts    int
	LockedUntil       *time.Time
	CreatedAt         time.Time
	CreatedBy         *uuid.UUID
	UpdatedAt         time.Time
	PasswordChangedAt time.Time

	// computed (از JOIN با sales_agents)
	AgentFullName string
	AgentCode     string
	AgentType     string
}

// IsLocked — آیا اعتبار به‌خاطر تلاش‌های ناموفق قفل است؟
func (c *AgentCredential) IsLocked() bool {
	return c.LockedUntil != nil && c.LockedUntil.After(time.Now())
}

type CreateCredentialInput struct {
	TenantID  uuid.UUID
	AgentID   uuid.UUID
	Username  string
	Password  string // plain text — در usecase hash می‌شود
	IsActive  bool
	CreatedBy uuid.UUID
}

type UpdateCredentialInput struct {
	TenantID uuid.UUID
	AgentID  uuid.UUID
	Username string // اگر تغییر کرده
	Password string // اگر داده شده، rotate می‌شود
	IsActive bool
}

// ════════════════════════════════════════════════════════════════
// Session
// ════════════════════════════════════════════════════════════════

type AgentSession struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	AgentID       uuid.UUID
	CredentialID  uuid.UUID
	TokenJTI      string
	DeviceInfo    string
	IPAddress     string
	ExpiresAt     time.Time
	RevokedAt     *time.Time
	RevokedReason string
	CreatedAt     time.Time
	LastUsedAt    time.Time
}

func (s *AgentSession) IsActive() bool {
	if s.RevokedAt != nil {
		return false
	}
	return s.ExpiresAt.After(time.Now())
}

type CreateSessionInput struct {
	TenantID     uuid.UUID
	AgentID      uuid.UUID
	CredentialID uuid.UUID
	TokenJTI     string
	DeviceInfo   string
	IPAddress    string
	ExpiresAt    time.Time
}

// ════════════════════════════════════════════════════════════════
// Repository
// ════════════════════════════════════════════════════════════════

type Repository interface {
	// Credentials
	CreateCredential(ctx context.Context, in *CreateCredentialInput, passwordHash string) (*AgentCredential, error)
	GetCredentialByAgent(ctx context.Context, tenantID, agentID uuid.UUID) (*AgentCredential, error)
	GetCredentialByUsername(ctx context.Context, username string) (*AgentCredential, error)
	UpdateCredential(ctx context.Context, in *UpdateCredentialInput, passwordHash string) (*AgentCredential, error)
	DeleteCredential(ctx context.Context, tenantID, agentID uuid.UUID) error
	ListCredentials(ctx context.Context, tenantID uuid.UUID) ([]*AgentCredential, error)

	// Failed attempts & lock
	IncrementFailedAttempts(ctx context.Context, id uuid.UUID) (int, error)
	LockCredential(ctx context.Context, id uuid.UUID, until time.Time) error
	ResetFailedAttempts(ctx context.Context, id uuid.UUID, ip string) error // also updates last_login

	// Sessions
	CreateSession(ctx context.Context, in *CreateSessionInput) (*AgentSession, error)
	GetSessionByJTI(ctx context.Context, jti string) (*AgentSession, error)
	TouchSession(ctx context.Context, jti string) error // update last_used_at
	RevokeSession(ctx context.Context, jti string, reason string) error
	RevokeAllByAgent(ctx context.Context, tenantID, agentID uuid.UUID, reason string) error
	ListSessionsByAgent(ctx context.Context, tenantID, agentID uuid.UUID) ([]*AgentSession, error)
}
