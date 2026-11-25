package invoicing

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/shopspring/decimal"
)

// Inventory — موتور رسید و حواله‌ی Inventory (در تراکنش فراخوان)
type Inventory interface {
	TypeID(ctx context.Context, code string) (uuid.UUID, error)
	PostInTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *invdomain.SaveTransactionInput, src *transactions.SourceRef, reactivateSerials bool) (uuid.UUID, *transactions.FinalizeResult, error)
	ReviseInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, in *invdomain.SaveTransactionInput, allowNegative bool) (*transactions.FinalizeResult, error)
	RemoveInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, allowNegative bool) error
}

// StockSync — اثر موجودی ردیف‌های کالای یک فاکتور: یک سند انبار برای هر انبار
type StockSync struct {
	TenantID, UserID, InvoiceID uuid.UUID
	Number                      int64
	Resolved                    *Resolved
	FiscalYearID                uuid.UUID
	TypeCode                    string // نوع سیستمی (رسید خرید / حواله‌ی فروش؛ بدون سند حسابداری خود)
	LinkTable                   string // (invoice_id, warehouse_id, transaction_id[, cost])
	WithCost                    bool   // ستون cost در جدول پیوند (بهای برگشتی Inventory)
	AllowNegative               bool   // فروش: کمبود فقط هشدار؛ خروج ثبت می‌شود
	Description                 string
}

// StockSourceID — مدرک مبدأ سند انبار هر انبار = (فاکتور، انبار). قرارداد Inventory برای هر
// مدرک مبدأ و جهت یک سند می‌پذیرد؛ فاکتور چندانباره چند سند دارد، پس شناسه‌ی پایدار مشتق.
func StockSourceID(invoiceID, warehouseID uuid.UUID) uuid.UUID {
	return uuid.NewSHA1(invoiceID, warehouseID[:])
}

// SyncStock — سند موجود هر انبار ثبت مجدد، انبار تازه سند تازه، انبار حذف‌شده حذف سند.
// جمع بهای برگشتی Inventory (TotalCost هر سند) را برمی‌گرداند — Store بها حساب نمی‌کند.
func SyncStock(ctx context.Context, tx pgx.Tx, inv Inventory, s *StockSync) (decimal.Decimal, error) {
	total := decimal.Zero
	var order []uuid.UUID
	groups := map[uuid.UUID][]invdomain.TransactionLineInput{}
	for i, l := range s.Resolved.Lines {
		if l.In.LineType != LineGoods {
			continue
		}
		wh := *l.In.WarehouseID
		if _, ok := groups[wh]; !ok {
			order = append(order, wh)
		}
		groups[wh] = append(groups[wh], invdomain.TransactionLineInput{VariantID: *l.In.VariantID, UnitID: l.In.UnitID, Quantity: l.In.Quantity,
			UnitCost: s.Resolved.Totals.Lines[i].UnitCost(l.In.Quantity), Description: l.In.Description,
			ReceiptSpecificationValues: l.In.ReceiptSpecificationValues, ReceiptSpecificationDefinitions: l.In.ReceiptSpecificationDefinitions,
			CostSourceLineID: l.CostSource})
	}
	link := pgx.Identifier{s.LinkTable}.Sanitize()
	existing := map[uuid.UUID]uuid.UUID{}
	rows, err := tx.Query(ctx, `SELECT warehouse_id, transaction_id FROM `+link+` WHERE invoice_id = $1`, s.InvoiceID)
	if err != nil {
		return total, err
	}
	for rows.Next() {
		var wh, id uuid.UUID
		if err := rows.Scan(&wh, &id); err != nil {
			rows.Close()
			return total, err
		}
		existing[wh] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return total, err
	}
	for wh, id := range existing {
		if _, ok := groups[wh]; !ok { // پیوند پیش از سند (FK)
			if _, err := tx.Exec(ctx, `DELETE FROM `+link+` WHERE invoice_id = $1 AND warehouse_id = $2`, s.InvoiceID, wh); err != nil {
				return total, err
			}
			if err := inv.RemoveInTx(ctx, tx, s.TenantID, s.UserID, id, s.AllowNegative); err != nil {
				return total, err
			}
		}
	}
	// Only goods need an inventory document type. Service-only invoices still
	// remove old stock documents when an existing invoice is changed to services.
	var typeID uuid.UUID
	if len(order) > 0 {
		typeID, err = inv.TypeID(ctx, s.TypeCode)
		if err != nil {
			return total, err
		}
	}
	for _, wh := range order {
		in := &invdomain.SaveTransactionInput{TypeID: typeID, WarehouseID: wh, DocumentDate: s.Resolved.Date, FiscalYearID: s.FiscalYearID,
			CounterpartyDetailID: &s.Resolved.PartyDetail, Description: s.Description, Lines: groups[wh]}
		var res *transactions.FinalizeResult
		if id, ok := existing[wh]; ok {
			if res, err = inv.ReviseInTx(ctx, tx, s.TenantID, s.UserID, id, in, s.AllowNegative); err != nil {
				return total, err
			}
			if s.WithCost {
				if _, err := tx.Exec(ctx, `UPDATE `+link+` SET cost = $3 WHERE invoice_id = $1 AND warehouse_id = $2`, s.InvoiceID, wh, res.TotalCost); err != nil {
					return total, err
				}
			}
		} else {
			var id uuid.UUID
			src := &transactions.SourceRef{Module: "STORE", DocumentID: StockSourceID(s.InvoiceID, wh), DocumentNumber: fmt.Sprint(s.Number), AllowNegativeStock: s.AllowNegative}
			if id, res, err = inv.PostInTx(ctx, tx, s.TenantID, s.UserID, in, src, false); err != nil {
				return total, err
			}
			q := `INSERT INTO ` + link + ` (invoice_id, warehouse_id, transaction_id) VALUES ($1, $2, $3)`
			args := []any{s.InvoiceID, wh, id}
			if s.WithCost {
				q = `INSERT INTO ` + link + ` (invoice_id, warehouse_id, transaction_id, cost) VALUES ($1, $2, $3, $4)`
				args = append(args, res.TotalCost)
			}
			if _, err := tx.Exec(ctx, q, args...); err != nil {
				return total, err
			}
		}
		total = total.Add(res.TotalCost)
	}
	return total, nil
}

