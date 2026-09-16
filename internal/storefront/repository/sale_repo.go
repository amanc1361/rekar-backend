package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/shopspring/decimal"
)

type saleRepo struct {
	db *pgxpool.Pool
}

func NewSaleRepo(db *pgxpool.Pool) domain.SaleRepository {
	return &saleRepo{db: db}
}

// ── Columns ────────────────────────────────────────────────────────

const saleCols = `
	s.id, s.tenant_id, s.sales_document_id, s.session_id, s.register_id,
	s.cashier_id, s.status, s.sale_number, s.total_amount, s.paid_amount,
	s.change_amount, COALESCE(s.customer_name, ''), COALESCE(s.notes, ''),
	s.receipt_printed, s.receipt_print_count, s.returned_document_id,
	s.created_at, s.voided_at, s.voided_by, COALESCE(s.void_reason, '')`

func scanSale(row pgx.Row) (*domain.Sale, error) {
	s := &domain.Sale{}
	err := row.Scan(
		&s.ID, &s.TenantID, &s.SalesDocumentID, &s.SessionID, &s.RegisterID,
		&s.CashierID, &s.Status, &s.SaleNumber, &s.TotalAmount, &s.PaidAmount,
		&s.ChangeAmount, &s.CustomerName, &s.Notes,
		&s.ReceiptPrinted, &s.ReceiptPrintCount, &s.ReturnedDocumentID,
		&s.CreatedAt, &s.VoidedAt, &s.VoidedBy, &s.VoidReason,
	)
	if err != nil {
		return nil, err
	}
	return s, nil
}

const paymentCols = `
	id, tenant_id, pos_sale_id, sort_order, method, amount,
	COALESCE(details, '{}'::jsonb), cheque_id, bank_account_id, coupon_id, created_at`

