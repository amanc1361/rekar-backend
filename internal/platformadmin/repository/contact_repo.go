package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ContactRepo struct{ db *pgxpool.Pool }

func NewContactRepo(db *pgxpool.Pool) *ContactRepo { return &ContactRepo{db: db} }

const contactCols = `id, name, COALESCE(email,''), COALESCE(phone,''), COALESCE(subject,''),
	message, status, COALESCE(admin_note,''), COALESCE(ip_address,''), COALESCE(user_agent,''),
	created_at, updated_at`

func scanContact(row pgx.Row) (*domain.ContactMessage, error) {
	m := &domain.ContactMessage{}
	err := row.Scan(&m.ID, &m.Name, &m.Email, &m.Phone, &m.Subject,
		&m.Message, &m.Status, &m.AdminNote, &m.IPAddress, &m.UserAgent,
		&m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CONTACT_NOT_FOUND", "پیام یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return m, nil
}

func (r *ContactRepo) Create(ctx context.Context, m *domain.ContactMessage) error {
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO contact_messages (id, name, email, phone, subject, message, ip_address, user_agent)
		VALUES ($1,$2,NULLIF($3,''),NULLIF($4,''),NULLIF($5,''),$6,NULLIF($7,''),NULLIF($8,''))`,
		m.ID, m.Name, m.Email, m.Phone, m.Subject, m.Message, m.IPAddress, m.UserAgent)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *ContactRepo) List(ctx context.Context, status string, page, perPage int) ([]*domain.ContactMessage, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	offset := (page - 1) * perPage

	where := "WHERE ($1 = '' OR status = $1::contact_status)"
	var total int64
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM contact_messages `+where, status).Scan(&total)

	rows, err := r.db.Query(ctx, `
		SELECT `+contactCols+` FROM contact_messages `+where+`
		ORDER BY created_at DESC LIMIT $2 OFFSET $3`, status, perPage, offset)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.ContactMessage
	for rows.Next() {
		m, err := scanContact(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, total, nil
}

func (r *ContactRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.ContactMessage, error) {
	return scanContact(r.db.QueryRow(ctx, `SELECT `+contactCols+` FROM contact_messages WHERE id=$1`, id))
}

func (r *ContactRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.ContactStatus, note string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE contact_messages SET status=$2, admin_note=COALESCE(NULLIF($3,''), admin_note), updated_at=NOW()
		WHERE id=$1`, id, status, note)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *ContactRepo) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM contact_messages WHERE id=$1`, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *ContactRepo) CountNew(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM contact_messages WHERE status='new'`).Scan(&n)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return n, nil
}
