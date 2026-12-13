package sale

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/shopspring/decimal"
)

type Voucher struct {
	ID             uuid.UUID `json:"id"`
	DocumentNumber int       `json:"document_number"`
	Status         string    `json:"status"` // از Accounting
}

type Invoice struct {
	ID                   uuid.UUID            `json:"id"`
	FiscalYearID         uuid.UUID            `json:"fiscal_year_id"`
	InvoiceNumber        int64                `json:"invoice_number"`
	InvoiceDate          time.Time            `json:"invoice_date"`
	DueDate              *time.Time           `json:"due_date"`
	PartyID              uuid.UUID            `json:"party_id"`
	PartyCode            string               `json:"party_code"`
	PartyName            string               `json:"party_name"`
	SettlementType       invoicing.Settlement `json:"settlement_type"`
	DefaultWarehouseID   *uuid.UUID           `json:"default_warehouse_id"`
	VATEnabled           bool                 `json:"vat_enabled"`
	SendToTaxpayerSystem bool                 `json:"send_to_taxpayer_system"`
	TaxStatus            string               `json:"tax_status"` // وضعیت در صف سامانه‌ی مالیاتی (خالی = ندارد)
	SourceProformaID     *uuid.UUID           `json:"source_proforma_id"`
	SourceProformaNumber *int64               `json:"source_proforma_number"`
	Description          string               `json:"description"`
	GrossTotal           decimal.Decimal      `json:"gross_total"`
	LineDiscountTotal    decimal.Decimal      `json:"line_discount_total"`
	LinesNetTotal        decimal.Decimal      `json:"lines_net_total"`
	AdditionsTotal       decimal.Decimal      `json:"additions_total"`
	DeductionsTotal      decimal.Decimal      `json:"deductions_total"`
	VATTotal             decimal.Decimal      `json:"vat_total"`
	FinalAmount          decimal.Decimal      `json:"final_amount"`
	ReturnedAmount       decimal.Decimal      `json:"returned_amount"`
	AllocatedAmount      decimal.Decimal      `json:"allocated_amount"`
	OutstandingAmount    decimal.Decimal      `json:"outstanding_amount"`
	PaymentStatus        string               `json:"payment_status"`
	CostTotal            decimal.Decimal      `json:"cost_total"`
	LineCount            int                  `json:"line_count"`
	GoodsLineCount       int                  `json:"goods_line_count"`
	AttachmentName       string               `json:"attachment_name"`
	AttachmentSize       int                  `json:"attachment_size"`
	CreatedAt            time.Time            `json:"created_at"`
	Lines                []invoicing.Line     `json:"lines,omitempty"`
	Charges              []invoicing.Charge   `json:"charges,omitempty"`
	Issues               []invoicing.StockDoc `json:"issues,omitempty"`
	Voucher              *Voucher             `json:"voucher,omitempty"`
}

// Only a confirmed direct cancellation releases a sale for reissue.
const acceptedVoidJoin = ` LEFT JOIN tax_submissions tv ON tv.tenant_id=ts.tenant_id
 AND tv.source_type='SALE_VOID' AND tv.source_id=ts.source_id
 AND tv.status='accepted' AND tv.invoice_subject=3 AND ts.status='accepted'
 AND tv.document->>'original_source_type'='SALE_INVOICE'
 AND tv.document->>'original_source_id'=ts.source_id::text `

const saleTaxStatus = `CASE WHEN tv.id IS NOT NULL THEN 'voided' ELSE ts.status END`

const headCols = `i.id, i.fiscal_year_id, i.invoice_number, i.invoice_date, i.due_date, i.party_id, p.code, p.name, i.settlement_type, i.default_warehouse_id,
	i.vat_enabled, i.send_to_taxpayer_system, COALESCE(` + saleTaxStatus + `, ''), COALESCE(i.description, ''), i.gross_total, i.line_discount_total, i.lines_net_total,
	i.additions_total, i.deductions_total, i.vat_total, i.final_amount, i.cost_total, i.line_count, COALESCE(i.attachment_name, ''), COALESCE(i.attachment_size, 0), i.created_at,
	i.source_proforma_id, pf.invoice_number, st.returned_amount, st.allocated_amount,
	GREATEST(i.final_amount - st.returned_amount - st.allocated_amount, 0),
	CASE WHEN i.final_amount - st.returned_amount <= 0 THEN 'returned'
	     WHEN i.final_amount - st.returned_amount <= st.allocated_amount THEN 'paid'
	     WHEN st.allocated_amount > 0 THEN 'partial' ELSE 'unpaid' END`

