package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
)

type chequeBookRepo struct{ db *pgxpool.Pool }

func NewChequeBookRepo(db *pgxpool.Pool) domain.ChequeBookRepository {
	return &chequeBookRepo{db: db}
}

const chequeBookCols = `id, tenant_id, bank_account_id, series_number,
	start_number, end_number, received_date, COALESCE(notes, ''),
	is_active, created_at`

func (r *chequeBookRepo) scan(row pgx.Row) (*domain.ChequeBook, error) {
	b := &domain.ChequeBook{}
	err := row.Scan(
		&b.ID, &b.TenantID, &b.BankAccountID, &b.SeriesNumber,
		&b.StartNumber, &b.EndNumber, &b.ReceivedDate, &b.Notes,
		&b.IsActive, &b.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func (r *chequeBookRepo) Create(ctx context.Context, in *domain.CreateChequeBookInput) (*domain.ChequeBook, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO cheque_books
		  (tenant_id, bank_account_id, series_number, start_number, end_number, received_date, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING `+chequeBookCols,
		in.TenantID, in.BankAccountID, in.SeriesNumber, in.StartNumber, in.EndNumber, in.ReceivedDate,
		func() interface{} {
			if in.Notes == "" {
				return nil
			}
			return in.Notes
		}(),
	)
	b, err := r.scan(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return b, nil
}

func (r *chequeBookRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.ChequeBook, error) {
	row := r.db.QueryRow(ctx, `SELECT `+chequeBookCols+` FROM cheque_books WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	b, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CHEQUE_BOOK_NOT_FOUND", "دسته چک یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return b, nil
}

func (r *chequeBookRepo) ListByBank(ctx context.Context, tenantID, bankID uuid.UUID) ([]*domain.ChequeBook, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+chequeBookCols+` FROM cheque_books
		 WHERE tenant_id=$1 AND bank_account_id=$2 ORDER BY received_date DESC`,
		tenantID, bankID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.ChequeBook
	for rows.Next() {
		b, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, b)
	}
	return out, nil
}

func (r *chequeBookRepo) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	var chequeCount int
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM cheques WHERE cheque_book_id=$1`, id).Scan(&chequeCount)
	if chequeCount > 0 {
		return apperror.New("CHEQUE_BOOK_HAS_CHEQUES", "دسته چک دارای چک است و حذف نمی‌شود", 409)
	}
	res, err := r.db.Exec(ctx, `DELETE FROM cheque_books WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if res.RowsAffected() == 0 {
		return apperror.New("CHEQUE_BOOK_NOT_FOUND", "دسته چک یافت نشد", 404)
	}
	return nil
}
