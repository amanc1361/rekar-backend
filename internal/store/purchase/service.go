// Package purchase — فاکتور خرید (ماژول فروشگاه).
//
// فاکتور نقطه‌ی هماهنگ‌کننده‌ی خرید است: ثبت آن در یک تراکنش
//
//	فاکتور + رسید انبار برای ردیف‌های کالا (یکی برای هر انبار؛ از موتور Inventory)
//	+ سند حسابداری (از موتور سند Accounting با قالب «فاکتور خرید»)
//
// را می‌سازد. خدمت وارد انبار نمی‌شود. Store حساب انتخاب نمی‌کند، جدول انبار یا
// حسابداری نمی‌نویسد و مانده نگه نمی‌دارد؛ وضعیت سند حسابداری همیشه از Accounting.
package purchase

import (
	"context"
	"errors"
	"fmt"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// قرارداد ثابت با Accounting و Inventory (نام‌ها در Registry موتورها)
const (
	sourceModule     = "STORE"
	sourceDocType    = "PURCHASE_INVOICE"
	postingDocType   = "STORE_PURCHASE_INVOICE"
	receiptTypeCode  = "INV_R_STORE_PURCHASE"
	fieldPartyDetail = "STORE_PARTY_TAFS"
	fieldGoods       = "STORE_PURCHASE_GOODS"
	fieldServices    = "STORE_PURCHASE_SERVICES"
	fieldVAT         = "STORE_PURCHASE_VAT"
	fieldPayable     = "STORE_PURCHASE_PAYABLE"
)

// Inventory — موتور رسید و حواله (در تراکنش فراخوان)
type Inventory interface {
	TypeID(ctx context.Context, code string) (uuid.UUID, error)
	PostInTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *invdomain.SaveTransactionInput, src *transactions.SourceRef, reactivateSerials bool) (uuid.UUID, *transactions.FinalizeResult, error)
	ReviseInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, in *invdomain.SaveTransactionInput, allowNegative bool) (*transactions.FinalizeResult, error)
	RemoveInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, allowNegative bool) error
}

// Poster — موتور سند Accounting
type Poster interface {
	Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error)
	Discard(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) error
	FindVoucher(ctx context.Context, tenantID uuid.UUID, module, documentType, documentID string) (*accdomain.PostingVoucherRef, error)
}

// Balances — قرارداد فقط‌خواندنی مانده‌ی تفصیلی‌ها (Accounting مرجع مانده است)
type Balances interface {
	Balances(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID) (map[uuid.UUID]decimal.Decimal, error)
}

type Manager struct {
	db       *pgxpool.Pool
	inv      Inventory
	poster   Poster
	balances Balances
}

func NewManager(db *pgxpool.Pool, inv Inventory, poster Poster, balances Balances) *Manager {
	return &Manager{db: db, inv: inv, poster: poster, balances: balances}
}

// انواع مشترک فاکتور (هسته‌ی invoicing)
type (
	LineType     = invoicing.LineType
	Settlement   = invoicing.Settlement
	LineInput    = invoicing.LineInput
	ChargeInput  = invoicing.ChargeInput
	DiscountMode = invoicing.DiscountMode
	ChargeKind   = invoicing.ChargeKind
	CalcType     = invoicing.CalcType
)

const (
	LineGoods         = invoicing.LineGoods
	LineService       = invoicing.LineService
	SettleCash        = invoicing.SettleCash
	SettleCredit      = invoicing.SettleCredit
	SettleMixed       = invoicing.SettleMixed
	DiscountByPercent = invoicing.DiscountByPercent
	DiscountByAmount  = invoicing.DiscountByAmount
	Addition          = invoicing.Addition
	Deduction         = invoicing.Deduction
	Percentage        = invoicing.Percentage
	Fixed             = invoicing.Fixed
)

func wrap(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "purchase_invoices_number_unique" {
		return apperror.New("PURCHASE_NUMBER_CONFLICT", "شماره‌ی فاکتور هم‌زمان گرفته شد؛ دوباره ذخیره کنید", 409)
	}
	return apperror.ErrInternal.Wrap(err)
}

type Input struct {
	ClientRequestID       *uuid.UUID    `json:"client_request_id"` // ارسال تکراری ← همان فاکتور
	FiscalYearID          uuid.UUID     `json:"fiscal_year_id"`    // دوره مالی فعال
	InvoiceDate           string        `json:"invoice_date"`      // YYYY-MM-DD
	SupplierInvoiceNumber string        `json:"supplier_invoice_number"`
	PartyID               uuid.UUID     `json:"party_id"`
	SettlementType        Settlement    `json:"settlement_type"`
	VATEnabled            bool          `json:"vat_enabled"`
	Description           string        `json:"description"`
	Lines                 []LineInput   `json:"lines"`
	Charges               []ChargeInput `json:"charges"`
}

