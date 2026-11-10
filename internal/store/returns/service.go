// Package returns — برگشت از خرید و برگشت از فروش (ماژول فروشگاه).
//
// برگشت فقط از فاکتور اصلی و فقط برای کالاست (خدمت برگشت‌پذیر نیست). مقدار هر ردیف حداکثر
// «مقدار اصلی − برگشت‌های معتبر دیگر» است؛ انبار همان انبار ردیف اصلی؛ فی و تخفیف قابل تغییر؛
// اضافات/کسورات از صفر و بدون سرشکن خودکار. برگشت مالک سند حسابداری است و سند انبار (انواع
// موجود Inventory) فقط اثر موجودی دارد؛ بها با مرجع بهای Inventory از حرکت سند اصلی گرفته می‌شود.
// هر دو نوع یک پیاده‌سازی دارند و فقط پیکربندی نوع فرق می‌کند.
package returns

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/internal/store/settlement"
	"github.com/saas-accounting/backend/internal/taxsystem/contract"
	"github.com/shopspring/decimal"
)

type Kind string

const (
	Purchase Kind = "purchase"
	Sale     Kind = "sale"
)

// cfg — تفاوت دو نوع برگشت (جدول‌ها، نوع سند انبار، قالب سند)
type cfg struct {
	title, returns, lines, charges, stock string
	origInvoices, origLines, origStock    string
	invType, postingDoc, sourceDocType    string
	allowNegative                         bool
}

var kinds = map[Kind]cfg{
	Purchase: {title: "برگشت از خرید", returns: "purchase_returns", lines: "purchase_return_lines", charges: "purchase_return_charges", stock: "purchase_return_stock",
		origInvoices: "purchase_invoices", origLines: "purchase_invoice_lines", origStock: "purchase_invoice_receipts",
		invType: "INV_I_PURCHASE_RETURN", postingDoc: "STORE_PURCHASE_RETURN", sourceDocType: "PURCHASE_RETURN"},
	Sale: {title: "برگشت از فروش", returns: "sale_returns", lines: "sale_return_lines", charges: "sale_return_charges", stock: "sale_return_stock",
		origInvoices: "sale_invoices", origLines: "sale_invoice_lines", origStock: "sale_invoice_issues",
		invType: "INV_R_SALES_RETURN", postingDoc: "STORE_SALE_RETURN", sourceDocType: "SALE_RETURN"},
}

func id(s string) string { return pgx.Identifier{s}.Sanitize() }

type Poster interface {
	Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error)
	Discard(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) error
	FindVoucher(ctx context.Context, tenantID uuid.UUID, module, documentType, documentID string) (*accdomain.PostingVoucherRef, error)
}

type Manager struct {
	kind   Kind
	c      cfg
	db     *pgxpool.Pool
	inv    invoicing.Inventory
	poster Poster
	tax    contract.Registry
}

func NewManager(kind Kind, db *pgxpool.Pool, inv invoicing.Inventory, poster Poster, tax contract.Registry) *Manager {
	return &Manager{kind: kind, c: kinds[kind], db: db, inv: inv, poster: poster, tax: tax}
}

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

func (m *Manager) wrap(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" && strings.HasSuffix(pe.ConstraintName, "_number_unique") {
		return apperror.New("RETURN_NUMBER_CONFLICT", "شماره‌ی برگشت هم‌زمان گرفته شد؛ دوباره ذخیره کنید", 409)
	}
	return apperror.ErrInternal.Wrap(err)
}

type LineInput struct {
	OriginalLineID  uuid.UUID              `json:"original_line_id"`
	Quantity        decimal.Decimal        `json:"quantity"`
	UnitPrice       decimal.Decimal        `json:"unit_price"`
	DiscountMode    invoicing.DiscountMode `json:"discount_mode"`
	DiscountPercent decimal.Decimal        `json:"discount_percent"`
	DiscountAmount  decimal.Decimal        `json:"discount_amount"`
	Description     string                 `json:"description"`
}

