package purchase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

type Line struct {
	VariantAttributes               json.RawMessage `json:"variant_attributes"`
	ReceiptSpecificationValues      json.RawMessage `json:"receipt_specification_values"`
	ReceiptSpecificationDefinitions json.RawMessage `json:"receipt_specification_definitions"`
	LineNo                          int             `json:"line_no"`
	LineType                        LineType        `json:"line_type"`
	VariantID                       *uuid.UUID      `json:"variant_id"`
	WarehouseID                     *uuid.UUID      `json:"warehouse_id"`
	WarehouseName                   string          `json:"warehouse_name"`
	UnitID                          *uuid.UUID      `json:"unit_id"`
	ServiceID                       *uuid.UUID      `json:"service_id"`
	ItemCode                        string          `json:"item_code"`
	ItemName                        string          `json:"item_name"`
	UnitName                        string          `json:"unit_name"`
	Quantity                        decimal.Decimal `json:"quantity"`
	UnitPrice                       decimal.Decimal `json:"unit_price"`
	DiscountPercent                 decimal.Decimal `json:"discount_percent"`
	DiscountAmount                  decimal.Decimal `json:"discount_amount"`
	GrossAmount                     decimal.Decimal `json:"gross_amount"`
	NetAmount                       decimal.Decimal `json:"net_amount"`
	AllocatedCharges                decimal.Decimal `json:"allocated_charges"`
	VATRate                         decimal.Decimal `json:"vat_rate"`
	VATAmount                       decimal.Decimal `json:"vat_amount"`
	Description                     string          `json:"description"`
}

type Charge struct {
	Kind        ChargeKind      `json:"kind"`
	Description string          `json:"description"`
	CalcType    CalcType        `json:"calc_type"`
	Percent     decimal.Decimal `json:"percent"`
	Amount      decimal.Decimal `json:"amount"`
}

type Receipt struct {
	TransactionID uuid.UUID `json:"transaction_id"`
	Number        int64     `json:"number"`
	WarehouseName string    `json:"warehouse_name"`
}

type Voucher struct {
	ID             uuid.UUID `json:"id"`
	DocumentNumber int       `json:"document_number"`
	Status         string    `json:"status"` // از Accounting
}

type Invoice struct {
	ID                    uuid.UUID       `json:"id"`
	FiscalYearID          uuid.UUID       `json:"fiscal_year_id"`
	InvoiceNumber         int64           `json:"invoice_number"`
	InvoiceDate           time.Time       `json:"invoice_date"`
	DueDate               *time.Time      `json:"due_date"`
	SupplierInvoiceNumber string          `json:"supplier_invoice_number"`
	PartyID               uuid.UUID       `json:"party_id"`
	PartyCode             string          `json:"party_code"`
	PartyName             string          `json:"party_name"`
	SettlementType        Settlement      `json:"settlement_type"`
	VATEnabled            bool            `json:"vat_enabled"`
	Description           string          `json:"description"`
	GrossTotal            decimal.Decimal `json:"gross_total"`
	LineDiscountTotal     decimal.Decimal `json:"line_discount_total"`
	LinesNetTotal         decimal.Decimal `json:"lines_net_total"`
	AdditionsTotal        decimal.Decimal `json:"additions_total"`
	DeductionsTotal       decimal.Decimal `json:"deductions_total"`
	VATTotal              decimal.Decimal `json:"vat_total"`
	FinalAmount           decimal.Decimal `json:"final_amount"`
	ReturnedAmount        decimal.Decimal `json:"returned_amount"`
	AllocatedAmount       decimal.Decimal `json:"allocated_amount"`
	OutstandingAmount     decimal.Decimal `json:"outstanding_amount"`
	PaymentStatus         string          `json:"payment_status"`
	LineCount             int             `json:"line_count"`
	GoodsLineCount        int             `json:"goods_line_count"`
	AttachmentName        string          `json:"attachment_name"`
	AttachmentSize        int             `json:"attachment_size"`
	CreatedAt             time.Time       `json:"created_at"`
	Lines                 []Line          `json:"lines,omitempty"`
	Charges               []Charge        `json:"charges,omitempty"`
	Receipts              []Receipt       `json:"receipts,omitempty"`
	Voucher               *Voucher        `json:"voucher,omitempty"`
}

const headCols = `i.id, i.fiscal_year_id, i.invoice_number, i.invoice_date, i.due_date, COALESCE(i.supplier_invoice_number, ''), i.party_id, p.code, p.name,
	i.settlement_type, i.vat_enabled, COALESCE(i.description, ''), i.gross_total, i.line_discount_total, i.lines_net_total, i.additions_total,
	i.deductions_total, i.vat_total, i.final_amount, i.line_count, COALESCE(i.attachment_name, ''), COALESCE(i.attachment_size, 0), i.created_at,
	st.returned_amount, st.allocated_amount, GREATEST(i.final_amount - st.returned_amount - st.allocated_amount, 0),
	CASE WHEN i.final_amount - st.returned_amount <= 0 THEN 'returned'
	     WHEN i.final_amount - st.returned_amount <= st.allocated_amount THEN 'paid'
	     WHEN st.allocated_amount > 0 THEN 'partial' ELSE 'unpaid' END`

