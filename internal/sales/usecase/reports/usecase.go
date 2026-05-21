// Package reports — گزارش‌های فروش
package reports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type UseCase struct {
	db *pgxpool.Pool
}

func NewUseCase(db *pgxpool.Pool) *UseCase {
	return &UseCase{db: db}
}

// ── SalesByPeriod — فروش به تفکیک ماه ──────────────────────────

type SalesByPeriodRow struct {
	Period      string          // "2025-01" or "1403-01"
	InvoiceCount int
	Subtotal    decimal.Decimal
	Discount    decimal.Decimal
	Tax         decimal.Decimal
	Total       decimal.Decimal
	PaidAmount  decimal.Decimal
	Balance     decimal.Decimal
}

// SalesByPeriod — فروش ماهیانه (date_trunc by month)
func (uc *UseCase) SalesByPeriod(
	ctx context.Context,
	tenantID uuid.UUID,
	fyID *uuid.UUID,
	from, to *time.Time,
) ([]*SalesByPeriodRow, error) {
	query := `
		SELECT
			TO_CHAR(document_date, 'YYYY-MM') AS period,
			COUNT(*)::int AS invoice_count,
			COALESCE(SUM(subtotal), 0) AS subtotal,
			COALESCE(SUM(discount_amount), 0) AS discount,
			COALESCE(SUM(tax_amount), 0) AS tax,
			COALESCE(SUM(total_amount), 0) AS total,
			COALESCE(SUM(paid_amount), 0) AS paid_amount,
			COALESCE(SUM(total_amount - paid_amount), 0) AS balance
		FROM sales_documents
		WHERE tenant_id = $1
		  AND document_type = 'invoice'
		  AND status != 'voided'`
	args := []any{tenantID}
	i := 2
	if fyID != nil {
		query += " AND fiscal_year_id = $" + itoa(i)
		args = append(args, *fyID)
		i++
	}
	if from != nil {
		query += " AND document_date >= $" + itoa(i)
		args = append(args, *from)
		i++
	}
	if to != nil {
		query += " AND document_date <= $" + itoa(i)
		args = append(args, *to)
		i++
	}
	query += `
		GROUP BY period
		ORDER BY period DESC`

	rows, err := uc.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*SalesByPeriodRow{}
	for rows.Next() {
		r := &SalesByPeriodRow{}
		if err := rows.Scan(&r.Period, &r.InvoiceCount, &r.Subtotal, &r.Discount, &r.Tax, &r.Total, &r.PaidAmount, &r.Balance); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, r)
	}
	return result, nil
}

// ── TopCustomers — رتبه‌بندی مشتریان ───────────────────────────

type TopCustomerRow struct {
	CustomerID    uuid.UUID
	CustomerCode  string
	CustomerName  string
	InvoiceCount  int
	TotalAmount   decimal.Decimal
	PaidAmount    decimal.Decimal
	Balance       decimal.Decimal
}

func (uc *UseCase) TopCustomers(
	ctx context.Context,
	tenantID uuid.UUID,
	fyID *uuid.UUID,
	limit int,
) ([]*TopCustomerRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := `
		SELECT
			c.id, c.code, c.name,
			COUNT(d.id)::int AS invoice_count,
			COALESCE(SUM(d.total_amount), 0) AS total_amount,
			COALESCE(SUM(d.paid_amount), 0) AS paid_amount,
			COALESCE(SUM(d.total_amount - d.paid_amount), 0) AS balance
		FROM customers c
		JOIN sales_documents d ON d.customer_id = c.id
		WHERE c.tenant_id = $1
		  AND d.document_type = 'invoice'
		  AND d.status != 'voided'`
	args := []any{tenantID}
	i := 2
	if fyID != nil {
		query += " AND d.fiscal_year_id = $" + itoa(i)
		args = append(args, *fyID)
		i++
	}
	query += `
		GROUP BY c.id, c.code, c.name
		ORDER BY total_amount DESC
		LIMIT $` + itoa(i)
	args = append(args, limit)

	rows, err := uc.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*TopCustomerRow{}
	for rows.Next() {
		r := &TopCustomerRow{}
		if err := rows.Scan(&r.CustomerID, &r.CustomerCode, &r.CustomerName, &r.InvoiceCount, &r.TotalAmount, &r.PaidAmount, &r.Balance); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, r)
	}
	return result, nil
}

// ── TopProducts — کالاهای پرفروش ───────────────────────────────

