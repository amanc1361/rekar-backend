package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
	"github.com/shopspring/decimal"
)

type cashBoxRepo struct{ db *pgxpool.Pool }

func NewCashBoxRepo(db *pgxpool.Pool) domain.CashBoxRepository {
	return &cashBoxRepo{db: db}
}

const cashBoxCols = `id, tenant_id, code, name, COALESCE(description, ''), currency_code,
	ledger_account_id, COALESCE(custodian_name, ''), COALESCE(location, ''),
	is_active, is_default, created_at, updated_at`

func (r *cashBoxRepo) scan(row pgx.Row) (*domain.CashBox, error) {
	cb := &domain.CashBox{}
	err := row.Scan(
		&cb.ID, &cb.TenantID, &cb.Code, &cb.Name, &cb.Description, &cb.CurrencyCode,
		&cb.LedgerAccountID, &cb.CustodianName, &cb.Location,
		&cb.IsActive, &cb.IsDefault, &cb.CreatedAt, &cb.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return cb, nil
}

func nullable(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func (r *cashBoxRepo) Create(ctx context.Context, in *domain.CreateCashBoxInput) (*domain.CashBox, error) {
	if in.IsDefault {
		_ = r.UnsetDefault(ctx, in.TenantID)
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO cash_boxes
		  (tenant_id, code, name, description, currency_code, ledger_account_id,
		   custodian_name, location, is_default)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING `+cashBoxCols,
		in.TenantID, in.Code, in.Name, nullable(in.Description), in.CurrencyCode,
		in.LedgerAccountID, nullable(in.CustodianName), nullable(in.Location), in.IsDefault,
	)
	cb, err := r.scan(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return cb, nil
}

func (r *cashBoxRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.CashBox, error) {
	row := r.db.QueryRow(ctx, `SELECT `+cashBoxCols+` FROM cash_boxes WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	cb, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CASH_BOX_NOT_FOUND", "صندوق یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return cb, nil
}

func (r *cashBoxRepo) List(ctx context.Context, f *domain.ListCashBoxesFilter) ([]*domain.CashBox, error) {
	args := []any{f.TenantID}
	q := `SELECT ` + cashBoxCols + ` FROM cash_boxes WHERE tenant_id = $1`
	if f.IsActive != nil {
		args = append(args, *f.IsActive)
		q += fmt.Sprintf(" AND is_active = $%d", len(args))
	}
	q += " ORDER BY is_default DESC, name ASC"
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.CashBox
	for rows.Next() {
		cb, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, cb)
	}
	return out, nil
}

func (r *cashBoxRepo) Update(ctx context.Context, id, tenantID uuid.UUID, in *domain.UpdateCashBoxInput) (*domain.CashBox, error) {
	if in.IsDefault {
		_ = r.UnsetDefault(ctx, tenantID)
	}
	row := r.db.QueryRow(ctx, `
		UPDATE cash_boxes
		SET name=$1, description=$2, ledger_account_id=$3, custodian_name=$4, location=$5,
		    is_active=$6, is_default=$7, updated_at=NOW()
		WHERE id=$8 AND tenant_id=$9
		RETURNING `+cashBoxCols,
		in.Name, nullable(in.Description), in.LedgerAccountID,
		nullable(in.CustodianName), nullable(in.Location),
		in.IsActive, in.IsDefault, id, tenantID,
	)
	cb, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CASH_BOX_NOT_FOUND", "صندوق یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return cb, nil
}

func (r *cashBoxRepo) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	var txCount int
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM treasury_transactions WHERE cash_box_id=$1`, id).Scan(&txCount)
	if txCount > 0 {
		return apperror.New("CASH_BOX_HAS_TX", "صندوق دارای تراکنش است و حذف نمی‌شود", 409)
	}
	res, err := r.db.Exec(ctx, `DELETE FROM cash_boxes WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if res.RowsAffected() == 0 {
		return apperror.New("CASH_BOX_NOT_FOUND", "صندوق یافت نشد", 404)
	}
	return nil
}

func (r *cashBoxRepo) GetBalance(ctx context.Context, id, tenantID uuid.UUID) (decimal.Decimal, error) {
	var bal decimal.Decimal
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN direction = 'in' THEN amount ELSE -amount END), 0)
		FROM treasury_transactions
		WHERE cash_box_id = $1 AND tenant_id = $2 AND is_voided = FALSE`,
		id, tenantID,
	).Scan(&bal)
	if err != nil {
		return decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	return bal, nil
}

func (r *cashBoxRepo) NextCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var max int
	_ = r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(CAST(NULLIF(REGEXP_REPLACE(code, '\D', '', 'g'), '') AS INT)), 0)
		FROM cash_boxes WHERE tenant_id = $1`, tenantID).Scan(&max)
	return fmt.Sprintf("CB%03d", max+1), nil
}

func (r *cashBoxRepo) UnsetDefault(ctx context.Context, tenantID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE cash_boxes SET is_default = FALSE WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