func (m *Manager) resolve(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *Input) (*invoicing.Resolved, error) {
	in.SupplierInvoiceNumber = strings.TrimSpace(in.SupplierInvoiceNumber)
	if len([]rune(in.SupplierInvoiceNumber)) > 50 {
		return nil, invoicing.RuleErr("PURCHASE_SUPPLIER_NO_TOO_LONG", "شماره‌ی فاکتور فروشنده حداکثر ۵۰ نویسه است")
	}
	r, err := invoicing.Resolve(ctx, tx, tenantID, &invoicing.Header{FiscalYearID: in.FiscalYearID, InvoiceDate: in.InvoiceDate, PartyID: in.PartyID,
		SettlementType: in.SettlementType, VATEnabled: in.VATEnabled, Lines: in.Lines, Charges: in.Charges})
	if err != nil {
		return nil, err
	}
	for i := range r.Lines { // ردیف‌های مقدار پیش‌فرض (واحد اصلی) به ورودی برمی‌گردند
		in.Lines[i] = r.Lines[i].In
	}
	return r, nil
}

// ── ثبت ────────────────────────────────────────────────────────────────

// NextNumber — پیش‌نمایش شماره‌ی فاکتور بعدی (شماره‌ی نهایی هنگام ثبت گرفته می‌شود)
func (m *Manager) NextNumber(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	var n int64
	err := m.db.QueryRow(ctx, `SELECT COALESCE(MAX(invoice_number), 0) + 1 FROM purchase_invoices WHERE tenant_id = $1`, tenantID).Scan(&n)
	return n, wrap(err)
}

func (m *Manager) Create(ctx context.Context, tenantID, userID uuid.UUID, in *Input) (*Invoice, error) {
	if in.ClientRequestID != nil {
		var existing uuid.UUID
		if err := m.db.QueryRow(ctx, `SELECT id FROM purchase_invoices WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing); err == nil {
			return m.Get(ctx, tenantID, existing) // ارسال تکراری: همان فاکتور، بدون رسید/سند دوم
		}
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		r, err := m.resolve(ctx, tx, tenantID, in)
		if err != nil {
			return err
		}
		number, err := invoicing.NextNumber(ctx, tx, tenantID, "purchase_invoices")
		if err != nil {
			return err
		}
		t := r.Totals
		if err := tx.QueryRow(ctx, `
			INSERT INTO purchase_invoices (tenant_id, fiscal_year_id, invoice_number, invoice_date, supplier_invoice_number, party_id, settlement_type,
			       vat_enabled, description, gross_total, line_discount_total, lines_net_total, additions_total, deductions_total, vat_total,
			       final_amount, line_count, client_request_id, created_by, updated_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, NULLIF($9, ''), $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $19) RETURNING id`,
			tenantID, in.FiscalYearID, number, r.Date, in.SupplierInvoiceNumber, in.PartyID, in.SettlementType, in.VATEnabled, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.Lines), in.ClientRequestID, userID).Scan(&id); err != nil {
			return err
		}
		if err := insertDetails(ctx, tx, id, r, in.Charges); err != nil {
			return err
		}
		if err := m.syncReceipts(ctx, tx, tenantID, userID, id, number, r, in.FiscalYearID); err != nil {
			return err
		}
		return m.post(ctx, tx, tenantID, userID, id, number, r)
	})
	if err != nil {
		var pe *pgconn.PgError
		if in.ClientRequestID != nil && errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "purchase_invoices_request_unique" {
			var existing uuid.UUID
			if m.db.QueryRow(ctx, `SELECT id FROM purchase_invoices WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
				return m.Get(ctx, tenantID, existing)
			}
		}
		return nil, wrap(err)
	}
	return m.Get(ctx, tenantID, id)
}