type TopProductRow struct {
	ProductID    uuid.UUID
	ProductCode  string
	ProductName  string
	Quantity     decimal.Decimal
	Revenue      decimal.Decimal
}

func (uc *UseCase) TopProducts(
	ctx context.Context,
	tenantID uuid.UUID,
	fyID *uuid.UUID,
	limit int,
) ([]*TopProductRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := `
		SELECT
			p.id, p.code, p.name,
			COALESCE(SUM(l.quantity), 0) AS quantity,
			COALESCE(SUM(l.line_total), 0) AS revenue
		FROM products p
		JOIN sales_document_lines l ON l.product_id = p.id
		JOIN sales_documents d ON d.id = l.document_id
		WHERE p.tenant_id = $1
		  AND d.document_type = 'invoice'
		  AND d.status != 'voided'`
	args := []any{tenantID}
	i := 2
	if fyID != nil {
		query += " AND d.fiscal_year_id = $" + itoa(i)
		args = append(args, *fyID)
		i++
	}
	query += `
		GROUP BY p.id, p.code, p.name
		ORDER BY revenue DESC
		LIMIT $` + itoa(i)
	args = append(args, limit)

	rows, err := uc.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*TopProductRow{}
	for rows.Next() {
		r := &TopProductRow{}
		if err := rows.Scan(&r.ProductID, &r.ProductCode, &r.ProductName, &r.Quantity, &r.Revenue); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, r)
	}
	return result, nil
}

// ── Receivables Aging — تحلیل سنی دریافتنی‌ها ───────────────────

type AgingBucket string

const (
	BucketCurrent      AgingBucket = "current"       // مهلت پرداخت نگذشته
	BucketOverdue30    AgingBucket = "overdue_1_30"  // 1-30 روز
	BucketOverdue60    AgingBucket = "overdue_31_60" // 31-60 روز
	BucketOverdue90    AgingBucket = "overdue_61_90" // 61-90 روز
	BucketOverdue90Plus AgingBucket = "overdue_90_plus" // 90+ روز
)

type ReceivablesAgingRow struct {
	CustomerID    uuid.UUID
	CustomerName  string
	CustomerCode  string
	Current       decimal.Decimal
	Overdue1_30   decimal.Decimal
	Overdue31_60  decimal.Decimal
	Overdue61_90  decimal.Decimal
	Overdue90Plus decimal.Decimal
	Total         decimal.Decimal
}

func (uc *UseCase) ReceivablesAging(
	ctx context.Context,
	tenantID uuid.UUID,
	asOfDate time.Time,
) ([]*ReceivablesAgingRow, error) {
	// محاسبه سن هر فاکتور (روزها از due_date یا document_date اگر due_date نیست) برای فاکتورهای با مانده >0
	query := `
		WITH unpaid AS (
			SELECT
				d.customer_id,
				(d.total_amount - d.paid_amount) AS balance,
				($1::date - COALESCE(d.due_date, d.document_date))::int AS days_overdue
			FROM sales_documents d
			WHERE d.tenant_id = $2
			  AND d.document_type = 'invoice'
			  AND d.status != 'voided'
			  AND d.total_amount > d.paid_amount
		)
		SELECT
			c.id, c.code, c.name,
			COALESCE(SUM(CASE WHEN u.days_overdue <= 0 THEN u.balance ELSE 0 END), 0) AS current,
			COALESCE(SUM(CASE WHEN u.days_overdue BETWEEN 1 AND 30 THEN u.balance ELSE 0 END), 0) AS d1_30,
			COALESCE(SUM(CASE WHEN u.days_overdue BETWEEN 31 AND 60 THEN u.balance ELSE 0 END), 0) AS d31_60,
			COALESCE(SUM(CASE WHEN u.days_overdue BETWEEN 61 AND 90 THEN u.balance ELSE 0 END), 0) AS d61_90,
			COALESCE(SUM(CASE WHEN u.days_overdue > 90 THEN u.balance ELSE 0 END), 0) AS d90_plus,
			COALESCE(SUM(u.balance), 0) AS total
		FROM customers c
		JOIN unpaid u ON u.customer_id = c.id
		GROUP BY c.id, c.code, c.name
		HAVING SUM(u.balance) > 0
		ORDER BY total DESC`

	rows, err := uc.db.Query(ctx, query, asOfDate, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*ReceivablesAgingRow{}
	for rows.Next() {
		r := &ReceivablesAgingRow{}
		err := rows.Scan(&r.CustomerID, &r.CustomerCode, &r.CustomerName,
			&r.Current, &r.Overdue1_30, &r.Overdue31_60, &r.Overdue61_90, &r.Overdue90Plus, &r.Total)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, r)
	}
	return result, nil
}