const headFrom = ` FROM purchase_invoices i JOIN parties p ON p.id = i.party_id
	LEFT JOIN LATERAL (SELECT
		COALESCE((SELECT SUM(r.final_amount) FROM purchase_returns r WHERE r.tenant_id = i.tenant_id AND r.original_invoice_id = i.id), 0) AS returned_amount,
		COALESCE((SELECT SUM(a.amount) FROM treasury_invoice_allocations a JOIN treasury_vouchers v ON v.id = a.voucher_id
		          WHERE a.tenant_id = i.tenant_id AND a.purchase_invoice_id = i.id AND v.status = 'posted'), 0) AS allocated_amount) st ON TRUE`

func scanHead(row pgx.Row) (*Invoice, error) {
	v := &Invoice{}
	err := row.Scan(&v.ID, &v.FiscalYearID, &v.InvoiceNumber, &v.InvoiceDate, &v.DueDate, &v.SupplierInvoiceNumber, &v.PartyID, &v.PartyCode, &v.PartyName,
		&v.SettlementType, &v.VATEnabled, &v.Description, &v.GrossTotal, &v.LineDiscountTotal, &v.LinesNetTotal, &v.AdditionsTotal,
		&v.DeductionsTotal, &v.VATTotal, &v.FinalAmount, &v.LineCount, &v.AttachmentName, &v.AttachmentSize, &v.CreatedAt,
		&v.ReturnedAmount, &v.AllocatedAmount, &v.OutstandingAmount, &v.PaymentStatus)
	return v, err
}