// InsertDetails — ردیف‌ها و اضافات/کسورات محاسبه‌شده (جدول‌های هم‌ساختار هر نوع فاکتور)
func InsertDetails(ctx context.Context, tx pgx.Tx, linesTable, chargesTable string, id uuid.UUID, r *Resolved, charges []ChargeInput) error {
	lt, ct := pgx.Identifier{linesTable}.Sanitize(), pgx.Identifier{chargesTable}.Sanitize()
	for i, l := range r.Lines {
		lr := r.Totals.Lines[i]
		// سند بی‌انبار (پیش‌فاکتور): جدول ردیف‌ها ستون انبار ندارد
		q := `INSERT INTO ` + lt + ` (invoice_id, line_no, line_type, variant_id, warehouse_id, unit_id, service_id, item_code, item_name,
			       unit_name, quantity, unit_price, discount_percent, discount_amount, gross_amount, net_amount, allocated_charges, vat_rate, vat_amount, description)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, NULLIF($20, ''))`
		if r.NoWarehouse {
			q = `INSERT INTO ` + lt + ` (invoice_id, line_no, line_type, variant_id, unit_id, service_id, item_code, item_name,
			       unit_name, quantity, unit_price, discount_percent, discount_amount, gross_amount, net_amount, allocated_charges, vat_rate, vat_amount, description)
			SELECT $1, $2, $3, $4, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, NULLIF($20, '') WHERE $5::uuid IS NULL`
		}
		if _, err := tx.Exec(ctx, q,
			id, i+1, l.In.LineType, l.In.VariantID, l.In.WarehouseID, l.In.UnitID, l.In.ServiceID, l.Code, l.Name, l.Unit,
			l.In.Quantity, l.In.UnitPrice, lr.DiscountPercent, lr.DiscountAmount, lr.Gross, lr.Net, lr.Allocated, l.VATRate, lr.VAT, l.In.Description); err != nil {
			return err
		}
	}
	for i, c := range charges {
		pct := decimal.Zero
		if c.CalcType == Percentage {
			pct = c.Percent
		}
		if _, err := tx.Exec(ctx, `INSERT INTO `+ct+` (invoice_id, kind, line_no, description, calc_type, percent, amount) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, c.Kind, i+1, c.Description, c.CalcType, pct, r.Totals.Charges[i]); err != nil {
			return err
		}
	}
	return nil
}

var _ = time.Time{}