// ── Summary — خلاصه برای داشبورد ─────────────────────────────────

type SalesSummary struct {
	TotalInvoiceCount   int             // تعداد کل فاکتورها
	TotalSales          decimal.Decimal // فروش کل (after discount, before tax)
	TotalReceivable     decimal.Decimal // کل دریافتنی فعلی
	TotalReceived       decimal.Decimal // کل دریافت‌شده
	OverdueAmount       decimal.Decimal // مجموع معوقات
	OverdueCount        int             // تعداد فاکتورهای معوق
	TopCustomerName     string
	TopCustomerAmount   decimal.Decimal
	CustomerCount       int
	ActiveCustomerCount int // مشتریانی که در این FY فاکتور داشتند
}

func (uc *UseCase) Summary(
	ctx context.Context,
	tenantID uuid.UUID,
	fyID *uuid.UUID,
	asOfDate time.Time,
) (*SalesSummary, error) {
	s := &SalesSummary{}

	// Counts and totals
	query := `
		SELECT
			COUNT(*)::int,
			COALESCE(SUM(subtotal - discount_amount), 0),
			COALESCE(SUM(total_amount - paid_amount), 0),
			COALESCE(SUM(paid_amount), 0)
		FROM sales_documents
		WHERE tenant_id = $1 AND document_type = 'invoice' AND status != 'voided'`
	args := []any{tenantID}
	if fyID != nil {
		query += " AND fiscal_year_id = $2"
		args = append(args, *fyID)
	}

	if err := uc.db.QueryRow(ctx, query, args...).Scan(
		&s.TotalInvoiceCount, &s.TotalSales, &s.TotalReceivable, &s.TotalReceived,
	); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// Overdue
	overdueQ := `
		SELECT COUNT(*)::int, COALESCE(SUM(total_amount - paid_amount), 0)
		FROM sales_documents
		WHERE tenant_id = $1
		  AND document_type = 'invoice'
		  AND status != 'voided'
		  AND total_amount > paid_amount
		  AND COALESCE(due_date, document_date) < $2::date`
	overdueArgs := []any{tenantID, asOfDate}
	if fyID != nil {
		overdueQ += " AND fiscal_year_id = $3"
		overdueArgs = append(overdueArgs, *fyID)
	}
	if err := uc.db.QueryRow(ctx, overdueQ, overdueArgs...).Scan(&s.OverdueCount, &s.OverdueAmount); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// Top customer
	topQ := `
		SELECT c.name, COALESCE(SUM(d.total_amount), 0) AS total
		FROM customers c
		JOIN sales_documents d ON d.customer_id = c.id
		WHERE c.tenant_id = $1 AND d.document_type = 'invoice' AND d.status != 'voided'`
	topArgs := []any{tenantID}
	if fyID != nil {
		topQ += " AND d.fiscal_year_id = $2"
		topArgs = append(topArgs, *fyID)
	}
	topQ += `
		GROUP BY c.name
		ORDER BY total DESC
		LIMIT 1`
	row := uc.db.QueryRow(ctx, topQ, topArgs...)
	var topName *string
	var topAmt decimal.Decimal
	if err := row.Scan(&topName, &topAmt); err == nil && topName != nil {
		s.TopCustomerName = *topName
		s.TopCustomerAmount = topAmt
	}

	// Customer counts
	if err := uc.db.QueryRow(ctx,
		`SELECT COUNT(*)::int FROM customers WHERE tenant_id = $1 AND is_active = TRUE`,
		tenantID).Scan(&s.CustomerCount); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	activeQ := `
		SELECT COUNT(DISTINCT d.customer_id)::int
		FROM sales_documents d
		WHERE d.tenant_id = $1 AND d.document_type = 'invoice' AND d.status != 'voided'`
	activeArgs := []any{tenantID}
	if fyID != nil {
		activeQ += " AND d.fiscal_year_id = $2"
		activeArgs = append(activeArgs, *fyID)
	}
	if err := uc.db.QueryRow(ctx, activeQ, activeArgs...).Scan(&s.ActiveCustomerCount); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	return s, nil
}

// ── helper ────────────────────────────────────────────────────────

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	digits := []byte{}
	for i > 0 {
		digits = append([]byte{byte('0' + i%10)}, digits...)
		i /= 10
	}
	return string(digits)
}

// ensure domain import used
var _ = domain.SalesDocQuote
