package returns

import (
	"context"
	"encoding/json"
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

type Line struct {
	VariantAttributes json.RawMessage `json:"variant_attributes"`
	LineNo            int             `json:"line_no"`
	OriginalLineID    uuid.UUID       `json:"original_line_id"`
	VariantID         uuid.UUID       `json:"variant_id"`
	WarehouseID       uuid.UUID       `json:"warehouse_id"`
	WarehouseName     string          `json:"warehouse_name"`
	UnitID            uuid.UUID       `json:"unit_id"`
	ItemCode          string          `json:"item_code"`
	ItemName          string          `json:"item_name"`
	UnitName          string          `json:"unit_name"`
	Quantity          decimal.Decimal `json:"quantity"`
	OriginalUnitPrice decimal.Decimal `json:"original_unit_price"`
	UnitPrice         decimal.Decimal `json:"unit_price"`
	DiscountPercent   decimal.Decimal `json:"discount_percent"`
	DiscountAmount    decimal.Decimal `json:"discount_amount"`
	GrossAmount       decimal.Decimal `json:"gross_amount"`
	NetAmount         decimal.Decimal `json:"net_amount"`
	VATRate           decimal.Decimal `json:"vat_rate"`
	VATAmount         decimal.Decimal `json:"vat_amount"`
	Description       string          `json:"description"`
}

type Voucher struct {
	ID             uuid.UUID `json:"id"`
	DocumentNumber int       `json:"document_number"`
	Status         string    `json:"status"`
}

type Return struct {
	ID                    uuid.UUID            `json:"id"`
	FiscalYearID          uuid.UUID            `json:"fiscal_year_id"`
	ReturnNumber          int64                `json:"return_number"`
	ReturnDate            time.Time            `json:"return_date"`
	OriginalInvoiceID     uuid.UUID            `json:"original_invoice_id"`
	OriginalInvoiceNumber int64                `json:"original_invoice_number"`
	OriginalInvoiceDate   time.Time            `json:"original_invoice_date"`
	PartyID               uuid.UUID            `json:"party_id"`
	PartyCode             string               `json:"party_code"`
	PartyName             string               `json:"party_name"`
	VATEnabled            bool                 `json:"vat_enabled"`
	SendToTaxpayerSystem  bool                 `json:"send_to_taxpayer_system"`
	TaxStatus             string               `json:"tax_status"`
	Description           string               `json:"description"`
	GrossTotal            decimal.Decimal      `json:"gross_total"`
	LineDiscountTotal     decimal.Decimal      `json:"line_discount_total"`
	LinesNetTotal         decimal.Decimal      `json:"lines_net_total"`
	AdditionsTotal        decimal.Decimal      `json:"additions_total"`
	DeductionsTotal       decimal.Decimal      `json:"deductions_total"`
	VATTotal              decimal.Decimal      `json:"vat_total"`
	FinalAmount           decimal.Decimal      `json:"final_amount"`
	CostTotal             decimal.Decimal      `json:"cost_total"`
	LineCount             int                  `json:"line_count"`
	AttachmentName        string               `json:"attachment_name"`
	AttachmentSize        int                  `json:"attachment_size"`
	CreatedAt             time.Time            `json:"created_at"`
	Lines                 []Line               `json:"lines,omitempty"`
	Charges               []invoicing.Charge   `json:"charges,omitempty"`
	StockDocs             []invoicing.StockDoc `json:"stock_docs,omitempty"`
	Voucher               *Voucher             `json:"voucher,omitempty"`
}

func (m *Manager) headSQL() (cols, from string) {
	tax := "''"
	from = ` FROM ` + id(m.c.returns) + ` r JOIN parties p ON p.id = r.party_id JOIN ` + id(m.c.origInvoices) + ` o ON o.id = r.original_invoice_id`
	if m.kind == Sale {
		tax = "COALESCE(ts.status, '')"
		from += ` LEFT JOIN tax_submissions ts ON ts.tenant_id = r.tenant_id AND ts.source_type = 'SALE_RETURN' AND ts.source_id = r.id`
	}
	cols = `r.id, r.fiscal_year_id, r.return_number, r.return_date, r.original_invoice_id, o.invoice_number, o.invoice_date, r.party_id, p.code, p.name,
		r.vat_enabled, r.send_to_taxpayer_system, ` + tax + `, COALESCE(r.description, ''), r.gross_total, r.line_discount_total, r.lines_net_total,
		r.additions_total, r.deductions_total, r.vat_total, r.final_amount, r.cost_total, r.line_count, COALESCE(r.attachment_name, ''), COALESCE(r.attachment_size, 0), r.created_at`
	return
}

func scanHead(row pgx.Row) (*Return, error) {
	v := &Return{}
	err := row.Scan(&v.ID, &v.FiscalYearID, &v.ReturnNumber, &v.ReturnDate, &v.OriginalInvoiceID, &v.OriginalInvoiceNumber, &v.OriginalInvoiceDate,
		&v.PartyID, &v.PartyCode, &v.PartyName, &v.VATEnabled, &v.SendToTaxpayerSystem, &v.TaxStatus, &v.Description, &v.GrossTotal, &v.LineDiscountTotal,
		&v.LinesNetTotal, &v.AdditionsTotal, &v.DeductionsTotal, &v.VATTotal, &v.FinalAmount, &v.CostTotal, &v.LineCount, &v.AttachmentName, &v.AttachmentSize, &v.CreatedAt)
	return v, err
}

func (m *Manager) Get(ctx context.Context, tenantID, rid uuid.UUID) (*Return, error) {
	cols, from := m.headSQL()
	v, err := scanHead(m.db.QueryRow(ctx, `SELECT `+cols+from+` WHERE r.id = $1 AND r.tenant_id = $2`, rid, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("RETURN_NOT_FOUND", "برگشت یافت نشد", 404)
	}
	if err != nil {
		return nil, m.wrap(err)
	}
	rows, err := m.db.Query(ctx, `SELECT l.line_no, l.original_line_id, l.variant_id, l.warehouse_id, w.name, l.unit_id, l.item_code, l.item_name, l.unit_name,
	       l.quantity, l.original_unit_price, l.unit_price, l.discount_percent, l.discount_amount, l.gross_amount, l.net_amount, l.vat_rate, l.vat_amount,
	       COALESCE(l.description, ''), l.variant_attributes FROM `+id(m.c.lines)+` l JOIN warehouses w ON w.id = l.warehouse_id WHERE l.return_id = $1 ORDER BY l.line_no`, rid)
	if err != nil {
		return nil, m.wrap(err)
	}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.LineNo, &l.OriginalLineID, &l.VariantID, &l.WarehouseID, &l.WarehouseName, &l.UnitID, &l.ItemCode, &l.ItemName, &l.UnitName,
			&l.Quantity, &l.OriginalUnitPrice, &l.UnitPrice, &l.DiscountPercent, &l.DiscountAmount, &l.GrossAmount, &l.NetAmount, &l.VATRate, &l.VATAmount, &l.Description, &l.VariantAttributes); err != nil {
			rows.Close()
			return nil, m.wrap(err)
		}
		v.Lines = append(v.Lines, l)
	}
	rows.Close()
	if _, v.Charges, _, err = loadCharges(ctx, m, rid); err != nil {
		return nil, m.wrap(err)
	}
	if v.StockDocs, err = invoicing.LoadStockDocs(ctx, m.db, m.c.stock, true, rid); err != nil {
		return nil, m.wrap(err)
	}
	if ref, err := m.poster.FindVoucher(ctx, tenantID, "STORE", m.c.sourceDocType, rid.String()); err == nil && ref != nil {
		v.Voucher = &Voucher{ID: ref.VoucherID, DocumentNumber: ref.DocumentNumber, Status: ref.Status}
	}
	return v, nil
}

