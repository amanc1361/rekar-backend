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
	"github.com/shopspring/decimal"
)

type docRepo struct{ db *pgxpool.Pool }

func NewPurchaseDocumentRepo(db *pgxpool.Pool) domain.PurchaseDocumentRepository {
	return &docRepo{db: db}
}

const docCols = `
	id, tenant_id, fiscal_year_id, document_type, document_number, status, document_date, due_date,
	supplier_id, warehouse_id, COALESCE(reference, ''), COALESCE(description, ''), parent_document_id,
	subtotal, discount_amount, overall_discount, overall_discount_pct, tax_amount, total_amount, paid_amount,
	journal_entry_id, inventory_doc_id, reversal_journal_entry_id,
	confirmed_at, confirmed_by, voided_at, voided_by, COALESCE(void_reason, ''),
	created_at, created_by, updated_at`

func (r *docRepo) scan(row pgx.Row) (*domain.PurchaseDocument, error) {
	d := &domain.PurchaseDocument{}
	err := row.Scan(
		&d.ID, &d.TenantID, &d.FiscalYearID, &d.DocumentType, &d.DocumentNumber,
		&d.Status, &d.DocumentDate, &d.DueDate,
		&d.SupplierID, &d.WarehouseID, &d.Reference, &d.Description, &d.ParentDocumentID,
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

func (r *docRepo) loadLines(ctx context.Context, docID uuid.UUID) ([]*domain.PurchaseDocLine, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, document_id, line_no, product_id, COALESCE(description, ''),
		       quantity, unit_price, discount_pct, discount_amount, tax_rate, tax_amount, line_total
		FROM purchase_document_lines WHERE document_id = $1 ORDER BY line_no`, docID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var lines []*domain.PurchaseDocLine
	for rows.Next() {
		l := &domain.PurchaseDocLine{}
		if err := rows.Scan(
			&l.ID, &l.DocumentID, &l.LineNo, &l.ProductID, &l.Description,
			&l.Quantity, &l.UnitPrice, &l.DiscountPct, &l.DiscountAmount,
			&l.TaxRate, &l.TaxAmount, &l.LineTotal,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		lines = append(lines, l)
	}
	return lines, nil
}

func (r *docRepo) Create(ctx context.Context, doc *domain.PurchaseDocument) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
		INSERT INTO purchase_documents
		  (tenant_id, fiscal_year_id, document_type, document_number, status, document_date, due_date,
		   supplier_id, warehouse_id, reference, description, parent_document_id,
		   subtotal, discount_amount, overall_discount, overall_discount_pct, tax_amount, total_amount, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		RETURNING `+docCols,
		doc.TenantID, doc.FiscalYearID, doc.DocumentType, doc.DocumentNumber, doc.Status,
		doc.DocumentDate, doc.DueDate,
		doc.SupplierID, doc.WarehouseID, nullable(doc.Reference), nullable(doc.Description), doc.ParentDocumentID,
		doc.Subtotal, doc.DiscountAmount, doc.OverallDiscount, doc.OverallDiscountPct, doc.TaxAmount, doc.TotalAmount,
		doc.CreatedBy,
	)
	created, err := r.scan(row)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	*doc = *created

	for _, line := range doc.Lines {
		var lineID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO purchase_document_lines
			  (document_id, line_no, product_id, description, quantity, unit_price,
			   discount_pct, discount_amount, tax_rate, tax_amount, line_total)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
			doc.ID, line.LineNo, line.ProductID, nullable(line.Description),
			line.Quantity, line.UnitPrice, line.DiscountPct, line.DiscountAmount,
			line.TaxRate, line.TaxAmount, line.LineTotal,
		).Scan(&lineID)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		line.ID = lineID
		line.DocumentID = doc.ID
	}

	return tx.Commit(ctx)
}

func (r *docRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.PurchaseDocument, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+docCols+` FROM purchase_documents WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	d, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("PURCHASE_DOC_NOT_FOUND", "سند خرید یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	lines, err := r.loadLines(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	d.Lines = lines
	return d, nil
}

func (r *docRepo) List(ctx context.Context, f *domain.ListPurchaseDocsFilter) ([]*domain.PurchaseDocument, int64, error) {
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
	if f.Type != nil {
		where = append(where, fmt.Sprintf("document_type = $%d", argN))
		args = append(args, *f.Type)
		argN++
	}
	if f.Status != nil {
		where = append(where, fmt.Sprintf("status = $%d", argN))
		args = append(args, *f.Status)
		argN++
	}
	if f.SupplierID != nil {
		where = append(where, fmt.Sprintf("supplier_id = $%d", argN))
		args = append(args, *f.SupplierID)
		argN++
	}
	if f.FromDate != nil {
		where = append(where, fmt.Sprintf("document_date >= $%d", argN))
		args = append(args, *f.FromDate)
		argN++
	}
	if f.ToDate != nil {
		where = append(where, fmt.Sprintf("document_date <= $%d", argN))
		args = append(args, *f.ToDate)
		argN++
	}
	if f.Search != "" {
		where = append(where, fmt.Sprintf("(reference ILIKE $%d OR description ILIKE $%d)", argN, argN))
		args = append(args, "%"+f.Search+"%")
		argN++
	}
	whereClause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM purchase_documents WHERE `+whereClause, args...,
	).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	rows, err := r.db.Query(ctx,
		`SELECT `+docCols+` FROM purchase_documents
		 WHERE `+whereClause+`
		 ORDER BY document_date DESC, document_number DESC
		 LIMIT $`+fmt.Sprint(argN)+` OFFSET $`+fmt.Sprint(argN+1), args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var result []*domain.PurchaseDocument
	for rows.Next() {
		d, err := r.scan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, d)
	}
	return result, total, nil
}

