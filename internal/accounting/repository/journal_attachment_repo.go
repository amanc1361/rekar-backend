package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type journalAttachmentRepo struct{ db *pgxpool.Pool }

func NewJournalAttachmentRepo(db *pgxpool.Pool) domain.JournalAttachmentRepository {
	return &journalAttachmentRepo{db: db}
}

const journalAttachmentCols = `id, tenant_id, entry_id, file_name, content_type, size_bytes, storage_key, uploaded_by, created_at`

func scanJournalAttachment(row pgx.Row) (*domain.JournalAttachment, error) {
	a := &domain.JournalAttachment{}
	err := row.Scan(&a.ID, &a.TenantID, &a.EntryID, &a.FileName, &a.ContentType, &a.SizeBytes,
		&a.StorageKey, &a.UploadedBy, &a.CreatedAt)
	return a, err
}

func (r *journalAttachmentRepo) Create(ctx context.Context, a *domain.JournalAttachment) (*domain.JournalAttachment, error) {
	out, err := scanJournalAttachment(r.db.QueryRow(ctx, `
		INSERT INTO journal_entry_attachments
			(tenant_id, entry_id, file_name, content_type, size_bytes, storage_key, uploaded_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+journalAttachmentCols,
		a.TenantID, a.EntryID, a.FileName, a.ContentType, a.SizeBytes, a.StorageKey, a.UploadedBy))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return out, nil
}

func (r *journalAttachmentRepo) ListByEntry(ctx context.Context, tenantID, entryID uuid.UUID) ([]*domain.JournalAttachment, error) {
	rows, err := r.db.Query(ctx, `SELECT `+journalAttachmentCols+` FROM journal_entry_attachments
		WHERE tenant_id = $1 AND entry_id = $2 ORDER BY created_at`, tenantID, entryID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.JournalAttachment{}
	for rows.Next() {
		a, err := scanJournalAttachment(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *journalAttachmentRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.JournalAttachment, error) {
	a, err := scanJournalAttachment(r.db.QueryRow(ctx, `SELECT `+journalAttachmentCols+`
		FROM journal_entry_attachments WHERE tenant_id = $1 AND id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *journalAttachmentRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM journal_entry_attachments WHERE tenant_id = $1 AND id = $2`, tenantID, id); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *journalAttachmentRepo) TotalSize(ctx context.Context, tenantID, entryID uuid.UUID) (int, error) {
	var n int
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(SUM(size_bytes), 0) FROM journal_entry_attachments
		WHERE tenant_id = $1 AND entry_id = $2`, tenantID, entryID).Scan(&n); err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return n, nil
}
