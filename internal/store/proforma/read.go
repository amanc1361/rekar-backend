package proforma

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

type Proforma struct {
	ID                  uuid.UUID            `json:"id"`
	InvoiceNumber       int64                `json:"invoice_number"`
	InvoiceDate         time.Time            `json:"invoice_date"`
	ValidUntil          time.Time            `json:"valid_until"`
	Expired             bool                 `json:"expired"` // محاسباتی: valid_until < امروز
	PartyID             uuid.UUID            `json:"party_id"`
	PartyCode           string               `json:"party_code"`
	PartyName           string               `json:"party_name"`
	SettlementType      invoicing.Settlement `json:"settlement_type"`
	DefaultWarehouseID  *uuid.UUID           `json:"default_warehouse_id"`
	VATEnabled          bool                 `json:"vat_enabled"`
	Description         string               `json:"description"`
	GrossTotal          decimal.Decimal      `json:"gross_total"`
	LineDiscountTotal   decimal.Decimal      `json:"line_discount_total"`
	LinesNetTotal       decimal.Decimal      `json:"lines_net_total"`
	AdditionsTotal      decimal.Decimal      `json:"additions_total"`
	DeductionsTotal     decimal.Decimal      `json:"deductions_total"`
	VATTotal            decimal.Decimal      `json:"vat_total"`
	FinalAmount         decimal.Decimal      `json:"final_amount"`
	LineCount           int                  `json:"line_count"`
	GoodsLineCount      int                  `json:"goods_line_count"`
	AttachmentName      string               `json:"attachment_name"`
	AttachmentSize      int                  `json:"attachment_size"`
	CreatedAt           time.Time            `json:"created_at"`
	ConvertedSaleID     *uuid.UUID           `json:"converted_sale_id"` // از رابطه، نه ستون تکراری
	ConvertedSaleNumber *int64               `json:"converted_sale_number"`
	Lines               []invoicing.Line     `json:"lines,omitempty"`
	Charges             []invoicing.Charge   `json:"charges,omitempty"`
}

const headCols = `f.id, f.invoice_number, f.invoice_date, f.valid_until, f.valid_until < CURRENT_DATE, f.party_id, p.code, p.name, f.settlement_type,
	f.default_warehouse_id, f.vat_enabled, COALESCE(f.description, ''), f.gross_total, f.line_discount_total, f.lines_net_total, f.additions_total,
	f.deductions_total, f.vat_total, f.final_amount, f.line_count, COALESCE(f.attachment_name, ''), COALESCE(f.attachment_size, 0), f.created_at, s.id, s.invoice_number`

const headFrom = ` FROM proforma_invoices f JOIN parties p ON p.id = f.party_id LEFT JOIN sale_invoices s ON s.source_proforma_id = f.id`

func scanHead(row pgx.Row) (*Proforma, error) {
	v := &Proforma{}
	err := row.Scan(&v.ID, &v.InvoiceNumber, &v.InvoiceDate, &v.ValidUntil, &v.Expired, &v.PartyID, &v.PartyCode, &v.PartyName, &v.SettlementType,
		&v.DefaultWarehouseID, &v.VATEnabled, &v.Description, &v.GrossTotal, &v.LineDiscountTotal, &v.LinesNetTotal, &v.AdditionsTotal,
		&v.DeductionsTotal, &v.VATTotal, &v.FinalAmount, &v.LineCount, &v.AttachmentName, &v.AttachmentSize, &v.CreatedAt, &v.ConvertedSaleID, &v.ConvertedSaleNumber)
	return v, err
}

