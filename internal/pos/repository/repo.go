package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/pos/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) domain.Repository {
	return &repo{db: db}
}

// ════════════════════════════════════════════════════════════════
// Devices
// ════════════════════════════════════════════════════════════════

const deviceCols = `
	d.id, d.tenant_id, d.name, COALESCE(d.terminal_id,''), COALESCE(d.merchant_id,''),
	COALESCE(d.bank_name,''), d.bank_account_id, d.receivable_account_id,
	d.floating_sub_id, d.is_active, COALESCE(d.notes,''),
	d.created_at, d.created_by, d.updated_at,
	COALESCE(ba.bank_name || ' - ' || ba.account_number, ''),
	COALESCE(la.code || ' - ' || la.name, ''),
	COALESCE(fs.name, '')
`

func scanDevice(row pgx.Row) (*domain.Device, error) {
	d := &domain.Device{}
	err := row.Scan(
		&d.ID, &d.TenantID, &d.Name, &d.TerminalID, &d.MerchantID,
		&d.BankName, &d.BankAccountID, &d.ReceivableAccountID,
		&d.FloatingSubID, &d.IsActive, &d.Notes,
		&d.CreatedAt, &d.CreatedBy, &d.UpdatedAt,
		&d.BankAccountName, &d.ReceivableAccountName, &d.FloatingSubName,
	)
	return d, err
}

func (r *repo) CreateDevice(
	ctx context.Context, in *domain.CreateDeviceInput,
) (*domain.Device, error) {
	row := r.db.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO pos_devices
			  (tenant_id, name, terminal_id, merchant_id, bank_name,
			   bank_account_id, receivable_account_id, is_active, notes, created_by)
			VALUES ($1, $2, NULLIF($3,''), NULLIF($4,''), NULLIF($5,''),
			        $6, $7, $8, $9, $10)
			RETURNING *
		)
		SELECT `+deviceCols+`
		FROM ins d
		LEFT JOIN cash_accounts ba ON ba.id = d.bank_account_id
		LEFT JOIN ledger_accounts la ON la.id = d.receivable_account_id
		LEFT JOIN floating_subs fs ON fs.id = d.floating_sub_id`,
		in.TenantID, in.Name, in.TerminalID, in.MerchantID, in.BankName,
		in.BankAccountID, in.ReceivableAccountID, in.IsActive, in.Notes, in.CreatedBy,
	)
	d, err := scanDevice(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_DEVICE",
				"دستگاهی با این نام یا شناسه قبلاً ثبت شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (r *repo) GetDevice(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Device, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+deviceCols+`
		 FROM pos_devices d
		 LEFT JOIN cash_accounts ba ON ba.id = d.bank_account_id
		 LEFT JOIN ledger_accounts la ON la.id = d.receivable_account_id
		 LEFT JOIN floating_subs fs ON fs.id = d.floating_sub_id
		 WHERE d.id=$1 AND d.tenant_id=$2`,
		id, tenantID)
	d, err := scanDevice(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("DEVICE_NOT_FOUND", "دستگاه POS یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (r *repo) UpdateDevice(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateDeviceInput,
) (*domain.Device, error) {
	_, err := r.db.Exec(ctx, `
		UPDATE pos_devices SET
			name=$1, terminal_id=NULLIF($2,''), merchant_id=NULLIF($3,''),
			bank_name=NULLIF($4,''), bank_account_id=$5, receivable_account_id=$6,
			is_active=$7, notes=$8, updated_at=NOW()
		WHERE id=$9 AND tenant_id=$10`,
		in.Name, in.TerminalID, in.MerchantID, in.BankName,
		in.BankAccountID, in.ReceivableAccountID, in.IsActive, in.Notes,
		id, tenantID,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_DEVICE",
				"دستگاه دیگری با این نام/شناسه وجود دارد", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetDevice(ctx, tenantID, id)
}

func (r *repo) DeleteDevice(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک می‌کنیم آیا تراکنش دارد
	var n int
	_ = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pos_transactions WHERE device_id=$1 AND tenant_id=$2`,
		id, tenantID,
	).Scan(&n)
	if n > 0 {
		return apperror.New("DEVICE_HAS_TRANSACTIONS",
			"این دستگاه دارای تراکنش است و قابل حذف نیست. می‌توانید آن را غیرفعال کنید.", 409)
	}
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM pos_devices WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("DEVICE_NOT_FOUND", "دستگاه یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListDevices(
	ctx context.Context, tenantID uuid.UUID, onlyActive bool,
) ([]*domain.Device, error) {
	q := `SELECT ` + deviceCols + `
		FROM pos_devices d
		LEFT JOIN cash_accounts ba ON ba.id = d.bank_account_id
		LEFT JOIN ledger_accounts la ON la.id = d.receivable_account_id
		LEFT JOIN floating_subs fs ON fs.id = d.floating_sub_id
		WHERE d.tenant_id = $1`
	if onlyActive {
		q += ` AND d.is_active = TRUE`
	}
	q += ` ORDER BY d.is_active DESC, d.name`

	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, d)
	}
	return result, nil
}

