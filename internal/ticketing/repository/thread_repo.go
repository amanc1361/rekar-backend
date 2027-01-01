package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
)

// ── پیام‌ها ──────────────────────────────────────────────────────

type MessageRepo struct{ db *pgxpool.Pool }

func NewMessageRepo(db *pgxpool.Pool) *MessageRepo { return &MessageRepo{db: db} }

// Add پیام را ثبت و last_activity_at تیکت را به‌روز می‌کند تا فهرست
// «آخرین فعالیت» بدون join درست بماند.
func (r *MessageRepo) Add(ctx context.Context, m *domain.Message) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err = tx.QueryRow(ctx, `
		INSERT INTO ticket_messages (id, tenant_id, ticket_id, author_id, author_admin_id, author_kind, body, visibility)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING created_at`,
		m.ID, m.TenantID, m.TicketID, m.AuthorID, m.AuthorAdminID, m.AuthorKind, m.Body, m.Visibility,
	).Scan(&m.CreatedAt); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if _, err = tx.Exec(ctx,
		`UPDATE tickets SET last_activity_at = NOW(), updated_at = NOW() WHERE id = $1`, m.TicketID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if err = tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ListByTicket پیام‌ها را برمی‌گرداند. includeInternal=false یادداشت‌های
// داخلی کارشناسان را حذف می‌کند (درخواست‌دهنده نباید ببیند).
func (r *MessageRepo) ListByTicket(ctx context.Context, tenantID, ticketID uuid.UUID, includeInternal bool) ([]domain.Message, error) {
	q := `
		SELECT m.id, m.tenant_id, m.ticket_id, m.author_id, m.author_admin_id, m.author_kind,
		       m.body, m.visibility, m.created_at, m.edited_at,
		       COALESCE(u.full_name, pa.full_name, '')
		FROM ticket_messages m
		LEFT JOIN users u ON u.id = m.author_id
		LEFT JOIN platform_admins pa ON pa.id = m.author_admin_id
		WHERE m.tenant_id = $1 AND m.ticket_id = $2`
	if !includeInternal {
		q += ` AND m.visibility = 'public'`
	}
	q += ` ORDER BY m.created_at ASC`

	rows, err := r.db.Query(ctx, q, tenantID, ticketID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.Message{}
	for rows.Next() {
		var m domain.Message
		if err := rows.Scan(&m.ID, &m.TenantID, &m.TicketID, &m.AuthorID, &m.AuthorAdminID,
			&m.AuthorKind, &m.Body, &m.Visibility, &m.CreatedAt, &m.EditedAt, &m.AuthorName); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *MessageRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `DELETE FROM ticket_messages WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("MESSAGE_NOT_FOUND", "پیام یافت نشد", 404)
	}
	return nil
}

// ── پیوست‌ها ─────────────────────────────────────────────────────

type AttachmentRepo struct{ db *pgxpool.Pool }

func NewAttachmentRepo(db *pgxpool.Pool) *AttachmentRepo { return &AttachmentRepo{db: db} }

func (r *AttachmentRepo) Add(ctx context.Context, a *domain.Attachment) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	err := r.db.QueryRow(ctx, `
		INSERT INTO ticket_attachments (id, tenant_id, ticket_id, message_id, file_url, storage_key, file_name, content_type, size_bytes, uploaded_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING created_at`,
		a.ID, a.TenantID, a.TicketID, a.MessageID, a.FileURL, a.StorageKey, a.FileName, a.ContentType, a.SizeBytes, a.UploadedBy,
	).Scan(&a.CreatedAt)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *AttachmentRepo) ListByTicket(ctx context.Context, tenantID, ticketID uuid.UUID) ([]domain.Attachment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, ticket_id, message_id, file_url, storage_key, file_name, content_type, size_bytes, uploaded_by, created_at
		FROM ticket_attachments WHERE tenant_id=$1 AND ticket_id=$2 ORDER BY created_at`, tenantID, ticketID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.Attachment{}
	for rows.Next() {
		var a domain.Attachment
		if err := rows.Scan(&a.ID, &a.TenantID, &a.TicketID, &a.MessageID, &a.FileURL, &a.StorageKey,
			&a.FileName, &a.ContentType, &a.SizeBytes, &a.UploadedBy, &a.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *AttachmentRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Attachment, error) {
	var a domain.Attachment
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, ticket_id, message_id, file_url, storage_key, file_name, content_type, size_bytes, uploaded_by, created_at
		FROM ticket_attachments WHERE tenant_id=$1 AND id=$2`, tenantID, id).
		Scan(&a.ID, &a.TenantID, &a.TicketID, &a.MessageID, &a.FileURL, &a.StorageKey,
			&a.FileName, &a.ContentType, &a.SizeBytes, &a.UploadedBy, &a.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("ATTACHMENT_NOT_FOUND", "پیوست یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return &a, nil
}

func (r *AttachmentRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `DELETE FROM ticket_attachments WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ATTACHMENT_NOT_FOUND", "پیوست یافت نشد", 404)
	}
	return nil
}

// ── شرکت‌کنندگان ─────────────────────────────────────────────────

type ParticipantRepo struct{ db *pgxpool.Pool }

func NewParticipantRepo(db *pgxpool.Pool) *ParticipantRepo { return &ParticipantRepo{db: db} }

func (r *ParticipantRepo) Add(ctx context.Context, p *domain.Participant) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO ticket_participants (id, tenant_id, ticket_id, user_id, role)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (ticket_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		p.ID, p.TenantID, p.TicketID, p.UserID, p.Role)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *ParticipantRepo) ListByTicket(ctx context.Context, tenantID, ticketID uuid.UUID) ([]domain.Participant, error) {
	rows, err := r.db.Query(ctx, `
		SELECT p.id, p.tenant_id, p.ticket_id, p.user_id, p.role, p.created_at, COALESCE(u.full_name,'')
		FROM ticket_participants p
		LEFT JOIN users u ON u.id = p.user_id
		WHERE p.tenant_id=$1 AND p.ticket_id=$2 ORDER BY p.created_at`, tenantID, ticketID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.Participant{}
	for rows.Next() {
		var p domain.Participant
		if err := rows.Scan(&p.ID, &p.TenantID, &p.TicketID, &p.UserID, &p.Role, &p.CreatedAt, &p.UserName); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *ParticipantRepo) Remove(ctx context.Context, tenantID, ticketID, userID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM ticket_participants WHERE tenant_id=$1 AND ticket_id=$2 AND user_id=$3`,
		tenantID, ticketID, userID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *ParticipantRepo) UserIDs(ctx context.Context, tenantID, ticketID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx,
		`SELECT user_id FROM ticket_participants WHERE tenant_id=$1 AND ticket_id=$2`, tenantID, ticketID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ── تاریخچه‌ی رویدادها ───────────────────────────────────────────

type EventRepo struct{ db *pgxpool.Pool }

func NewEventRepo(db *pgxpool.Pool) *EventRepo { return &EventRepo{db: db} }

func (r *EventRepo) Add(ctx context.Context, e *domain.Event) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	metadata := e.Metadata
	if len(metadata) == 0 {
		metadata = []byte(`{}`)
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO ticket_events (id, tenant_id, ticket_id, actor_id, actor_admin_id, actor_kind, event_type, from_value, to_value, note, metadata)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		e.ID, e.TenantID, e.TicketID, e.ActorID, e.ActorAdminID, e.ActorKind,
		e.EventType, e.FromValue, e.ToValue, e.Note, metadata)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *EventRepo) ListByTicket(ctx context.Context, tenantID, ticketID uuid.UUID) ([]domain.Event, error) {
	rows, err := r.db.Query(ctx, `
		SELECT e.id, e.tenant_id, e.ticket_id, e.actor_id, e.actor_admin_id, e.actor_kind,
		       e.event_type, e.from_value, e.to_value, e.note, e.metadata, e.created_at,
		       COALESCE(u.full_name, pa.full_name, '')
		FROM ticket_events e
		LEFT JOIN users u ON u.id = e.actor_id
		LEFT JOIN platform_admins pa ON pa.id = e.actor_admin_id
		WHERE e.tenant_id=$1 AND e.ticket_id=$2
		ORDER BY e.created_at ASC`, tenantID, ticketID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.Event{}
	for rows.Next() {
		var e domain.Event
		if err := rows.Scan(&e.ID, &e.TenantID, &e.TicketID, &e.ActorID, &e.ActorAdminID, &e.ActorKind,
			&e.EventType, &e.FromValue, &e.ToValue, &e.Note, &e.Metadata, &e.CreatedAt, &e.ActorName); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
