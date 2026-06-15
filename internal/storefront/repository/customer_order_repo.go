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
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

type customerOrderRepo struct {
	db *pgxpool.Pool
}

func NewCustomerOrderRepo(db *pgxpool.Pool) domain.CustomerOrderRepository {
	return &customerOrderRepo{db: db}
}

// ─── ستون‌ها ──────────────────────────────────────────────────────

const orderCols = `
	o.id, o.tenant_id, o.order_number, o.status,
	o.customer_id, o.customer_name, o.customer_phone,
	COALESCE(o.customer_email, ''),
	o.shipping_address,
	COALESCE(o.shipping_city, ''),
	COALESCE(o.shipping_province, ''),
	COALESCE(o.shipping_postal_code, ''),
	COALESCE(o.customer_note, ''),
	o.subtotal, o.discount_amount, o.tax_amount,
	o.shipping_amount, o.total_amount,
	o.payment_method, COALESCE(o.payment_reference, ''), o.paid_at,
	o.sales_document_id,
	o.placed_at, o.confirmed_at, o.shipped_at, o.delivered_at,
	o.cancelled_at, COALESCE(o.cancelled_reason, ''),
	o.shipping_method_id, COALESCE(o.shipping_method_name, ''),
	COALESCE(o.tracking_code, ''), COALESCE(o.tracking_carrier, ''),
	o.updated_at`

