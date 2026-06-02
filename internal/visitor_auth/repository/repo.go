package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/visitor_auth/domain"
)

type repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) domain.Repository {
	return &repo{db: db}
}

// ════════════════════════════════════════════════════════════════
// Credentials
// ════════════════════════════════════════════════════════════════

const credCols = `
	c.id, c.tenant_id, c.agent_id, c.username, c.password_hash,
	c.is_active, c.last_login_at, COALESCE(c.last_login_ip, ''),
	c.failed_attempts, c.locked_until,
	c.created_at, c.created_by, c.updated_at, c.password_changed_at,
	COALESCE(sa.full_name, ''), COALESCE(sa.code, ''), COALESCE(sa.agent_type, '')
`

func scanCredential(row pgx.Row) (*domain.AgentCredential, error) {
	c := &domain.AgentCredential{}
	err := row.Scan(
		&c.ID, &c.TenantID, &c.AgentID, &c.Username, &c.PasswordHash,
		&c.IsActive, &c.LastLoginAt, &c.LastLoginIP,
		&c.FailedAttempts, &c.LockedUntil,
		&c.CreatedAt, &c.CreatedBy, &c.UpdatedAt, &c.PasswordChangedAt,
		&c.AgentFullName, &c.AgentCode, &c.AgentType,
	)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (r *repo) CreateCredential(
	ctx context.Context, in *domain.CreateCredentialInput, passwordHash string,
) (*domain.AgentCredential, error) {
	row := r.db.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO agent_credentials
			  (tenant_id, agent_id, username, password_hash, is_active, created_by)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING *
		)
		SELECT `+credCols+`
		FROM ins c
		LEFT JOIN sales_agents sa ON sa.id = c.agent_id`,
		in.TenantID, in.AgentID, strings.ToLower(strings.TrimSpace(in.Username)),
		passwordHash, in.IsActive, in.CreatedBy,
	)
	c, err := scanCredential(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			if strings.Contains(err.Error(), "agent_id") {
				return nil, apperror.New("DUPLICATE_AGENT",
					"این agent قبلاً اعتبار ورود دارد", 409)
			}
			return nil, apperror.New("DUPLICATE_USERNAME",
				"نام کاربری تکراری است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *repo) GetCredentialByAgent(
	ctx context.Context, tenantID, agentID uuid.UUID,
) (*domain.AgentCredential, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+credCols+`
		FROM agent_credentials c
		LEFT JOIN sales_agents sa ON sa.id = c.agent_id
		WHERE c.tenant_id=$1 AND c.agent_id=$2`,
		tenantID, agentID,
	)
	c, err := scanCredential(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

// GetCredentialByUsername — برای login (بدون tenant filter چون username یکتاست در tenant ولی برای login نمی‌دانیم tenant)
// نکته: username یکتا در tenant است؛ پس برای login باید username + tenant subdomain یا username unique جهانی استفاده کنیم.
// در نسخه فعلی: username را global unique می‌گیریم (با prefix شبیه tenant_username).
func (r *repo) GetCredentialByUsername(
	ctx context.Context, username string,
) (*domain.AgentCredential, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+credCols+`
		FROM agent_credentials c
		LEFT JOIN sales_agents sa ON sa.id = c.agent_id
		WHERE c.username=$1 AND c.is_active=TRUE
		LIMIT 1`,
		strings.ToLower(strings.TrimSpace(username)),
	)
	c, err := scanCredential(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("INVALID_CREDENTIALS",
				"نام کاربری یا رمز عبور اشتباه است", 401)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *repo) UpdateCredential(
	ctx context.Context, in *domain.UpdateCredentialInput, passwordHash string,
) (*domain.AgentCredential, error) {
	if passwordHash != "" {
		_, err := r.db.Exec(ctx, `
			UPDATE agent_credentials SET
				username=$1, password_hash=$2, is_active=$3,
				password_changed_at=NOW(), updated_at=NOW(),
				failed_attempts=0, locked_until=NULL
			WHERE tenant_id=$4 AND agent_id=$5`,
			strings.ToLower(strings.TrimSpace(in.Username)),
			passwordHash, in.IsActive,
			in.TenantID, in.AgentID,
		)
		if err != nil {
			if strings.Contains(err.Error(), "duplicate") {
				return nil, apperror.New("DUPLICATE_USERNAME", "نام کاربری تکراری است", 409)
			}
			return nil, apperror.ErrInternal.Wrap(err)
		}
	} else {
		_, err := r.db.Exec(ctx, `
			UPDATE agent_credentials SET
				username=$1, is_active=$2, updated_at=NOW()
			WHERE tenant_id=$3 AND agent_id=$4`,
			strings.ToLower(strings.TrimSpace(in.Username)),
			in.IsActive,
			in.TenantID, in.AgentID,
		)
		if err != nil {
			if strings.Contains(err.Error(), "duplicate") {
				return nil, apperror.New("DUPLICATE_USERNAME", "نام کاربری تکراری است", 409)
			}
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	return r.GetCredentialByAgent(ctx, in.TenantID, in.AgentID)
}

func (r *repo) DeleteCredential(ctx context.Context, tenantID, agentID uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM agent_credentials WHERE tenant_id=$1 AND agent_id=$2`,
		tenantID, agentID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CREDENTIAL_NOT_FOUND", "اعتبار یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListCredentials(
	ctx context.Context, tenantID uuid.UUID,
) ([]*domain.AgentCredential, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+credCols+`
		FROM agent_credentials c
		LEFT JOIN sales_agents sa ON sa.id = c.agent_id
		WHERE c.tenant_id=$1
		ORDER BY c.created_at DESC`,
		tenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.AgentCredential{}
	for rows.Next() {
		c, err := scanCredential(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	return result, nil
}

// ─ Failed attempts & lock ─────────────────────────────────────────

func (r *repo) IncrementFailedAttempts(
	ctx context.Context, id uuid.UUID,
) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		UPDATE agent_credentials
		SET failed_attempts = failed_attempts + 1
		WHERE id=$1
		RETURNING failed_attempts`, id,
	).Scan(&n)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return n, nil
}

func (r *repo) LockCredential(
	ctx context.Context, id uuid.UUID, until time.Time,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE agent_credentials SET locked_until=$1 WHERE id=$2`,
		until, id,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) ResetFailedAttempts(
	ctx context.Context, id uuid.UUID, ip string,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE agent_credentials SET
			failed_attempts=0, locked_until=NULL,
			last_login_at=NOW(), last_login_ip=NULLIF($1,'')
		WHERE id=$2`, ip, id,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// Sessions
// ════════════════════════════════════════════════════════════════

func (r *repo) CreateSession(
	ctx context.Context, in *domain.CreateSessionInput,
) (*domain.AgentSession, error) {
	s := &domain.AgentSession{}
	err := r.db.QueryRow(ctx, `
		INSERT INTO agent_sessions
		  (tenant_id, agent_id, credential_id, token_jti, device_info, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, NULLIF($5,''), NULLIF($6,''), $7)
		RETURNING id, tenant_id, agent_id, credential_id, token_jti,
		          COALESCE(device_info,''), COALESCE(ip_address,''),
		          expires_at, revoked_at, COALESCE(revoked_reason,''),
		          created_at, last_used_at`,
		in.TenantID, in.AgentID, in.CredentialID, in.TokenJTI,
		in.DeviceInfo, in.IPAddress, in.ExpiresAt,
	).Scan(
		&s.ID, &s.TenantID, &s.AgentID, &s.CredentialID, &s.TokenJTI,
		&s.DeviceInfo, &s.IPAddress,
		&s.ExpiresAt, &s.RevokedAt, &s.RevokedReason,
		&s.CreatedAt, &s.LastUsedAt,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *repo) GetSessionByJTI(ctx context.Context, jti string) (*domain.AgentSession, error) {
	s := &domain.AgentSession{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, agent_id, credential_id, token_jti,
		       COALESCE(device_info,''), COALESCE(ip_address,''),
		       expires_at, revoked_at, COALESCE(revoked_reason,''),
		       created_at, last_used_at
		FROM agent_sessions WHERE token_jti=$1`, jti,
	).Scan(
		&s.ID, &s.TenantID, &s.AgentID, &s.CredentialID, &s.TokenJTI,
		&s.DeviceInfo, &s.IPAddress,
		&s.ExpiresAt, &s.RevokedAt, &s.RevokedReason,
		&s.CreatedAt, &s.LastUsedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("SESSION_NOT_FOUND", "جلسه یافت نشد", 401)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *repo) TouchSession(ctx context.Context, jti string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE agent_sessions SET last_used_at=NOW() WHERE token_jti=$1`, jti,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) RevokeSession(ctx context.Context, jti string, reason string) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE agent_sessions SET revoked_at=NOW(), revoked_reason=NULLIF($1,'')
		WHERE token_jti=$2 AND revoked_at IS NULL`,
		reason, jti,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("SESSION_NOT_FOUND", "جلسه فعال یافت نشد", 404)
	}
	return nil
}

func (r *repo) RevokeAllByAgent(
	ctx context.Context, tenantID, agentID uuid.UUID, reason string,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE agent_sessions SET revoked_at=NOW(), revoked_reason=NULLIF($1,'')
		WHERE tenant_id=$2 AND agent_id=$3 AND revoked_at IS NULL`,
		reason, tenantID, agentID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) ListSessionsByAgent(
	ctx context.Context, tenantID, agentID uuid.UUID,
) ([]*domain.AgentSession, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, agent_id, credential_id, token_jti,
		       COALESCE(device_info,''), COALESCE(ip_address,''),
		       expires_at, revoked_at, COALESCE(revoked_reason,''),
		       created_at, last_used_at
		FROM agent_sessions
		WHERE tenant_id=$1 AND agent_id=$2
		ORDER BY last_used_at DESC LIMIT 50`,
		tenantID, agentID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.AgentSession{}
	for rows.Next() {
		s := &domain.AgentSession{}
		err := rows.Scan(
			&s.ID, &s.TenantID, &s.AgentID, &s.CredentialID, &s.TokenJTI,
			&s.DeviceInfo, &s.IPAddress,
			&s.ExpiresAt, &s.RevokedAt, &s.RevokedReason,
			&s.CreatedAt, &s.LastUsedAt,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, s)
	}
	return result, nil
}
