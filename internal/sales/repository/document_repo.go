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
	"github.com/shopspring/decimal"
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
	created_at, created_by, updated_at,
	price_list_id, COALESCE(doc_discount_type, ''), COALESCE(doc_discount_value, 0), COALESCE(doc_discount_amount, 0),
	coupon_id, COALESCE(coupon_discount_amount, 0), COALESCE(total_discount_amount, 0),
	sales_agent_id, COALESCE(agent_role_snapshot, ''),
	COALESCE(settlement_method, 'credit'), settlement_account_id, auto_payment_id`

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
		&d.PriceListID, &d.DocDiscountType, &d.DocDiscountValue, &d.DocDiscountAmount,
		&d.CouponID, &d.CouponDiscountAmount, &d.TotalDiscountAmount,
		&d.SalesAgentID, &d.AgentRoleSnapshot,
		&d.SettlementMethod, &d.SettlementAccountID, &d.AutoPaymentID,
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
		   subtotal, discount_amount, overall_discount, overall_discount_pct, tax_amount, total_amount, created_by,
		   price_list_id, doc_discount_type, doc_discount_value, doc_discount_amount,
		   coupon_id, coupon_discount_amount, total_discount_amount,
		   sales_agent_id, agent_role_snapshot, settlement_method, settlement_account_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,
		        $20, NULLIF($21,''), $22, $23, $24, $25, $26,
		        $27, NULLIF($28,''), COALESCE(NULLIF($29,''),'credit'), $30)
		RETURNING `+docCols,
		doc.TenantID, doc.FiscalYearID, doc.DocumentType, doc.DocumentNumber, doc.Status,
		doc.DocumentDate, doc.DueDate,
		doc.CustomerID, doc.WarehouseID, doc.Reference, doc.Description, doc.ParentDocumentID,
		doc.Subtotal, doc.DiscountAmount, doc.OverallDiscount, doc.OverallDiscountPct, doc.TaxAmount, doc.TotalAmount,
		doc.CreatedBy,
		doc.PriceListID, doc.DocDiscountType, doc.DocDiscountValue, doc.DocDiscountAmount,
		doc.CouponID, doc.CouponDiscountAmount, doc.TotalDiscountAmount,
		doc.SalesAgentID, doc.AgentRoleSnapshot,
		string(doc.SettlementMethod), doc.SettlementAccountID,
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
			   line_subtotal, line_total, description,
			   base_unit_price, item_discount_type, item_discount_value, item_discount_amount,
			   unit_name, unit_quantity, conversion_factor, options_snapshot, options_summary)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NULLIF($14,''),$15,$16,$17,$18,$19,NULLIF($20,'')::jsonb,$21) RETURNING id`,
			created.ID, line.LineNo, line.ProductID,
			line.Quantity, line.UnitPrice,
			line.DiscountPct, line.DiscountAmount,
			line.TaxRate, line.TaxAmount,
			line.LineSubtotal, line.LineTotal, line.Description,
			line.BaseUnitPrice, line.ItemDiscountType, line.ItemDiscountValue, line.ItemDiscountAmount,
			line.UnitName, defaultUnitQty(line.UnitQuantity, line.Quantity), defaultFactor(line.ConversionFactor),
			line.OptionsSnapshot, line.OptionsSummary,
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
		    tax_amount = $12, total_amount = $13,
		    price_list_id = $14, doc_discount_type = NULLIF($15,''), doc_discount_value = $16, doc_discount_amount = $17,
		    coupon_id = $18, coupon_discount_amount = $19, total_discount_amount = $20,
		    sales_agent_id = $21, agent_role_snapshot = NULLIF($22,''),
		    updated_at = NOW()
		WHERE id = $23 AND tenant_id = $24 AND status = 'draft'`,
		doc.DocumentDate, doc.DueDate, doc.CustomerID, doc.WarehouseID,
		doc.Reference, doc.Description, doc.ParentDocumentID,
		doc.Subtotal, doc.DiscountAmount, doc.OverallDiscount, doc.OverallDiscountPct,
		doc.TaxAmount, doc.TotalAmount,
		doc.PriceListID, doc.DocDiscountType, doc.DocDiscountValue, doc.DocDiscountAmount,
		doc.CouponID, doc.CouponDiscountAmount, doc.TotalDiscountAmount,
		doc.SalesAgentID, doc.AgentRoleSnapshot,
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
			   line_subtotal, line_total, description,
			   base_unit_price, item_discount_type, item_discount_value, item_discount_amount,
			   unit_name, unit_quantity, conversion_factor, options_snapshot, options_summary)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NULLIF($14,''),$15,$16,$17,$18,$19,NULLIF($20,'')::jsonb,$21)`,
			doc.ID, line.LineNo, line.ProductID,
			line.Quantity, line.UnitPrice,
			line.DiscountPct, line.DiscountAmount,
			line.TaxRate, line.TaxAmount,
			line.LineSubtotal, line.LineTotal, line.Description,
			line.BaseUnitPrice, line.ItemDiscountType, line.ItemDiscountValue, line.ItemDiscountAmount,
			line.UnitName, defaultUnitQty(line.UnitQuantity, line.Quantity), defaultFactor(line.ConversionFactor),
			line.OptionsSnapshot, line.OptionsSummary,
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
			"سند یافت نشد یا قابل حذف نیست (فقط پیش‌نویس قابل حذف است)", 400)
	}
	return nil
}

func (r *docRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesDocument, error) {
	row := r.db.QueryRow(ctx, `SELECT `+docCols+` FROM sales_documents WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	d, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("DOCUMENT_NOT_FOUND", "سند یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// Load lines
	lineRows, err := r.db.Query(ctx, `
		SELECT id, document_id, line_no, product_id, quantity, unit_price,
		       discount_pct, discount_amount, tax_rate, tax_amount,
		       line_subtotal, line_total, COALESCE(description, ''),
		       COALESCE(base_unit_price, 0), COALESCE(item_discount_type, ''),
		       COALESCE(item_discount_value, 0), COALESCE(item_discount_amount, 0),
		       COALESCE(unit_name, ''), COALESCE(unit_quantity, 0), COALESCE(conversion_factor, 1),
		       COALESCE(options_snapshot::text, ''), COALESCE(options_summary, '')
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
			&l.BaseUnitPrice, &l.ItemDiscountType,
			&l.ItemDiscountValue, &l.ItemDiscountAmount,
			&l.UnitName, &l.UnitQuantity, &l.ConversionFactor,
			&l.OptionsSnapshot, &l.OptionsSummary,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		d.Lines = append(d.Lines, l)
	}
	return d, nil
}

func (r *docRepo) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListSalesDocOptions) ([]*domain.SalesDocument, int64, error) {
	where := ` WHERE tenant_id = $1`
	args := []any{tenantID}
	i := 2
	if opts.FiscalYearID != nil {
		where += fmt.Sprintf(" AND fiscal_year_id = $%d", i)
		args = append(args, *opts.FiscalYearID)
		i++
	}
	if opts.DocumentType != nil {
		where += fmt.Sprintf(" AND document_type = $%d", i)
		args = append(args, *opts.DocumentType)
		i++
	}
	if opts.Status != nil {
		where += fmt.Sprintf(" AND status = $%d", i)
		args = append(args, *opts.Status)
		i++
	}
	if opts.CustomerID != nil {
		where += fmt.Sprintf(" AND customer_id = $%d", i)
		args = append(args, *opts.CustomerID)
		i++
	}
	if opts.SalesAgentID != nil {
		where += fmt.Sprintf(" AND sales_agent_id = $%d", i)
		args = append(args, *opts.SalesAgentID)
		i++
	}
	if opts.FromDate != nil {
		where += fmt.Sprintf(" AND document_date >= $%d", i)
		args = append(args, *opts.FromDate)
		i++
	}
	if opts.ToDate != nil {
		where += fmt.Sprintf(" AND document_date <= $%d", i)
		args = append(args, *opts.ToDate)
		i++
	}

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM sales_documents"+where, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	query := `SELECT ` + docCols + ` FROM sales_documents` + where +
		" ORDER BY document_date DESC, document_number DESC"
	if opts.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", i, i+1)
		args = append(args, opts.Limit, opts.Offset)
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.SalesDocument{}
	for rows.Next() {
		d, err := r.scan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, d)
	}
	return result, total, nil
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
		return apperror.New("INVALID_STATUS", "تغییر وضعیت نامعتبر است", 400)
	}
	cmd, err := r.db.Exec(ctx, query, byUser, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CANNOT_TRANSITION", "سند یافت نشد یا در وضعیت مجاز برای این تغییر نیست", 400)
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

// ── Phase 2: Returns ──────────────────────────────────────────────

// SumReturnsByInvoice — مجموع quantity برگشتی per product برای یک فاکتور
// (با احتساب فقط return های confirmed، نه voided)
func (r *docRepo) SumReturnsByInvoice(
	ctx context.Context, tenantID, invoiceID uuid.UUID,
) (map[uuid.UUID]decimal.Decimal, error) {
	rows, err := r.db.Query(ctx, `
		SELECT sdl.product_id, COALESCE(SUM(sdl.quantity), 0)::text
		FROM sales_documents sd
		JOIN sales_document_lines sdl ON sdl.document_id = sd.id
		WHERE sd.tenant_id = $1
		  AND sd.parent_document_id = $2
		  AND sd.document_type = 'return'
		  AND sd.status != 'voided'
		GROUP BY sdl.product_id`,
		tenantID, invoiceID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := map[uuid.UUID]decimal.Decimal{}
	for rows.Next() {
		var pid uuid.UUID
		var qtyStr string
		if err := rows.Scan(&pid, &qtyStr); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		v, _ := decimal.NewFromString(qtyStr)
		result[pid] = v
	}
	return result, nil
}

// ListReturnsByInvoice — فهرست همه return های مرتبط با یک فاکتور
func (r *docRepo) ListReturnsByInvoice(
	ctx context.Context, tenantID, invoiceID uuid.UUID,
) ([]*domain.SalesDocument, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+docCols+` FROM sales_documents
		 WHERE tenant_id = $1 AND parent_document_id = $2 AND document_type = 'return'
		 ORDER BY document_number DESC`,
		tenantID, invoiceID)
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

// ── Phase 3.1: Sales Document Agents (split commission persistence) ──

// ReplaceDocumentAgents — همه‌ی agents مرتبط با یک سند را با لیست جدید جایگزین می‌کند.
// اگر primaryAgentID داده شده باشد، آن agent با is_primary=true ست می‌شود.
func (r *docRepo) ReplaceDocumentAgents(
	ctx context.Context, tenantID, docID uuid.UUID,
	shares []domain.CommissionShare, primaryAgentID *uuid.UUID,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	// delete existing
	if _, err := tx.Exec(ctx,
		`DELETE FROM sales_document_agents WHERE sales_document_id=$1 AND tenant_id=$2`,
		docID, tenantID,
	); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// insert new
	for _, s := range shares {
		isPrimary := primaryAgentID != nil && s.AgentID == *primaryAgentID
		if _, err := tx.Exec(ctx, `
			INSERT INTO sales_document_agents
			  (tenant_id, sales_document_id, agent_id, share_percent, is_primary)
			VALUES ($1, $2, $3, $4, $5)`,
			tenantID, docID, s.AgentID, s.SharePercent, isPrimary,
		); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ListDocumentAgents — همه‌ی agents مرتبط با یک سند را با نام و کد برمی‌گرداند
func (r *docRepo) ListDocumentAgents(
	ctx context.Context, tenantID, docID uuid.UUID,
) ([]*domain.SalesDocumentAgent, error) {
	rows, err := r.db.Query(ctx, `
		SELECT sda.id, sda.tenant_id, sda.sales_document_id, sda.agent_id,
		       sda.share_percent, sda.is_primary, COALESCE(sda.notes, ''),
		       sda.created_at,
		       COALESCE(sa.full_name, ''), COALESCE(sa.code, ''), COALESCE(sa.agent_type, '')
		FROM sales_document_agents sda
		LEFT JOIN sales_agents sa ON sa.id = sda.agent_id
		WHERE sda.tenant_id=$1 AND sda.sales_document_id=$2
		ORDER BY sda.is_primary DESC, sa.full_name`,
		tenantID, docID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.SalesDocumentAgent{}
	for rows.Next() {
		da := &domain.SalesDocumentAgent{}
		err := rows.Scan(
			&da.ID, &da.TenantID, &da.SalesDocumentID, &da.AgentID,
			&da.SharePercent, &da.IsPrimary, &da.Notes,
			&da.CreatedAt,
			&da.AgentName, &da.AgentCode, &da.AgentType,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, da)
	}
	return result, nil
}

// SetSignature — Phase 4.5: ذخیره امضای دیجیتال مشتری
// dataURL: base64 PNG (مثل "data:image/png;base64,...")
func (r *docRepo) SetSignature(
	ctx context.Context, tenantID, id uuid.UUID, dataURL string,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE sales_documents SET
			signature_data_url = NULLIF($1, ''),
			signed_at = NOW(),
			updated_at = NOW()
		WHERE tenant_id = $2 AND id = $3`,
		dataURL, tenantID, id,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("DOCUMENT_NOT_FOUND", "سند یافت نشد", 404)
	}
	return nil
}

