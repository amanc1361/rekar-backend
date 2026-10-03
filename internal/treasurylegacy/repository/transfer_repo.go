package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
)

type transferRepo struct{ db *pgxpool.Pool }

func NewInternalTransferRepo(db *pgxpool.Pool) domain.InternalTransferRepository {
	return &transferRepo{db: db}
}

const transferCols = `id, tenant_id, fiscal_year_id, transfer_number, transfer_date,
	from_type, from_cash_box_id, from_bank_id,
	to_type, to_cash_box_id, to_bank_id,
	amount, fee, fee_account_id, method,
	COALESCE(reference, ''), COALESCE(description, ''),
	out_transaction_id, in_transaction_id, journal_entry_id,
	is_voided, voided_at, COALESCE(void_reason, ''),
	created_at, created_by`

func (r *transferRepo) scan(row pgx.Row) (*domain.InternalTransfer, error) {
	t := &domain.InternalTransfer{}
	err := row.Scan(
		&t.ID, &t.TenantID, &t.FiscalYearID, &t.TransferNumber, &t.TransferDate,
		&t.FromType, &t.FromCashBoxID, &t.FromBankID,
		&t.ToType, &t.ToCashBoxID, &t.ToBankID,
		&t.Amount, &t.Fee, &t.FeeAccountID, &t.Method,
		&t.Reference, &t.Description,
		&t.OutTransactionID, &t.InTransactionID, &t.JournalEntryID,
		&t.IsVoided, &t.VoidedAt, &t.VoidReason,
		&t.CreatedAt, &t.CreatedBy,
	)
	if err != nil {
		return nil, err
	}
	return t, nil
}

func nullableT(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func (r *transferRepo) Create(ctx context.Context, t *domain.InternalTransfer) error {
	row := r.db.QueryRow(ctx, `
		INSERT INTO internal_transfers
		  (tenant_id, fiscal_year_id, transfer_number, transfer_date,
		   from_type, from_cash_box_id, from_bank_id,
		   to_type, to_cash_box_id, to_bank_id,
		   amount, fee, fee_account_id, method, reference, description, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		RETURNING `+transferCols,
		t.TenantID, t.FiscalYearID, t.TransferNumber, t.TransferDate,
		t.FromType, t.FromCashBoxID, t.FromBankID,
		t.ToType, t.ToCashBoxID, t.ToBankID,
		t.Amount, t.Fee, t.FeeAccountID, t.Method,
		nullableT(t.Reference), nullableT(t.Description), t.CreatedBy,
	)
	created, err := r.scan(row)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	*t = *created
	return nil
}

func (r *transferRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.InternalTransfer, error) {
	row := r.db.QueryRow(ctx, `SELECT `+transferCols+` FROM internal_transfers WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	t, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("TRANSFER_NOT_FOUND", "انتقال یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

func (r *transferRepo) List(ctx context.Context, f *domain.ListTransfersFilter) ([]*domain.InternalTransfer, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 200 {
		f.PerPage = 50
	}
	where := []string{"tenant_id = $1"}
	args := []any{f.TenantID}
	argN := 2

	if f.FiscalYearID != nil {
		where = append(where, fmt.Sprintf("fiscal_year_id = $%d", argN))
		args = append(args, *f.FiscalYearID)
		argN++
	}
	if f.FromDate != nil {
		where = append(where, fmt.Sprintf("transfer_date >= $%d", argN))
		args = append(args, *f.FromDate)
		argN++
	}
	if f.ToDate != nil {
		where = append(where, fmt.Sprintf("transfer_date <= $%d", argN))
		args = append(args, *f.ToDate)
		argN++
	}
	whereClause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM internal_transfers WHERE `+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	rows, err := r.db.Query(ctx,
		`SELECT `+transferCols+` FROM internal_transfers WHERE `+whereClause+
			` ORDER BY transfer_date DESC, transfer_number DESC
		 LIMIT $`+fmt.Sprint(argN)+` OFFSET $`+fmt.Sprint(argN+1), args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.InternalTransfer
	for rows.Next() {
		t, err := r.scan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}
	return out, total, nil
}

func (r *transferRepo) NextNumber(ctx context.Context, tenantID, fyID uuid.UUID) (int, error) {
	var max int
	_ = r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(transfer_number), 0) FROM internal_transfers
		WHERE tenant_id=$1 AND fiscal_year_id=$2`, tenantID, fyID).Scan(&max)
	return max + 1, nil
}

func (r *transferRepo) MarkVoided(ctx context.Context, id, by uuid.UUID, reason string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE internal_transfers
		SET is_voided=TRUE, voided_at=NOW(), voided_by=$1, void_reason=$2
		WHERE id=$3`, by, nullableT(reason), id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *transferRepo) SetTransactionIDs(ctx context.Context, id, outTxID, inTxID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE internal_transfers SET out_transaction_id=$1, in_transaction_id=$2 WHERE id=$3`,
		outTxID, inTxID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *transferRepo) SetJournalEntry(ctx context.Context, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE internal_transfers SET journal_entry_id=$1 WHERE id=$2`, journalID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
