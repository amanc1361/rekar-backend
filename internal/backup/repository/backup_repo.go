package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/backup/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type BackupRepo struct{ db *pgxpool.Pool }

func NewBackupRepo(db *pgxpool.Pool) *BackupRepo { return &BackupRepo{db: db} }

const backupCols = `id, tenant_id, format, status,
	COALESCE(file_path,''), COALESCE(file_size_bytes,0), COALESCE(sha256,''),
	is_scheduled, COALESCE(table_counts,'{}'::jsonb),
	COALESCE(error_message,''), COALESCE(email_sent_to,''), email_sent_at,
	created_by, started_at, completed_at, expires_at, created_at`

func scanBackup(row pgx.Row) (*domain.Backup, error) {
	b := &domain.Backup{}
	err := row.Scan(
		&b.ID, &b.TenantID, &b.Format, &b.Status,
		&b.FilePath, &b.FileSizeBytes, &b.SHA256,
		&b.IsScheduled, &b.TableCounts,
		&b.ErrorMessage, &b.EmailSentTo, &b.EmailSentAt,
		&b.CreatedBy, &b.StartedAt, &b.CompletedAt, &b.ExpiresAt, &b.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrNotFound
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن backup")
	}
	return b, nil
}

func (r *BackupRepo) Create(ctx context.Context, b *domain.Backup) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO tenant_backups (id,tenant_id,format,status,is_scheduled,created_by,expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		b.ID, b.TenantID, b.Format, b.Status, b.IsScheduled, b.CreatedBy, b.ExpiresAt,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ایجاد backup")
	}
	return nil
}

func (r *BackupRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.Backup, error) {
	return scanBackup(r.db.QueryRow(ctx,
		`SELECT `+backupCols+` FROM tenant_backups WHERE id=$1 AND tenant_id=$2`, id, tenantID))
}

func (r *BackupRepo) UpdateStatus(
	ctx context.Context, id uuid.UUID, status domain.Status, fields map[string]any,
) error {
	parts := []string{"status = $2"}
	args := []any{id, status}
	i := 3
	for k, v := range fields {
		parts = append(parts, fmt.Sprintf("%s = $%d", k, i))
		args = append(args, v)
		i++
	}
	_, err := r.db.Exec(ctx,
		"UPDATE tenant_backups SET "+strings.Join(parts, ", ")+" WHERE id = $1", args...)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در update backup")
	}
	return nil
}

func (r *BackupRepo) List(
	ctx context.Context, tenantID uuid.UUID, page, perPage int,
) ([]*domain.Backup, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	offset := (page - 1) * perPage

	var total int64
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenant_backups WHERE tenant_id=$1`, tenantID).Scan(&total)

	rows, err := r.db.Query(ctx,
		`SELECT `+backupCols+` FROM tenant_backups WHERE tenant_id=$1
		 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, tenantID, perPage, offset)
	if err != nil {
		return nil, 0, apperror.Wrap(err, "DB_ERROR", "خطا در list")
	}
	defer rows.Close()

	var out []*domain.Backup
	for rows.Next() {
		b, err := scanBackup(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, b)
	}
	return out, total, nil
}

func (r *BackupRepo) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM tenant_backups WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در حذف backup")
	}
	return nil
}

func (r *BackupRepo) ListOlderThanKeep(
	ctx context.Context, tenantID uuid.UUID, keep int,
) ([]*domain.Backup, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+backupCols+` FROM tenant_backups
		WHERE tenant_id=$1 AND status='completed'
		ORDER BY created_at DESC
		OFFSET $2`, tenantID, keep)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا")
	}
	defer rows.Close()
	var out []*domain.Backup
	for rows.Next() {
		b, err := scanBackup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}
