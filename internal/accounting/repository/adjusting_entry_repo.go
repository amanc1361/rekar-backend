package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type adjustingEntryRepo struct{ db *pgxpool.Pool }

func NewAdjustingEntryRepo(db *pgxpool.Pool) domain.AdjustingEntryRepository {
	return &adjustingEntryRepo{db: db}
}

const adjCols = `
	id, tenant_id, fiscal_year_id, adjustment_type, title, COALESCE(description,''),
	total_amount, debit_account_id, credit_account_id,
	adjustment_date, reverse_date, status,
	adjustment_entry_id, reversal_entry_id,
	is_recurring, auto_reverse, COALESCE(notes,''),
	created_at, created_by, updated_at
`

func scanAdjustingEntry(row pgx.Row) (*domain.AdjustingEntry, error) {
	a := &domain.AdjustingEntry{}
	var adjType, status string
	err := row.Scan(
		&a.ID, &a.TenantID, &a.FiscalYearID, &adjType, &a.Title, &a.Description,
		&a.TotalAmount, &a.DebitAccountID, &a.CreditAccountID,
		&a.AdjustmentDate, &a.ReverseDate, &status,
		&a.AdjustmentEntryID, &a.ReversalEntryID,
		&a.IsRecurring, &a.AutoReverse, &a.Notes,
		&a.CreatedAt, &a.CreatedBy, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	a.AdjustmentType = domain.AdjustmentType(adjType)
	a.Status = domain.AdjustmentStatus(status)
	return a, nil
}

func (r *adjustingEntryRepo) Create(
	ctx context.Context, in *domain.CreateAdjustingEntryInput,
) (*domain.AdjustingEntry, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO adjusting_entries (
			tenant_id, fiscal_year_id, adjustment_type, title, description,
			total_amount, debit_account_id, credit_account_id,
			adjustment_date, reverse_date, is_recurring, auto_reverse, notes, created_by
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		RETURNING `+adjCols,
		in.TenantID, in.FiscalYearID, string(in.AdjustmentType),
		in.Title, in.Description, in.TotalAmount,
		in.DebitAccountID, in.CreditAccountID,
		in.AdjustmentDate, in.ReverseDate,
		in.IsRecurring, in.AutoReverse, in.Notes, in.CreatedBy,
	)
	a, err := scanAdjustingEntry(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create adjusting: %w", err))
	}
	return a, nil
}

func (r *adjustingEntryRepo) GetByID(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.AdjustingEntry, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+adjCols+` FROM adjusting_entries WHERE id=$1 AND tenant_id=$2`,
		id, tenantID)
	a, err := scanAdjustingEntry(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ADJ_NOT_FOUND", "تعدیل یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *adjustingEntryRepo) Update(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateAdjustingEntryInput,
) (*domain.AdjustingEntry, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE adjusting_entries SET
			title=$1, description=$2, total_amount=$3,
			debit_account_id=$4, credit_account_id=$5,
			adjustment_date=$6, reverse_date=$7,
			is_recurring=$8, auto_reverse=$9, notes=$10,
			updated_at=NOW()
		WHERE id=$11 AND tenant_id=$12 AND status='pending'
		RETURNING `+adjCols,
		in.Title, in.Description, in.TotalAmount,
		in.DebitAccountID, in.CreditAccountID,
		in.AdjustmentDate, in.ReverseDate,
		in.IsRecurring, in.AutoReverse, in.Notes,
		id, tenantID,
	)
	a, err := scanAdjustingEntry(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ADJ_NOT_EDITABLE",
				"تعدیل یافت نشد یا قبلاً اجرا شده — فقط تعدیلات pending قابل ویرایش هستند", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *adjustingEntryRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM adjusting_entries WHERE id=$1 AND tenant_id=$2 AND status IN ('pending','cancelled')`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ADJ_NOT_DELETABLE",
			"تعدیل یافت نشد یا قبلاً اجرا شده — فقط تعدیلات pending/cancelled قابل حذف هستند", 409)
	}
	return nil
}

func (r *adjustingEntryRepo) ListByFy(
	ctx context.Context, tenantID, fyID uuid.UUID, status *domain.AdjustmentStatus,
) ([]*domain.AdjustingEntry, error) {
	args := []any{tenantID, fyID}
	where := "tenant_id=$1 AND fiscal_year_id=$2"
	if status != nil {
		where += " AND status=$3"
		args = append(args, string(*status))
	}
	rows, err := r.db.Query(ctx,
		`SELECT `+adjCols+` FROM adjusting_entries WHERE `+where+` ORDER BY adjustment_date, created_at`,
		args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.AdjustingEntry{}
	for rows.Next() {
		a, err := scanAdjustingEntry(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, a)
	}
	return result, nil
}

func (r *adjustingEntryRepo) SetExecuted(
	ctx context.Context, tenantID, id, journalID uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE adjusting_entries
		SET status='executed', adjustment_entry_id=$3, updated_at=NOW()
		WHERE id=$1 AND tenant_id=$2 AND status='pending'`,
		id, tenantID, journalID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ADJ_NOT_PENDING", "تعدیل در وضعیت pending نیست", 409)
	}
	return nil
}

func (r *adjustingEntryRepo) SetReversed(
	ctx context.Context, tenantID, id, reversalID uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE adjusting_entries
		SET status='reversed', reversal_entry_id=$3, updated_at=NOW()
		WHERE id=$1 AND tenant_id=$2 AND status='executed'`,
		id, tenantID, reversalID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ADJ_NOT_EXECUTED", "تعدیل در وضعیت executed نیست", 409)
	}
	return nil
}

func (r *adjustingEntryRepo) SetCancelled(
	ctx context.Context, tenantID, id uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE adjusting_entries
		SET status='cancelled', updated_at=NOW()
		WHERE id=$1 AND tenant_id=$2 AND status='pending'`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ADJ_NOT_PENDING", "تنها تعدیلات pending قابل لغو هستند", 409)
	}
	return nil
}

