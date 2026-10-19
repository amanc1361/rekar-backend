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
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

type postgresInvitationRepo struct {
	db *pgxpool.Pool
}

// NewInvitationRepo
func NewInvitationRepo(db *pgxpool.Pool) domain.InvitationRepository {
	return &postgresInvitationRepo{db: db}
}

const invitationColumns = `
	id, tenant_id, invited_by,
	COALESCE(phone, ''), COALESCE(email, ''), COALESCE(full_name, ''),
	channel, token, expires_at,
	accepted_at, accepted_by_user_id, revoked_at, created_at, role_ids`

func scanInvitation(row pgx.Row) (*domain.TenantInvitation, error) {
	inv := &domain.TenantInvitation{}
	var channel string
	err := row.Scan(
		&inv.ID, &inv.TenantID, &inv.InvitedBy,
		&inv.Phone, &inv.Email, &inv.FullName,
		&channel, &inv.Token, &inv.ExpiresAt,
		&inv.AcceptedAt, &inv.AcceptedByUserID, &inv.RevokedAt, &inv.CreatedAt, &inv.RoleIDs,
	)
	if err != nil {
		return nil, err
	}
	inv.Channel = domain.InvitationChannel(channel)
	return inv, nil
}

func (r *postgresInvitationRepo) Create(
	ctx context.Context, in *domain.CreateInvitationInput,
) (*domain.TenantInvitation, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO tenant_invitations
			(tenant_id, invited_by, phone, email, full_name, channel, token, expires_at, role_ids)
		VALUES
			($1, $2, NULLIF($3,''), NULLIF($4,''), NULLIF($5,''), $6, $7, $8, COALESCE($9::uuid[], '{}'))
		RETURNING `+invitationColumns,
		in.TenantID, in.InvitedBy,
		strings.TrimSpace(in.Phone), strings.TrimSpace(strings.ToLower(in.Email)),
		strings.TrimSpace(in.FullName),
		string(in.Channel), in.Token, in.ExpiresAt, in.RoleIDs,
	)
	inv, err := scanInvitation(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return inv, nil
}

func (r *postgresInvitationRepo) GetByToken(
	ctx context.Context, token string,
) (*domain.TenantInvitation, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+invitationColumns+`
		FROM tenant_invitations
		WHERE token = $1`,
		token,
	)
	inv, err := scanInvitation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("INVITATION_NOT_FOUND",
			"دعوت‌نامه یافت نشد یا منقضی شده است", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return inv, nil
}

func (r *postgresInvitationRepo) GetByID(
	ctx context.Context, id, tenantID uuid.UUID,
) (*domain.TenantInvitation, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+invitationColumns+`
		FROM tenant_invitations
		WHERE id = $1 AND tenant_id = $2`,
		id, tenantID,
	)
	inv, err := scanInvitation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("INVITATION_NOT_FOUND",
			"دعوت‌نامه یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return inv, nil
}

func (r *postgresInvitationRepo) FindActiveByPhone(
	ctx context.Context, tenantID uuid.UUID, phone string,
) (*domain.TenantInvitation, error) {
	if phone == "" {
		return nil, nil
	}
	row := r.db.QueryRow(ctx, `
		SELECT `+invitationColumns+`
		FROM tenant_invitations
		WHERE tenant_id = $1
		  AND phone = $2
		  AND accepted_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > NOW()
		ORDER BY created_at DESC
		LIMIT 1`,
		tenantID, strings.TrimSpace(phone),
	)
	inv, err := scanInvitation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return inv, nil
}

func (r *postgresInvitationRepo) FindActiveByEmail(
	ctx context.Context, tenantID uuid.UUID, email string,
) (*domain.TenantInvitation, error) {
	if email == "" {
		return nil, nil
	}
	row := r.db.QueryRow(ctx, `
		SELECT `+invitationColumns+`
		FROM tenant_invitations
		WHERE tenant_id = $1
		  AND LOWER(email) = LOWER($2)
		  AND accepted_at IS NULL
		  AND revoked_at IS NULL
		  AND expires_at > NOW()
		ORDER BY created_at DESC
		LIMIT 1`,
		tenantID, strings.TrimSpace(email),
	)
	inv, err := scanInvitation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return inv, nil
}

func (r *postgresInvitationRepo) List(
	ctx context.Context, tenantID uuid.UUID, includeAccepted bool,
) ([]*domain.TenantInvitation, error) {
	query := `SELECT ` + invitationColumns + ` FROM tenant_invitations WHERE tenant_id = $1`
	if !includeAccepted {
		query += ` AND accepted_at IS NULL AND revoked_at IS NULL`
	}
	query += ` ORDER BY created_at DESC LIMIT 200`

	rows, err := r.db.Query(ctx, query, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.TenantInvitation
	for rows.Next() {
		inv, err := scanInvitation(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, inv)
	}
	return out, nil
}

func (r *postgresInvitationRepo) MarkAccepted(
	ctx context.Context, id, userID uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE tenant_invitations
		SET accepted_at = NOW(), accepted_by_user_id = $2
		WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL`,
		id, userID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("INVITATION_NOT_VALID",
			"دعوت‌نامه نامعتبر است", 400)
	}
	return nil
}

func (r *postgresInvitationRepo) Revoke(
	ctx context.Context, id, tenantID uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE tenant_invitations
		SET revoked_at = NOW()
		WHERE id = $1 AND tenant_id = $2
		  AND accepted_at IS NULL AND revoked_at IS NULL`,
		id, tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("INVITATION_NOT_FOUND",
			"دعوت‌نامه فعالی یافت نشد", 404)
	}
	return nil
}

func (r *postgresInvitationRepo) Renew(ctx context.Context, id, tenantID uuid.UUID, token string, expiresAt time.Time) (*domain.TenantInvitation, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE tenant_invitations SET token = $3, expires_at = $4
		 WHERE id = $1 AND tenant_id = $2 AND accepted_at IS NULL AND revoked_at IS NULL
		RETURNING `+invitationColumns, id, tenantID, token, expiresAt)
	inv, err := scanInvitation(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("INVITATION_NOT_FOUND", "دعوت‌نامه‌ی قابل ارسال دوباره یافت نشد (پذیرفته یا لغو شده است)", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return inv, nil
}