func insertDetails(ctx context.Context, tx pgx.Tx, id uuid.UUID, r *invoicing.Resolved, charges []ChargeInput) error {
	for i, l := range r.Lines {
		lr := r.Totals.Lines[i]
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_invoice_lines (invoice_id, line_no, line_type, variant_id, warehouse_id, unit_id, service_id, item_code, item_name,
			       unit_name, quantity, unit_price, discount_percent, discount_amount, gross_amount, net_amount, allocated_charges, vat_rate, vat_amount, description)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, NULLIF($20, ''))`,
			id, i+1, l.In.LineType, l.In.VariantID, l.In.WarehouseID, l.In.UnitID, l.In.ServiceID, l.Code, l.Name, l.Unit,
			l.In.Quantity, l.In.UnitPrice, lr.DiscountPercent, lr.DiscountAmount, lr.Gross, lr.Net, lr.Allocated, l.VATRate, lr.VAT, l.In.Description); err != nil {
			return err
		}
	}
	for i, c := range charges {
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_invoice_charges (invoice_id, kind, line_no, description, calc_type, percent, amount)
		                          VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, c.Kind, i+1, c.Description, c.CalcType, map[bool]decimal.Decimal{true: c.Percent}[c.CalcType == Percentage], r.Totals.Charges[i]); err != nil {
			return err
		}
	}
	return nil
}

// syncReceipts — یک رسید برای هر انبار؛ رسید موجود ثبت مجدد، انبار تازه رسید تازه، انبار حذف‌شده حذف رسید
func (m *Manager) syncReceipts(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, number int64, r *invoicing.Resolved, fiscalYearID uuid.UUID) error {
	typeID, err := m.inv.TypeID(ctx, receiptTypeCode)
	if err != nil {
		return err
	}
	type group struct {
		wh    uuid.UUID
		lines []invdomain.TransactionLineInput
	}
	var order []uuid.UUID
	groups := map[uuid.UUID]*group{}
	for i, l := range r.Lines {
		if l.In.LineType != LineGoods {
			continue
		}
		wh := *l.In.WarehouseID
		if groups[wh] == nil {
			groups[wh] = &group{wh: wh}
			order = append(order, wh)
		}
		groups[wh].lines = append(groups[wh].lines, invdomain.TransactionLineInput{
			VariantID: *l.In.VariantID, UnitID: l.In.UnitID, Quantity: l.In.Quantity,
			UnitCost: r.Totals.Lines[i].UnitCost(l.In.Quantity), Description: l.In.Description,
		})
	}
	existing := map[uuid.UUID]uuid.UUID{}
	rows, err := tx.Query(ctx, `SELECT warehouse_id, transaction_id FROM purchase_invoice_receipts WHERE invoice_id = $1`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var wh, txID uuid.UUID
		if err := rows.Scan(&wh, &txID); err != nil {
			rows.Close()
			return err
		}
		existing[wh] = txID
	}
	rows.Close()
	for wh, txID := range existing {
		if groups[wh] == nil { // پیوند پیش از رسید (FK)
			if _, err := tx.Exec(ctx, `DELETE FROM purchase_invoice_receipts WHERE invoice_id = $1 AND warehouse_id = $2`, id, wh); err != nil {
				return err
			}
			if err := m.inv.RemoveInTx(ctx, tx, tenantID, userID, txID, false); err != nil {
				return err
			}
		}
	}
	for _, wh := range order {
		in := &invdomain.SaveTransactionInput{TypeID: typeID, WarehouseID: wh, DocumentDate: r.Date, FiscalYearID: fiscalYearID,
			CounterpartyDetailID: &r.PartyDetail, Description: fmt.Sprintf("رسید خرید — فاکتور خرید شماره %d", number), Lines: groups[wh].lines}
		if txID, ok := existing[wh]; ok {
			if _, err := m.inv.ReviseInTx(ctx, tx, tenantID, userID, txID, in, false); err != nil {
				return err
			}
			continue
		}
		txID, _, err := m.inv.PostInTx(ctx, tx, tenantID, userID, in, &transactions.SourceRef{Module: sourceModule, DocumentID: ReceiptSourceID(id, wh), DocumentNumber: fmt.Sprint(number)}, false)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_invoice_receipts (invoice_id, warehouse_id, transaction_id) VALUES ($1, $2, $3)`, id, wh, txID); err != nil {
			return err
		}
	}
	return nil
}