// ListOutstandingByCustomer — فاکتورهای باز (total_amount > paid_amount) یک مشتری
func (r *docRepo) ListOutstandingByCustomer(
	ctx context.Context, tenantID, customerID uuid.UUID,
) ([]*domain.OutstandingInvoice, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, document_number, document_date, total_amount, paid_amount
		FROM sales_documents
		WHERE tenant_id = $1 AND customer_id = $2
		  AND status NOT IN ('voided', 'draft')
		  AND total_amount > paid_amount
		ORDER BY document_date ASC, document_number ASC`,
		tenantID, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*domain.OutstandingInvoice{}
	for rows.Next() {
		var inv domain.OutstandingInvoice
		if err := rows.Scan(&inv.ID, &inv.DocumentNumber, &inv.DocumentDate, &inv.TotalAmount, &inv.PaidAmount); err != nil {
			return nil, err
		}
		inv.Remaining = inv.TotalAmount.Sub(inv.PaidAmount)
		out = append(out, &inv)
	}
	return out, rows.Err()
}


// defaultFactor — اگر ضریب صفر/منفی باشد، ۱ برمی‌گرداند.
func defaultFactor(f decimal.Decimal) decimal.Decimal {
	if f.LessThanOrEqual(decimal.Zero) {
		return decimal.NewFromInt(1)
	}
	return f
}

// defaultUnitQty — اگر unit_quantity ست نشده باشد، از quantity پایه استفاده می‌کند.
func defaultUnitQty(unitQty, baseQty decimal.Decimal) decimal.Decimal {
	if unitQty.LessThanOrEqual(decimal.Zero) {
		return baseQty
	}
	return unitQty
}


// SetAutoPayment — ثبت شناسه‌ی پرداخت خودکار (تسویه‌ی نقدی/کارت هنگام تأیید)
func (r *docRepo) SetAutoPayment(ctx context.Context, tenantID, id, paymentID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE sales_documents SET auto_payment_id = $1 WHERE id = $2 AND tenant_id = $3`,
		paymentID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
