package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/shopspring/decimal"
)

type receiptRepo struct {
	db *pgxpool.Pool
}

func NewReceiptRepo(db *pgxpool.Pool) domain.ReceiptRepository {
	return &receiptRepo{db: db}
}

// Get بارگذاری کامل receipt — 3 query.
func (r *receiptRepo) Get(
	ctx context.Context, tenantID, saleID uuid.UUID,
) (*domain.Receipt, error) {
	rec := &domain.Receipt{}

	// ─── ۱. main row ──────────────────────────────────────────────
	var legalOrName string
	err := r.db.QueryRow(ctx, `
		SELECT
			ps.id, ps.sale_number, ps.total_amount, ps.paid_amount,
			ps.change_amount, COALESCE(ps.customer_name, ''),
			COALESCE(ps.notes, ''), ps.created_at,

			sd.document_number, sd.subtotal, sd.discount_amount,
			sd.tax_amount, sd.journal_entry_id,

			COALESCE(t.name, ''), COALESCE(t.tax_id, ''),
			COALESCE(NULLIF(t.legal_name, ''), t.name) AS legal_or_name,

			COALESCE(pc.full_name, ''),
			COALESCE(pr.name, '')
		FROM pos_sales ps
		JOIN sales_documents sd ON sd.id = ps.sales_document_id
		JOIN tenants t ON t.id = ps.tenant_id
		LEFT JOIN pos_cashiers pc ON pc.id = ps.cashier_id
		LEFT JOIN pos_registers pr ON pr.id = ps.register_id
		WHERE ps.id = $1 AND ps.tenant_id = $2`,
		saleID, tenantID,
	).Scan(
		&rec.SaleID, &rec.SaleNumber, &rec.GrandTotal, &rec.PaidAmount,
		&rec.ChangeAmount, &rec.CustomerName,
		&rec.Notes, &rec.IssuedAt,

		&rec.DocumentNumber, &rec.Subtotal, &rec.LineDiscount,
		&rec.TaxAmount, &rec.JournalEntryID,

		&rec.Header.TenantName, &rec.Header.TenantTaxID, &legalOrName,
		&rec.Header.CashierName, &rec.Header.RegisterNo,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SALE_NOT_FOUND", "فروش یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	rec.Header.SessionDate = rec.IssuedAt

	// ─── ۲. lines با joining product ─────────────────────────────
	rows, err := r.db.Query(ctx, `
		SELECT
			sdl.line_no,
			COALESCE(NULLIF(sdl.description, ''), p.name) AS product_name,
			COALESCE(p.code, ''), COALESCE(p.barcode, ''),
			COALESCE(p.base_unit, 'عدد'),
			sdl.quantity, sdl.unit_price,
			sdl.discount_amount, sdl.tax_amount, sdl.line_total
		FROM sales_document_lines sdl
		LEFT JOIN products p ON p.id = sdl.product_id
		WHERE sdl.document_id = (
			SELECT sales_document_id FROM pos_sales WHERE id = $1
		)
		ORDER BY sdl.line_no ASC`,
		saleID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	totalDiscountFromDoc := rec.LineDiscount
	sumLineDiscounts := decimal.Zero
	rec.Lines = make([]domain.ReceiptLine, 0, 16)
	for rows.Next() {
		l := domain.ReceiptLine{}
		if err := rows.Scan(
			&l.LineNo, &l.ProductName, &l.ProductCode, &l.Barcode, &l.Unit,
			&l.Quantity, &l.UnitPrice, &l.Discount, &l.TaxAmount, &l.LineTotal,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		sumLineDiscounts = sumLineDiscounts.Add(l.Discount)
		rec.Lines = append(rec.Lines, l)
	}
	// global discount = total_discount - sum(line_discount)
	gd := totalDiscountFromDoc.Sub(sumLineDiscounts)
	if gd.IsNegative() {
		gd = decimal.Zero
	}
	rec.GlobalDiscount = gd
	rec.LineDiscount = sumLineDiscounts

	// ─── ۳. payments ─────────────────────────────────────────────
	pRows, err := r.db.Query(ctx, `
		SELECT method, amount, COALESCE(details, '{}'::jsonb)
		FROM pos_payments
		WHERE pos_sale_id = $1
		ORDER BY sort_order ASC, created_at ASC`,
		saleID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer pRows.Close()

	rec.Payments = make([]domain.ReceiptPayment, 0, 4)
	for pRows.Next() {
		var p domain.ReceiptPayment
		var details []byte
		if err := pRows.Scan(&p.Method, &p.Amount, &details); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		p.Detail = summarizePaymentDetails(p.Method, details)
		rec.Payments = append(rec.Payments, p)
	}

	return rec, nil
}

// summarizePaymentDetails — یک خلاصه‌ی متنی فارسی از JSON details برای چاپ
func summarizePaymentDetails(method domain.PaymentMethod, raw []byte) string {
	if len(raw) == 0 || string(raw) == "{}" {
		return ""
	}
	var d map[string]interface{}
	if err := json.Unmarshal(raw, &d); err != nil {
		return ""
	}

	switch method {
	case domain.PaymentCard:
		parts := []string{}
		if v, ok := d["terminal_id"].(string); ok && v != "" {
			parts = append(parts, "پایانه "+v)
		}
		if v, ok := d["card_last4"].(string); ok && v != "" {
			parts = append(parts, "**** "+v)
		}
		if v, ok := d["reference"].(string); ok && v != "" {
			parts = append(parts, "رهگیری "+v)
		}
		return joinParts(parts, " · ")
	case domain.PaymentCheque:
		parts := []string{}
		if v, ok := d["cheque_number"].(string); ok && v != "" {
			parts = append(parts, "چک "+v)
		}
		if v, ok := d["bank"].(string); ok && v != "" {
			parts = append(parts, "بانک "+v)
		}
		if v, ok := d["due_date"].(string); ok && v != "" {
			parts = append(parts, "سررسید "+v)
		}
		return joinParts(parts, " · ")
	case domain.PaymentCoupon:
		if v, ok := d["code"].(string); ok && v != "" {
			return "کد " + v
		}
	case domain.PaymentOnAccount:
		if v, ok := d["due_date"].(string); ok && v != "" {
			return "سررسید " + v
		}
	}
	return ""
}

func joinParts(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}
