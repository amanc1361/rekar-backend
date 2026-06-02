package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type paymentRepo struct{ db *pgxpool.Pool }

func NewPaymentRepo(db *pgxpool.Pool) domain.PaymentRepository {
	return &paymentRepo{db: db}
}

const paymentCols = `
	id, tenant_id, fiscal_year_id, payment_number, payment_date,
	customer_id, sales_document_id, method, amount,
	COALESCE(reference, ''), COALESCE(description, ''),
	cash_account_id, journal_entry_id, reversal_journal_entry_id,
	status, voided_at, voided_by, COALESCE(void_reason, ''),
	created_at, created_by, updated_at`

func (r *paymentRepo) scan(row pgx.Row) (*domain.SalesPayment, error) {
	p := &domain.SalesPayment{}
	err := row.Scan(
		&p.ID, &p.TenantID, &p.FiscalYearID, &p.PaymentNumber, &p.PaymentDate,
		&p.CustomerID, &p.SalesDocumentID, &p.Method, &p.Amount,
		&p.Reference, &p.Description,
		&p.CashAccountID, &p.JournalEntryID, &p.ReversalJournalEntryID,
		&p.Status, &p.VoidedAt, &p.VoidedBy, &p.VoidReason,
		&p.CreatedAt, &p.CreatedBy, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *paymentRepo) Create(ctx context.Context, p *domain.SalesPayment) (*domain.SalesPayment, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO sales_payments
		  (tenant_id, fiscal_year_id, payment_number, payment_date,
		   customer_id, sales_document_id, method, amount,
		   reference, description, cash_account_id, status, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING `+paymentCols,
		p.TenantID, p.FiscalYearID, p.PaymentNumber, p.PaymentDate,
		p.CustomerID, p.SalesDocumentID, p.Method, p.Amount,
		nullable(p.Reference), nullable(p.Description),
		p.CashAccountID, p.Status, p.CreatedBy,
	)
	return r.scan(row)
}

func (r *paymentRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesPayment, error) {
	row := r.db.QueryRow(ctx, `SELECT `+paymentCols+` FROM sales_payments WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	p, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PAYMENT_NOT_FOUND", "payment not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *paymentRepo) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListPaymentOptions) ([]*domain.SalesPayment, error) {
	query := `SELECT ` + paymentCols + ` FROM sales_payments WHERE tenant_id = $1`
	args := []any{tenantID}
	i := 2
	if opts.FiscalYearID != nil {
		query += fmt.Sprintf(" AND fiscal_year_id = $%d", i)
		args = append(args, *opts.FiscalYearID)
		i++
	}
	if opts.CustomerID != nil {
		query += fmt.Sprintf(" AND customer_id = $%d", i)
		args = append(args, *opts.CustomerID)
		i++
	}
	if opts.SalesDocumentID != nil {
		query += fmt.Sprintf(" AND sales_document_id = $%d", i)
		args = append(args, *opts.SalesDocumentID)
		i++
	}
	if opts.Method != nil {
		query += fmt.Sprintf(" AND method = $%d", i)
		args = append(args, *opts.Method)
		i++
	}
	if opts.FromDate != nil {
		query += fmt.Sprintf(" AND payment_date >= $%d", i)
		args = append(args, *opts.FromDate)
		i++
	}
	if opts.ToDate != nil {
		query += fmt.Sprintf(" AND payment_date <= $%d", i)
		args = append(args, *opts.ToDate)
		i++
	}
	query += " ORDER BY payment_date DESC, payment_number DESC"

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.SalesPayment{}
	for rows.Next() {
		p, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, p)
	}
	return result, nil
}

func (r *paymentRepo) NextPaymentNumber(ctx context.Context, tenantID, fyID uuid.UUID) (int, error) {
	var nextNum int
	err := r.db.QueryRow(ctx, `
		INSERT INTO sales_payment_sequences (tenant_id, fiscal_year_id, last_number)
		VALUES ($1, $2, 1)
		ON CONFLICT (tenant_id, fiscal_year_id)
		DO UPDATE SET last_number = sales_payment_sequences.last_number + 1
		RETURNING last_number`,
		tenantID, fyID,
	).Scan(&nextNum)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return nextNum, nil
}

func (r *paymentRepo) SetJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE sales_payments SET journal_entry_id = $1 WHERE id = $2 AND tenant_id = $3`,
		journalID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *paymentRepo) SetReversalJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE sales_payments SET reversal_journal_entry_id = $1 WHERE id = $2 AND tenant_id = $3`,
		journalID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *paymentRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.SalesDocStatus, byUser uuid.UUID, reason string) error {
	if status == domain.SalesStatusVoided {
		cmd, err := r.db.Exec(ctx, `
			UPDATE sales_payments SET status = 'voided', voided_at = NOW(), voided_by = $1, void_reason = $2, updated_at = NOW()
			WHERE id = $3 AND tenant_id = $4 AND status = 'confirmed'`,
			byUser, nullable(reason), id, tenantID)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if cmd.RowsAffected() == 0 {
			return apperror.New("CANNOT_TRANSITION", "payment not found or in invalid state", 400)
		}
	}
	return nil
}

// ── Allocations ─────────────────────────────────────────────────

func (r *paymentRepo) CreateAllocations(ctx context.Context, paymentID uuid.UUID, allocations []domain.AllocationInput) error {
	if len(allocations) == 0 {
		return nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, a := range allocations {
		_, err := tx.Exec(ctx, `
			INSERT INTO sales_payment_allocations (payment_id, sales_document_id, amount)
			VALUES ($1, $2, $3)`,
			paymentID, a.SalesDocumentID, a.Amount)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

func (r *paymentRepo) ListAllocations(ctx context.Context, tenantID, paymentID uuid.UUID) ([]*domain.PaymentAllocation, error) {
	rows, err := r.db.Query(ctx, `
		SELECT a.id, a.payment_id, a.sales_document_id, a.amount, a.created_at
		FROM sales_payment_allocations a
		JOIN sales_payments p ON p.id = a.payment_id
		WHERE a.payment_id = $1 AND p.tenant_id = $2`,
		paymentID, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.PaymentAllocation{}
	for rows.Next() {
		a := &domain.PaymentAllocation{}
		if err := rows.Scan(&a.ID, &a.PaymentID, &a.SalesDocumentID, &a.Amount, &a.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, a)
	}
	return result, nil
}

func (r *paymentRepo) GetAllocationsForDocument(ctx context.Context, tenantID, docID uuid.UUID) ([]*domain.PaymentAllocation, error) {
	rows, err := r.db.Query(ctx, `
		SELECT a.id, a.payment_id, a.sales_document_id, a.amount, a.created_at
		FROM sales_payment_allocations a
		JOIN sales_documents d ON d.id = a.sales_document_id
		WHERE a.sales_document_id = $1 AND d.tenant_id = $2
		ORDER BY a.created_at`,
		docID, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.PaymentAllocation{}
	for rows.Next() {
		a := &domain.PaymentAllocation{}
		if err := rows.Scan(&a.ID, &a.PaymentID, &a.SalesDocumentID, &a.Amount, &a.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, a)
	}
	return result, nil
}