type Input struct {
	ClientRequestID      *uuid.UUID              `json:"client_request_id"`
	FiscalYearID         uuid.UUID               `json:"fiscal_year_id"`
	ReturnDate           string                  `json:"return_date"`
	OriginalInvoiceID    uuid.UUID               `json:"original_invoice_id"`
	VATEnabled           bool                    `json:"vat_enabled"`
	SendToTaxpayerSystem bool                    `json:"send_to_taxpayer_system"` // فقط برگشت از فروش
	Description          string                  `json:"description"`
	Lines                []LineInput             `json:"lines"`
	Charges              []invoicing.ChargeInput `json:"charges"`
}

// origLine — ردیف فاکتور اصلی با مقدار برگشت‌شده در برگشت‌های دیگر
type origLine struct {
	ID, VariantID                   uuid.UUID
	LineNo                          int
	LineType                        string
	WarehouseID, UnitID             *uuid.UUID
	Code, Name, Unit, WarehouseName string
	Quantity, UnitPrice, Discount   decimal.Decimal
	VATRate, Returned               decimal.Decimal
}

type origInvoice struct {
	ID, PartyID, PartyDetail uuid.UUID
	Number                   int64
	Date                     time.Time
	PartyName, PartyCode     string
	SettlementType           string
	FinalAmount              decimal.Decimal
	VATEnabled, SendToTax    bool
	Lines                    []origLine
}

// loadOriginal — فاکتور اصلی همین شرکت و ردیف‌هایش با برگشت‌شده‌ی دیگر برگشت‌ها (بجز exclude)
func (m *Manager) loadOriginal(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, tenantID, invoiceID uuid.UUID, exclude *uuid.UUID) (*origInvoice, error) {
	o := &origInvoice{ID: invoiceID}
	sendCol := "FALSE"
	if m.kind == Sale {
		sendCol = "i.send_to_taxpayer_system"
	}
	err := q.QueryRow(ctx, `SELECT i.party_id, p.accounting_detail_id, i.invoice_number, i.invoice_date, p.name, p.code, i.settlement_type, i.final_amount, i.vat_enabled, `+sendCol+`
	                        FROM `+id(m.c.origInvoices)+` i JOIN parties p ON p.id = i.party_id WHERE i.id = $1 AND i.tenant_id = $2`, invoiceID, tenantID).
		Scan(&o.PartyID, &o.PartyDetail, &o.Number, &o.Date, &o.PartyName, &o.PartyCode, &o.SettlementType, &o.FinalAmount, &o.VATEnabled, &o.SendToTax)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, bad("RETURN_ORIGINAL_INVALID", "فاکتور اصلی یافت نشد")
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT l.id, l.line_no, l.line_type, COALESCE(l.variant_id, '00000000-0000-0000-0000-000000000000'), l.warehouse_id, l.unit_id, l.item_code, l.item_name,
		       l.unit_name, COALESCE(w.name, ''), l.quantity, l.unit_price, l.discount_percent, l.vat_rate,
		       COALESCE((SELECT SUM(rl.quantity) FROM `+id(m.c.lines)+` rl JOIN `+id(m.c.returns)+` r ON r.id = rl.return_id
		                  WHERE rl.original_line_id = l.id AND ($2::uuid IS NULL OR r.id <> $2)), 0)
		  FROM `+id(m.c.origLines)+` l LEFT JOIN warehouses w ON w.id = l.warehouse_id
		 WHERE l.invoice_id = $1 ORDER BY l.line_no`, invoiceID, exclude)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l origLine
		if err := rows.Scan(&l.ID, &l.LineNo, &l.LineType, &l.VariantID, &l.WarehouseID, &l.UnitID, &l.Code, &l.Name, &l.Unit, &l.WarehouseName,
			&l.Quantity, &l.UnitPrice, &l.Discount, &l.VATRate, &l.Returned); err != nil {
			return nil, err
		}
		o.Lines = append(o.Lines, l)
	}
	return o, rows.Err()
}

// stockSourceLine — ردیف سند انبار اصلی همان ردیف فاکتور (مرجع بها): جایگاه ردیف در گروه انبارش
func (m *Manager) stockSourceLine(ctx context.Context, tx pgx.Tx, invoiceID uuid.UUID, l origLine) (*uuid.UUID, error) {
	var src uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT il.id FROM `+id(m.c.origStock)+` s JOIN inventory_transaction_lines il ON il.transaction_id = s.transaction_id
		 WHERE s.invoice_id = $1 AND s.warehouse_id = $2 AND il.variant_id = $4
		   AND il.line_no = (SELECT count(*) FROM `+id(m.c.origLines)+` x WHERE x.invoice_id = $1 AND x.line_type = 'goods' AND x.warehouse_id = $2 AND x.line_no <= $3)`,
		invoiceID, *l.WarehouseID, l.LineNo, l.VariantID).Scan(&src)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, bad("RETURN_STOCK_SOURCE_MISSING", fmt.Sprintf("سند انبار ردیف %d فاکتور اصلی یافت نشد", l.LineNo))
	}
	return &src, err
}