// Get — فاکتور کامل؛ ردیف‌ها، اضافات/کسورات و رسیدها هرکدام یک کوئری (بدون N+1)
func (m *Manager) Get(ctx context.Context, tenantID, id uuid.UUID) (*Invoice, error) {
	v, err := scanHead(m.db.QueryRow(ctx, `SELECT `+headCols+headFrom+` WHERE i.id = $1 AND i.tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("PURCHASE_NOT_FOUND", "فاکتور یافت نشد", 404)
	}
	if err != nil {
		return nil, wrap(err)
	}
	rows, err := m.db.Query(ctx, `
		SELECT l.line_no, l.line_type, l.variant_id, l.warehouse_id, COALESCE(w.name, ''), l.unit_id, l.service_id, l.item_code, l.item_name, l.unit_name,
		       l.quantity, l.unit_price, l.discount_percent, l.discount_amount, l.gross_amount, l.net_amount, l.allocated_charges, l.vat_rate, l.vat_amount,
		       COALESCE(l.description, ''), l.variant_attributes, l.receipt_specification_values, l.receipt_specification_definitions
		  FROM purchase_invoice_lines l LEFT JOIN warehouses w ON w.id = l.warehouse_id
		 WHERE l.invoice_id = $1 ORDER BY l.line_no`, id)
	if err != nil {
		return nil, wrap(err)
	}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.LineNo, &l.LineType, &l.VariantID, &l.WarehouseID, &l.WarehouseName, &l.UnitID, &l.ServiceID, &l.ItemCode, &l.ItemName,
			&l.UnitName, &l.Quantity, &l.UnitPrice, &l.DiscountPercent, &l.DiscountAmount, &l.GrossAmount, &l.NetAmount, &l.AllocatedCharges,
			&l.VATRate, &l.VATAmount, &l.Description, &l.VariantAttributes, &l.ReceiptSpecificationValues, &l.ReceiptSpecificationDefinitions); err != nil {
			rows.Close()
			return nil, wrap(err)
		}
		if l.LineType == LineGoods {
			v.GoodsLineCount++
		}
		v.Lines = append(v.Lines, l)
	}
	rows.Close()
	rows, err = m.db.Query(ctx, `SELECT kind, description, calc_type, percent, amount FROM purchase_invoice_charges WHERE invoice_id = $1 ORDER BY kind, line_no`, id)
	if err != nil {
		return nil, wrap(err)
	}
	for rows.Next() {
		var c Charge
		if err := rows.Scan(&c.Kind, &c.Description, &c.CalcType, &c.Percent, &c.Amount); err != nil {
			rows.Close()
			return nil, wrap(err)
		}
		v.Charges = append(v.Charges, c)
	}
	rows.Close()
	rows, err = m.db.Query(ctx, `
		SELECT r.transaction_id, t.transaction_number, w.name FROM purchase_invoice_receipts r
		  JOIN inventory_transactions t ON t.id = r.transaction_id JOIN warehouses w ON w.id = r.warehouse_id
		 WHERE r.invoice_id = $1 ORDER BY t.transaction_number`, id)
	if err != nil {
		return nil, wrap(err)
	}
	for rows.Next() {
		var r Receipt
		if err := rows.Scan(&r.TransactionID, &r.Number, &r.WarehouseName); err != nil {
			rows.Close()
			return nil, wrap(err)
		}
		v.Receipts = append(v.Receipts, r)
	}
	rows.Close()
	if ref, err := m.poster.FindVoucher(ctx, tenantID, sourceModule, sourceDocType, id.String()); err == nil && ref != nil {
		v.Voucher = &Voucher{ID: ref.VoucherID, DocumentNumber: ref.DocumentNumber, Status: ref.Status}
	}
	return v, nil
}

// ListSpec — ستون‌های فهرست (پروتکل مشترک listquery / ServerDataTable)
var ListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"invoice_number":          {SQL: "i.invoice_number", Kind: listquery.Number},
		"invoice_date":            {SQL: "i.invoice_date", Kind: listquery.Date},
		"due_date":                {SQL: "i.due_date", Kind: listquery.Date},
		"supplier_invoice_number": {SQL: "COALESCE(i.supplier_invoice_number, '')", Kind: listquery.Text},
		"party_name":              {SQL: "p.name", Kind: listquery.Text},
		"settlement_type":         {SQL: "i.settlement_type", Kind: listquery.Enum},
		"vat_enabled":             {SQL: "CASE WHEN i.vat_enabled THEN 'yes' ELSE 'no' END", Kind: listquery.Enum},
		"final_amount":            {SQL: "i.final_amount", Kind: listquery.Number},
		"line_count":              {SQL: "i.line_count", Kind: listquery.Number},
	},
	DefaultSort: "invoice_number",
	TieBreaker:  "i.id",
}

// List — صفحه‌بندی سمت سرور؛ q: شماره‌ی فاکتور، شماره‌ی فروشنده، نام یا کد طرف حساب
func (m *Manager) List(ctx context.Context, tenantID uuid.UUID, q *listquery.Query, search string, partyID *uuid.UUID) ([]*Invoice, int64, error) {
	conds, args := q.Where(2)
	args = append([]any{tenantID}, args...)
	where := ` WHERE i.tenant_id = $1`
	for _, c := range conds {
		where += " AND " + c
	}
	if s := strings.TrimSpace(search); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(` AND (i.invoice_number::text ILIKE $%[1]d OR i.supplier_invoice_number ILIKE $%[1]d OR p.name ILIKE $%[1]d OR p.code ILIKE $%[1]d)`, len(args))
	}
	if partyID != nil {
		args = append(args, *partyID)
		where += fmt.Sprintf(` AND i.party_id = $%d`, len(args))
	}
	var total int64
	if err := m.db.QueryRow(ctx, `SELECT count(*)`+headFrom+where, args...).Scan(&total); err != nil {
		return nil, 0, wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := m.db.Query(ctx, `SELECT `+headCols+headFrom+where+q.OrderBy()+` `+limit, append(args, largs...)...)
	if err != nil {
		return nil, 0, wrap(err)
	}
	defer rows.Close()
	out := []*Invoice{}
	for rows.Next() {
		v, err := scanHead(rows)
		if err != nil {
			return nil, 0, wrap(err)
		}
		out = append(out, v)
	}
	return out, total, rows.Err()
}

// ── بخش‌های مشترک فاکتورها (هسته‌ی invoicing) ──

type PartyInfo = invoicing.PartyInfo
type GoodsItem = invoicing.GoodsItem

func (m *Manager) PartyInfo(ctx context.Context, tenantID, partyID uuid.UUID) (*PartyInfo, error) {
	p, err := invoicing.LoadPartyInfo(ctx, m.db, m.balances, tenantID, partyID)
	return p, wrap(err)
}

// SearchGoods — قیمت پیش‌فرض خرید = فی آخرین خرید همان کالا
func (m *Manager) SearchGoods(ctx context.Context, tenantID uuid.UUID, q string, limit int, warehouseID *uuid.UUID) ([]invoicing.GoodsItem, error) {
	g, err := invoicing.SearchGoods(ctx, m.db, tenantID, q, limit, invoicing.PriceLastPurchase, warehouseID)
	return g, wrap(err)
}

func (m *Manager) DefaultVATRate(ctx context.Context, tenantID uuid.UUID) (decimal.Decimal, error) {
	r, err := invoicing.DefaultVATRate(ctx, m.db, tenantID)
	return r, wrap(err)
}

func (m *Manager) AttachmentKey(ctx context.Context, tenantID, id uuid.UUID) (key, name, contentType string, err error) {
	key, name, contentType, err = invoicing.AttachmentKey(ctx, m.db, "purchase_invoices", tenantID, id)
	return key, name, contentType, wrap(err)
}

func (m *Manager) SetAttachment(ctx context.Context, tenantID, id uuid.UUID, key, name, contentType string, size int) (string, error) {
	old, err := invoicing.SetAttachment(ctx, m.db, "purchase_invoices", tenantID, id, key, name, contentType, size)
	return old, wrap(err)
}

func (m *Manager) StockLevels(ctx context.Context, tenantID uuid.UUID, keys []invoicing.StockKey) ([]invoicing.StockLevel, error) {
	l, err := invoicing.StockLevels(ctx, m.db, tenantID, keys)
	return l, wrap(err)
}
