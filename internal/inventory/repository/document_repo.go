package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type documentRepo struct{ db *pgxpool.Pool }

func NewDocumentRepo(db *pgxpool.Pool) domain.DocumentRepository {
	return &documentRepo{db: db}
}

const docCols = `
	id, tenant_id, fiscal_year_id, document_type, document_number, status, document_date,
	source_warehouse_id, destination_warehouse_id,
	COALESCE(reference, ''), counterparty_id, counterparty_account_id, COALESCE(description, ''),
	journal_entry_id, reversal_journal_entry_id, confirmed_at, confirmed_by, voided_at, voided_by, COALESCE(void_reason, ''),
	created_at, created_by, updated_at`

func (r *documentRepo) scanDoc(row pgx.Row) (*domain.InventoryDocument, error) {
	d := &domain.InventoryDocument{}
	err := row.Scan(
		&d.ID, &d.TenantID, &d.FiscalYearID, &d.DocumentType, &d.DocumentNumber,
		&d.Status, &d.DocumentDate,
		&d.SourceWarehouseID, &d.DestinationWarehouseID,
		&d.Reference, &d.CounterpartyID, &d.CounterpartyAccountID, &d.Description,
		&d.JournalEntryID, &d.ReversalJournalEntryID,
		&d.ConfirmedAt, &d.ConfirmedBy,
		&d.VoidedAt, &d.VoidedBy, &d.VoidReason,
		&d.CreatedAt, &d.CreatedBy, &d.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (r *documentRepo) Create(ctx context.Context, doc *domain.InventoryDocument) (*domain.InventoryDocument, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Header
	row := tx.QueryRow(ctx, `
		INSERT INTO inventory_documents
		  (tenant_id, fiscal_year_id, document_type, document_number, status, document_date,
		   source_warehouse_id, destination_warehouse_id, reference, counterparty_id,
		   counterparty_account_id, description, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING `+docCols,
		doc.TenantID, doc.FiscalYearID, doc.DocumentType, doc.DocumentNumber, doc.Status,
		doc.DocumentDate, doc.SourceWarehouseID, doc.DestinationWarehouseID,
		doc.Reference, doc.CounterpartyID, doc.CounterpartyAccountID, doc.Description, doc.CreatedBy)
	created, err := r.scanDoc(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// Lines
	created.Lines = make([]*domain.DocumentLine, 0, len(doc.Lines))
	for _, line := range doc.Lines {
		var lineID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO inventory_document_lines
			  (document_id, line_no, variant_id, quantity, unit_cost, total_cost, description)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			created.ID, line.LineNo, line.VariantID, line.Quantity,
			line.UnitCost, line.TotalCost, line.Description,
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

func (r *documentRepo) Update(ctx context.Context, doc *domain.InventoryDocument) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Update header
	_, err = tx.Exec(ctx, `
		UPDATE inventory_documents
		SET document_date = $1, source_warehouse_id = $2, destination_warehouse_id = $3,
		    reference = $4, counterparty_id = $5, counterparty_account_id = $6,
		    description = $7, updated_at = NOW()
		WHERE id = $8 AND tenant_id = $9 AND status = 'draft'`,
		doc.DocumentDate, doc.SourceWarehouseID, doc.DestinationWarehouseID,
		doc.Reference, doc.CounterpartyID, doc.CounterpartyAccountID, doc.Description,
		doc.ID, doc.TenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// Delete existing lines + re-insert
	_, err = tx.Exec(ctx, `DELETE FROM inventory_document_lines WHERE document_id = $1`, doc.ID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	for _, line := range doc.Lines {
		_, err = tx.Exec(ctx, `
			INSERT INTO inventory_document_lines (document_id, line_no, variant_id, quantity, unit_cost, total_cost, description)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			doc.ID, line.LineNo, line.VariantID, line.Quantity, line.UnitCost, line.TotalCost, line.Description)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

func (r *documentRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// فقط drafts قابل حذف هستند
	cmd, err := r.db.Exec(ctx, `
		DELETE FROM inventory_documents
		WHERE id = $1 AND tenant_id = $2 AND status = 'draft'`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CANNOT_DELETE",
			"سند یافت نشد یا قابل حذف نیست (فقط پیش‌نویس‌ها قابل حذف هستند)", 400)
	}
	return nil
}

func (r *documentRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.InventoryDocument, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+docCols+` FROM inventory_documents WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	d, err := r.scanDoc(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("DOCUMENT_NOT_FOUND", "سند یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// Load lines
	lineRows, err := r.db.Query(ctx, `
		SELECT l.id, l.document_id, l.line_no, l.variant_id, l.quantity, l.unit_cost, l.total_cost, COALESCE(l.description, ''),
		       COALESCE(c.code, ''), COALESCE(c.display_name, ''), COALESCE(c.base_unit, '')
		FROM inventory_document_lines l LEFT JOIN variant_catalog c ON c.variant_id = l.variant_id
		WHERE l.document_id = $1 ORDER BY l.line_no`, id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer lineRows.Close()
	d.Lines = []*domain.DocumentLine{}
	for lineRows.Next() {
		l := &domain.DocumentLine{}
		err := lineRows.Scan(&l.ID, &l.DocumentID, &l.LineNo, &l.VariantID, &l.Quantity, &l.UnitCost, &l.TotalCost, &l.Description,
			&l.ProductCode, &l.ProductName, &l.BaseUnit)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		d.Lines = append(d.Lines, l)
	}
	return d, nil
}

func (r *documentRepo) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListDocumentOptions) ([]*domain.InventoryDocument, error) {
	query := `SELECT ` + docCols + ` FROM inventory_documents WHERE tenant_id = $1`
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
	if opts.WarehouseID != nil {
		query += fmt.Sprintf(" AND (source_warehouse_id = $%d OR destination_warehouse_id = $%d)", i, i)
		args = append(args, *opts.WarehouseID)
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
	result := []*domain.InventoryDocument{}
	for rows.Next() {
		d, err := r.scanDoc(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, d)
	}
	return result, nil
}

func (r *documentRepo) NextDocumentNumber(ctx context.Context, tenantID, fyID uuid.UUID, docType domain.InvDocType) (int, error) {
	// Atomic via INSERT ... ON CONFLICT
	var nextNum int
	err := r.db.QueryRow(ctx, `
		INSERT INTO inv_document_sequences (tenant_id, fiscal_year_id, document_type, last_number)
		VALUES ($1, $2, $3, 1)
		ON CONFLICT (tenant_id, fiscal_year_id, document_type)
		DO UPDATE SET last_number = inv_document_sequences.last_number + 1
		RETURNING last_number`,
		tenantID, fyID, docType,
	).Scan(&nextNum)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return nextNum, nil
}

func (r *documentRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.InvDocStatus, byUser uuid.UUID) error {
	var query string
	switch status {
	case domain.DocStatusConfirmed:
		query = `UPDATE inventory_documents
			SET status = 'confirmed', confirmed_at = NOW(), confirmed_by = $1, updated_at = NOW()
			WHERE id = $2 AND tenant_id = $3 AND status = 'draft'`
	case domain.DocStatusVoided:
		query = `UPDATE inventory_documents
			SET status = 'voided', voided_at = NOW(), voided_by = $1, updated_at = NOW()
			WHERE id = $2 AND tenant_id = $3 AND status = 'confirmed'`
	default:
		return apperror.New("INVALID_STATUS", "تغییر وضعیت نامعتبر است", 400)
	}
	cmd, err := r.db.Exec(ctx, query, byUser, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CANNOT_TRANSITION",
			"سند یافت نشد یا در وضعیت مجاز برای این تغییر نیست", 400)
	}
	return nil
}

func (r *documentRepo) SetJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE inventory_documents SET journal_entry_id = $1 WHERE id = $2 AND tenant_id = $3`,
		journalID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *documentRepo) SetReversalJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE inventory_documents SET reversal_journal_entry_id = $1 WHERE id = $2 AND tenant_id = $3`,
		journalID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