type resolved struct {
	orig *origInvoice
	r    *invoicing.Resolved
	used []origLine // ردیف اصلی هر ردیف برگشت
}

func (m *Manager) resolve(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *Input, exclude *uuid.UUID) (*resolved, error) {
	date, err := time.Parse("2006-01-02", strings.TrimSpace(in.ReturnDate))
	if err != nil {
		return nil, bad("RETURN_DATE_REQUIRED", "تاریخ برگشت الزامی است")
	}
	var start, end time.Time
	var status string
	if err := tx.QueryRow(ctx, `SELECT start_date, end_date, status FROM fiscal_years WHERE id = $1 AND tenant_id = $2`, in.FiscalYearID, tenantID).Scan(&start, &end, &status); err != nil {
		return nil, bad("FISCAL_YEAR_REQUIRED", "دوره مالی فعال مشخص نیست")
	}
	if status != "open" {
		return nil, bad("FISCAL_YEAR_CLOSED", "دوره مالی فعال بسته است")
	}
	if date.Before(start) || date.After(end) {
		return nil, bad("DATE_OUTSIDE_FISCAL_YEAR", "تاریخ برگشت در محدوده‌ی دوره مالی فعال نیست")
	}
	if in.OriginalInvoiceID == uuid.Nil {
		return nil, bad("RETURN_ORIGINAL_REQUIRED", "فاکتور اصلی را انتخاب کنید")
	}
	invoiceKind := settlement.Purchase
	if m.kind == Sale {
		invoiceKind = settlement.Sale
	}
	settled, err := settlement.Lock(ctx, tx, tenantID, invoiceKind, in.OriginalInvoiceID)
	if errors.Is(err, settlement.ErrInvoiceNotFound) {
		return nil, bad("RETURN_ORIGINAL_INVALID", "فاکتور اصلی یافت نشد")
	}
	if err != nil {
		return nil, err
	}
	oldFinal := decimal.Zero
	if exclude != nil {
		if err := tx.QueryRow(ctx, `SELECT final_amount FROM `+id(m.c.returns)+` WHERE id = $1 AND tenant_id = $2`, *exclude, tenantID).Scan(&oldFinal); err != nil {
			return nil, err
		}
	}
	o, err := m.loadOriginal(ctx, tx, tenantID, in.OriginalInvoiceID, exclude)
	if err != nil {
		return nil, err
	}
	if date.Before(o.Date) {
		return nil, bad("RETURN_BEFORE_INVOICE", "تاریخ برگشت پیش از تاریخ فاکتور اصلی است")
	}
	byID := map[uuid.UUID]origLine{}
	hasGoods := false
	for _, l := range o.Lines {
		byID[l.ID] = l
		hasGoods = hasGoods || l.LineType == "goods"
	}
	if !hasGoods {
		return nil, bad("RETURN_NO_GOODS", "این فاکتور فاقد کالای قابل برگشت است")
	}
	if len(in.Lines) == 0 {
		return nil, bad("RETURN_LINES_REQUIRED", "دست‌کم یک ردیف کالا برای برگشت انتخاب کنید")
	}
	res := &resolved{orig: o, r: &invoicing.Resolved{Date: date, PartyDetail: o.PartyDetail, PartyName: o.PartyName}}
	asked := map[uuid.UUID]decimal.Decimal{}
	calc := make([]invoicing.CalcLine, 0, len(in.Lines))
	for i, li := range in.Lines {
		ol, ok := byID[li.OriginalLineID]
		switch {
		case !ok:
			return nil, invoicing.LineErr(i, "ردیف فاکتور اصلی یافت نشد")
		case ol.LineType != "goods":
			return nil, invoicing.LineErr(i, "خدمت قابل برگشت نیست")
		case !li.Quantity.IsPositive():
			return nil, invoicing.LineErr(i, "مقدار برگشت باید بیشتر از صفر باشد")
		case li.UnitPrice.IsNegative():
			return nil, invoicing.LineErr(i, "فی برگشت نمی‌تواند منفی باشد")
		}
		asked[ol.ID] = asked[ol.ID].Add(li.Quantity)
		if remaining := ol.Quantity.Sub(ol.Returned); asked[ol.ID].GreaterThan(remaining) {
			return nil, invoicing.RuleErr("RETURN_QUANTITY_EXCEEDED", fmt.Sprintf("ردیف %d («%s»): مقدار برگشت بیش از باقی‌مانده‌ی قابل برگشت (%s) است", i+1, ol.Name, remaining.String()))
		}
		src, err := m.stockSourceLine(ctx, tx, o.ID, ol)
		if err != nil {
			return nil, err
		}
		mode := li.DiscountMode
		if mode == "" {
			mode = invoicing.DiscountByAmount
		}
		calc = append(calc, invoicing.CalcLine{Goods: true, Quantity: li.Quantity, UnitPrice: li.UnitPrice, DiscountMode: mode,
			DiscountPercent: li.DiscountPercent, DiscountAmount: li.DiscountAmount, VATRate: ol.VATRate})
		res.r.Lines = append(res.r.Lines, invoicing.ResolvedLine{
			In: invoicing.LineInput{LineType: invoicing.LineGoods, VariantID: &ol.VariantID, WarehouseID: ol.WarehouseID, UnitID: ol.UnitID,
				Quantity: li.Quantity, UnitPrice: li.UnitPrice, Description: strings.TrimSpace(li.Description)},
			Code: ol.Code, Name: ol.Name, Unit: ol.Unit, VATRate: ol.VATRate, CostSource: src})
		res.used = append(res.used, ol)
	}
	charges := make([]invoicing.CalcCharge, 0, len(in.Charges))
	for i := range in.Charges {
		c := &in.Charges[i]
		c.Description = strings.TrimSpace(c.Description)
		if c.Kind != invoicing.Addition && c.Kind != invoicing.Deduction {
			return nil, bad("RETURN_CHARGE_INVALID", "نوع ردیف باید اضافه یا کسر باشد")
		}
		charges = append(charges, invoicing.CalcCharge{Kind: c.Kind, CalcType: c.CalcType, Percent: c.Percent, Amount: c.Amount})
	}
	if res.r.Totals, err = invoicing.Calculate(calc, charges, in.VATEnabled); err != nil {
		return nil, err
	}
	returnedOther := settled.Returned.Sub(oldFinal)
	if settled.Final.Sub(returnedOther).Sub(res.r.Totals.Final).LessThan(settled.Allocated) {
		word := "دریافت"
		if m.kind == Purchase {
			word = "پرداخت"
		}
		return nil, apperror.New("RETURN_EXCEEDS_SETTLED_BALANCE", "مبلغ برگشت باعث می‌شود خالص فاکتور از "+word+"‌های تخصیص‌یافته کمتر شود", 409)
	}
	return res, nil
}