func (r *repo) UpdateDeviceFloatingSub(
	ctx context.Context, tenantID, id, subID uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE pos_devices SET floating_sub_id=$1 WHERE id=$2 AND tenant_id=$3`,
		subID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// Transactions
// ════════════════════════════════════════════════════════════════

const txCols = `
	t.id, t.tenant_id, t.fiscal_year_id, t.device_id,
	t.transaction_date, t.transaction_time,
	t.amount, t.currency_code,
	COALESCE(t.reference_number,''), COALESCE(t.terminal_ref,''), COALESCE(t.card_mask,''),
	t.status, t.related_invoice_id, COALESCE(t.related_invoice_type,''),
	t.related_customer_id,
	t.journal_entry_id, t.reversal_journal_entry_id, t.settlement_id,
	t.imported_from, t.import_batch_id,
	COALESCE(t.description,''), COALESCE(t.notes,''),
	t.created_at, t.created_by, t.updated_at,
	COALESCE(d.name, ''),
	COALESCE(fs.name, ''),
	COALESCE(je.document_number, 0)
`

func scanTransaction(row pgx.Row) (*domain.Transaction, error) {
	t := &domain.Transaction{}
	var status, imported, invoiceType string
	err := row.Scan(
		&t.ID, &t.TenantID, &t.FiscalYearID, &t.DeviceID,
		&t.TransactionDate, &t.TransactionTime,
		&t.Amount, &t.CurrencyCode,
		&t.ReferenceNumber, &t.TerminalRef, &t.CardMask,
		&status, &t.RelatedInvoiceID, &invoiceType,
		&t.RelatedCustomerID,
		&t.JournalEntryID, &t.ReversalJournalEntryID, &t.SettlementID,
		&imported, &t.ImportBatchID,
		&t.Description, &t.Notes,
		&t.CreatedAt, &t.CreatedBy, &t.UpdatedAt,
		&t.DeviceName, &t.CustomerName, &t.DocumentNumber,
	)
	if err != nil {
		return nil, err
	}
	t.Status = domain.TransactionStatus(status)
	t.ImportedFrom = domain.ImportSource(imported)
	t.RelatedInvoiceType = invoiceType
	return t, nil
}

func (r *repo) CreateTransaction(
	ctx context.Context, in *domain.CreateTransactionInput,
) (*domain.Transaction, error) {
	importedFrom := in.ImportedFrom
	if importedFrom == "" {
		importedFrom = domain.ImportManual
	}
	row := r.db.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO pos_transactions
			  (tenant_id, fiscal_year_id, device_id, transaction_date, transaction_time,
			   amount, currency_code, reference_number, terminal_ref, card_mask,
			   related_invoice_id, related_invoice_type, related_customer_id,
			   imported_from, import_batch_id, description, notes, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,'IRR',
			        NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),
			        $10, NULLIF($11,''), $12,
			        $13, $14, $15, $16, $17)
			RETURNING *
		)
		SELECT `+txCols+`
		FROM ins t
		LEFT JOIN pos_devices d ON d.id = t.device_id
		LEFT JOIN floating_subs fs ON fs.id = t.related_customer_id
		LEFT JOIN journal_entries je ON je.id = t.journal_entry_id`,
		in.TenantID, in.FiscalYearID, in.DeviceID, in.TransactionDate, in.TransactionTime,
		in.Amount,
		in.ReferenceNumber, in.TerminalRef, in.CardMask,
		in.RelatedInvoiceID, in.RelatedInvoiceType, in.RelatedCustomerID,
		string(importedFrom), in.ImportBatchID, in.Description, in.Notes, in.CreatedBy,
	)
	t, err := scanTransaction(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_TX",
				"تراکنشی با این شماره مرجع از این دستگاه قبلاً ثبت شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

func (r *repo) GetTransaction(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Transaction, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+txCols+`
		 FROM pos_transactions t
		 LEFT JOIN pos_devices d ON d.id = t.device_id
		 LEFT JOIN floating_subs fs ON fs.id = t.related_customer_id
		 LEFT JOIN journal_entries je ON je.id = t.journal_entry_id
		 WHERE t.id=$1 AND t.tenant_id=$2`,
		id, tenantID)
	t, err := scanTransaction(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("TX_NOT_FOUND", "تراکنش یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

func (r *repo) UpdateTransaction(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateTransactionInput,
) (*domain.Transaction, error) {
	// فقط در pending قابل ویرایش
	var status string
	err := r.db.QueryRow(ctx,
		`SELECT status FROM pos_transactions WHERE id=$1 AND tenant_id=$2`,
		id, tenantID,
	).Scan(&status)
	if err != nil {
		return nil, apperror.New("TX_NOT_FOUND", "تراکنش یافت نشد", 404)
	}
	if status != "pending" {
		return nil, apperror.New("TX_LOCKED",
			"تراکنش پس از تسویه یا برگشت قابل ویرایش نیست", 409)
	}
	_, err = r.db.Exec(ctx, `
		UPDATE pos_transactions SET
			transaction_date=$1, transaction_time=$2, amount=$3,
			reference_number=NULLIF($4,''), terminal_ref=NULLIF($5,''),
			card_mask=NULLIF($6,''),
			related_invoice_id=$7, related_invoice_type=NULLIF($8,''),
			related_customer_id=$9, description=$10, notes=$11, updated_at=NOW()
		WHERE id=$12 AND tenant_id=$13`,
		in.TransactionDate, in.TransactionTime, in.Amount,
		in.ReferenceNumber, in.TerminalRef, in.CardMask,
		in.RelatedInvoiceID, in.RelatedInvoiceType, in.RelatedCustomerID,
		in.Description, in.Notes, id, tenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetTransaction(ctx, tenantID, id)
}

func (r *repo) DeleteTransaction(ctx context.Context, tenantID, id uuid.UUID) error {
	var status string
	err := r.db.QueryRow(ctx,
		`SELECT status FROM pos_transactions WHERE id=$1 AND tenant_id=$2`,
		id, tenantID,
	).Scan(&status)
	if err != nil {
		return apperror.New("TX_NOT_FOUND", "تراکنش یافت نشد", 404)
	}
	if status != "pending" && status != "cancelled" {
		return apperror.New("TX_LOCKED",
			"تنها تراکنش‌های در حال تسویه یا ابطال‌شده قابل حذف هستند", 409)
	}
	_, err = r.db.Exec(ctx,
		`DELETE FROM pos_transactions WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) ListTransactions(
	ctx context.Context, tenantID uuid.UUID, f domain.TransactionListFilters,
) ([]*domain.Transaction, int, error) {
	args := []any{tenantID}
	where := []string{"t.tenant_id=$1"}
	i := 2

	if f.DeviceID != nil {
		where = append(where, fmt.Sprintf("t.device_id=$%d", i))
		args = append(args, *f.DeviceID)
		i++
	}
	if f.Status != nil {
		where = append(where, fmt.Sprintf("t.status=$%d", i))
		args = append(args, string(*f.Status))
		i++
	}
	if f.FromDate != nil {
		where = append(where, fmt.Sprintf("t.transaction_date >= $%d", i))
		args = append(args, *f.FromDate)
		i++
	}
	if f.ToDate != nil {
		where = append(where, fmt.Sprintf("t.transaction_date <= $%d", i))
		args = append(args, *f.ToDate)
		i++
	}
	if f.OnlyPending {
		where = append(where, "t.status='pending'")
	}
	if f.Search != "" {
		where = append(where, fmt.Sprintf("(t.reference_number ILIKE $%d OR t.card_mask ILIKE $%d)", i, i))
		args = append(args, "%"+f.Search+"%")
		i++
	}
	whereClause := strings.Join(where, " AND ")

	// total count
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pos_transactions t WHERE `+whereClause,
		args...,
	).Scan(&total)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	// data
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	q := `SELECT ` + txCols + `
		FROM pos_transactions t
		LEFT JOIN pos_devices d ON d.id = t.device_id
		LEFT JOIN floating_subs fs ON fs.id = t.related_customer_id
		LEFT JOIN journal_entries je ON je.id = t.journal_entry_id
		WHERE ` + whereClause + `
		ORDER BY t.transaction_date DESC, t.transaction_time DESC NULLS LAST, t.created_at DESC
		LIMIT ` + fmt.Sprintf("%d OFFSET %d", limit, offset)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Transaction{}
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, t)
	}
	return result, total, nil
}

func (r *repo) UpdateTransactionStatus(
	ctx context.Context, tenantID, id uuid.UUID, status domain.TransactionStatus,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE pos_transactions SET status=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3`,
		string(status), id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) UpdateTransactionJournal(
	ctx context.Context, tenantID, id uuid.UUID, journalID *uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE pos_transactions SET journal_entry_id=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3`,
		journalID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) UpdateTransactionReversalJournal(
	ctx context.Context, tenantID, id uuid.UUID, journalID *uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE pos_transactions SET reversal_journal_entry_id=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3`,
		journalID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) UpdateTransactionSettlement(
	ctx context.Context, tenantID, txID uuid.UUID, settlementID *uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE pos_transactions SET settlement_id=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3`,
		settlementID, txID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) BulkUpdateSettlement(
	ctx context.Context, tenantID uuid.UUID, txIDs []uuid.UUID, settlementID *uuid.UUID,
) error {
	if len(txIDs) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx,
		`UPDATE pos_transactions SET settlement_id=$1, updated_at=NOW()
		 WHERE id = ANY($2) AND tenant_id=$3`,
		settlementID, txIDs, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) BulkUpdateStatus(
	ctx context.Context, tenantID uuid.UUID, txIDs []uuid.UUID, status domain.TransactionStatus,
) error {
	if len(txIDs) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx,
		`UPDATE pos_transactions SET status=$1, updated_at=NOW()
		 WHERE id = ANY($2) AND tenant_id=$3`,
		string(status), txIDs, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// Settlements
// ════════════════════════════════════════════════════════════════

const settlementCols = `
	s.id, s.tenant_id, s.fiscal_year_id, s.settlement_date,
	s.device_id, s.bank_account_id, s.bank_transaction_id,
	s.gross_amount, s.fee_amount, s.net_amount,
	s.journal_entry_id, s.status, COALESCE(s.notes,''),
	s.created_at, s.created_by,
	COALESCE(d.name, ''),
	COALESCE(ba.bank_name || ' - ' || ba.account_number, ''),
	(SELECT COUNT(*) FROM pos_settlement_items WHERE settlement_id = s.id),
	COALESCE(je.document_number, 0)
`

func scanSettlement(row pgx.Row) (*domain.Settlement, error) {
	s := &domain.Settlement{}
	var status string
	err := row.Scan(
		&s.ID, &s.TenantID, &s.FiscalYearID, &s.SettlementDate,
		&s.DeviceID, &s.BankAccountID, &s.BankTransactionID,
		&s.GrossAmount, &s.FeeAmount, &s.NetAmount,
		&s.JournalEntryID, &status, &s.Notes,
		&s.CreatedAt, &s.CreatedBy,
		&s.DeviceName, &s.BankAccountName,
		&s.TransactionCount, &s.DocumentNumber,
	)
	if err != nil {
		return nil, err
	}
	s.Status = domain.SettlementStatus(status)
	return s, nil
}

func (r *repo) CreateSettlement(
	ctx context.Context, in *domain.CreateSettlementInput,
) (*domain.Settlement, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	// 1) محاسبه gross از روی تراکنش‌های انتخابی
	// با چک: همه باید pending باشند، همه از یک device، همه از یک tenant
	var gross decimal.Decimal
	var deviceCheck *uuid.UUID
	rows, err := tx.Query(ctx, `
		SELECT id, amount, status, device_id
		FROM pos_transactions
		WHERE id = ANY($1) AND tenant_id=$2
		FOR UPDATE`,
		in.TransactionIDs, in.TenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var txAmounts = map[uuid.UUID]decimal.Decimal{}
	for rows.Next() {
		var id uuid.UUID
		var amt decimal.Decimal
		var st string
		var devID uuid.UUID
		if err := rows.Scan(&id, &amt, &st, &devID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if st != "pending" {
			return nil, apperror.New("TX_NOT_PENDING",
				"یکی از تراکنش‌های انتخابی در حالت pending نیست", 409)
		}
		// چک device consistency اگر device_id فیلتر شده
		if in.DeviceID != nil {
			if devID != *in.DeviceID {
				return nil, apperror.New("DEVICE_MISMATCH",
					"همه تراکنش‌ها باید از یک دستگاه باشند", 409)
			}
		}
		if deviceCheck == nil {
			d := devID
			deviceCheck = &d
		}
		gross = gross.Add(amt)
		txAmounts[id] = amt
	}
	rows.Close()

	if len(txAmounts) != len(in.TransactionIDs) {
		return nil, apperror.New("TX_NOT_FOUND",
			"برخی تراکنش‌های انتخابی یافت نشدند", 404)
	}

	// 2) ساخت settlement
	row := tx.QueryRow(ctx, `
		INSERT INTO pos_settlements
		  (tenant_id, fiscal_year_id, settlement_date, device_id,
		   bank_account_id, bank_transaction_id,
		   gross_amount, fee_amount, net_amount,
		   status, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING id, created_at`,
		in.TenantID, in.FiscalYearID, in.SettlementDate, in.DeviceID,
		in.BankAccountID, in.BankTransactionID,
		gross, in.FeeAmount, in.NetAmount,
		string(decideStatus(gross, in.FeeAmount, in.NetAmount)),
		in.Notes, in.CreatedBy,
	)
	settlement := &domain.Settlement{
		TenantID: in.TenantID, FiscalYearID: in.FiscalYearID,
		SettlementDate: in.SettlementDate, DeviceID: in.DeviceID,
		BankAccountID: in.BankAccountID, BankTransactionID: in.BankTransactionID,
		GrossAmount: gross, FeeAmount: in.FeeAmount, NetAmount: in.NetAmount,
		Status: decideStatus(gross, in.FeeAmount, in.NetAmount),
		Notes:  in.Notes,
	}
	if err := row.Scan(&settlement.ID, &settlement.CreatedAt); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	createdBy := in.CreatedBy
	settlement.CreatedBy = &createdBy

	// 3) ساخت items
	for txID, amt := range txAmounts {
		_, err = tx.Exec(ctx, `
			INSERT INTO pos_settlement_items (settlement_id, transaction_id, amount)
			VALUES ($1, $2, $3)`,
			settlement.ID, txID, amt,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}

	// 4) به‌روزرسانی تراکنش‌ها: status=settled, settlement_id=settlement.ID
	_, err = tx.Exec(ctx, `
		UPDATE pos_transactions
		SET status='settled', settlement_id=$1, updated_at=NOW()
		WHERE id = ANY($2) AND tenant_id=$3`,
		settlement.ID, in.TransactionIDs, in.TenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	settlement.TransactionCount = len(txAmounts)
	return settlement, nil
}

func decideStatus(gross, fee, net decimal.Decimal) domain.SettlementStatus {
	expected := gross.Sub(fee)
	if expected.Equal(net) {
		return domain.SettlementMatched
	}
	return domain.SettlementDisputed
}

func (r *repo) GetSettlement(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Settlement, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+settlementCols+`
		 FROM pos_settlements s
		 LEFT JOIN pos_devices d ON d.id = s.device_id
		 LEFT JOIN cash_accounts ba ON ba.id = s.bank_account_id
		 LEFT JOIN journal_entries je ON je.id = s.journal_entry_id
		 WHERE s.id=$1 AND s.tenant_id=$2`,
		id, tenantID)
	s, err := scanSettlement(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("SETTLEMENT_NOT_FOUND", "تسویه یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *repo) DeleteSettlement(ctx context.Context, tenantID, id uuid.UUID) error {
	// بازگشت همه تراکنش‌ها به pending
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		UPDATE pos_transactions SET status='pending', settlement_id=NULL, updated_at=NOW()
		WHERE settlement_id=$1 AND tenant_id=$2`,
		id, tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	cmd, err := tx.Exec(ctx,
		`DELETE FROM pos_settlements WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("SETTLEMENT_NOT_FOUND", "تسویه یافت نشد", 404)
	}

	return tx.Commit(ctx)
}

func (r *repo) ListSettlements(
	ctx context.Context, tenantID uuid.UUID, f domain.SettlementListFilters,
) ([]*domain.Settlement, int, error) {
	args := []any{tenantID}
	where := []string{"s.tenant_id=$1"}
	i := 2

	if f.DeviceID != nil {
		where = append(where, fmt.Sprintf("s.device_id=$%d", i))
		args = append(args, *f.DeviceID)
		i++
	}
	if f.BankAccountID != nil {
		where = append(where, fmt.Sprintf("s.bank_account_id=$%d", i))
		args = append(args, *f.BankAccountID)
		i++
	}
	if f.FromDate != nil {
		where = append(where, fmt.Sprintf("s.settlement_date >= $%d", i))
		args = append(args, *f.FromDate)
		i++
	}
	if f.ToDate != nil {
		where = append(where, fmt.Sprintf("s.settlement_date <= $%d", i))
		args = append(args, *f.ToDate)
		i++
	}
	whereClause := strings.Join(where, " AND ")

	var total int
	_ = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pos_settlements s WHERE `+whereClause,
		args...,
	).Scan(&total)

	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}

	q := `SELECT ` + settlementCols + `
		FROM pos_settlements s
		LEFT JOIN pos_devices d ON d.id = s.device_id
		LEFT JOIN cash_accounts ba ON ba.id = s.bank_account_id
		LEFT JOIN journal_entries je ON je.id = s.journal_entry_id
		WHERE ` + whereClause + `
		ORDER BY s.settlement_date DESC, s.created_at DESC
		LIMIT ` + fmt.Sprintf("%d OFFSET %d", limit, f.Offset)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Settlement{}
	for rows.Next() {
		s, err := scanSettlement(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, s)
	}
	return result, total, nil
}

func (r *repo) UpdateSettlementJournal(
	ctx context.Context, tenantID, id uuid.UUID, journalID *uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE pos_settlements SET journal_entry_id=$1 WHERE id=$2 AND tenant_id=$3`,
		journalID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) ListSettlementItems(
	ctx context.Context, settlementID uuid.UUID,
) ([]*domain.SettlementItem, error) {
	rows, err := r.db.Query(ctx,
		`SELECT settlement_id, transaction_id, amount FROM pos_settlement_items
		 WHERE settlement_id=$1`,
		settlementID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.SettlementItem{}
	for rows.Next() {
		item := &domain.SettlementItem{}
		if err := rows.Scan(&item.SettlementID, &item.TransactionID, &item.Amount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, item)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Stats
// ════════════════════════════════════════════════════════════════

func (r *repo) GetStats(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.POSStats, error) {
	stats := &domain.POSStats{}
	err := r.db.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM pos_devices WHERE tenant_id=$1),
			(SELECT COUNT(*) FROM pos_devices WHERE tenant_id=$1 AND is_active),
			COALESCE(COUNT(*) FILTER (WHERE status='pending'), 0),
			COALESCE(SUM(amount) FILTER (WHERE status='pending'), 0),
			COALESCE(COUNT(*) FILTER (WHERE transaction_date = CURRENT_DATE), 0),
			COALESCE(SUM(amount) FILTER (WHERE transaction_date = CURRENT_DATE), 0),
			COALESCE(COUNT(*) FILTER (WHERE transaction_date >= DATE_TRUNC('month', CURRENT_DATE)), 0),
			COALESCE(SUM(amount) FILTER (WHERE transaction_date >= DATE_TRUNC('month', CURRENT_DATE)), 0),
			COALESCE((SELECT MAX(CURRENT_DATE - transaction_date)::INT FROM pos_transactions WHERE tenant_id=$1 AND status='pending'), 0)
		FROM pos_transactions WHERE tenant_id=$1`,
		tenantID,
	).Scan(
		&stats.TotalDevices, &stats.ActiveDevices,
		&stats.PendingTransactions, &stats.PendingAmount,
		&stats.TodaysTransactions, &stats.TodaysAmount,
		&stats.MonthTransactions, &stats.MonthAmount,
		&stats.OldestPendingDays,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return stats, nil
}

func (r *repo) GetDailySummary(
	ctx context.Context, tenantID uuid.UUID, fromDate, toDate time.Time,
) ([]*domain.DailySummary, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			v.device_id, COALESCE(d.name, ''), v.transaction_date,
			v.transaction_count, v.total_amount,
			v.pending_amount, v.settled_amount,
			v.reversed_amount, v.cancelled_amount
		FROM v_pos_daily_summary v
		LEFT JOIN pos_devices d ON d.id = v.device_id
		WHERE v.tenant_id=$1
		  AND v.transaction_date BETWEEN $2 AND $3
		ORDER BY v.transaction_date DESC, d.name`,
		tenantID, fromDate, toDate)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.DailySummary{}
	for rows.Next() {
		s := &domain.DailySummary{}
		if err := rows.Scan(
			&s.DeviceID, &s.DeviceName, &s.TransactionDate,
			&s.TransactionCount, &s.TotalAmount,
			&s.PendingAmount, &s.SettledAmount,
			&s.ReversedAmount, &s.CancelledAmount,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, s)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Settings
// ════════════════════════════════════════════════════════════════

func (r *repo) GetSettings(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.POSSettings, error) {
	s := &domain.POSSettings{}
	err := r.db.QueryRow(ctx, `
		SELECT pos_receivable_account_id, pos_fee_account_id, pos_revenue_account_id
		FROM tenant_settings WHERE tenant_id=$1`,
		tenantID,
	).Scan(&s.ReceivableAccountID, &s.FeeAccountID, &s.RevenueAccountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *repo) UpdateSettings(
	ctx context.Context, tenantID uuid.UUID, s *domain.POSSettings,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tenant_settings SET
			pos_receivable_account_id=$1,
			pos_fee_account_id=$2,
			pos_revenue_account_id=$3,
			updated_at=NOW()
		WHERE tenant_id=$4`,
		s.ReceivableAccountID, s.FeeAccountID, s.RevenueAccountID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// Validation Helpers
// ════════════════════════════════════════════════════════════════

func (r *repo) BankTransactionAvailable(
	ctx context.Context, tenantID, bankTxID uuid.UUID,
) (bool, error) {
	// چک: آیا این bank_transaction قبلاً به یک settlement متصل شده؟
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pos_settlements
		 WHERE bank_transaction_id=$1 AND tenant_id=$2`,
		bankTxID, tenantID,
	).Scan(&n)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return n == 0, nil
}
