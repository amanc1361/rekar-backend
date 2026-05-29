package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type PeriodRepo struct{ db *pgxpool.Pool }

func NewPeriodRepo(db *pgxpool.Pool) *PeriodRepo { return &PeriodRepo{db: db} }

const periodSelectColumns = `id, tenant_id, fiscal_year_id, year_jalali, month_jalali,
	period_no, start_date, end_date, status, journal_entry_id,
	finalized_at, finalized_by, COALESCE(notes,''), created_at, updated_at`

func scanPeriod(row pgx.Row) (*domain.PayrollPeriod, error) {
	p := &domain.PayrollPeriod{}
	err := row.Scan(
		&p.ID, &p.TenantID, &p.FiscalYearID, &p.YearJalali, &p.MonthJalali,
		&p.PeriodNo, &p.StartDate, &p.EndDate, &p.Status, &p.JournalEntryID,
		&p.FinalizedAt, &p.FinalizedBy, &p.Notes, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *PeriodRepo) Create(ctx context.Context, p *domain.PayrollPeriod) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if p.PeriodNo == "" {
		p.PeriodNo = fmt.Sprintf("%04d-%02d", p.YearJalali, p.MonthJalali)
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO pay_periods (
			id, tenant_id, fiscal_year_id, year_jalali, month_jalali,
			period_no, start_date, end_date, status, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''))`,
		p.ID, p.TenantID, p.FiscalYearID, p.YearJalali, p.MonthJalali,
		p.PeriodNo, p.StartDate, p.EndDate, p.Status, p.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("PERIOD_EXISTS",
				"دوره حقوقی برای این ماه قبلاً ایجاد شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *PeriodRepo) Update(ctx context.Context, p *domain.PayrollPeriod) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_periods SET
			start_date=$3, end_date=$4, notes=NULLIF($5,''), updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		p.TenantID, p.ID, p.StartDate, p.EndDate, p.Notes,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("PERIOD_NOT_FOUND", "دوره حقوقی یافت نشد", 404)
	}
	return nil
}

func (r *PeriodRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.PayrollPeriodStatus) error {
	q := `UPDATE pay_periods SET status=$3, updated_at=NOW()`
	if status == domain.PeriodFinalized {
		q += `, finalized_at=NOW()`
	}
	q += ` WHERE tenant_id=$1 AND id=$2`
	ct, err := r.db.Exec(ctx, q, tenantID, id, status)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("PERIOD_NOT_FOUND", "دوره حقوقی یافت نشد", 404)
	}
	return nil
}

func (r *PeriodRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک کن: نباید finalized باشد
	var status string
	err := r.db.QueryRow(ctx,
		`SELECT status FROM pay_periods WHERE tenant_id=$1 AND id=$2`,
		tenantID, id).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("PERIOD_NOT_FOUND", "دوره حقوقی یافت نشد", 404)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if status == string(domain.PeriodFinalized) {
		return apperror.New("PERIOD_FINALIZED",
			"دوره قطعی‌شده قابل حذف نیست", 409)
	}
	// با CASCADE همه فیش‌ها هم پاک می‌شوند
	_, err = r.db.Exec(ctx, `DELETE FROM pay_periods WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *PeriodRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.PayrollPeriod, error) {
	p, err := scanPeriod(r.db.QueryRow(ctx,
		`SELECT `+periodSelectColumns+` FROM pay_periods WHERE tenant_id=$1 AND id=$2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PERIOD_NOT_FOUND", "دوره حقوقی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	// لود آمار
	r.loadAggregates(ctx, p)
	return p, nil
}

func (r *PeriodRepo) GetByYearMonth(ctx context.Context, tenantID uuid.UUID, year, month int) (*domain.PayrollPeriod, error) {
	p, err := scanPeriod(r.db.QueryRow(ctx,
		`SELECT `+periodSelectColumns+` FROM pay_periods WHERE tenant_id=$1 AND year_jalali=$2 AND month_jalali=$3`,
		tenantID, year, month))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *PeriodRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.PeriodListFilter) ([]*domain.PayrollPeriod, int64, error) {
	args := []any{tenantID}
	conds := []string{"tenant_id=$1"}
	if filter.YearJalali != nil {
		args = append(args, *filter.YearJalali)
		conds = append(conds, "year_jalali=$"+itoa(len(args)))
	}
	if filter.Status != nil {
		args = append(args, *filter.Status)
		conds = append(conds, "status=$"+itoa(len(args)))
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pay_periods WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	per := filter.PerPage
	if per < 1 || per > 200 {
		per = 50
	}
	args = append(args, per, (page-1)*per)
	q := `SELECT ` + periodSelectColumns + ` FROM pay_periods WHERE ` + where +
		` ORDER BY year_jalali DESC, month_jalali DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.PayrollPeriod, 0)
	for rows.Next() {
		p, err := scanPeriod(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	// لود آمار برای هر دوره
	for _, p := range out {
		r.loadAggregates(ctx, p)
	}
	return out, total, nil
}

// loadAggregates — آمار فیش‌های دوره را محاسبه و در period پر می‌کند
func (r *PeriodRepo) loadAggregates(ctx context.Context, p *domain.PayrollPeriod) {
	_ = r.db.QueryRow(ctx, `
		SELECT
			COALESCE(COUNT(*), 0),
			COALESCE(SUM(net_payable), 0),
			COALESCE(SUM(total_earnings), 0),
			COALESCE(SUM(total_deductions), 0)
		FROM pay_slips
		WHERE tenant_id=$1 AND period_id=$2`,
		p.TenantID, p.ID,
	).Scan(&p.SlipCount, &p.TotalNetPayable, &p.TotalEarnings, &p.TotalDeductions)
}

// SetJournalEntry — ذخیره یا پاک کردن لینک سند حسابداری دوره
func (r *PeriodRepo) SetJournalEntry(ctx context.Context, tenantID, id uuid.UUID, journalEntryID *uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_periods SET journal_entry_id=$3, updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, journalEntryID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("PERIOD_NOT_FOUND", "دوره حقوقی یافت نشد", 404)
	}
	return nil
}