// post — سند حسابداری از موتور سند (ثبت یا بازنویسی همان سند مدرک)
func (m *Manager) post(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, number int64, r *invoicing.Resolved) error {
	t := r.Totals
	res, err := m.poster.Post(ctx, tx, tenantID, userID, &pc.Request{
		DocumentTypeCode: postingDocType, DocumentDate: r.Date,
		SourceModule: sourceModule, SourceDocumentType: sourceDocType, SourceDocumentID: id.String(), SourceDocumentNumber: fmt.Sprint(number),
		ExtraDescription: "— " + r.PartyName,
		Amounts:          map[string]decimal.Decimal{fieldGoods: t.GoodsAmount, fieldServices: t.ServicesAmount, fieldVAT: t.VAT, fieldPayable: t.Final},
		Details:          map[string]uuid.UUID{fieldPartyDetail: r.PartyDetail},
	})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE purchase_invoices SET voucher_id = $2 WHERE id = $1`, id, res.VoucherID)
	return err
}

// voucherFinal — وضعیت سند از Accounting (Store پرچم مستقل نگه نمی‌دارد)
func (m *Manager) voucherFinal(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	v, err := m.poster.FindVoucher(ctx, tenantID, sourceModule, sourceDocType, id.String())
	if err != nil {
		return false, err
	}
	return v != nil && v.Status == "final", nil
}

func (m *Manager) Update(ctx context.Context, tenantID, userID, id uuid.UUID, in *Input) (*Invoice, error) {
	final, err := m.voucherFinal(ctx, tenantID, id)
	if err != nil {
		return nil, wrap(err)
	}
	if final {
		return nil, apperror.New("PURCHASE_VOUCHER_FINAL", "این فاکتور دارای سند حسابداری قطعی است و قابل ویرایش نیست", 409)
	}
	err = pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		var number int64
		var fy uuid.UUID
		err := tx.QueryRow(ctx, `SELECT invoice_number, fiscal_year_id FROM purchase_invoices WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&number, &fy)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("PURCHASE_NOT_FOUND", "فاکتور یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if fy != in.FiscalYearID {
			return invoicing.RuleErr("PURCHASE_FISCAL_YEAR_CHANGE", "فاکتور فقط در دوره مالی خودش ویرایش می‌شود؛ همان دوره را در سوییچر انتخاب کنید")
		}
		r, err := m.resolve(ctx, tx, tenantID, in)
		if err != nil {
			return err
		}
		t := r.Totals
		if _, err := tx.Exec(ctx, `
			UPDATE purchase_invoices SET invoice_date = $3, supplier_invoice_number = NULLIF($4, ''), party_id = $5, settlement_type = $6, vat_enabled = $7,
			       description = NULLIF($8, ''), gross_total = $9, line_discount_total = $10, lines_net_total = $11, additions_total = $12,
			       deductions_total = $13, vat_total = $14, final_amount = $15, line_count = $16, updated_by = $17, updated_at = NOW()
			 WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, r.Date, in.SupplierInvoiceNumber, in.PartyID, in.SettlementType, in.VATEnabled, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.Lines), userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_invoice_lines WHERE invoice_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_invoice_charges WHERE invoice_id = $1`, id); err != nil {
			return err
		}
		if err := insertDetails(ctx, tx, id, r, in.Charges); err != nil {
			return err
		}
		if err := m.syncReceipts(ctx, tx, tenantID, userID, id, number, r, fy); err != nil {
			return err
		}
		return m.post(ctx, tx, tenantID, userID, id, number, r)
	})
	if err != nil {
		return nil, wrap(err)
	}
	return m.Get(ctx, tenantID, id)
}

// Delete — فاکتور با سند حسابداری قطعی تحت هیچ شرایطی حذف نمی‌شود (سمت سرور).
// وگرنه رسیدها (از موتور انبار)، سند (از موتور سند) و خود فاکتور با هم حذف می‌شوند.
// کلید فایل پیوست برگردانده می‌شود تا پس از commit از ذخیره‌سازی پاک شود.
func (m *Manager) Delete(ctx context.Context, tenantID, userID, id uuid.UUID) (string, error) {
	final, err := m.voucherFinal(ctx, tenantID, id)
	if err != nil {
		return "", wrap(err)
	}
	if final {
		return "", apperror.New("PURCHASE_VOUCHER_FINAL", "این فاکتور دارای سند حسابداری قطعی است و امکان حذف آن وجود ندارد", 409)
	}
	var attachment *string
	err = pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT attachment_key FROM purchase_invoices WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&attachment)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("PURCHASE_NOT_FOUND", "فاکتور یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT transaction_id FROM purchase_invoice_receipts WHERE invoice_id = $1`, id)
		if err != nil {
			return err
		}
		var receipts []uuid.UUID
		for rows.Next() {
			var r uuid.UUID
			if err := rows.Scan(&r); err != nil {
				rows.Close()
				return err
			}
			receipts = append(receipts, r)
		}
		rows.Close()
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_invoice_receipts WHERE invoice_id = $1`, id); err != nil {
			return err
		}
		for _, r := range receipts {
			if err := m.inv.RemoveInTx(ctx, tx, tenantID, userID, r, false); err != nil {
				return err
			}
		}
		if err := m.poster.Discard(ctx, tx, tenantID, sourceModule, sourceDocType, id.String()); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM purchase_invoices WHERE id = $1 AND tenant_id = $2`, id, tenantID)
		return err
	})
	if err != nil {
		return "", wrap(err)
	}
	if attachment != nil {
		return *attachment, nil
	}
	return "", nil
}

// ReceiptSourceID — مدرک مبدأ رسید هر انبار = (فاکتور، انبار). قرارداد Inventory برای هر
// مدرک مبدأ و جهت یک سند می‌پذیرد (uq_inv_tx_source)؛ فاکتور چندانباره چند رسید دارد، پس
// شناسه‌ی پایدار مشتق از فاکتور و انبار؛ شماره‌ی مبدأ همان شماره‌ی فاکتور است.
func ReceiptSourceID(invoiceID, warehouseID uuid.UUID) uuid.UUID {
	return uuid.NewSHA1(invoiceID, warehouseID[:])
}
