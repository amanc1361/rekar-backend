package invoicing

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// Line — ردیف ذخیره‌شده‌ی فاکتور (خرید، فروش، …)
type Line struct {
	VariantAttributes json.RawMessage `json:"variant_attributes"`
	LineNo            int             `json:"line_no"`
	LineType          LineType        `json:"line_type"`
	VariantID         *uuid.UUID      `json:"variant_id"`
	WarehouseID       *uuid.UUID      `json:"warehouse_id"`
	WarehouseName     string          `json:"warehouse_name"`
	UnitID            *uuid.UUID      `json:"unit_id"`
	ServiceID         *uuid.UUID      `json:"service_id"`
	ItemCode          string          `json:"item_code"`
	ItemName          string          `json:"item_name"`
	UnitName          string          `json:"unit_name"`
	Quantity          decimal.Decimal `json:"quantity"`
	UnitPrice         decimal.Decimal `json:"unit_price"`
	DiscountPercent   decimal.Decimal `json:"discount_percent"`
	DiscountAmount    decimal.Decimal `json:"discount_amount"`
	GrossAmount       decimal.Decimal `json:"gross_amount"`
	NetAmount         decimal.Decimal `json:"net_amount"`
	AllocatedCharges  decimal.Decimal `json:"allocated_charges"`
	// CurrentVATRate is for editing/copy previews; VATRate remains the saved rate.
	CurrentVATRate decimal.Decimal `json:"current_vat_rate"`
	VATRate        decimal.Decimal `json:"vat_rate"`
	VATAmount      decimal.Decimal `json:"vat_amount"`
	Description    string          `json:"description"`
	// EmployeeShare — فقط ردیف خدمت فاکتور فروش (کارکن انجام‌دهنده و سهم ثبت‌شده)
	EmployeeShare *EmployeeShare `json:"employee_share,omitempty"`
	// فقط فاکتور فروش: گروه واحد ردیف و ابعاد ردیف سطحی (مقدار = طول × عرض)
	UnitGroup  string           `json:"unit_group,omitempty"`
	Length     *decimal.Decimal `json:"length,omitempty"`
	Width      *decimal.Decimal `json:"width,omitempty"`
	PieceCount *decimal.Decimal `json:"piece_count,omitempty"`
}

// EmployeeShare — کارکن انجام‌دهنده‌ی خدمت و سهم Snapshot همان معامله
type EmployeeShare struct {
	PartyID   uuid.UUID        `json:"performed_by_party_id"`
	PartyCode string           `json:"performed_by_code"`
	PartyName string           `json:"performed_by_name"`
	Type      string           `json:"employee_share_type"`
	Percent   *decimal.Decimal `json:"employee_share_percent"`
	Amount    decimal.Decimal  `json:"employee_share_amount"`
}

type Charge struct {
	Kind        ChargeKind      `json:"kind"`
	Description string          `json:"description"`
	CalcType    CalcType        `json:"calc_type"`
	Percent     decimal.Decimal `json:"percent"`
	Amount      decimal.Decimal `json:"amount"`
}

// noWarehouseLines — جدول ردیف‌های سند بی‌انبار (پیش‌فاکتور)
var noWarehouseLines = map[string]bool{"proforma_invoice_lines": true}

// LoadDetails — ردیف‌ها و اضافات/کسورات یک فاکتور (هرکدام یک کوئری)؛ تعداد ردیف‌های کالا
func LoadDetails(ctx context.Context, db *pgxpool.Pool, linesTable, chargesTable string, id uuid.UUID) ([]Line, []Charge, int, error) {
	wh, join := "l.warehouse_id, COALESCE(w.name, '')", " LEFT JOIN warehouses w ON w.id = l.warehouse_id"
	if noWarehouseLines[linesTable] {
		wh, join = "NULL::uuid, ''", ""
	}
	rows, err := db.Query(ctx, `
		SELECT l.line_no, l.line_type, l.variant_id, `+wh+`, l.unit_id, l.service_id, l.item_code, l.item_name, l.unit_name,
		       l.quantity, l.unit_price, l.discount_percent, l.discount_amount, l.gross_amount, l.net_amount, l.allocated_charges, l.vat_rate, l.vat_amount,
		       COALESCE(l.description, ''), l.variant_attributes,
		       COALESCE((SELECT tp.rate FROM product_variants v JOIN products p ON p.id = v.product_id
		                   JOIN tax_profiles tp ON tp.id = p.tax_profile_id AND tp.is_active WHERE v.id = l.variant_id), 0)
		  FROM `+pgx.Identifier{linesTable}.Sanitize()+` l`+join+`
		 WHERE l.invoice_id = $1 ORDER BY l.line_no`, id)
	if err != nil {
		return nil, nil, 0, err
	}
	var lines []Line
	goods := 0
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.LineNo, &l.LineType, &l.VariantID, &l.WarehouseID, &l.WarehouseName, &l.UnitID, &l.ServiceID, &l.ItemCode, &l.ItemName,
			&l.UnitName, &l.Quantity, &l.UnitPrice, &l.DiscountPercent, &l.DiscountAmount, &l.GrossAmount, &l.NetAmount, &l.AllocatedCharges,
			&l.VATRate, &l.VATAmount, &l.Description, &l.VariantAttributes, &l.CurrentVATRate); err != nil {
			rows.Close()
			return nil, nil, 0, err
		}
		if l.LineType == LineGoods {
			goods++
		}
		lines = append(lines, l)
	}
	rows.Close()
	rows, err = db.Query(ctx, `SELECT kind, description, calc_type, percent, amount FROM `+pgx.Identifier{chargesTable}.Sanitize()+` WHERE invoice_id = $1 ORDER BY kind, line_no`, id)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()
	var charges []Charge
	for rows.Next() {
		var c Charge
		if err := rows.Scan(&c.Kind, &c.Description, &c.CalcType, &c.Percent, &c.Amount); err != nil {
			return nil, nil, 0, err
		}
		charges = append(charges, c)
	}
	return lines, charges, goods, rows.Err()
}

// StockDoc — سند انبار مرتبط (رسید/حواله) با شماره، انبار و بهای برگشتی Inventory
type StockDoc struct {
	TransactionID uuid.UUID       `json:"transaction_id"`
	Number        int64           `json:"number"`
	WarehouseName string          `json:"warehouse_name"`
	Cost          decimal.Decimal `json:"cost,omitempty"`
}

func LoadStockDocs(ctx context.Context, db *pgxpool.Pool, linkTable string, withCost bool, id uuid.UUID) ([]StockDoc, error) {
	cost := "0"
	if withCost {
		cost = "r.cost"
	}
	rows, err := db.Query(ctx, `SELECT r.transaction_id, t.transaction_number, w.name, `+cost+` FROM `+pgx.Identifier{linkTable}.Sanitize()+` r
		  JOIN inventory_transactions t ON t.id = r.transaction_id JOIN warehouses w ON w.id = r.warehouse_id
		 WHERE r.invoice_id = $1 ORDER BY t.transaction_number`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StockDoc
	for rows.Next() {
		var d StockDoc
		if err := rows.Scan(&d.TransactionID, &d.Number, &d.WarehouseName, &d.Cost); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