func scanOrder(row pgx.Row) (*domain.CustomerOrder, error) {
	o := &domain.CustomerOrder{}
	var paymentMethod *string
	err := row.Scan(
		&o.ID, &o.TenantID, &o.OrderNumber, &o.Status,
		&o.CustomerID, &o.CustomerName, &o.CustomerPhone, &o.CustomerEmail,
		&o.ShippingAddress, &o.ShippingCity, &o.ShippingProvince, &o.ShippingPostalCode,
		&o.CustomerNote,
		&o.Subtotal, &o.DiscountAmount, &o.TaxAmount,
		&o.ShippingAmount, &o.TotalAmount,
		&paymentMethod, &o.PaymentReference, &o.PaidAt,
		&o.SalesDocumentID,
		&o.PlacedAt, &o.ConfirmedAt, &o.ShippedAt, &o.DeliveredAt,
		&o.CancelledAt, &o.CancelledReason,
		&o.ShippingMethodID, &o.ShippingMethodName,
		&o.TrackingCode, &o.TrackingCarrier,
		&o.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if paymentMethod != nil {
		m := domain.OrderPaymentMethod(*paymentMethod)
		o.PaymentMethod = &m
	}
	return o, nil
}

// ─── Create ────────────────────────────────────────────────────────

func (r *customerOrderRepo) Create(ctx context.Context, order *domain.CustomerOrder) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var paymentMethod interface{}
	if order.PaymentMethod != nil {
		paymentMethod = string(*order.PaymentMethod)
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO customer_orders (
			tenant_id, order_number, status,
			customer_id, customer_name, customer_phone, customer_email,
			shipping_address, shipping_city, shipping_province, shipping_postal_code,
			customer_note,
			subtotal, discount_amount, tax_amount, shipping_amount, total_amount,
			payment_method, paid_at,
			shipping_method_id, shipping_method_name
		) VALUES (
			$1, $2, $3,
			$4, $5, $6, NULLIF($7, ''),
			$8, NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''),
			NULLIF($12, ''),
			$13, $14, $15, $16, $17,
			$18, $19,
			$20, $21
		)
		RETURNING id, placed_at, updated_at`,
		order.TenantID, order.OrderNumber, order.Status,
		order.CustomerID, order.CustomerName, order.CustomerPhone, order.CustomerEmail,
		order.ShippingAddress, order.ShippingCity, order.ShippingProvince, order.ShippingPostalCode,
		order.CustomerNote,
		order.Subtotal, order.DiscountAmount, order.TaxAmount, order.ShippingAmount, order.TotalAmount,
		paymentMethod, order.PaidAt,
		order.ShippingMethodID, order.ShippingMethodName,
	).Scan(&order.ID, &order.PlacedAt, &order.UpdatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "uq_customer_order_number") {
			return apperror.New("DUPLICATE_ORDER_NUMBER",
				"شماره سفارش تکراری است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}

	// درج اقلام
	for i := range order.Lines {
		line := &order.Lines[i]
		line.OrderID = order.ID
		line.LineNo = i + 1
		err = tx.QueryRow(ctx, `
			INSERT INTO customer_order_lines (
				order_id, line_no, product_id,
				product_name, product_code, unit_label,
				quantity, unit_price, discount_amount, tax_rate, line_total
			) VALUES (
				$1, $2, $3,
				$4, NULLIF($5, ''), NULLIF($6, ''),
				$7, $8, $9, $10, $11
			)
			RETURNING id, created_at`,
			order.ID, line.LineNo, line.ProductID,
			line.ProductName, line.ProductCode, line.UnitLabel,
			line.Quantity, line.UnitPrice, line.DiscountAmount, line.TaxRate, line.LineTotal,
		).Scan(&line.ID, &line.CreatedAt)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	return tx.Commit(ctx)
}

// ─── GetByID ───────────────────────────────────────────────────────

func (r *customerOrderRepo) GetByID(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.CustomerOrder, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+orderCols+` FROM customer_orders o WHERE o.id = $1 AND o.tenant_id = $2`,
		id, tenantID,
	)
	o, err := scanOrder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("ORDER_NOT_FOUND", "سفارش یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	o.Lines, err = r.loadLines(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	return o, nil
}

// ─── GetByOrderNumber ──────────────────────────────────────────────

func (r *customerOrderRepo) GetByOrderNumber(
	ctx context.Context, tenantID uuid.UUID, orderNumber string,
) (*domain.CustomerOrder, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+orderCols+` FROM customer_orders o WHERE o.tenant_id = $1 AND o.order_number = $2`,
		tenantID, orderNumber,
	)
	o, err := scanOrder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("ORDER_NOT_FOUND", "سفارش یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	o.Lines, err = r.loadLines(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	return o, nil
}

// ─── loadLines ─────────────────────────────────────────────────────

func (r *customerOrderRepo) loadLines(
	ctx context.Context, orderID uuid.UUID,
) ([]domain.CustomerOrderLine, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, order_id, line_no, product_id,
		       product_name, COALESCE(product_code, ''), COALESCE(unit_label, ''),
		       quantity, unit_price, discount_amount, tax_rate, line_total,
		       created_at
		FROM customer_order_lines
		WHERE order_id = $1
		ORDER BY line_no ASC`,
		orderID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []domain.CustomerOrderLine
	for rows.Next() {
		l := domain.CustomerOrderLine{}
		if err := rows.Scan(
			&l.ID, &l.OrderID, &l.LineNo, &l.ProductID,
			&l.ProductName, &l.ProductCode, &l.UnitLabel,
			&l.Quantity, &l.UnitPrice, &l.DiscountAmount, &l.TaxRate, &l.LineTotal,
			&l.CreatedAt,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, l)
	}
	return out, nil
}

// ─── List ─────────────────────────────────────────────────────────

func (r *customerOrderRepo) List(
	ctx context.Context, f domain.OrderListFilter,
) ([]*domain.CustomerOrder, error) {
	args := []interface{}{f.TenantID}
	conds := []string{"o.tenant_id = $1"}
	idx := 2

	add := func(cond string, value interface{}) {
		conds = append(conds, fmt.Sprintf(cond, idx))
		args = append(args, value)
		idx++
	}
	if f.Status != nil {
		add("o.status = $%d", *f.Status)
	}
	if f.From != nil {
		add("o.placed_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("o.placed_at <= $%d", *f.To)
	}
	if f.Phone != "" {
		add("o.customer_phone = $%d", f.Phone)
	}

	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	args = append(args, limit, offset)

	q := `SELECT ` + orderCols + ` FROM customer_orders o WHERE ` +
		strings.Join(conds, " AND ") +
		fmt.Sprintf(" ORDER BY o.placed_at DESC LIMIT $%d OFFSET $%d", idx, idx+1)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.CustomerOrder
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, o)
	}
	return out, nil
}

