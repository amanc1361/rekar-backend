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

type docRepo struct{ db *pgxpool.Pool }

func NewSalesDocumentRepo(db *pgxpool.Pool) domain.SalesDocumentRepository {
	return &docRepo{db: db}
}

const docCols = `
	id, tenant_id, fiscal_year_id, document_type, document_number, status, document_date, due_date,
	customer_id, warehouse_id, COALESCE(reference, ''), COALESCE(description, ''), parent_document_id,
	subtotal, discount_amount, overall_discount, overall_discount_pct, tax_amount, total_amount, paid_amount,
	journal_entry_id, inventory_doc_id, reversal_journal_entry_id,
	confirmed_at, confirmed_by, voided_at, voided_by, COALESCE(void_reason, ''),
	created_at, created_by, updated_at`

func (r *docRepo) scan(row pgx.Row) (*domain.SalesDocument, error) {
	d := &domain.SalesDocument{}
	err := row.Scan(
		&d.ID, &d.TenantID, &d.FiscalYearID, &d.DocumentType, &d.DocumentNumber,
		&d.Status, &d.DocumentDate, &d.DueDate,
		&d.CustomerID, &d.WarehouseID, &d.Reference, &d.Description, &d.ParentDocumentID,
		&d.Subtotal, &d.DiscountAmount, &d.OverallDiscount, &d.OverallDiscountPct, &d.TaxAmount, &d.TotalAmount, &d.PaidAmount,
		&d.JournalEntryID, &d.InventoryDocID, &d.ReversalJournalEntryID,
		&d.ConfirmedAt, &d.ConfirmedBy, &d.VoidedAt, &d.VoidedBy, &d.VoidReason,
		&d.CreatedAt, &d.CreatedBy, &d.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (r *docRepo) Create(ctx context.Context, doc *domain.SalesDocument) (*domain.SalesDocument, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
		INSERT INTO sales_documents
		  (tenant_id, fiscal_year_id, document_type, document_number, status, document_date, due_date,
		   customer_id, warehouse_id, reference, description, parent_document_id,
		   subtotal, discount_amount, overall_discount, overall_discount_pct, tax_amount, total_amount, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		RETURNING `+docCols,
		doc.TenantID, doc.FiscalYearID, doc.DocumentType, doc.DocumentNumber, doc.Status,
		doc.DocumentDate, doc.DueDate,
		doc.CustomerID, doc.WarehouseID, doc.Reference, doc.Description, doc.ParentDocumentID,
		doc.Subtotal, doc.DiscountAmount, doc.OverallDiscount, doc.OverallDiscountPct, doc.TaxAmount, doc.TotalAmount,
		doc.CreatedBy,
	)
	created, err := r.scan(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	created.Lines = make([]*domain.SalesDocumentLine, 0, len(doc.Lines))
	for _, line := range doc.Lines {
		var lineID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO sales_document_lines
			  (document_id, line_no, product_id, quantity, unit_price,
			   discount_pct, discount_amount, tax_rate, tax_amount,
			   line_subtotal, line_total, description)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`,
			created.ID, line.LineNo, line.ProductID,
			line.Quantity, line.UnitPrice,
			line.DiscountPct, line.DiscountAmount,
			line.TaxRate, line.TaxAmount,
			line.LineSubtotal, line.LineTotal, line.Description,
		).Scan(&lineID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		line.ID = lineID
		line.DocumentID = created.ID
		created.Lines = append(created.Lines, line)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return created, nil
}

func (r *docRepo) Update(ctx context.Context, doc *domain.SalesDocument) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		UPDATE sales_documents
		SET document_date = $1, due_date = $2, customer_id = $3, warehouse_id = $4,
		    reference = $5, description = $6, parent_document_id = $7,
		    subtotal = $8, discount_amount = $9, overall_discount = $10, overall_discount_pct = $11,
		    tax_amount = $12, total_amount = $13, updated_at = NOW()
		WHERE id = $14 AND tenant_id = $15 AND status = 'draft'`,
		doc.DocumentDate, doc.DueDate, doc.CustomerID, doc.WarehouseID,
		doc.Reference, doc.Description, doc.ParentDocumentID,
		doc.Subtotal, doc.DiscountAmount, doc.OverallDiscount, doc.OverallDiscountPct,
		doc.TaxAmount, doc.TotalAmount,
		doc.ID, doc.TenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	_, err = tx.Exec(ctx, `DELETE FROM sales_document_lines WHERE document_id = $1`, doc.ID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	for _, line := range doc.Lines {
		_, err = tx.Exec(ctx, `
			INSERT INTO sales_document_lines
			  (document_id, line_no, product_id, quantity, unit_price,
			   discount_pct, discount_amount, tax_rate, tax_amount,
			   line_subtotal, line_total, description)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			doc.ID, line.LineNo, line.ProductID,
			line.Quantity, line.UnitPrice,
			line.DiscountPct, line.DiscountAmount,
			line.TaxRate, line.TaxAmount,
			line.LineSubtotal, line.LineTotal, line.Description,
		)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

func (r *docRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM sales_documents WHERE id = $1 AND tenant_id = $2 AND status = 'draft'`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CANNOT_DELETE",
			"document not found or cannot be deleted (only draft is deletable)", 400)
	}
	return nil
}

func (r *docRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesDocument, error) {
	row := r.db.QueryRow(ctx, `SELECT `+docCols+` FROM sales_documents WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	d, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("DOCUMENT_NOT_FOUND", "document not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// Load lines
	lineRows, err := r.db.Query(ctx, `
		SELECT id, document_id, line_no, product_id, quantity, unit_price,
		       discount_pct, discount_amount, tax_rate, tax_amount,
		       line_subtotal, line_total, COALESCE(description, '')
		FROM sales_document_lines WHERE document_id = $1 ORDER BY line_no`, id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer lineRows.Close()
	d.Lines = []*domain.SalesDocumentLine{}
	for lineRows.Next() {
		l := &domain.SalesDocumentLine{}
		err := lineRows.Scan(
			&l.ID, &l.DocumentID, &l.LineNo, &l.ProductID,
			&l.Quantity, &l.UnitPrice,
			&l.DiscountPct, &l.DiscountAmount,
			&l.TaxRate, &l.TaxAmount,
			&l.LineSubtotal, &l.LineTotal, &l.Description,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		d.Lines = append(d.Lines, l)
	}
	return d, nil
}

func (r *docRepo) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListSalesDocOptions) ([]*domain.SalesDocument, error) {
	query := `SELECT ` + docCols + ` FROM sales_documents WHERE tenant_id = $1`
	args := []any{tenantID}
	i := 2
	if opts.FiscalYearID != nil {
		query += fmt.Sprintf(" AND fiscal_year_id = $%d", i)
		args = append(args, *opts.FiscalYearID)
		i++
	}
	if opts.DocumentType != nil {
		query += fmt.Sprintf(" AND document_type = $%d", i)
		args = append(args, *opts.DocumentType)
		i++
	}
	if opts.Status != nil {
		query += fmt.Sprintf(" AND status = $%d", i)
		args = append(args, *opts.Status)
		i++
	}
	if opts.CustomerID != nil {
		query += fmt.Sprintf(" AND customer_id = $%d", i)
		args = append(args, *opts.CustomerID)
		i++
	}
	if opts.FromDate != nil {
		query += fmt.Sprintf(" AND document_date >= $%d", i)
		args = append(args, *opts.FromDate)
		i++
	}
	if opts.ToDate != nil {
		query += fmt.Sprintf(" AND document_date <= $%d", i)
		args = append(args, *opts.ToDate)
		i++
	}
	query += " ORDER BY document_date DESC, document_number DESC"
	if opts.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", i, i+1)
		args = append(args, opts.Limit, opts.Offset)
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.SalesDocument{}
	for rows.Next() {
		d, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, d)
	}
	return result, nil
}

func (r *docRepo) NextDocumentNumber(ctx context.Context, tenantID, fyID uuid.UUID, docType domain.SalesDocType) (int, error) {
	var nextNum int
	err := r.db.QueryRow(ctx, `
		INSERT INTO sales_document_sequences (tenant_id, fiscal_year_id, document_type, last_number)
		VALUES ($1, $2, $3, 1)
		ON CONFLICT (tenant_id, fiscal_year_id, document_type)
		DO UPDATE SET last_number = sales_document_sequences.last_number + 1
		RETURNING last_number`,
		tenantID, fyID, docType,
	).Scan(&nextNum)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return nextNum, nil
}

func (r *docRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.SalesDocStatus, byUser uuid.UUID) error {
	var query string
	switch status {
	case domain.SalesStatusConfirmed:
		query = `UPDATE sales_documents SET status = 'confirmed', confirmed_at = NOW(), confirmed_by = $1, updated_at = NOW()
			WHERE id = $2 AND tenant_id = $3 AND status = 'draft'`
	case domain.SalesStatusInvoiced:
		query = `UPDATE sales_documents SET status = 'invoiced', updated_at = NOW()
			WHERE id = $2 AND tenant_id = $3 AND status IN ('draft', 'confirmed')`
	case domain.SalesStatusVoided:
		query = `UPDATE sales_documents SET status = 'voided', voided_at = NOW(), voided_by = $1, updated_at = NOW()
			WHERE id = $2 AND tenant_id = $3 AND status = 'confirmed'`
	default:
		return apperror.New("INVALID_STATUS", "invalid status transition", 400)
	}
	cmd, err := r.db.Exec(ctx, query, byUser, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CANNOT_TRANSITION", "document not found or in invalid state for this transition", 400)
	}
	return nil
}

func (r *docRepo) SetJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE sales_documents SET journal_entry_id = $1 WHERE id = $2 AND tenant_id = $3`,
		journalID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *docRepo) SetReversalJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE sales_documents SET reversal_journal_entry_id = $1 WHERE id = $2 AND tenant_id = $3`,
		journalID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *docRepo) SetInventoryDocID(ctx context.Context, tenantID, id, invDocID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE sales_documents SET inventory_doc_id = $1 WHERE id = $2 AND tenant_id = $3`,
		invDocID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *docRepo) AddPaidAmount(ctx context.Context, tenantID, id uuid.UUID, amount string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE sales_documents SET paid_amount = paid_amount + $1::numeric WHERE id = $2 AND tenant_id = $3`,
		amount, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *docRepo) GetCustomerBalance(ctx context.Context, tenantID, customerID uuid.UUID) (string, string, error) {
	var totalInv, totalPaid string
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(total_amount), 0)::text, COALESCE(SUM(paid_amount), 0)::text
		FROM sales_documents
		WHERE tenant_id = $1 AND customer_id = $2 AND document_type = 'invoice' AND status != 'voided'`,
		tenantID, customerID).Scan(&totalInv, &totalPaid)
	if err != nil {
		return "0", "0", apperror.ErrInternal.Wrap(err)
	}
	return totalInv, totalPaid, nil
}
