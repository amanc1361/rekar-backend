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
	"github.com/saas-accounting/backend/internal/treasury/domain"
)

type chequeRepo struct{ db *pgxpool.Pool }

func NewChequeRepo(db *pgxpool.Pool) domain.ChequeRepository {
	return &chequeRepo{db: db}
}

const chequeCols = `id, tenant_id, direction, status,
	cheque_number, COALESCE(serial_number, ''),
	bank_account_id, cheque_book_id, COALESCE(bank_name, ''), COALESCE(branch_name, ''),
	issue_date, due_date, cleared_date,
	amount, currency_code,
	payer_name, COALESCE(payer_id_no, ''), COALESCE(payee_name, ''),
	customer_id, supplier_id, sales_payment_id, purchase_payment_id,
	journal_entry_id, bounce_journal_entry_id,
	deposited_to_account_id, deposited_at, cleared_at, bounced_at, COALESCE(bounce_reason, ''),
	COALESCE(description, ''), COALESCE(notes, ''),
	created_at, created_by, updated_at`

func (r *chequeRepo) scan(row pgx.Row) (*domain.Cheque, error) {
	c := &domain.Cheque{}
	err := row.Scan(
		&c.ID, &c.TenantID, &c.Direction, &c.Status,
		&c.ChequeNumber, &c.SerialNumber,
		&c.BankAccountID, &c.ChequeBookID, &c.BankName, &c.BranchName,
		&c.IssueDate, &c.DueDate, &c.ClearedDate,
		&c.Amount, &c.CurrencyCode,
		&c.PayerName, &c.PayerIDNo, &c.PayeeName,
		&c.CustomerID, &c.SupplierID, &c.SalesPaymentID, &c.PurchasePaymentID,
		&c.JournalEntryID, &c.BounceJournalEntryID,
		&c.DepositedToAccountID, &c.DepositedAt, &c.ClearedAt, &c.BouncedAt, &c.BounceReason,
		&c.Description, &c.Notes,
		&c.CreatedAt, &c.CreatedBy, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func nullableC(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func (r *chequeRepo) Create(ctx context.Context, in *domain.CreateChequeInput, status domain.ChequeStatus) (*domain.Cheque, error) {
	if in.CurrencyCode == "" {
		in.CurrencyCode = "IRR"
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO cheques
		  (tenant_id, direction, status, cheque_number, serial_number,
		   bank_account_id, cheque_book_id, bank_name, branch_name,
		   issue_date, due_date, amount, currency_code,
		   payer_name, payer_id_no, payee_name,
		   customer_id, supplier_id, description, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
		RETURNING `+chequeCols,
		in.TenantID, in.Direction, status, in.ChequeNumber, nullableC(in.SerialNumber),
		in.BankAccountID, in.ChequeBookID, nullableC(in.BankName), nullableC(in.BranchName),
		in.IssueDate, in.DueDate, in.Amount, in.CurrencyCode,
		in.PayerName, nullableC(in.PayerIDNo), nullableC(in.PayeeName),
		in.CustomerID, in.SupplierID, nullableC(in.Description), nullableC(in.Notes), in.CreatedBy,
	)
	c, err := r.scan(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *chequeRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.Cheque, error) {
	row := r.db.QueryRow(ctx, `SELECT `+chequeCols+` FROM cheques WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	c, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CHEQUE_NOT_FOUND", "چک یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *chequeRepo) List(ctx context.Context, f *domain.ListChequesFilter) ([]*domain.Cheque, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 200 {
		f.PerPage = 50
	}
	where := []string{"tenant_id = $1"}
	args := []any{f.TenantID}
	argN := 2

	if f.Direction != nil {
		where = append(where, fmt.Sprintf("direction = $%d", argN))
		args = append(args, *f.Direction)
		argN++
	}
	if f.Status != nil {
		where = append(where, fmt.Sprintf("status = $%d", argN))
		args = append(args, *f.Status)
		argN++
	}
	if f.CustomerID != nil {
		where = append(where, fmt.Sprintf("customer_id = $%d", argN))
		args = append(args, *f.CustomerID)
		argN++
	}
	if f.SupplierID != nil {
		where = append(where, fmt.Sprintf("supplier_id = $%d", argN))
		args = append(args, *f.SupplierID)
		argN++
	}
	if f.FromDate != nil {
		where = append(where, fmt.Sprintf("issue_date >= $%d", argN))
		args = append(args, *f.FromDate)
		argN++
	}
	if f.ToDate != nil {
		where = append(where, fmt.Sprintf("issue_date <= $%d", argN))
		args = append(args, *f.ToDate)
		argN++
	}
	if f.DueFrom != nil {
		where = append(where, fmt.Sprintf("due_date >= $%d", argN))
		args = append(args, *f.DueFrom)
		argN++
	}
	if f.DueTo != nil {
		where = append(where, fmt.Sprintf("due_date <= $%d", argN))
		args = append(args, *f.DueTo)
		argN++
	}
	if f.Search != "" {
		where = append(where, fmt.Sprintf("(cheque_number ILIKE $%d OR payer_name ILIKE $%d OR bank_name ILIKE $%d)", argN, argN, argN))
		args = append(args, "%"+f.Search+"%")
		argN++
	}
	whereClause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM cheques WHERE `+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	rows, err := r.db.Query(ctx,
		`SELECT `+chequeCols+` FROM cheques WHERE `+whereClause+
			` ORDER BY due_date DESC, issue_date DESC
		 LIMIT $`+fmt.Sprint(argN)+` OFFSET $`+fmt.Sprint(argN+1), args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.Cheque
	for rows.Next() {
		c, err := r.scan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, total, nil
}

func (r *chequeRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.ChequeStatus, fields map[string]any) error {
	setParts := []string{"status = $1", "updated_at = NOW()"}
	args := []any{status}
	argN := 2
	for k, v := range fields {
		setParts = append(setParts, fmt.Sprintf("%s = $%d", k, argN))
		args = append(args, v)
		argN++
	}
	args = append(args, id)
	q := fmt.Sprintf(`UPDATE cheques SET %s WHERE id = $%d`, strings.Join(setParts, ", "), argN)
	_, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *chequeRepo) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	res, err := r.db.Exec(ctx,
		`DELETE FROM cheques WHERE id=$1 AND tenant_id=$2 AND status IN ('in_hand', 'drafted')`,
		id, tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if res.RowsAffected() == 0 {
		return apperror.New("CHEQUE_NOT_DELETABLE", "فقط چک‌های در حالت 'در دست' یا 'پیش‌نویس' قابل حذف هستند", 409)
	}
	return nil
}

func (r *chequeRepo) SetJournalEntry(ctx context.Context, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE cheques SET journal_entry_id=$1 WHERE id=$2`, journalID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *chequeRepo) SetBounceJournalEntry(ctx context.Context, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE cheques SET bounce_journal_entry_id=$1 WHERE id=$2`, journalID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