// ─── UpdateStatus ──────────────────────────────────────────────────

func (r *customerOrderRepo) UpdateStatus(
	ctx context.Context,
	tenantID, id uuid.UUID,
	status domain.OrderStatus,
	reason string,
) error {
	if !status.IsValid() {
		return apperror.New("INVALID_STATUS", "وضعیت سفارش نامعتبر است", 400)
	}

	// تنظیم timestamp مرتبط با هر تغییر وضعیت
	timestampClause := ""
	switch status {
	case domain.OrderPaid:
		timestampClause = ", paid_at = COALESCE(paid_at, NOW())"
	case domain.OrderPreparing:
		timestampClause = ", confirmed_at = COALESCE(confirmed_at, NOW())"
	case domain.OrderShipped:
		timestampClause = ", shipped_at = COALESCE(shipped_at, NOW())"
	case domain.OrderDelivered:
		timestampClause = ", delivered_at = COALESCE(delivered_at, NOW())"
	case domain.OrderCancelled:
		timestampClause = ", cancelled_at = COALESCE(cancelled_at, NOW()), cancelled_reason = NULLIF($4, '')"
	}

	args := []interface{}{id, tenantID, string(status)}
	if status == domain.OrderCancelled {
		args = append(args, reason)
	}

	q := fmt.Sprintf(`
		UPDATE customer_orders
		SET status = $3, updated_at = NOW() %s
		WHERE id = $1 AND tenant_id = $2`,
		timestampClause,
	)
	cmd, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ORDER_NOT_FOUND", "سفارش یافت نشد", 404)
	}
	return nil
}

// ─── SetSalesDocumentID ────────────────────────────────────────────
// لینک کردن customer_order به sales_document (وقتی فاکتور اتومات ساخته می‌شود).
// Idempotent: اگر sales_document_id قبلاً ست شده، error نمی‌دهد (overwrite می‌کند).

func (r *customerOrderRepo) SetSalesDocumentID(
	ctx context.Context,
	tenantID, orderID, salesDocID uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE customer_orders
		SET sales_document_id = $3, updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2`,
		orderID, tenantID, salesDocID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ORDER_NOT_FOUND", "سفارش یافت نشد", 404)
	}
	return nil
}

// SetTracking — ثبت کد رهگیری پستی و نام شرکت حمل
func (r *customerOrderRepo) SetTracking(
	ctx context.Context, tenantID, id uuid.UUID, code, carrier string,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE customer_orders
		SET tracking_code = $3, tracking_carrier = $4, updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2`,
		id, tenantID, code, carrier,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ORDER_NOT_FOUND", "سفارش یافت نشد", 404)
	}
	return nil
}

// ─── NextOrderNumber ───────────────────────────────────────────────
// Format: ORD-YYYYMMDD-NNNN (counter روزانه)

func (r *customerOrderRepo) NextOrderNumber(
	ctx context.Context, tenantID uuid.UUID,
) (string, error) {
	now := time.Now()
	prefix := fmt.Sprintf("ORD-%04d%02d%02d-", now.Year(), now.Month(), now.Day())

	var maxSeq int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(
			CAST(SUBSTRING(order_number FROM $2::int) AS INT)
		), 0)
		FROM customer_orders
		WHERE tenant_id = $1 AND order_number LIKE $3`,
		tenantID, len(prefix)+1, prefix+"%",
	).Scan(&maxSeq)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxSeq+1), nil
}