func (r *docRepo) Update(ctx context.Context, doc *domain.PurchaseDocument) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		UPDATE purchase_documents
		SET document_date = $1, due_date = $2, supplier_id = $3, warehouse_id = $4,
		    reference = $5, description = $6,
		    subtotal = $7, discount_amount = $8, overall_discount = $9, overall_discount_pct = $10,
		    tax_amount = $11, total_amount = $12, updated_at = NOW()
		WHERE id = $13 AND tenant_id = $14`,
		doc.DocumentDate, doc.DueDate, doc.SupplierID, doc.WarehouseID,
		nullable(doc.Reference), nullable(doc.Description),
		doc.Subtotal, doc.DiscountAmount, doc.OverallDiscount, doc.OverallDiscountPct,
		doc.TaxAmount, doc.TotalAmount,
		doc.ID, doc.TenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM purchase_document_lines WHERE document_id = $1`, doc.ID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	for _, line := range doc.Lines {
		var lineID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO purchase_document_lines
			  (document_id, line_no, product_id, description, quantity, unit_price,
			   discount_pct, discount_amount, tax_rate, tax_amount, line_total)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
			doc.ID, line.LineNo, line.ProductID, nullable(line.Description),
			line.Quantity, line.UnitPrice, line.DiscountPct, line.DiscountAmount,
			line.TaxRate, line.TaxAmount, line.LineTotal,
		).Scan(&lineID)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		line.ID = lineID
	}
	return tx.Commit(ctx)
}

func (r *docRepo) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	res, err := r.db.Exec(ctx,
		`DELETE FROM purchase_documents WHERE id = $1 AND tenant_id = $2 AND status = 'draft'`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if res.RowsAffected() == 0 {
		return apperror.New("PURCHASE_DOC_NOT_DELETABLE", "سند یافت نشد یا در وضعیت پیش‌نویس نیست", 409)
	}
	return nil
}

func (r *docRepo) NextNumber(ctx context.Context, tenantID, fyID uuid.UUID, docType domain.PurchaseDocType) (int, error) {
	var max int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(document_number), 0)
		FROM purchase_documents
		WHERE tenant_id = $1 AND fiscal_year_id = $2 AND document_type = $3`,
		tenantID, fyID, docType,
	).Scan(&max)
	if err != nil {
		return 1, nil
	}
	return max + 1, nil
}

func (r *docRepo) MarkConfirmed(ctx context.Context, id uuid.UUID, by uuid.UUID, journalID, invDocID *uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE purchase_documents
		SET status = 'confirmed', confirmed_at = NOW(), confirmed_by = $1,
		    journal_entry_id = $2, inventory_doc_id = $3
		WHERE id = $4 AND status = 'draft'`,
		by, journalID, invDocID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *docRepo) MarkVoided(ctx context.Context, id uuid.UUID, by uuid.UUID, reason string, reversalJournalID *uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE purchase_documents
		SET status = 'voided', voided_at = NOW(), voided_by = $1,
		    void_reason = $2, reversal_journal_entry_id = $3
		WHERE id = $4`,
		by, nullable(reason), reversalJournalID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *docRepo) MarkInvoiced(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE purchase_documents SET status = 'invoiced' WHERE id = $1`, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *docRepo) AddPayment(ctx context.Context, id uuid.UUID, amount decimal.Decimal) error {
	_, err := r.db.Exec(ctx,
		`UPDATE purchase_documents SET paid_amount = paid_amount + $1 WHERE id = $2`,
		amount, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *docRepo) SubtractPayment(ctx context.Context, id uuid.UUID, amount decimal.Decimal) error {
	_, err := r.db.Exec(ctx,
		`UPDATE purchase_documents SET paid_amount = GREATEST(0, paid_amount - $1) WHERE id = $2`,
		amount, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ListOutstandingBySupplier — فاکتورهای باز (total_amount > paid_amount) یک تأمین‌کننده
func (r *docRepo) ListOutstandingBySupplier(
	ctx context.Context, tenantID, supplierID uuid.UUID,
) ([]*domain.OutstandingPurchaseInvoice, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, document_number, document_date, total_amount, paid_amount
		FROM purchase_documents
		WHERE tenant_id = $1 AND supplier_id = $2
		  AND status NOT IN ('voided', 'draft')
		  AND total_amount > paid_amount
		ORDER BY document_date ASC, document_number ASC`,
		tenantID, supplierID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*domain.OutstandingPurchaseInvoice{}
	for rows.Next() {
		var inv domain.OutstandingPurchaseInvoice
		if err := rows.Scan(&inv.ID, &inv.DocumentNumber, &inv.DocumentDate, &inv.TotalAmount, &inv.PaidAmount); err != nil {
			return nil, err
		}
		inv.Remaining = inv.TotalAmount.Sub(inv.PaidAmount)
		out = append(out, &inv)
	}
	return out, rows.Err()
}
