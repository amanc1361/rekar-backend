package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type attachmentRepo struct{ db *pgxpool.Pool }

func NewAttachmentRepo(db *pgxpool.Pool) domain.SalesLineAttachmentRepository {
	return &attachmentRepo{db: db}
}

const attCols = `a.id, a.tenant_id, a.line_id, a.file_name, a.file_url, a.storage_key, a.content_type, a.size_bytes, a.note, a.created_at`

func (r *attachmentRepo) ListByDocument(ctx context.Context, tenantID, documentID uuid.UUID) ([]*domain.SalesLineAttachment, error) {
	rows, err := r.db.Query(ctx, `SELECT `+attCols+` FROM sales_line_attachments a
		JOIN sales_document_lines l ON l.id = a.line_id
		WHERE a.tenant_id = $1 AND l.document_id = $2 ORDER BY a.created_at`, tenantID, documentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.SalesLineAttachment{}
	for rows.Next() {
		a := &domain.SalesLineAttachment{}
		if err := rows.Scan(&a.ID, &a.TenantID, &a.LineID, &a.FileName, &a.FileURL, &a.StorageKey, &a.ContentType, &a.SizeBytes, &a.Note, &a.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *attachmentRepo) Create(ctx context.Context, a *domain.SalesLineAttachment) (*domain.SalesLineAttachment, error) {
	row := r.db.QueryRow(ctx, `INSERT INTO sales_line_attachments (tenant_id, line_id, file_name, file_url, storage_key, content_type, size_bytes, note)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id, created_at`, a.TenantID, a.LineID, a.FileName, a.FileURL, a.StorageKey, a.ContentType, a.SizeBytes, a.Note)
	if err := row.Scan(&a.ID, &a.CreatedAt); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *attachmentRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesLineAttachment, error) {
	a := &domain.SalesLineAttachment{}
	row := r.db.QueryRow(ctx, `DELETE FROM sales_line_attachments a WHERE tenant_id=$1 AND id=$2 RETURNING `+attCols, tenantID, id)
	if err := row.Scan(&a.ID, &a.TenantID, &a.LineID, &a.FileName, &a.FileURL, &a.StorageKey, &a.ContentType, &a.SizeBytes, &a.Note, &a.CreatedAt); err != nil {
		return nil, apperror.ErrNotFound
	}
	return a, nil
}

func (r *attachmentRepo) GetByDocument(ctx context.Context, tenantID, documentID, id uuid.UUID) (*domain.SalesLineAttachment, error) {
	a := &domain.SalesLineAttachment{}
	row := r.db.QueryRow(ctx, `SELECT `+attCols+` FROM sales_line_attachments a
		JOIN sales_document_lines l ON l.id = a.line_id
		WHERE a.tenant_id = $1 AND l.document_id = $2 AND a.id = $3`, tenantID, documentID, id)
	if err := row.Scan(&a.ID, &a.TenantID, &a.LineID, &a.FileName, &a.FileURL, &a.StorageKey, &a.ContentType, &a.SizeBytes, &a.Note, &a.CreatedAt); err != nil {
		return nil, apperror.ErrNotFound
	}
	return a, nil
}

func (r *attachmentRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesLineAttachment, error) {
	a := &domain.SalesLineAttachment{}
	row := r.db.QueryRow(ctx, `SELECT `+attCols+` FROM sales_line_attachments a
		WHERE a.tenant_id = $1 AND a.id = $2`, tenantID, id)
	if err := row.Scan(&a.ID, &a.TenantID, &a.LineID, &a.FileName, &a.FileURL, &a.StorageKey, &a.ContentType, &a.SizeBytes, &a.Note, &a.CreatedAt); err != nil {
		return nil, apperror.ErrNotFound
	}
	return a, nil
}
