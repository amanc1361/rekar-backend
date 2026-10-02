package purchase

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
	"github.com/shopspring/decimal"
)

type Line struct {
	LineNo           int             `json:"line_no"`
	LineType         LineType        `json:"line_type"`
	VariantID        *uuid.UUID      `json:"variant_id"`
	WarehouseID      *uuid.UUID      `json:"warehouse_id"`
	WarehouseName    string          `json:"warehouse_name"`
	UnitID           *uuid.UUID      `json:"unit_id"`
	ServiceID        *uuid.UUID      `json:"service_id"`
	ItemCode         string          `json:"item_code"`
	ItemName         string          `json:"item_name"`
	UnitName         string          `json:"unit_name"`
	Quantity         decimal.Decimal `json:"quantity"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	DiscountPercent  decimal.Decimal `json:"discount_percent"`
	DiscountAmount   decimal.Decimal `json:"discount_amount"`
	GrossAmount      decimal.Decimal `json:"gross_amount"`
	NetAmount        decimal.Decimal `json:"net_amount"`
	AllocatedCharges decimal.Decimal `json:"allocated_charges"`
	VATRate          decimal.Decimal `json:"vat_rate"`
	VATAmount        decimal.Decimal `json:"vat_amount"`
	Description      string          `json:"description"`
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

const headCols = `i.id, i.fiscal_year_id, i.invoice_number, i.invoice_date, COALESCE(i.supplier_invoice_number, ''), i.party_id, p.code, p.name,
	i.settlement_type, i.vat_enabled, COALESCE(i.description, ''), i.gross_total, i.line_discount_total, i.lines_net_total, i.additions_total,
	i.deductions_total, i.vat_total, i.final_amount, i.line_count, COALESCE(i.attachment_name, ''), COALESCE(i.attachment_size, 0), i.created_at`

const headFrom = ` FROM purchase_invoices i JOIN parties p ON p.id = i.party_id`

func scanHead(row pgx.Row) (*Invoice, error) {
	v := &Invoice{}
	err := row.Scan(&v.ID, &v.FiscalYearID, &v.InvoiceNumber, &v.InvoiceDate, &v.SupplierInvoiceNumber, &v.PartyID, &v.PartyCode, &v.PartyName,
		&v.SettlementType, &v.VATEnabled, &v.Description, &v.GrossTotal, &v.LineDiscountTotal, &v.LinesNetTotal, &v.AdditionsTotal,
		&v.DeductionsTotal, &v.VATTotal, &v.FinalAmount, &v.LineCount, &v.AttachmentName, &v.AttachmentSize, &v.CreatedAt)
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
		       COALESCE(l.description, '')
		  FROM purchase_invoice_lines l LEFT JOIN warehouses w ON w.id = l.warehouse_id
		 WHERE l.invoice_id = $1 ORDER BY l.line_no`, id)
	if err != nil {
		return nil, wrap(err)
	}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.LineNo, &l.LineType, &l.VariantID, &l.WarehouseID, &l.WarehouseName, &l.UnitID, &l.ServiceID, &l.ItemCode, &l.ItemName,
			&l.UnitName, &l.Quantity, &l.UnitPrice, &l.DiscountPercent, &l.DiscountAmount, &l.GrossAmount, &l.NetAmount, &l.AllocatedCharges,
			&l.VATRate, &l.VATAmount, &l.Description); err != nil {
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

// PartyInfo — اطلاعات کاربردی طرف حساب؛ مانده از Accounting (مرجع مانده)
type PartyInfo struct {
	ID      uuid.UUID       `json:"id"`
	Code    string          `json:"code"`
	Name    string          `json:"name"`
	Mobile  string          `json:"mobile"`
	Balance decimal.Decimal `json:"balance"` // بدهکار − بستانکار
}

func (m *Manager) PartyInfo(ctx context.Context, tenantID, partyID uuid.UUID) (*PartyInfo, error) {
	p := &PartyInfo{ID: partyID}
	var detail uuid.UUID
	err := m.db.QueryRow(ctx, `SELECT code, name, COALESCE(mobile, ''), accounting_detail_id FROM parties WHERE id = $1 AND tenant_id = $2`, partyID, tenantID).
		Scan(&p.Code, &p.Name, &p.Mobile, &detail)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("PARTY_NOT_FOUND", "طرف حساب یافت نشد", 404)
	}
	if err != nil {
		return nil, wrap(err)
	}
	b, err := m.balances.Balances(ctx, tenantID, []uuid.UUID{detail})
	if err != nil {
		return nil, wrap(err)
	}
	p.Balance = b[detail]
	return p, nil
}

// GoodsItem — نتیجه‌ی جست‌وجوی کالا برای ردیف خرید
type GoodsItem struct {
	VariantID     uuid.UUID       `json:"variant_id"`
	Code          string          `json:"code"`
	Name          string          `json:"name"`
	TrackingType  string          `json:"tracking_type"`
	BaseUnitID    uuid.UUID       `json:"base_unit_id"`
	Units         []GoodsUnit     `json:"units"`
	VATRate       decimal.Decimal `json:"vat_rate"`
	LastUnitPrice decimal.Decimal `json:"last_unit_price"` // فی آخرین خرید همین کالا (پیش‌فرض)
}

