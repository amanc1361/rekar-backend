package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type recurringRepo struct{ db *pgxpool.Pool }

func NewRecurringRepo(db *pgxpool.Pool) domain.RecurringRepository {
	return &recurringRepo{db: db}
}

const recurringSelectCols = `id, tenant_id, template_id, name, frequency,
	day_of_month, day_of_week, start_date, end_date, last_run_date, next_run_date,
	is_active, variable_values, created_at, created_by`

func scanRecurring(row pgx.Row) (*domain.RecurringEntry, error) {
	r := &domain.RecurringEntry{}
	var varsJSON []byte
	err := row.Scan(
		&r.ID, &r.TenantID, &r.TemplateID, &r.Name, &r.Frequency,
		&r.DayOfMonth, &r.DayOfWeek, &r.StartDate, &r.EndDate,
		&r.LastRunDate, &r.NextRunDate,
		&r.IsActive, &varsJSON, &r.CreatedAt, &r.CreatedBy,
	)
	if err != nil {
		return nil, err
	}
	r.VariableValues = map[string]string{}
	_ = json.Unmarshal(varsJSON, &r.VariableValues)
	return r, nil
}

func (r *recurringRepo) Create(ctx context.Context, in *domain.CreateRecurringInput, by uuid.UUID) (*domain.RecurringEntry, error) {
	varsJSON, _ := json.Marshal(in.VariableValues)
	// تنظیم next_run_date اولیه
	nextRun := in.StartDate

	row := r.db.QueryRow(ctx, `
		INSERT INTO recurring_entries (
			tenant_id, template_id, name, frequency,
			day_of_month, day_of_week, start_date, end_date,
			next_run_date, variable_values, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING `+recurringSelectCols,
		in.TenantID, in.TemplateID, in.Name, in.Frequency,
		in.DayOfMonth, in.DayOfWeek, in.StartDate, in.EndDate,
		nextRun, varsJSON, by)
	rec, err := scanRecurring(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create recurring: %w", err))
	}
	return rec, nil
}

func (r *recurringRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.RecurringEntry, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+recurringSelectCols+` FROM recurring_entries WHERE id=$1 AND tenant_id=$2`,
		id, tenantID)
	rec, err := scanRecurring(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("RECURRING_NOT_FOUND", "recurring entry not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return rec, nil
}

func (r *recurringRepo) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*domain.RecurringEntry, error) {
	q := `SELECT ` + recurringSelectCols + ` FROM recurring_entries WHERE tenant_id=$1`
	if activeOnly {
		q += ` AND is_active = true`
	}
	q += ` ORDER BY name`

	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	results := []*domain.RecurringEntry{}
	for rows.Next() {
		rec, err := scanRecurring(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, rec)
	}
	return results, nil
}

func (r *recurringRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.CreateRecurringInput) (*domain.RecurringEntry, error) {
	varsJSON, _ := json.Marshal(in.VariableValues)
	_, err := r.db.Exec(ctx, `
		UPDATE recurring_entries SET
			name=$1, frequency=$2, day_of_month=$3, day_of_week=$4,
			start_date=$5, end_date=$6, variable_values=$7
		WHERE id=$8 AND tenant_id=$9`,
		in.Name, in.Frequency, in.DayOfMonth, in.DayOfWeek,
		in.StartDate, in.EndDate, varsJSON, id, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetByID(ctx, tenantID, id)
}

func (r *recurringRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx, `DELETE FROM recurring_entries WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("RECURRING_NOT_FOUND", "recurring entry not found", 404)
	}
	return nil
}

func (r *recurringRepo) UpdateRunStatus(ctx context.Context, tenantID, id uuid.UUID, lastRun, nextRun *time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE recurring_entries SET last_run_date=$1, next_run_date=$2
		WHERE id=$3 AND tenant_id=$4`,
		lastRun, nextRun, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *recurringRepo) GetDueRecurrings(ctx context.Context, tenantID uuid.UUID, asOf time.Time) ([]*domain.RecurringEntry, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+recurringSelectCols+` FROM recurring_entries
		 WHERE tenant_id=$1 AND is_active=true AND next_run_date IS NOT NULL AND next_run_date <= $2
		 ORDER BY next_run_date`,
		tenantID, asOf)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	results := []*domain.RecurringEntry{}
	for rows.Next() {
		rec, err := scanRecurring(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, rec)
	}
	return results, nil
}
