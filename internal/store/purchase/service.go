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
	"github.com/saas-accounting/backend/internal/store/settlement"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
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
type Inventory = invoicing.Inventory

// Poster — موتور سند Accounting
type Poster interface {
	Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error)
	Discard(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) error
	FindVoucher(ctx context.Context, tenantID uuid.UUID, module, documentType, documentID string) (*accdomain.PostingVoucherRef, error)
}

// Balances — مانده‌ی تفصیلی‌ها از Accounting
type Balances = invoicing.Balances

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
	// فاکتور دارای برگشت: ردیف برگشت یا مرجع بهای سند انبار برگشت به آن ارجاع دارد (پیش از خطای پیچیده‌شده)
	var fk *pgconn.PgError
	if errors.As(err, &fk) && fk.Code == "23503" && (strings.Contains(fk.ConstraintName, "_return") || strings.Contains(fk.ConstraintName, "cost_source")) {
		return apperror.New("INVOICE_HAS_RETURNS", "این فاکتور برگشت دارد؛ ابتدا برگشت‌های آن را حذف کنید", 409)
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

type TaxMapping struct {
	LineIndex int    `json:"line_index"`
	ItemCode  string `json:"item_code"`
	UnitCode  string `json:"unit_code"`
}

type Input struct {
	ImportTotal           *decimal.Decimal `json:"import_total,omitempty"`
	TaxMappings           []TaxMapping     `json:"tax_mappings,omitempty"`
	ClientRequestID       *uuid.UUID       `json:"client_request_id"` // ارسال تکراری ← همان فاکتور
	FiscalYearID          uuid.UUID        `json:"fiscal_year_id"`    // دوره مالی فعال
	InvoiceDate           string           `json:"invoice_date"`      // YYYY-MM-DD
	DueDate               string           `json:"due_date"`
	SupplierInvoiceNumber string           `json:"supplier_invoice_number"`
	PartyID               uuid.UUID        `json:"party_id"`
	SettlementType        Settlement       `json:"settlement_type"`
	VATEnabled            bool             `json:"vat_enabled"`
	Description           string           `json:"description"`
	Lines                 []LineInput      `json:"lines"`
	Charges               []ChargeInput    `json:"charges"`
}

func (m *Manager) resolve(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *Input) (*invoicing.Resolved, error) {
	in.SupplierInvoiceNumber = strings.TrimSpace(in.SupplierInvoiceNumber)
	if len([]rune(in.SupplierInvoiceNumber)) > 50 {
		return nil, invoicing.RuleErr("PURCHASE_SUPPLIER_NO_TOO_LONG", "شماره‌ی فاکتور فروشنده حداکثر ۵۰ نویسه است")
	}
	if in.FiscalYearID == uuid.Nil {
		return nil, invoicing.RuleErr("FISCAL_YEAR_REQUIRED", "دوره مالی فعال مشخص نیست")
	}
	r, err := invoicing.Resolve(ctx, tx, tenantID, &invoicing.Header{FiscalYearID: in.FiscalYearID, InvoiceDate: in.InvoiceDate, PartyID: in.PartyID,
		SettlementType: in.SettlementType, VATEnabled: in.VATEnabled, Lines: in.Lines, Charges: in.Charges})
	if err != nil {
		return nil, err
	}
	if err := resolveReceiptSpecifications(ctx, tx, tenantID, r); err != nil {
		return nil, err
	}
	if in.ImportTotal != nil && !r.Totals.Final.Equal(*in.ImportTotal) {
		return nil, invoicing.RuleErr("IMPORT_TOTAL_MISMATCH", "جمع نهایی محاسبه‌شده با جمع اصل فاکتور برابر نیست")
	}
	in.DueDate = strings.TrimSpace(in.DueDate)
	if in.DueDate != "" {
		due, err := time.Parse("2006-01-02", in.DueDate)
		if err != nil || due.Before(r.Date) {
			return nil, invoicing.RuleErr("INVOICE_DUE_DATE_INVALID", "تاریخ سررسید باید معتبر و برابر یا بعد از تاریخ فاکتور باشد")
		}
	}
	for i := range r.Lines { // ردیف‌های مقدار پیش‌فرض (واحد اصلی) به ورودی برمی‌گردند
		in.Lines[i] = r.Lines[i].In
	}
	return r, nil
}

// ── ثبت ────────────────────────────────────────────────────────────────

// NextNumber — پیش‌نمایش شماره‌ی فاکتور بعدی (شماره‌ی نهایی هنگام ثبت)
func (m *Manager) NextNumber(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	n, err := invoicing.PreviewNumber(ctx, m.db, tenantID, "purchase_invoices")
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
		if err := saveImportMappings(ctx, tx, tenantID, r.Lines, in.TaxMappings); err != nil {
			return err
		}
		number, err := invoicing.NextNumber(ctx, tx, tenantID, "purchase_invoices")
		if err != nil {
			return err
		}
		t := r.Totals
		if err := tx.QueryRow(ctx, `
			INSERT INTO purchase_invoices (tenant_id, fiscal_year_id, invoice_number, invoice_date, due_date, supplier_invoice_number, party_id, settlement_type,
			       vat_enabled, description, gross_total, line_discount_total, lines_net_total, additions_total, deductions_total, vat_total,
			       final_amount, line_count, client_request_id, created_by, updated_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, '')::date, NULLIF($6, ''), $7, $8, $9, NULLIF($10, ''), $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $20) RETURNING id`,
			tenantID, in.FiscalYearID, number, r.Date, in.DueDate, in.SupplierInvoiceNumber, in.PartyID, in.SettlementType, in.VATEnabled, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.Lines), in.ClientRequestID, userID).Scan(&id); err != nil {
			return err
		}
		if err := invoicing.InsertDetails(ctx, tx, "purchase_invoice_lines", "purchase_invoice_charges", id, r, in.Charges); err != nil {
			return err
		}
		if err := saveReceiptSpecifications(ctx, tx, id, r); err != nil {
			return err
		}
		if _, err := invoicing.SyncStock(ctx, tx, m.inv, m.stockSync(tenantID, userID, id, number, r, in.FiscalYearID)); err != nil {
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
		settled, err := settlement.Lock(ctx, tx, tenantID, settlement.Purchase, id)
		if err != nil {
			return err
		}
		if settled.Allocated.IsPositive() && settled.PartyID != in.PartyID {
			return apperror.New("PURCHASE_SETTLED_PARTY_CHANGE", "فروشنده فاکتوری که پرداخت به آن تخصیص یافته قابل تغییر نیست", 409)
		}
		if t.Final.Sub(settled.Returned).LessThan(settled.Allocated) {
			return apperror.New("PURCHASE_AMOUNT_BELOW_PAYMENTS", "مبلغ جدید فاکتور از جمع برگشت‌ها و پرداخت‌های تخصیص‌یافته کمتر است", 409)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE purchase_invoices SET invoice_date = $3, due_date = NULLIF($4, '')::date, supplier_invoice_number = NULLIF($5, ''), party_id = $6, settlement_type = $7, vat_enabled = $8,
			       description = NULLIF($9, ''), gross_total = $10, line_discount_total = $11, lines_net_total = $12, additions_total = $13,
			       deductions_total = $14, vat_total = $15, final_amount = $16, line_count = $17, updated_by = $18, updated_at = NOW()
			 WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, r.Date, in.DueDate, in.SupplierInvoiceNumber, in.PartyID, in.SettlementType, in.VATEnabled, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.Lines), userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_invoice_lines WHERE invoice_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_invoice_charges WHERE invoice_id = $1`, id); err != nil {
			return err
		}
		if err := invoicing.InsertDetails(ctx, tx, "purchase_invoice_lines", "purchase_invoice_charges", id, r, in.Charges); err != nil {
			return err
		}
		if err := saveReceiptSpecifications(ctx, tx, id, r); err != nil {
			return err
		}
		if _, err := invoicing.SyncStock(ctx, tx, m.inv, m.stockSync(tenantID, userID, id, number, r, fy)); err != nil {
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
		var allocated bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM treasury_invoice_allocations WHERE tenant_id = $1 AND purchase_invoice_id = $2)`, tenantID, id).Scan(&allocated); err != nil {
			return err
		}
		if allocated {
			return apperror.New("PURCHASE_HAS_PAYMENTS", "این فاکتور سابقه پرداخت تخصیص‌یافته دارد و قابل حذف نیست؛ در صورت نیاز فاکتور را اصلاح یا برگشت ثبت کنید", 409)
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

// ReceiptSourceID — مدرک مبدأ رسید هر انبار = (فاکتور، انبار)؛ نگاه کنید به invoicing.StockSourceID
func ReceiptSourceID(invoiceID, warehouseID uuid.UUID) uuid.UUID {
	return invoicing.StockSourceID(invoiceID, warehouseID)
}

// stockSync — رسید خرید: یک رسید برای هر انبار؛ موجودی منفی مجاز نیست (حذف/ویرایش خریدی که کالایش خارج شده رد می‌شود)
func (m *Manager) stockSync(tenantID, userID, id uuid.UUID, number int64, r *invoicing.Resolved, fy uuid.UUID) *invoicing.StockSync {
	return &invoicing.StockSync{TenantID: tenantID, UserID: userID, InvoiceID: id, Number: number, Resolved: r, FiscalYearID: fy,
		TypeCode: receiptTypeCode, LinkTable: "purchase_invoice_receipts", Description: fmt.Sprintf("رسید خرید — فاکتور خرید شماره %d", number)}
}