const headFrom = ` FROM sale_invoices i JOIN parties p ON p.id = i.party_id
	LEFT JOIN tax_submissions ts ON ts.tenant_id = i.tenant_id AND ts.source_type = 'SALE_INVOICE' AND ts.source_id = i.id ` + acceptedVoidJoin + `
	LEFT JOIN proforma_invoices pf ON pf.id = i.source_proforma_id
	LEFT JOIN LATERAL (SELECT
		COALESCE((SELECT SUM(r.final_amount) FROM sale_returns r WHERE r.tenant_id = i.tenant_id AND r.original_invoice_id = i.id), 0) AS returned_amount,
		COALESCE((SELECT SUM(a.amount) FROM treasury_invoice_allocations a JOIN treasury_vouchers v ON v.id = a.voucher_id
		          WHERE a.tenant_id = i.tenant_id AND a.sale_invoice_id = i.id AND v.status = 'posted'), 0) AS allocated_amount) st ON TRUE`

func scanHead(row pgx.Row) (*Invoice, error) {
	v := &Invoice{}
	err := row.Scan(&v.ID, &v.FiscalYearID, &v.InvoiceNumber, &v.InvoiceDate, &v.DueDate, &v.PartyID, &v.PartyCode, &v.PartyName, &v.SettlementType, &v.DefaultWarehouseID,
		&v.VATEnabled, &v.SendToTaxpayerSystem, &v.TaxStatus, &v.Description, &v.GrossTotal, &v.LineDiscountTotal, &v.LinesNetTotal,
		&v.AdditionsTotal, &v.DeductionsTotal, &v.VATTotal, &v.FinalAmount, &v.CostTotal, &v.LineCount, &v.AttachmentName, &v.AttachmentSize, &v.CreatedAt,
		&v.SourceProformaID, &v.SourceProformaNumber, &v.ReturnedAmount, &v.AllocatedAmount, &v.OutstandingAmount, &v.PaymentStatus)
	return v, err
}

