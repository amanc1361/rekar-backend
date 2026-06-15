package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

// postgresFiscalYearRepo implements domain.FiscalYearRepository
type postgresFiscalYearRepo struct{ db *pgxpool.Pool }

func NewFiscalYearRepo(db *pgxpool.Pool) domain.FiscalYearRepository {
	return &postgresFiscalYearRepo{db: db}
}

func (r *postgresFiscalYearRepo) Create(ctx context.Context, in *domain.CreateFiscalYearInput) (*domain.FiscalYear, error) {
	startDate, err := time.Parse("2006-01-02", in.StartDate)
	if err != nil {
		return nil, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است (فرمت: YYYY-MM-DD)", 400)
	}
	endDate, err := time.Parse("2006-01-02", in.EndDate)
	if err != nil {
		return nil, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است (فرمت: YYYY-MM-DD)", 400)
	}
	if !endDate.After(startDate) {
		return nil, apperror.New("INVALID_DATE_RANGE", "تاریخ پایان باید بعد از تاریخ شروع باشد", 400)
	}

	fy := &domain.FiscalYear{}
	err = r.db.QueryRow(ctx, `
		INSERT INTO fiscal_years (tenant_id, name, start_date, end_date)
		VALUES ($1,$2,$3,$4)
		RETURNING id, tenant_id, name, start_date, end_date,
		          status, closed_at, closed_by, created_at`,
		in.TenantID, in.Name, startDate, endDate,
	).Scan(&fy.ID, &fy.TenantID, &fy.Name, &fy.StartDate, &fy.EndDate,
		&fy.Status, &fy.ClosedAt, &fy.ClosedBy, &fy.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, apperror.ErrFiscalYearDateConflict
		}
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create fiscal year: %w", err))
	}
	return fy, nil
}

func (r *postgresFiscalYearRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.FiscalYear, error) {
	fy := &domain.FiscalYear{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, name, start_date, end_date,
		       status, closed_at, closed_by, created_at
		FROM fiscal_years WHERE id=$1 AND tenant_id=$2`, id, tenantID,
	).Scan(&fy.ID, &fy.TenantID, &fy.Name, &fy.StartDate, &fy.EndDate,
		&fy.Status, &fy.ClosedAt, &fy.ClosedBy, &fy.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrFiscalYearNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return fy, nil
}

func (r *postgresFiscalYearRepo) GetActive(ctx context.Context, tenantID uuid.UUID) (*domain.FiscalYear, error) {
	fy := &domain.FiscalYear{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, name, start_date, end_date,
		       status, closed_at, closed_by, created_at
		FROM fiscal_years
		WHERE tenant_id=$1 AND status='open'
		ORDER BY start_date DESC LIMIT 1`, tenantID,
	).Scan(&fy.ID, &fy.TenantID, &fy.Name, &fy.StartDate, &fy.EndDate,
		&fy.Status, &fy.ClosedAt, &fy.ClosedBy, &fy.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrNoActiveFiscalYear
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return fy, nil
}

func (r *postgresFiscalYearRepo) ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]*domain.FiscalYear, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, name, start_date, end_date,
		       status, closed_at, closed_by, created_at
		FROM fiscal_years WHERE tenant_id=$1
		ORDER BY start_date DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var list []*domain.FiscalYear
	for rows.Next() {
		fy := &domain.FiscalYear{}
		if err := rows.Scan(&fy.ID, &fy.TenantID, &fy.Name, &fy.StartDate, &fy.EndDate,
			&fy.Status, &fy.ClosedAt, &fy.ClosedBy, &fy.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		list = append(list, fy)
	}
	return list, nil
}

func (r *postgresFiscalYearRepo) Close(ctx context.Context, id, tenantID, closedBy uuid.UUID) error {
	result, err := r.db.Exec(ctx, `
		UPDATE fiscal_years
		SET status='closed', closed_at=NOW(), closed_by=$3
		WHERE id=$1 AND tenant_id=$2 AND status='open'`,
		id, tenantID, closedBy)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if result.RowsAffected() == 0 {
		return apperror.ErrFiscalYearNotFound
	}
	return nil
}