func (m *Manager) Get(ctx context.Context, tenantID, id uuid.UUID) (*Proforma, error) {
	v, err := scanHead(m.db.QueryRow(ctx, `SELECT `+headCols+headFrom+` WHERE f.id = $1 AND f.tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("PROFORMA_NOT_FOUND", "پیش‌فاکتور یافت نشد", 404)
	}
	if err != nil {
		return nil, wrap(err)
	}
	if v.Lines, v.Charges, v.GoodsLineCount, err = invoicing.LoadDetails(ctx, m.db, "proforma_invoice_lines", "proforma_invoice_charges", id); err != nil {
		return nil, wrap(err)
	}
	return v, nil
}

var ListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"invoice_number":  {SQL: "f.invoice_number", Kind: listquery.Number},
		"invoice_date":    {SQL: "f.invoice_date", Kind: listquery.Date},
		"valid_until":     {SQL: "f.valid_until", Kind: listquery.Date},
		"validity":        {SQL: "CASE WHEN f.valid_until < CURRENT_DATE THEN 'expired' ELSE 'valid' END", Kind: listquery.Enum},
		"converted":       {SQL: "CASE WHEN s.id IS NULL THEN 'no' ELSE 'yes' END", Kind: listquery.Enum},
		"party_name":      {SQL: "p.name", Kind: listquery.Text},
		"settlement_type": {SQL: "f.settlement_type", Kind: listquery.Enum},
		"final_amount":    {SQL: "f.final_amount", Kind: listquery.Number},
		"line_count":      {SQL: "f.line_count", Kind: listquery.Number},
	},
	DefaultSort: "invoice_number",
	TieBreaker:  "f.id",
}

// List — جست‌وجو: شماره‌ی پیش‌فاکتور، نام یا کد طرف حساب؛ فیلتر طرف حساب
func (m *Manager) List(ctx context.Context, tenantID uuid.UUID, q *listquery.Query, search string, partyID *uuid.UUID) ([]*Proforma, int64, error) {
	conds, args := q.Where(2)
	args = append([]any{tenantID}, args...)
	where := ` WHERE f.tenant_id = $1`
	for _, c := range conds {
		where += " AND " + c
	}
	if s := strings.TrimSpace(search); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(` AND (f.invoice_number::text ILIKE $%[1]d OR p.name ILIKE $%[1]d OR p.code ILIKE $%[1]d)`, len(args))
	}
	if partyID != nil {
		args = append(args, *partyID)
		where += fmt.Sprintf(` AND f.party_id = $%d`, len(args))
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
	out := []*Proforma{}
	for rows.Next() {
		v, err := scanHead(rows)
		if err != nil {
			return nil, 0, wrap(err)
		}
		out = append(out, v)
	}
	return out, total, rows.Err()
}

// ── بخش‌های مشترک فقط‌خواندنی (هسته‌ی invoicing)؛ قیمت پیش‌فرض = قیمت فروش ──

func (m *Manager) PartyInfo(ctx context.Context, tenantID, partyID uuid.UUID) (*invoicing.PartyInfo, error) {
	p, err := invoicing.LoadPartyInfo(ctx, m.db, m.balances, tenantID, partyID)
	return p, wrap(err)
}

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

func (m *Manager) Meta(ctx context.Context, tenantID uuid.UUID) (map[string]any, error) {
	n, err := invoicing.PreviewNumber(ctx, m.db, tenantID, "proforma_invoices")
	if err != nil {
		return nil, wrap(err)
	}
	rate, err := invoicing.DefaultVATRate(ctx, m.db, tenantID)
	if err != nil {
		return nil, wrap(err)
	}
	return map[string]any{"next_number": n, "default_vat_rate": rate, "max_attachment_bytes": invoicing.MaxAttachmentBytes}, nil
}

func (m *Manager) AttachmentKey(ctx context.Context, tenantID, id uuid.UUID) (key, name, contentType string, err error) {
	key, name, contentType, err = invoicing.AttachmentKey(ctx, m.db, "proforma_invoices", tenantID, id)
	return key, name, contentType, wrap(err)
}

func (m *Manager) SetAttachment(ctx context.Context, tenantID, id uuid.UUID, key, name, contentType string, size int) (string, error) {
	old, err := invoicing.SetAttachment(ctx, m.db, "proforma_invoices", tenantID, id, key, name, contentType, size)
	return old, wrap(err)
}
