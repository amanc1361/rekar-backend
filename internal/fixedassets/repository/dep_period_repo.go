package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type DepPeriodRepo struct{ db *pgxpool.Pool }

func NewDepPeriodRepo(db *pgxpool.Pool) *DepPeriodRepo { return &DepPeriodRepo{db: db} }

const depPeriodColumns = `id, tenant_id, fiscal_year_id, year_jalali, month_jalali,
	period_no, end_date, status, journal_entry_id,
	finalized_at, finalized_by, COALESCE(notes,''), created_at, updated_at`

func scanDepPeriod(row pgx.Row) (*domain.DepreciationPeriod, error) {
	p := &domain.DepreciationPeriod{}
	err := row.Scan(
		&p.ID, &p.TenantID, &p.FiscalYearID, &p.YearJalali, &p.MonthJalali,
		&p.PeriodNo, &p.EndDate, &p.Status, &p.JournalEntryID,
		&p.FinalizedAt, &p.FinalizedBy, &p.Notes, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *DepPeriodRepo) Create(ctx context.Context, p *domain.DepreciationPeriod) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if p.PeriodNo == "" {
		p.PeriodNo = fmt.Sprintf("FA-%04d-%02d", p.YearJalali, p.MonthJalali)
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO fa_depreciation_periods (
			id, tenant_id, fiscal_year_id, year_jalali, month_jalali,
			period_no, end_date, status, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''))`,
		p.ID, p.TenantID, p.FiscalYearID, p.YearJalali, p.MonthJalali,
		p.PeriodNo, p.EndDate, p.Status, p.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("DEP_PERIOD_EXISTS",
				"دوره استهلاک برای این ماه قبلاً ایجاد شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *DepPeriodRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	var status string
	err := r.db.QueryRow(ctx,
		`SELECT status FROM fa_depreciation_periods WHERE tenant_id=$1 AND id=$2`,
		tenantID, id).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("DEP_PERIOD_NOT_FOUND", "دوره یافت نشد", 404)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if status == string(domain.DepPeriodFinalized) {
		return apperror.New("DEP_PERIOD_FINALIZED", "دوره قطعی‌شده قابل حذف نیست", 409)
	}
	_, err = r.db.Exec(ctx,
		`DELETE FROM fa_depreciation_periods WHERE tenant_id=$1 AND id=$2`,
		tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *DepPeriodRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.DepreciationPeriod, error) {
	p, err := scanDepPeriod(r.db.QueryRow(ctx,
		`SELECT `+depPeriodColumns+` FROM fa_depreciation_periods WHERE tenant_id=$1 AND id=$2`,
		tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("DEP_PERIOD_NOT_FOUND", "دوره استهلاک یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	r.loadAggregates(ctx, p)
	return p, nil
}

func (r *DepPeriodRepo) GetByYearMonth(ctx context.Context, tenantID uuid.UUID, year, month int) (*domain.DepreciationPeriod, error) {
	p, err := scanDepPeriod(r.db.QueryRow(ctx,
		`SELECT `+depPeriodColumns+` FROM fa_depreciation_periods
		 WHERE tenant_id=$1 AND year_jalali=$2 AND month_jalali=$3`,
		tenantID, year, month))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *DepPeriodRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.DepPeriodListFilter) ([]*domain.DepreciationPeriod, int64, error) {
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
		`SELECT COUNT(*) FROM fa_depreciation_periods WHERE `+where, args...).Scan(&total); err != nil {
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
	q := `SELECT ` + depPeriodColumns + ` FROM fa_depreciation_periods WHERE ` + where +
		` ORDER BY year_jalali DESC, month_jalali DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.DepreciationPeriod, 0)
	for rows.Next() {
		p, err := scanDepPeriod(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	for _, p := range out {
		r.loadAggregates(ctx, p)
	}
	return out, total, nil
}

func (r *DepPeriodRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.DepreciationPeriodStatus) error {
	q := `UPDATE fa_depreciation_periods SET status=$3, updated_at=NOW()`
	if status == domain.DepPeriodFinalized {
		q += `, finalized_at=NOW()`
	}
	q += ` WHERE tenant_id=$1 AND id=$2`
	ct, err := r.db.Exec(ctx, q, tenantID, id, status)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("DEP_PERIOD_NOT_FOUND", "دوره یافت نشد", 404)
	}
	return nil
}

func (r *DepPeriodRepo) SetJournalEntry(ctx context.Context, tenantID, id uuid.UUID, journalEntryID *uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE fa_depreciation_periods SET journal_entry_id=$3, updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, journalEntryID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("DEP_PERIOD_NOT_FOUND", "دوره یافت نشد", 404)
	}
	return nil
}

func (r *DepPeriodRepo) loadAggregates(ctx context.Context, p *domain.DepreciationPeriod) {
	_ = r.db.QueryRow(ctx, `
		SELECT
			COALESCE(COUNT(*), 0),
			COALESCE(SUM(depreciation_amount), 0)
		FROM fa_depreciation_lines
		WHERE tenant_id=$1 AND period_id=$2`,
		p.TenantID, p.ID,
	).Scan(&p.LineCount, &p.TotalDepreciation)
}