// ── Schedules ────────────────────────────────────────────────────

func (r *adjustingEntryRepo) CreateSchedules(
	ctx context.Context, schedules []*domain.AdjustmentSchedule,
) error {
	if len(schedules) == 0 {
		return nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	for _, s := range schedules {
		_, err := tx.Exec(ctx, `
			INSERT INTO adjustment_schedules
			  (tenant_id, adjusting_entry_id, period_no, period_date, amount)
			VALUES ($1,$2,$3,$4,$5)`,
			s.TenantID, s.AdjustingEntryID, s.PeriodNo, s.PeriodDate, s.Amount,
		)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

func (r *adjustingEntryRepo) ListSchedules(
	ctx context.Context, tenantID, adjID uuid.UUID,
) ([]*domain.AdjustmentSchedule, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, adjusting_entry_id, period_no, period_date, amount,
		       status, journal_entry_id, created_at
		FROM adjustment_schedules
		WHERE tenant_id=$1 AND adjusting_entry_id=$2
		ORDER BY period_no`,
		tenantID, adjID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.AdjustmentSchedule{}
	for rows.Next() {
		s := &domain.AdjustmentSchedule{}
		if err := rows.Scan(
			&s.ID, &s.TenantID, &s.AdjustingEntryID, &s.PeriodNo, &s.PeriodDate, &s.Amount,
			&s.Status, &s.JournalEntryID, &s.CreatedAt,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, s)
	}
	return result, nil
}

func (r *adjustingEntryRepo) SetScheduleExecuted(
	ctx context.Context, tenantID, schedID, journalID uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE adjustment_schedules
		SET status='executed', journal_entry_id=$3
		WHERE id=$1 AND tenant_id=$2 AND status='pending'`,
		schedID, tenantID, journalID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("SCHED_NOT_PENDING", "مرحله در وضعیت pending نیست", 409)
	}
	return nil
}