type GoodsUnit struct {
	ID     uuid.UUID       `json:"id"`
	Name   string          `json:"name"`
	Factor decimal.Decimal `json:"factor"`
}

// SearchGoods — کد، نام/شرح، SKU یا بارکد؛ واحدها، نرخ مالیات و آخرین فی در همان کوئری
func (m *Manager) SearchGoods(ctx context.Context, tenantID uuid.UUID, q string, limit int) ([]GoodsItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := m.db.Query(ctx, `
		SELECT c.variant_id, c.code, c.display_name, c.tracking_type::text, c.base_unit_id,
		       (SELECT json_agg(json_build_object('id', u.id, 'name', u.name, 'factor', pu.conversion_factor) ORDER BY pu.is_base DESC, pu.conversion_factor)
		          FROM product_units pu JOIN units u ON u.id = pu.unit_id WHERE pu.product_id = c.product_id AND pu.is_active),
		       COALESCE((SELECT tp.rate FROM products p JOIN tax_profiles tp ON tp.id = p.tax_profile_id AND tp.is_active WHERE p.id = c.product_id),
		                (SELECT rate FROM tax_profiles WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1), 0),
		       COALESCE((SELECT l.unit_price FROM purchase_invoice_lines l JOIN purchase_invoices i ON i.id = l.invoice_id
		                  WHERE i.tenant_id = $1 AND l.variant_id = c.variant_id ORDER BY i.invoice_date DESC, i.invoice_number DESC LIMIT 1), 0)
		  FROM variant_catalog c
		 WHERE c.tenant_id = $1 AND c.is_active
		   AND ($2 = '' OR c.code ILIKE $2 || '%' OR c.display_name ILIKE '%' || $2 || '%' OR c.sku ILIKE $2 || '%'
		        OR EXISTS (SELECT 1 FROM product_barcodes b WHERE b.variant_id = c.variant_id AND b.is_active AND b.barcode = $2))
		 ORDER BY (c.code = $2) DESC, c.code
		 LIMIT $3`, tenantID, strings.TrimSpace(q), limit)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []GoodsItem{}
	for rows.Next() {
		var g GoodsItem
		var units []byte
		if err := rows.Scan(&g.VariantID, &g.Code, &g.Name, &g.TrackingType, &g.BaseUnitID, &units, &g.VATRate, &g.LastUnitPrice); err != nil {
			return nil, wrap(err)
		}
		_ = json.Unmarshal(units, &g.Units)
		out = append(out, g)
	}
	return out, rows.Err()
}

// DefaultVATRate — نرخ پروفایل مالیاتی پیش‌فرض (برای پیش‌نمایش ردیف خدمت در فرم)
func (m *Manager) DefaultVATRate(ctx context.Context, tenantID uuid.UUID) (decimal.Decimal, error) {
	var r decimal.Decimal
	err := m.db.QueryRow(ctx, `SELECT COALESCE((SELECT rate FROM tax_profiles WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1), 0)`, tenantID).Scan(&r)
	return r, wrap(err)
}

// ── پیوست ──────────────────────────────────────────────────────────────

func (m *Manager) AttachmentKey(ctx context.Context, tenantID, id uuid.UUID) (key, name, contentType string, err error) {
	var k, n, t *string
	err = m.db.QueryRow(ctx, `SELECT attachment_key, attachment_name, attachment_type FROM purchase_invoices WHERE id = $1 AND tenant_id = $2`, id, tenantID).Scan(&k, &n, &t)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", apperror.New("PURCHASE_NOT_FOUND", "فاکتور یافت نشد", 404)
	}
	if err != nil || k == nil {
		return "", "", "", wrap(err)
	}
	return *k, *n, *t, nil
}

// SetAttachment — پیوست تازه را ثبت و کلید پیوست قبلی را (برای پاک کردن از ذخیره‌سازی) برمی‌گرداند
func (m *Manager) SetAttachment(ctx context.Context, tenantID, id uuid.UUID, key, name, contentType string, size int) (string, error) {
	var old *string
	err := m.db.QueryRow(ctx, `
		WITH prev AS (SELECT attachment_key FROM purchase_invoices WHERE id = $1 AND tenant_id = $2 FOR UPDATE)
		UPDATE purchase_invoices SET attachment_key = $3, attachment_name = $4, attachment_type = NULLIF($5, ''), attachment_size = $6, updated_at = NOW()
		 WHERE id = $1 AND tenant_id = $2 RETURNING (SELECT attachment_key FROM prev)`,
		id, tenantID, nilIfEmpty(key), nilIfEmpty(name), contentType, nilIfZero(size)).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperror.New("PURCHASE_NOT_FOUND", "فاکتور یافت نشد", 404)
	}
	if err != nil {
		return "", wrap(err)
	}
	if old != nil {
		return *old, nil
	}
	return "", nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nilIfZero(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}