func loadCharges(ctx context.Context, m *Manager, rid uuid.UUID) ([]invoicing.Line, []invoicing.Charge, int, error) {
	rows, err := m.db.Query(ctx, `SELECT kind, description, calc_type, percent, amount FROM `+id(m.c.charges)+` WHERE invoice_id = $1 ORDER BY kind, line_no`, rid)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()
	var out []invoicing.Charge
	for rows.Next() {
		var c invoicing.Charge
		if err := rows.Scan(&c.Kind, &c.Description, &c.CalcType, &c.Percent, &c.Amount); err != nil {
			return nil, nil, 0, err
		}
		out = append(out, c)
	}
	return nil, out, 0, rows.Err()
}

var ListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"return_number":           {SQL: "r.return_number", Kind: listquery.Number},
		"return_date":             {SQL: "r.return_date", Kind: listquery.Date},
		"original_invoice_number": {SQL: "o.invoice_number", Kind: listquery.Number},
		"party_name":              {SQL: "p.name", Kind: listquery.Text},
		"final_amount":            {SQL: "r.final_amount", Kind: listquery.Number},
		"line_count":              {SQL: "r.line_count", Kind: listquery.Number},
	},
	DefaultSort: "return_number",
	TieBreaker:  "r.id",
}

// List — جست‌وجو: شماره‌ی برگشت، شماره‌ی فاکتور اصلی، نام یا کد طرف حساب؛ فیلتر فاکتور اصلی
func (m *Manager) List(ctx context.Context, tenantID uuid.UUID, q *listquery.Query, search string, originalID *uuid.UUID) ([]*Return, int64, error) {
	cols, from := m.headSQL()
	conds, args := q.Where(2)
	args = append([]any{tenantID}, args...)
	where := ` WHERE r.tenant_id = $1`
	for _, c := range conds {
		where += " AND " + c
	}
	if s := strings.TrimSpace(search); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(` AND (r.return_number::text ILIKE $%[1]d OR o.invoice_number::text ILIKE $%[1]d OR p.name ILIKE $%[1]d OR p.code ILIKE $%[1]d)`, len(args))
	}
	if originalID != nil {
		args = append(args, *originalID)
		where += fmt.Sprintf(` AND r.original_invoice_id = $%d`, len(args))
	}
	var total int64
	if err := m.db.QueryRow(ctx, `SELECT count(*)`+from+where, args...).Scan(&total); err != nil {
		return nil, 0, m.wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := m.db.Query(ctx, `SELECT `+cols+from+where+q.OrderBy()+` `+limit, append(args, largs...)...)
	if err != nil {
		return nil, 0, m.wrap(err)
	}
	defer rows.Close()
	out := []*Return{}
	for rows.Next() {
		v, err := scanHead(rows)
		if err != nil {
			return nil, 0, m.wrap(err)
		}
		out = append(out, v)
	}
	return out, total, rows.Err()
}

