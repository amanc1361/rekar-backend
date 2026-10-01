package repository

import (
	"context"
	"errors"
	"fmt"
	"github.com/saas-accounting/backend/internal/shared/dataerase"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type fiscalYearRepo struct{ db *pgxpool.Pool }

func NewFiscalYearRepo(db *pgxpool.Pool) domain.FiscalYearRepository {
	return &fiscalYearRepo{db: db}
}

const fySelectCols = `id, tenant_id, name, start_date, end_date, status,
	closed_at, closed_by,
	closing_revenue_expense_entry_id, closing_profit_loss_entry_id,
	closing_balance_sheet_entry_id, opening_entry_id,
	retained_earnings_account_id, current_profit_loss_account_id,
	opening_balance_account_id, closing_balance_account_id,
	revenue_expense_closed_at, profit_loss_transferred_at,
	balance_sheet_closed_at, opening_entry_created_at,
	created_at, updated_at`

const fiscalYearSelectCols = fySelectCols

func scanFY(row pgx.Row) (*domain.FiscalYear, error) {
	fy := &domain.FiscalYear{}
	err := row.Scan(
		&fy.ID, &fy.TenantID, &fy.Name, &fy.StartDate, &fy.EndDate, &fy.Status,
		&fy.ClosedAt, &fy.ClosedBy,
		&fy.ClosingRevenueExpenseEntryID, &fy.ClosingProfitLossEntryID,
		&fy.ClosingBalanceSheetEntryID, &fy.OpeningEntryID,
		&fy.RetainedEarningsAccountID, &fy.CurrentProfitLossAccountID,
		&fy.OpeningBalanceAccountID, &fy.ClosingBalanceAccountID,
		&fy.RevenueExpenseClosedAt, &fy.ProfitLossTransferredAt,
		&fy.BalanceSheetClosedAt, &fy.OpeningEntryCreatedAt,
		&fy.CreatedAt, &fy.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return fy, nil
}

func (r *fiscalYearRepo) scanFY(row pgx.Row) (*domain.FiscalYear, error) {
	return scanFY(row)
}

func (r *fiscalYearRepo) Create(ctx context.Context, in *domain.CreateFiscalYearInput) (*domain.FiscalYear, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO fiscal_years (tenant_id, name, start_date, end_date)
		VALUES ($1,$2,$3,$4)
		RETURNING `+fySelectCols,
		in.TenantID, in.Name, in.StartDate, in.EndDate)
	fy, err := scanFY(row)
	if err != nil {
		if e := fiscalYearConflict(err); e != nil {
			return nil, e
		}
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create fiscal year: %w", err))
	}
	return fy, nil
}

// fiscalYearConflict — قید دیتابیس (migration 103) دوره‌های هم‌پوشان و نام یا
// شروع تکراری را رد می‌کند؛ پیام خوانا به‌جای خطای خام دیتابیس.
func fiscalYearConflict(err error) error {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return nil
	}
	switch pe.Code {
	case "23P01": // exclusion_violation — fiscal_years_no_overlap
		return apperror.ErrFiscalYearDateConflict
	case "23505":
		return apperror.New("FISCAL_YEAR_DUPLICATE", "دوره‌ی مالی با همین نام یا تاریخ شروع وجود دارد", 409)
	}
	return nil
}

func (r *fiscalYearRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.FiscalYear, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+fySelectCols+` FROM fiscal_years WHERE id=$1 AND tenant_id=$2`,
		id, tenantID)
	fy, err := scanFY(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("FISCAL_YEAR_NOT_FOUND", "سال مالی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return fy, nil
}

func (r *fiscalYearRepo) GetActive(ctx context.Context, tenantID uuid.UUID) (*domain.FiscalYear, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+fySelectCols+` FROM fiscal_years
		 WHERE tenant_id=$1 AND status='open' ORDER BY start_date DESC LIMIT 1`,
		tenantID)
	fy, err := scanFY(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return fy, nil
}

func (r *fiscalYearRepo) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.FiscalYear, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+fySelectCols+` FROM fiscal_years
		 WHERE tenant_id=$1 ORDER BY start_date DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	results := []*domain.FiscalYear{}
	for rows.Next() {
		fy, err := scanFY(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, fy)
	}
	return results, nil
}

func (r *fiscalYearRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.FiscalYearStatus, by uuid.UUID) error {
	if status == domain.FYClosed {
		_, err := r.db.Exec(ctx, `
			UPDATE fiscal_years SET status=$1, closed_at=NOW(), closed_by=$2, updated_at=NOW()
			WHERE id=$3 AND tenant_id=$4`, status, by, id, tenantID)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		return nil
	}
	_, err := r.db.Exec(ctx, `
		UPDATE fiscal_years SET status=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3`,
		status, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *fiscalYearRepo) Update(
	ctx context.Context, tenantID, id uuid.UUID,
	name string, startDate, endDate time.Time,
) (*domain.FiscalYear, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE fiscal_years
		SET name = $1, start_date = $2, end_date = $3, updated_at = NOW()
		WHERE id = $4 AND tenant_id = $5
		RETURNING `+fySelectCols,
		name, startDate, endDate, id, tenantID)
	fy, err := scanFY(row)
	if err != nil {
		if e := fiscalYearConflict(err); e != nil {
			return nil, e
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("FISCAL_YEAR_NOT_FOUND", "سال مالی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return fy, nil
}

// Delete — حذف کامل سال مالی همراه همه‌ی داده‌های آن سال، در یک تراکنش:
// هر جدولی که fiscal_year_id دارد (اسناد حسابداری، انبار، فروش، خرید، خزانه،
// صندوق، تولید، حقوق، بودجه، قفل دوره، شماره‌گذاری‌ها، …) — از کاتالوگ
// دیتابیس، نه فهرست دستی؛ ردیف‌های فرزند با CASCADE. موجودی انبار (که به
// سال مالی وابسته نیست) از حرکت‌های باقی‌مانده دوباره محاسبه می‌شود.
func (r *fiscalYearRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fiscal_years WHERE id = $1 AND tenant_id = $2 FOR UPDATE)`,
			id, tenantID).Scan(&exists); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if !exists {
			return apperror.New("FISCAL_YEAR_NOT_FOUND", "سال مالی یافت نشد", 404)
		}
		if _, err := dataerase.ByColumn(ctx, tx, "fiscal_year_id", id, "fiscal_years"); err != nil {
			return apperror.New("FISCAL_YEAR_DELETE_FAILED", "حذف داده‌های سال مالی ممکن نشد: "+err.Error(), 409)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM fiscal_years WHERE id = $1 AND tenant_id = $2`, id, tenantID); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		// موجودی انبار از حرکت‌های باقی‌مانده (میانگین موزون متحرک)
		if _, err := tx.Exec(ctx, `
			UPDATE stock_items si
			   SET quantity    = COALESCE(m.qty, 0),
			       total_value = COALESCE(m.val, 0),
			       avg_cost    = CASE WHEN COALESCE(m.qty, 0) > 0 THEN m.val / m.qty ELSE 0 END,
			       updated_at  = NOW()
			  FROM stock_items s
			  LEFT JOIN (
			      SELECT variant_id, warehouse_id, SUM(quantity) AS qty,
			             SUM(CASE WHEN movement_type IN ('in', 'opening', 'transfer_in', 'adjustment_in')
			                      THEN total_cost ELSE -total_cost END) AS val
			        FROM stock_movements WHERE tenant_id = $1
			       GROUP BY variant_id, warehouse_id
			  ) m ON m.variant_id = s.variant_id AND m.warehouse_id = s.warehouse_id
			 WHERE si.id = s.id AND s.tenant_id = $1`, tenantID); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		return nil
	})
}

func (r *fiscalYearRepo) HasEntries(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM journal_entries
			WHERE tenant_id = $1 AND fiscal_year_id = $2 LIMIT 1)`,
		tenantID, id).Scan(&exists)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return exists, nil
}

// ── New: closing/opening linkage ──────────────────────────────────

func (r *fiscalYearRepo) SetClosingRevenueExpenseEntry(ctx context.Context, tenantID, fyID, entryID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE fiscal_years
		SET closing_revenue_expense_entry_id = $1, revenue_expense_closed_at = NOW(), updated_at = NOW()
		WHERE id = $2 AND tenant_id = $3`,
		entryID, fyID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *fiscalYearRepo) MarkRevenueExpenseClosedEmpty(ctx context.Context, tenantID, fyID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE fiscal_years
		SET revenue_expense_closed_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2`,
		fyID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *fiscalYearRepo) SetClosingProfitLossEntry(ctx context.Context, tenantID, fyID, entryID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE fiscal_years
		SET closing_profit_loss_entry_id = $1, profit_loss_transferred_at = NOW(), updated_at = NOW()
		WHERE id = $2 AND tenant_id = $3`,
		entryID, fyID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *fiscalYearRepo) SetClosingBalanceSheetEntry(ctx context.Context, tenantID, fyID, entryID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE fiscal_years
		SET closing_balance_sheet_entry_id = $1, balance_sheet_closed_at = NOW(), updated_at = NOW()
		WHERE id = $2 AND tenant_id = $3`,
		entryID, fyID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *fiscalYearRepo) SetOpeningEntry(ctx context.Context, tenantID, fyID, entryID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE fiscal_years
		SET opening_entry_id = $1, opening_entry_created_at = NOW(), updated_at = NOW()
		WHERE id = $2 AND tenant_id = $3`,
		entryID, fyID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *fiscalYearRepo) ClearClosingEntries(ctx context.Context, tenantID, fyID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE fiscal_years
		SET closing_revenue_expense_entry_id = NULL,
		    closing_profit_loss_entry_id = NULL,
		    closing_balance_sheet_entry_id = NULL,
		    revenue_expense_closed_at = NULL,
		    profit_loss_transferred_at = NULL,
		    balance_sheet_closed_at = NULL,
		    updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2`,
		fyID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