func scanPayment(row pgx.Row) (*domain.Payment, error) {
	p := &domain.Payment{}
	var details []byte
	err := row.Scan(
		&p.ID, &p.TenantID, &p.PosSaleID, &p.SortOrder, &p.Method, &p.Amount,
		&details, &p.ChequeID, &p.BankAccountID, &p.CouponID, &p.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if len(details) > 0 {
		p.Details = json.RawMessage(details)
	}
	return p, nil
}

// ════════════════════════════════════════════════════════════════════
// Tx-based creation (atomic with sales_document + journal_entry)
// ════════════════════════════════════════════════════════════════════

// CreateInTx فروش جدید را در tx درج می‌کند.
// مسئولیت اجرای transaction با usecase است.
func (r *saleRepo) CreateInTx(ctx context.Context, tx pgx.Tx, s *domain.Sale) error {
	if s.SaleNumber == "" {
		return apperror.New("MISSING_SALE_NUMBER",
			"شماره فاکتور POS تعیین نشده", 500)
	}
	if s.Status == "" {
		s.Status = domain.SaleCompleted
	}

	row := tx.QueryRow(ctx, `
		INSERT INTO pos_sales (
			tenant_id, sales_document_id, session_id, register_id, cashier_id,
			status, sale_number, total_amount, paid_amount, change_amount,
			customer_name, notes, client_uuid, offline_created_at, synced_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), NULLIF($12, ''), $13, $14, NOW())
		RETURNING id, created_at`,
		s.TenantID, s.SalesDocumentID, s.SessionID, s.RegisterID, s.CashierID,
		s.Status, s.SaleNumber, s.TotalAmount, s.PaidAmount, s.ChangeAmount,
		s.CustomerName, s.Notes,
		s.ClientUUID, s.OfflineCreatedAt,
	)
	if err := row.Scan(&s.ID, &s.CreatedAt); err != nil {
		if strings.Contains(err.Error(), "uq_pos_sale_doc") {
			return apperror.New("DUPLICATE_SALE_DOC",
				"یک فروش POS برای این سند فروش از قبل ثبت شده", 409)
		}
		if strings.Contains(err.Error(), "uq_pos_sale_number") {
			return apperror.New("DUPLICATE_SALE_NUMBER",
				"شماره فاکتور POS تکراری است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// AddPaymentInTx یک خط پرداخت اضافه می‌کند.
func (r *saleRepo) AddPaymentInTx(ctx context.Context, tx pgx.Tx, p *domain.Payment) error {
	if !p.Method.IsValid() {
		return apperror.New("INVALID_METHOD",
			fmt.Sprintf("روش پرداخت نامعتبر: %s", p.Method), 400)
	}

	var details []byte
	if len(p.Details) > 0 {
		details = []byte(p.Details)
	}

	row := tx.QueryRow(ctx, `
		INSERT INTO pos_payments (
			tenant_id, pos_sale_id, sort_order, method, amount,
			details, cheque_id, bank_account_id, coupon_id
		) VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::jsonb, $7, $8, $9)
		RETURNING id, created_at`,
		p.TenantID, p.PosSaleID, p.SortOrder, p.Method, p.Amount,
		string(details), p.ChequeID, p.BankAccountID, p.CouponID,
	)
	if err := row.Scan(&p.ID, &p.CreatedAt); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// NextSaleNumber شماره فاکتور POS بعدی را برمی‌گرداند.
// Format: POS-YYYYMMDD-NNNN  (مثلاً POS-20260610-0001)
// counter روزانه است.
func (r *saleRepo) NextSaleNumber(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) (string, error) {
	now := time.Now()
	prefix := fmt.Sprintf("POS-%04d%02d%02d-", now.Year(), now.Month(), now.Day())

	var maxSeq int
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(
			CAST(SUBSTRING(sale_number FROM $2::int) AS INT)
		), 0)
		FROM pos_sales
		WHERE tenant_id = $1 AND sale_number LIKE $3`,
		tenantID, len(prefix)+1, prefix+"%",
	).Scan(&maxSeq)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxSeq+1), nil
}

// ════════════════════════════════════════════════════════════════════
// Read operations (with payments)
// ════════════════════════════════════════════════════════════════════

func (r *saleRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.Sale, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+saleCols+`
		FROM pos_sales s
		WHERE s.id = $1 AND s.tenant_id = $2`,
		id, tenantID,
	)
	s, err := scanSale(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SALE_NOT_FOUND", "فروش یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	payments, err := r.loadPayments(ctx, s.ID)
	if err != nil {
		return nil, err
	}
	s.Payments = payments
	return s, nil
}

func (r *saleRepo) GetByDocumentID(ctx context.Context, documentID, tenantID uuid.UUID) (*domain.Sale, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+saleCols+`
		FROM pos_sales s
		WHERE s.sales_document_id = $1 AND s.tenant_id = $2`,
		documentID, tenantID,
	)
	s, err := scanSale(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SALE_NOT_FOUND", "فروش یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	payments, err := r.loadPayments(ctx, s.ID)
	if err != nil {
		return nil, err
	}
	s.Payments = payments
	return s, nil
}

func (r *saleRepo) loadPayments(ctx context.Context, saleID uuid.UUID) ([]domain.Payment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+paymentCols+`
		FROM pos_payments
		WHERE pos_sale_id = $1
		ORDER BY sort_order ASC, created_at ASC`,
		saleID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []domain.Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, *p)
	}
	return out, nil
}

// ════════════════════════════════════════════════════════════════════
// Listing
// ════════════════════════════════════════════════════════════════════

func (r *saleRepo) List(ctx context.Context, f domain.SaleFilter) ([]*domain.Sale, error) {
	args := []interface{}{f.TenantID}
	conditions := []string{"s.tenant_id = $1"}
	idx := 2
	add := func(cond string, value interface{}) {
		conditions = append(conditions, fmt.Sprintf(cond, idx))
		args = append(args, value)
		idx++
	}
	if f.SessionID != nil {
		add("s.session_id = $%d", *f.SessionID)
	}
	if f.CashierID != nil {
		add("s.cashier_id = $%d", *f.CashierID)
	}
	if f.Status != nil {
		add("s.status = $%d", *f.Status)
	}
	if f.From != nil {
		add("s.created_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("s.created_at <= $%d", *f.To)
	}

	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	args = append(args, limit, offset)
	q := `SELECT ` + saleCols + ` FROM pos_sales s WHERE ` +
		strings.Join(conditions, " AND ") +
		fmt.Sprintf(" ORDER BY s.created_at DESC LIMIT $%d OFFSET $%d", idx, idx+1)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.Sale
	for rows.Next() {
		s, err := scanSale(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, s)
	}
	return out, nil
}

// ════════════════════════════════════════════════════════════════════
// Session totals (برای closing shift)
// ════════════════════════════════════════════════════════════════════

func (r *saleRepo) GetSessionTotals(ctx context.Context, sessionID uuid.UUID) (domain.SessionTotals, error) {
	t := domain.SessionTotals{}

	// total sales + count (excluding voided)
	err := r.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(total_amount), 0),
			COUNT(*)
		FROM pos_sales
		WHERE session_id = $1 AND status = 'completed'`,
		sessionID,
	).Scan(&t.TotalSales, &t.SalesCount)
	if err != nil {
		return t, apperror.ErrInternal.Wrap(err)
	}

	// totals by payment method
	rows, err := r.db.Query(ctx, `
		SELECT p.method, COALESCE(SUM(p.amount), 0)
		FROM pos_payments p
		JOIN pos_sales s ON s.id = p.pos_sale_id
		WHERE s.session_id = $1 AND s.status = 'completed'
		GROUP BY p.method`,
		sessionID,
	)
	if err != nil {
		return t, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	for rows.Next() {
		var method domain.PaymentMethod
		var amount decimal.Decimal
		if err := rows.Scan(&method, &amount); err != nil {
			return t, apperror.ErrInternal.Wrap(err)
		}
		switch method {
		case domain.PaymentCash:
			t.TotalCash = amount
		case domain.PaymentCard:
			t.TotalCard = amount
		case domain.PaymentCheque:
			t.TotalCheque = amount
		case domain.PaymentChange:
			// پسماند نقد را از total_cash کم کنیم (چون به مشتری برگشت شده)
			t.TotalCash = t.TotalCash.Sub(amount)
		default:
			t.TotalOther = t.TotalOther.Add(amount)
		}
	}
	return t, nil
}

// ════════════════════════════════════════════════════════════════════
// Void
// ════════════════════════════════════════════════════════════════════

func (r *saleRepo) Void(ctx context.Context, id, tenantID, voidedBy uuid.UUID, reason string) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE pos_sales
		SET status = 'voided',
		    voided_at = NOW(),
		    voided_by = $3,
		    void_reason = NULLIF($4, '')
		WHERE id = $1 AND tenant_id = $2 AND status = 'completed'`,
		id, tenantID, voidedBy, reason,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("SALE_NOT_VOIDABLE",
			"این فروش قابل ابطال نیست (شاید قبلاً باطل یا برگشت شده)", 409)
	}
	return nil
}


// FindByClientUUID — فروش قبلاً ثبت‌شده با همین شناسه‌ی کلاینت.
// هسته‌ی idempotency: اگر صف آفلاین دوباره ارسال شود، به‌جای ثبت تکراری
// همان فروش قبلی برگردانده می‌شود.
func (r *saleRepo) FindByClientUUID(ctx context.Context, tenantID, clientUUID uuid.UUID) (*domain.Sale, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx,
		`SELECT id FROM pos_sales WHERE tenant_id = $1 AND client_uuid = $2`,
		tenantID, clientUUID).Scan(&id)
	if err != nil {
		return nil, apperror.ErrNotFound
	}
	return r.GetByID(ctx, tenantID, id)
}