// ReturnableLine — ردیف کالای فاکتور اصلی با مقدار باقی‌مانده‌ی قابل برگشت
type ReturnableLine struct {
	OriginalLineID       uuid.UUID       `json:"original_line_id"`
	LineNo               int             `json:"line_no"`
	VariantID            uuid.UUID       `json:"variant_id"`
	ItemCode             string          `json:"item_code"`
	ItemName             string          `json:"item_name"`
	UnitName             string          `json:"unit_name"`
	WarehouseName        string          `json:"warehouse_name"`
	OriginalQuantity     decimal.Decimal `json:"original_quantity"`
	PreviouslyReturned   decimal.Decimal `json:"previously_returned"`
	RemainingReturnable  decimal.Decimal `json:"remaining_returnable"`
	OriginalUnitPrice    decimal.Decimal `json:"original_unit_price"`
	OriginalDiscountRate decimal.Decimal `json:"original_discount_percent"`
	VATRate              decimal.Decimal `json:"vat_rate"`
}

type Returnable struct {
	InvoiceID          uuid.UUID        `json:"invoice_id"`
	InvoiceNumber      int64            `json:"invoice_number"`
	InvoiceDate        time.Time        `json:"invoice_date"`
	PartyName          string           `json:"party_name"`
	PartyCode          string           `json:"party_code"`
	FinalAmount        decimal.Decimal  `json:"final_amount"`
	VATEnabled         bool             `json:"vat_enabled"`
	SendToTaxpayer     bool             `json:"send_to_taxpayer_system"`
	Lines              []ReturnableLine `json:"lines"` // فقط کالا
	HasReturnableGoods bool             `json:"has_returnable_goods"`
}

// Returnable — اطلاعات فاکتور اصلی و ردیف‌های کالای قابل برگشت (exclude: برگشت در حال ویرایش)
func (m *Manager) Returnable(ctx context.Context, tenantID, invoiceID uuid.UUID, exclude *uuid.UUID) (*Returnable, error) {
	o, err := m.loadOriginal(ctx, m.db, tenantID, invoiceID, exclude)
	if err != nil {
		return nil, m.wrap(err)
	}
	r := &Returnable{InvoiceID: o.ID, InvoiceNumber: o.Number, InvoiceDate: o.Date, PartyName: o.PartyName, PartyCode: o.PartyCode,
		FinalAmount: o.FinalAmount, VATEnabled: o.VATEnabled, SendToTaxpayer: o.SendToTax, Lines: []ReturnableLine{}}
	for _, l := range o.Lines {
		if l.LineType != "goods" {
			continue // خدمت برگشت‌پذیر نیست
		}
		rem := l.Quantity.Sub(l.Returned)
		r.Lines = append(r.Lines, ReturnableLine{OriginalLineID: l.ID, LineNo: l.LineNo, VariantID: l.VariantID, ItemCode: l.Code, ItemName: l.Name,
			UnitName: l.Unit, WarehouseName: l.WarehouseName, OriginalQuantity: l.Quantity, PreviouslyReturned: l.Returned, RemainingReturnable: rem,
			OriginalUnitPrice: l.UnitPrice, OriginalDiscountRate: l.Discount, VATRate: l.VATRate})
		r.HasReturnableGoods = true
	}
	return r, nil
}

func (m *Manager) NextNumber(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	var n int64
	err := m.db.QueryRow(ctx, `SELECT COALESCE(MAX(return_number), 0) + 1 FROM `+id(m.c.returns)+` WHERE tenant_id = $1`, tenantID).Scan(&n)
	return n, m.wrap(err)
}

func (m *Manager) AttachmentKey(ctx context.Context, tenantID, rid uuid.UUID) (key, name, contentType string, err error) {
	key, name, contentType, err = invoicing.AttachmentKey(ctx, m.db, m.c.returns, tenantID, rid)
	return key, name, contentType, m.wrap(err)
}

func (m *Manager) SetAttachment(ctx context.Context, tenantID, rid uuid.UUID, key, name, contentType string, size int) (string, error) {
	old, err := invoicing.SetAttachment(ctx, m.db, m.c.returns, tenantID, rid, key, name, contentType, size)
	return old, m.wrap(err)
}
