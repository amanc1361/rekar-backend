// Package settlement owns the cross-module rules for settling store invoices
// with treasury vouchers. All mutations lock the invoice row first, so invoice
// edits, returns and concurrent payments observe one stable outstanding amount.
package settlement

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type Kind string

const (
	Sale     Kind = "sale"
	Purchase Kind = "purchase"
)

var ErrInvoiceNotFound = errors.New("settlement invoice not found")

type Snapshot struct {
	ID          uuid.UUID
	PartyID     uuid.UUID
	Number      int64
	Final       decimal.Decimal
	Returned    decimal.Decimal
	Allocated   decimal.Decimal
	Outstanding decimal.Decimal
}

func names(kind Kind) (invoice, returns, allocationColumn string, ok bool) {
	switch kind {
	case Sale:
		return "sale_invoices", "sale_returns", "sale_invoice_id", true
	case Purchase:
		return "purchase_invoices", "purchase_returns", "purchase_invoice_id", true
	default:
		return "", "", "", false
	}
}

// Lock loads the current settlement snapshot while holding the invoice row lock.
func Lock(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, kind Kind, invoiceID uuid.UUID) (*Snapshot, error) {
	invoice, returns, allocationColumn, ok := names(kind)
	if !ok {
		return nil, ErrInvoiceNotFound
	}
	s := &Snapshot{ID: invoiceID}
	query := `SELECT i.party_id, i.invoice_number, i.final_amount,
		COALESCE((SELECT SUM(r.final_amount) FROM ` + returns + ` r WHERE r.tenant_id = i.tenant_id AND r.original_invoice_id = i.id), 0),
		COALESCE((SELECT SUM(a.amount) FROM treasury_invoice_allocations a
		          JOIN treasury_vouchers v ON v.id = a.voucher_id
		         WHERE a.tenant_id = i.tenant_id AND a.` + allocationColumn + ` = i.id AND v.status = 'posted'), 0)
	  FROM ` + invoice + ` i WHERE i.id = $1 AND i.tenant_id = $2 FOR UPDATE OF i`
	if err := tx.QueryRow(ctx, query, invoiceID, tenantID).Scan(&s.PartyID, &s.Number, &s.Final, &s.Returned, &s.Allocated); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvoiceNotFound
		}
		return nil, err
	}
	s.Outstanding = s.Final.Sub(s.Returned).Sub(s.Allocated)
	if s.Outstanding.IsNegative() {
		s.Outstanding = decimal.Zero
	}
	return s, nil
}
