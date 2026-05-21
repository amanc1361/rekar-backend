package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/purchases/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type paymentRepo struct{ db *pgxpool.Pool }

func NewPurchasePaymentRepo(db *pgxpool.Pool) domain.PurchasePaymentRepository {
	return &paymentRepo{db: db}
}

const payCols = `
	id, tenant_id, fiscal_year_id, payment_number, payment_date, supplier_id, purchase_document_id,
	method, amount, COALESCE(reference, ''), COALESCE(description, ''),
	cash_account_id, journal_entry_id, reversal_journal_entry_id,
	is_voided, voided_at, COALESCE(void_reason, ''),
	created_at, created_by`

func (r *paymentRepo) scan(row pgx.Row) (*domain.PurchasePayment, error) {
	p := &domain.PurchasePayment{}
	err := row.Scan(
		&p.ID, &p.TenantID, &p.FiscalYearID, &p.PaymentNumber, &p.PaymentDate,
		&p.SupplierID, &p.PurchaseDocumentID,
		&p.Method, &p.Amount, &p.Reference, &p.Description,
		&p.CashAccountID, &p.JournalEntryID, &p.ReversalJournalEntryID,
		&p.IsVoided, &p.VoidedAt, &p.VoidReason,
		&p.CreatedAt, &p.CreatedBy,
	)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (r *paymentRepo) Create(ctx context.Context, p *domain.PurchasePayment) error {
	row := r.db.QueryRow(ctx, `
		INSERT INTO purchase_payments
		  (tenant_id, fiscal_year_id, payment_number, payment_date, supplier_id, purchase_document_id,
		   method, amount, reference, description, cash_account_id, journal_entry_id, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING `+payCols,
		p.TenantID, p.FiscalYearID, p.PaymentNumber, p.PaymentDate, p.SupplierID, p.PurchaseDocumentID,
		p.Method, p.Amount, nullable(p.Reference), nullable(p.Description),
		p.CashAccountID, p.JournalEntryID, p.CreatedBy,
	)
	created, err := r.scan(row)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	*p = *created
	return nil
}

func (r *paymentRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.PurchasePayment, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+payCols+` FROM purchase_payments WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	p, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PURCHASE_PAYMENT_NOT_FOUND", "payment not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func (r *paymentRepo) List(ctx context.Context, f *domain.ListPurchasePaymentsFilter) ([]*domain.PurchasePayment, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 200 {
		f.PerPage = 50
	}

	where := []string{"tenant_id = $1"}
	args := []interface{}{f.TenantID}
	argN := 2

	if f.FiscalYearID != nil {
		where = append(where, fmt.Sprintf("fiscal_year_id = $%d", argN))
		args = append(args, *f.FiscalYearID)
		argN++
	}
	if f.SupplierID != nil {
		where = append(where, fmt.Sprintf("supplier_id = $%d", argN))
		args = append(args, *f.SupplierID)
		argN++
	}
	if f.FromDate != nil {
		where = append(where, fmt.Sprintf("payment_date >= $%d", argN))
		args = append(args, *f.FromDate)
		argN++
	}
	if f.ToDate != nil {
		where = append(where, fmt.Sprintf("payment_date <= $%d", argN))
		args = append(args, *f.ToDate)
		argN++
	}
	if f.IsVoided != nil {
		where = append(where, fmt.Sprintf("is_voided = $%d", argN))
		args = append(args, *f.IsVoided)
		argN++
	}
	whereClause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM purchase_payments WHERE `+whereClause, args...,
	).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	rows, err := r.db.Query(ctx,
		`SELECT `+payCols+` FROM purchase_payments
		 WHERE `+whereClause+`
		 ORDER BY payment_date DESC, payment_number DESC
		 LIMIT $`+fmt.Sprint(argN)+` OFFSET $`+fmt.Sprint(argN+1), args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var result []*domain.PurchasePayment
	for rows.Next() {
		p, err := r.scan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, p)
	}
	return result, total, nil
}

func (r *paymentRepo) NextNumber(ctx context.Context, tenantID, fyID uuid.UUID) (int, error) {
	var max int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(payment_number), 0)
		FROM purchase_payments WHERE tenant_id = $1 AND fiscal_year_id = $2`,
		tenantID, fyID,
	).Scan(&max)
	if err != nil {
		return 1, nil
	}
	return max + 1, nil
}

func (r *paymentRepo) MarkVoided(ctx context.Context, id uuid.UUID, by uuid.UUID, reason string, reversalJournalID *uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE purchase_payments
		SET is_voided = TRUE, voided_at = NOW(), voided_by = $1,
		    void_reason = $2, reversal_journal_entry_id = $3
		WHERE id = $4`,
		by, nullable(reason), reversalJournalID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *paymentRepo) SetJournalEntryID(ctx context.Context, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE purchase_payments SET journal_entry_id = $1 WHERE id = $2`,
		journalID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *paymentRepo) CreateAllocations(ctx context.Context, paymentID uuid.UUID, allocs []domain.CreatePurchasePaymentAllocInput) error {
	if len(allocs) == 0 {
		return nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, a := range allocs {
		if _, err := tx.Exec(ctx,
			`INSERT INTO purchase_payment_allocations (payment_id, purchase_document_id, amount)
			 VALUES ($1, $2, $3)`,
			paymentID, a.PurchaseDocumentID, a.Amount); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

func (r *paymentRepo) GetAllocations(ctx context.Context, paymentID uuid.UUID) ([]*domain.PurchasePaymentAllocation, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, payment_id, purchase_document_id, amount, created_at
		FROM purchase_payment_allocations WHERE payment_id = $1`,
		paymentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var result []*domain.PurchasePaymentAllocation
	for rows.Next() {
		a := &domain.PurchasePaymentAllocation{}
		if err := rows.Scan(&a.ID, &a.PaymentID, &a.PurchaseDocumentID, &a.Amount, &a.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, a)
	}
	return result, nil
}

func (r *paymentRepo) GetAllocationsForDocument(ctx context.Context, docID uuid.UUID) ([]*domain.PurchasePaymentAllocation, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, payment_id, purchase_document_id, amount, created_at
		FROM purchase_payment_allocations WHERE purchase_document_id = $1`,
		docID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var result []*domain.PurchasePaymentAllocation
	for rows.Next() {
		a := &domain.PurchasePaymentAllocation{}
		if err := rows.Scan(&a.ID, &a.PaymentID, &a.PurchaseDocumentID, &a.Amount, &a.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, a)
	}
	return result, nil
}
