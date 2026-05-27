package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/backup/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ScheduleRepo struct{ db *pgxpool.Pool }

func NewScheduleRepo(db *pgxpool.Pool) *ScheduleRepo { return &ScheduleRepo{db: db} }

func (r *ScheduleRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.Schedule, error) {
	s := &domain.Schedule{}
	err := r.db.QueryRow(ctx, `
		SELECT tenant_id, is_active, frequency, format, retention_count,
		       COALESCE(email_to,''), run_hour, last_run_at, next_run_at,
		       created_at, updated_at
		FROM tenant_backup_schedules WHERE tenant_id=$1`, tenantID).Scan(
		&s.TenantID, &s.IsActive, &s.Frequency, &s.Format, &s.RetentionCount,
		&s.EmailTo, &s.RunHour, &s.LastRunAt, &s.NextRunAt,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.Schedule{
				TenantID:       tenantID,
				IsActive:       false,
				Frequency:      domain.FreqWeekly,
				Format:         domain.FormatJSON,
				RetentionCount: 5,
				RunHour:        3,
			}, nil
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن schedule")
	}
	return s, nil
}

func (r *ScheduleRepo) Save(ctx context.Context, s *domain.Schedule) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO tenant_backup_schedules
		  (tenant_id,is_active,frequency,format,retention_count,email_to,run_hour,next_run_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),$7,$8,NOW())
		ON CONFLICT (tenant_id) DO UPDATE SET
		  is_active       = EXCLUDED.is_active,
		  frequency       = EXCLUDED.frequency,
		  format          = EXCLUDED.format,
		  retention_count = EXCLUDED.retention_count,
		  email_to        = EXCLUDED.email_to,
		  run_hour        = EXCLUDED.run_hour,
		  next_run_at     = EXCLUDED.next_run_at,
		  updated_at      = NOW()`,
		s.TenantID, s.IsActive, s.Frequency, s.Format,
		s.RetentionCount, s.EmailTo, s.RunHour, s.NextRunAt,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ذخیره schedule")
	}
	return nil
}

func (r *ScheduleRepo) DueSchedules(ctx context.Context) ([]*domain.Schedule, error) {
	rows, err := r.db.Query(ctx, `
		SELECT tenant_id, is_active, frequency, format, retention_count,
		       COALESCE(email_to,''), run_hour, last_run_at, next_run_at,
		       created_at, updated_at
		FROM tenant_backup_schedules
		WHERE is_active=TRUE AND next_run_at <= $1`, time.Now())
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در DueSchedules")
	}
	defer rows.Close()
	var out []*domain.Schedule
	for rows.Next() {
		s := &domain.Schedule{}
		if err := rows.Scan(
			&s.TenantID, &s.IsActive, &s.Frequency, &s.Format, &s.RetentionCount,
			&s.EmailTo, &s.RunHour, &s.LastRunAt, &s.NextRunAt,
			&s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, apperror.Wrap(err, "DB_ERROR", "scan schedule")
		}
		out = append(out, s)
	}
	return out, nil
}