func (m *Manager) Get(ctx context.Context, tenantID, id uuid.UUID) (*Invoice, error) {
	v, err := scanHead(m.db.QueryRow(ctx, `SELECT `+headCols+headFrom+` WHERE i.id = $1 AND i.tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SALE_NOT_FOUND", "فاکتور یافت نشد", 404)
	}
	if err != nil {
		return nil, wrap(err)
	}
	if v.Lines, v.Charges, v.GoodsLineCount, err = invoicing.LoadDetails(ctx, m.db, "sale_invoice_lines", "sale_invoice_charges", id); err != nil {
		return nil, wrap(err)
	}
	if err := loadEmployeeShares(ctx, m.db, id, v.Lines); err != nil {
		return nil, wrap(err)
	}
	if err := loadDimensions(ctx, m.db, id, v.Lines); err != nil {
		return nil, wrap(err)
	}
	if v.Issues, err = invoicing.LoadStockDocs(ctx, m.db, "sale_invoice_issues", true, id); err != nil {
		return nil, wrap(err)
	}
	if ref, err := m.poster.FindVoucher(ctx, tenantID, sourceModule, sourceDocType, id.String()); err == nil && ref != nil {
		v.Voucher = &Voucher{ID: ref.VoucherID, DocumentNumber: ref.DocumentNumber, Status: ref.Status}
	}
	return v, nil
}

var ListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"invoice_number":  {SQL: "i.invoice_number", Kind: listquery.Number},
		"invoice_date":    {SQL: "i.invoice_date", Kind: listquery.Date},
		"due_date":        {SQL: "i.due_date", Kind: listquery.Date},
		"party_name":      {SQL: "p.name", Kind: listquery.Text},
		"settlement_type": {SQL: "i.settlement_type", Kind: listquery.Enum},
		"vat_enabled":     {SQL: "CASE WHEN i.vat_enabled THEN 'yes' ELSE 'no' END", Kind: listquery.Enum},
		"tax_status":      {SQL: "COALESCE(" + saleTaxStatus + ", 'none')", Kind: listquery.Enum},
		"final_amount":    {SQL: "i.final_amount", Kind: listquery.Number},
		"line_count":      {SQL: "i.line_count", Kind: listquery.Number},
	},
	DefaultSort: "invoice_number",
	TieBreaker:  "i.id",
}

// List — جست‌وجو: شماره‌ی فاکتور، نام یا کد طرف حساب
func (m *Manager) List(ctx context.Context, tenantID uuid.UUID, q *listquery.Query, search string, partyID *uuid.UUID) ([]*Invoice, int64, error) {
	conds, args := q.Where(2)
	args = append([]any{tenantID}, args...)
	where := ` WHERE i.tenant_id = $1`
	for _, c := range conds {
		where += " AND " + c
	}
	if s := strings.TrimSpace(search); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(` AND (i.invoice_number::text ILIKE $%[1]d OR p.name ILIKE $%[1]d OR p.code ILIKE $%[1]d)`, len(args))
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

// ── بخش‌های مشترک (هسته‌ی invoicing) ──

func (m *Manager) PartyInfo(ctx context.Context, tenantID, partyID uuid.UUID) (*invoicing.PartyInfo, error) {
	p, err := invoicing.LoadPartyInfo(ctx, m.db, m.balances, tenantID, partyID)
	return p, wrap(err)
}

// SearchGoods / FindByBarcode — قیمت پیش‌فرض فروش = قیمت فعال فهرست قیمت پیش‌فرض
func (m *Manager) SearchGoods(ctx context.Context, tenantID uuid.UUID, q string, limit int, warehouseID *uuid.UUID) ([]invoicing.GoodsItem, error) {
	g, err := invoicing.SearchGoods(ctx, m.db, tenantID, q, limit, invoicing.PriceSaleList, warehouseID)
	return g, wrap(err)
}

func (m *Manager) FindByBarcode(ctx context.Context, tenantID uuid.UUID, code string, warehouseID *uuid.UUID) (*invoicing.GoodsItem, error) {
	g, err := invoicing.FindByBarcode(ctx, m.db, tenantID, code, invoicing.PriceSaleList, warehouseID)
	return g, wrap(err)
}

func (m *Manager) StockLevels(ctx context.Context, tenantID uuid.UUID, keys []invoicing.StockKey) ([]invoicing.StockLevel, error) {
	l, err := invoicing.StockLevels(ctx, m.db, tenantID, keys)
	return l, wrap(err)
}

func (m *Manager) Meta(ctx context.Context, tenantID, userID uuid.UUID) (map[string]any, error) {
	n, err := invoicing.PreviewNumber(ctx, m.db, tenantID, "sale_invoices")
	if err != nil {
		return nil, wrap(err)
	}
	rate, err := invoicing.DefaultVATRate(ctx, m.db, tenantID)
	if err != nil {
		return nil, wrap(err)
	}
	return map[string]any{"next_number": n, "default_vat_rate": rate, "send_to_taxpayer_default": m.SendToTaxpayerDefault(ctx, tenantID, userID)}, nil
}

func (m *Manager) AttachmentKey(ctx context.Context, tenantID, id uuid.UUID) (key, name, contentType string, err error) {
	key, name, contentType, err = invoicing.AttachmentKey(ctx, m.db, "sale_invoices", tenantID, id)
	return key, name, contentType, wrap(err)
}

func (m *Manager) SetAttachment(ctx context.Context, tenantID, id uuid.UUID, key, name, contentType string, size int) (string, error) {
	old, err := invoicing.SetAttachment(ctx, m.db, "sale_invoices", tenantID, id, key, name, contentType, size)
	return old, wrap(err)
}
