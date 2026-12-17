// Package sale — فاکتور فروش (ماژول فروشگاه).
//
// فروش مالک سند حسابداری است. ثبت آن در یک تراکنش:
//
//	فاکتور + حواله‌ی انبار برای ردیف‌های کالا (یکی برای هر انبار؛ فقط اثر موجودی، بدون سند
//	حسابداری خود؛ کمبود موجودی فقط هشدار، جز انبار متصل به فروشگاه آنلاین) + بهای تمام‌شده از Inventory + یک سند حسابداری
//	(موتور سند، قالب «فاکتور فروش») + (در صورت انتخاب) ثبت در صف سامانه‌ی مالیاتی.
//
// ارسال به سامانه‌ی رسمی جزء ثبت فروش نیست و فقط به دست کاربر از صفحه‌ی سامانه‌ی مودیان است.
package sale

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

const (
	sourceModule     = "STORE"
	sourceDocType    = "SALE_INVOICE"
	postingDocType   = "STORE_SALE_INVOICE"
	issueTypeCode    = "INV_I_STORE_SALE"
	fieldPartyDetail = "STORE_PARTY_TAFS"
	fieldGoods       = "STORE_SALE_GOODS"
	fieldServices    = "STORE_SALE_SERVICES"
	fieldVAT         = "STORE_SALE_VAT"
	fieldReceivable  = "STORE_SALE_RECEIVABLE"
	fieldCost        = "STORE_SALE_COST"
	// PrefSendToTaxpayer — آخرین انتخاب «ارسال به سامانه مودیان» (کاربر + شرکت)
	PrefSendToTaxpayer = "store.sale.send_to_taxpayer"
)

type Poster interface {
	Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error)
	Discard(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) error
	FindVoucher(ctx context.Context, tenantID uuid.UUID, module, documentType, documentID string) (*accdomain.PostingVoucherRef, error)
}

type Manager struct {
	db       *pgxpool.Pool
	inv      invoicing.Inventory
	poster   Poster
	balances invoicing.Balances
	tax      contract.Registry
}

func NewManager(db *pgxpool.Pool, inv invoicing.Inventory, poster Poster, balances invoicing.Balances, tax contract.Registry) *Manager {
	return &Manager{db: db, inv: inv, poster: poster, balances: balances, tax: tax}
}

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
	if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "sale_invoices_source_proforma_unique" {
		return apperror.New("SALE_PROFORMA_ALREADY_CONVERTED", "این پیش‌فاکتور قبلاً به فاکتور فروش تبدیل شده است", 409)
	}
	if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "sale_invoices_number_unique" {
		return apperror.New("SALE_NUMBER_CONFLICT", "شماره‌ی فاکتور هم‌زمان گرفته شد؛ دوباره ذخیره کنید", 409)
	}
	return apperror.ErrInternal.Wrap(err)
}

type Input struct {
	ClientRequestID      *uuid.UUID           `json:"client_request_id"`
	FiscalYearID         uuid.UUID            `json:"fiscal_year_id"`
	InvoiceDate          string               `json:"invoice_date"`
	DueDate              string               `json:"due_date"`
	PartyID              uuid.UUID            `json:"party_id"`
	SettlementType       invoicing.Settlement `json:"settlement_type"`
	DefaultWarehouseID   *uuid.UUID           `json:"default_warehouse_id"` // فقط پیش‌فرض ردیف‌های تازه
	VATEnabled           bool                 `json:"vat_enabled"`
	SendToTaxpayerSystem bool                 `json:"send_to_taxpayer_system"` // ورود به صف، نه ارسال فوری
	// SourceProformaID — تبدیل از پیش‌فاکتور (فقط هنگام ثبت؛ یکتا: هر پیش‌فاکتور حداکثر یک فاکتور فروش)
	SourceProformaID *uuid.UUID `json:"source_proforma_id"`
	// ReservationOrderID فقط برای صدور فاکتور همان سفارش آنلاین است؛ رزرو خود
	// سفارش از موجودی قابل فروش کسر نمی شود ولی رزرو سفارش های دیگر پابرجاست.
	ReservationOrderID *uuid.UUID              `json:"-"`
	Description        string                  `json:"description"`
	Lines              []invoicing.LineInput   `json:"lines"`
	Charges            []invoicing.ChargeInput `json:"charges"`
}

func (m *Manager) resolve(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *Input) (*invoicing.Resolved, error) {
	if in.DefaultWarehouseID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2)`, *in.DefaultWarehouseID, tenantID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, invoicing.RuleErr("SALE_DEFAULT_WAREHOUSE_INVALID", "انبار پیش‌فرض نامعتبر است")
		}
	}
	if in.FiscalYearID == uuid.Nil {
		return nil, invoicing.RuleErr("FISCAL_YEAR_REQUIRED", "دوره مالی فعال مشخص نیست")
	}
	// واحد سطحی: مقدار در سرور از طول × عرض × تعداد (پیش از محاسبه‌ی جمع‌ها و سند انبار)
	if err := applySurface(ctx, tx, tenantID, in.Lines); err != nil {
		return nil, err
	}
	r, err := invoicing.Resolve(ctx, tx, tenantID, &invoicing.Header{FiscalYearID: in.FiscalYearID, InvoiceDate: in.InvoiceDate, PartyID: in.PartyID,
		SettlementType: in.SettlementType, VATEnabled: in.VATEnabled, Lines: in.Lines, Charges: in.Charges, MoneyPrecision: 4})
	if err != nil {
		return nil, err
	}
	in.DueDate = strings.TrimSpace(in.DueDate)
	if in.DueDate != "" {
		due, err := time.Parse("2006-01-02", in.DueDate)
		if err != nil || due.Before(r.Date) {
			return nil, invoicing.RuleErr("INVOICE_DUE_DATE_INVALID", "تاریخ سررسید باید معتبر و برابر یا بعد از تاریخ فاکتور باشد")
		}
	}
	for i := range r.Lines {
		in.Lines[i] = r.Lines[i].In
	}
	return r, nil
}

func (m *Manager) stockSync(tenantID, userID, id uuid.UUID, number int64, r *invoicing.Resolved, fy uuid.UUID) *invoicing.StockSync {
	return &invoicing.StockSync{TenantID: tenantID, UserID: userID, InvoiceID: id, Number: number, Resolved: r, FiscalYearID: fy,
		TypeCode: issueTypeCode, LinkTable: "sale_invoice_issues", WithCost: true, AllowNegative: true,
		Description: fmt.Sprintf("حواله‌ی فروش — فاکتور فروش شماره %d", number)}
}

// effects — حواله‌ها (بها از Inventory)، یک سند حسابداری، صف مالیاتی؛ همه در تراکنش فروش
func (m *Manager) effects(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, number int64, r *invoicing.Resolved, fy uuid.UUID, in *Input) error {
	cost, err := invoicing.SyncStock(ctx, tx, m.inv, m.stockSync(tenantID, userID, id, number, r, fy))
	if err != nil {
		return err
	}
	t := r.Totals
	res, err := m.poster.Post(ctx, tx, tenantID, userID, &pc.Request{
		DocumentTypeCode: postingDocType, DocumentDate: r.Date,
		SourceModule: sourceModule, SourceDocumentType: sourceDocType, SourceDocumentID: id.String(), SourceDocumentNumber: fmt.Sprint(number),
		ExtraDescription: "— " + r.PartyName,
		Amounts: map[string]decimal.Decimal{fieldGoods: t.GoodsAmount, fieldServices: t.ServicesAmount, fieldVAT: t.VAT,
			fieldReceivable: t.Final, fieldCost: cost.Round(0)},
		Details: map[string]uuid.UUID{fieldPartyDetail: r.PartyDetail},
	})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE sale_invoices SET voucher_id = $2, cost_total = $3 WHERE id = $1`, id, res.VoucherID, cost); err != nil {
		return err
	}
	// بدون ماژول «سامانه مالیاتی» صورتحساب وارد صف نمی‌شود (فروش بی‌خطا ثبت می‌شود)
	if !in.SendToTaxpayerSystem || !contract.ModuleEnabled(ctx) {
		return m.tax.Withdraw(ctx, tx, tenantID, contract.SourceSaleInvoice, id)
	}
	c, err := m.candidate(ctx, tx, tenantID, id, number, r, in)
	if err != nil {
		return err
	}
	return m.tax.Register(ctx, tx, tenantID, c)
}

// candidate — نسخه‌ی عمومی سند برای سامانه‌ی مالیاتی (payload رسمی را آن ماژول می‌سازد)
func (m *Manager) candidate(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, number int64, r *invoicing.Resolved, in *Input) (*contract.Candidate, error) {
	c := &contract.Candidate{SourceType: contract.SourceSaleInvoice, SourceID: id, SourceNumber: fmt.Sprint(number), SourceDate: r.Date,
		SettlementType: string(in.SettlementType), Gross: r.Totals.Gross, Discount: r.Totals.Discount, Additions: r.Totals.Additions,
		Deductions: r.Totals.Deductions, VAT: r.Totals.VAT, Final: r.Totals.Final}
	p := &c.Party
	if err := tx.QueryRow(ctx, `SELECT code, name, legal_kind, COALESCE(national_id, ''), COALESCE(economic_code, ''), COALESCE(postal_code, ''), COALESCE(mobile, '')
	                            FROM parties WHERE id = $1 AND tenant_id = $2`, in.PartyID, tenantID).
		Scan(&p.Code, &p.Name, &p.LegalKind, &p.NationalID, &p.EconomicCode, &p.PostalCode, &p.Mobile); err != nil {
		return nil, err
	}
	for i, l := range r.Lines {
		lr := r.Totals.Lines[i]
		item := l.In.ServiceID
		if l.In.LineType == invoicing.LineGoods {
			item = l.In.VariantID
		}
		c.Lines = append(c.Lines, contract.Line{LineType: string(l.In.LineType), ItemID: *item, Code: l.Code, Name: l.Name, Unit: l.Unit,
			Quantity: l.In.Quantity, UnitPrice: l.In.UnitPrice, Gross: lr.Gross, Discount: lr.DiscountAmount, Net: lr.Net,
			Allocated: lr.Allocated, VATRate: l.VATRate, VATAmount: lr.VAT})
	}
	return c, nil
}

func (m *Manager) savePreference(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, v bool) error {
	_, err := tx.Exec(ctx, `INSERT INTO user_preferences (tenant_id, user_id, key, value) VALUES ($1, $2, $3, to_jsonb($4::boolean))
	                        ON CONFLICT (tenant_id, user_id, key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`, tenantID, userID, PrefSendToTaxpayer, v)
	return err
}

// SendToTaxpayerDefault — پیش‌فرض تیک برای فاکتور تازه = آخرین انتخاب همین کاربر در همین شرکت
func (m *Manager) SendToTaxpayerDefault(ctx context.Context, tenantID, userID uuid.UUID) bool {
	var v bool
	_ = m.db.QueryRow(ctx, `SELECT COALESCE((SELECT value::boolean FROM user_preferences WHERE tenant_id = $1 AND user_id = $2 AND key = $3), FALSE)`,
		tenantID, userID, PrefSendToTaxpayer).Scan(&v)
	return v
}

func (m *Manager) Create(ctx context.Context, tenantID, userID uuid.UUID, in *Input) (*Invoice, error) {
	if in.ClientRequestID != nil {
		var existing uuid.UUID
		if m.db.QueryRow(ctx, `SELECT id FROM sale_invoices WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
			return m.Get(ctx, tenantID, existing)
		}
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		r, err := m.resolve(ctx, tx, tenantID, in)
		if err != nil {
			return err
		}
		if err := m.guardOnlineReservations(ctx, tx, tenantID, r, nil, in.ReservationOrderID); err != nil {
			return err
		}
		if in.SourceProformaID != nil { // پیش‌فاکتور همین شرکت؛ تبدیل‌نشده بودن را قید یکتا تضمین می‌کند (حتی هم‌زمان)
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM proforma_invoices WHERE id = $1 AND tenant_id = $2)`, *in.SourceProformaID, tenantID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return invoicing.RuleErr("SALE_PROFORMA_INVALID", "پیش‌فاکتور مبدأ یافت نشد")
			}
		}
		number, err := invoicing.NextNumber(ctx, tx, tenantID, "sale_invoices")
		if err != nil {
			return err
		}
		t := r.Totals
		if err := tx.QueryRow(ctx, `
			INSERT INTO sale_invoices (tenant_id, fiscal_year_id, invoice_number, invoice_date, due_date, party_id, settlement_type, default_warehouse_id, vat_enabled,
			       send_to_taxpayer_system, description, gross_total, line_discount_total, lines_net_total, additions_total, deductions_total, vat_total,
			       final_amount, line_count, client_request_id, created_by, updated_by, source_proforma_id)
			VALUES ($1, $2, $3, $4, NULLIF($5, '')::date, $6, $7, $8, $9, $10, NULLIF($11, ''), $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $21, $22) RETURNING id`,
			tenantID, in.FiscalYearID, number, r.Date, in.DueDate, in.PartyID, in.SettlementType, in.DefaultWarehouseID, in.VATEnabled, in.SendToTaxpayerSystem,
			strings.TrimSpace(in.Description), t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.Lines),
			in.ClientRequestID, userID, in.SourceProformaID).Scan(&id); err != nil {
			return err
		}
		if err := invoicing.InsertDetails(ctx, tx, "sale_invoice_lines", "sale_invoice_charges", id, r, in.Charges); err != nil {
			return err
		}
		if err := saveEmployeeShares(ctx, tx, tenantID, id, r); err != nil {
			return err
		}
		if err := saveDimensions(ctx, tx, id, r); err != nil {
			return err
		}
		if err := m.effects(ctx, tx, tenantID, userID, id, number, r, in.FiscalYearID, in); err != nil {
			return err
		}
		return m.savePreference(ctx, tx, tenantID, userID, in.SendToTaxpayerSystem)
	})
	if err != nil {
		var pe *pgconn.PgError
		if in.ClientRequestID != nil && errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "sale_invoices_request_unique" {
			var existing uuid.UUID
			if m.db.QueryRow(ctx, `SELECT id FROM sale_invoices WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
				return m.Get(ctx, tenantID, existing)
			}
		}
		return nil, wrap(err)
	}
	return m.Get(ctx, tenantID, id)
}

// guard — سند حسابداری قطعی یا صورتحساب ارسال‌شده به سامانه‌ی مالیاتی ← تغییر/حذف عادی ممنوع
func (m *Manager) guard(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, action string) error {
	if v, err := m.poster.FindVoucher(ctx, tenantID, sourceModule, sourceDocType, id.String()); err != nil {
		return err
	} else if v != nil && v.Status == "final" {
		return apperror.New("SALE_VOUCHER_FINAL", "این فاکتور دارای سند حسابداری قطعی است و امکان "+action+" آن وجود ندارد", 409)
	}
	locked, err := m.tax.Locked(ctx, tx, tenantID, contract.SourceSaleInvoice, id)
	if err != nil {
		return err
	}
	if locked {
		return apperror.New("SALE_TAX_SUBMITTED", "این فاکتور به سامانه مودیان ارسال شده است؛ "+action+" آن فقط با فرآیند رسمی اصلاح/ابطال صورتحساب ممکن است", 409)
	}
	return nil
}

func (m *Manager) Update(ctx context.Context, tenantID, userID, id uuid.UUID, in *Input) (*Invoice, error) {
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		var number int64
		var fy uuid.UUID
		err := tx.QueryRow(ctx, `SELECT invoice_number, fiscal_year_id FROM sale_invoices WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&number, &fy)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("SALE_NOT_FOUND", "فاکتور یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		// Rotate the accepted pair in the edit transaction. Keep both immutable
		// snapshots, submission IDs, serials and attempts. The original submission
		// ID groups the archived pair and frees the invoice key for a fresh send.
		if _, err := tx.Exec(ctx, `WITH pair AS (
            SELECT ts.id AS original,tv.id AS cancellation FROM tax_submissions ts `+acceptedVoidJoin+`
            WHERE ts.tenant_id=$1 AND ts.source_type='SALE_INVOICE' AND ts.source_id=$2 AND tv.id IS NOT NULL
        )
        UPDATE tax_submissions t SET source_id=pair.original,
            source_type=CASE WHEN t.id=pair.original THEN 'SALE_VOIDED' ELSE 'SALE_VOID_HISTORY' END,
            updated_at=now()
        FROM pair WHERE t.tenant_id=$1 AND t.id IN (pair.original,pair.cancellation)`, tenantID, id); err != nil {
			return err
		}
		if err := m.guard(ctx, tx, tenantID, id, "ویرایش"); err != nil {
			return err
		}
		if fy != in.FiscalYearID {
			return invoicing.RuleErr("SALE_FISCAL_YEAR_CHANGE", "فاکتور فقط در دوره مالی خودش ویرایش می‌شود؛ همان دوره را در سوییچر انتخاب کنید")
		}
		r, err := m.resolve(ctx, tx, tenantID, in)
		if err != nil {
			return err
		}
		if err := m.guardOnlineReservations(ctx, tx, tenantID, r, &id, nil); err != nil {
			return err
		}
		t := r.Totals
		settled, err := settlement.Lock(ctx, tx, tenantID, settlement.Sale, id)
		if err != nil {
			return err
		}
		if settled.Allocated.IsPositive() && settled.PartyID != in.PartyID {
			return apperror.New("SALE_SETTLED_PARTY_CHANGE", "طرف حساب فاکتوری که دریافت به آن تخصیص یافته قابل تغییر نیست", 409)
		}
		if t.Final.Sub(settled.Returned).LessThan(settled.Allocated) {
			return apperror.New("SALE_AMOUNT_BELOW_RECEIPTS", "مبلغ جدید فاکتور از جمع برگشت‌ها و دریافت‌های تخصیص‌یافته کمتر است", 409)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE sale_invoices SET invoice_date = $3, due_date = NULLIF($4, '')::date, party_id = $5, settlement_type = $6, default_warehouse_id = $7, vat_enabled = $8,
			       send_to_taxpayer_system = $9, description = NULLIF($10, ''), gross_total = $11, line_discount_total = $12, lines_net_total = $13,
			       additions_total = $14, deductions_total = $15, vat_total = $16, final_amount = $17, line_count = $18, updated_by = $19, updated_at = NOW()
			 WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, r.Date, in.DueDate, in.PartyID, in.SettlementType, in.DefaultWarehouseID, in.VATEnabled, in.SendToTaxpayerSystem,
			strings.TrimSpace(in.Description), t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.Lines), userID); err != nil {
			return err
		}
		for _, q := range []string{`DELETE FROM sale_invoice_lines WHERE invoice_id = $1`, `DELETE FROM sale_invoice_charges WHERE invoice_id = $1`} {
			if _, err := tx.Exec(ctx, q, id); err != nil {
				return err
			}
		}
		if err := invoicing.InsertDetails(ctx, tx, "sale_invoice_lines", "sale_invoice_charges", id, r, in.Charges); err != nil {
			return err
		}
		if err := saveEmployeeShares(ctx, tx, tenantID, id, r); err != nil {
			return err
		}
		if err := saveDimensions(ctx, tx, id, r); err != nil {
			return err
		}
		if err := m.effects(ctx, tx, tenantID, userID, id, number, r, fy, in); err != nil {
			return err
		}
		return m.savePreference(ctx, tx, tenantID, userID, in.SendToTaxpayerSystem)
	})
	if err != nil {
		return nil, wrap(err)
	}
	return m.Get(ctx, tenantID, id)
}

// Delete — حواله‌ها (موتور انبار)، سند (موتور سند) و نامزد صف مالیاتی (خروج با حفظ تاریخچه) با فاکتور
func (m *Manager) Delete(ctx context.Context, tenantID, userID, id uuid.UUID) (string, error) {
	var attachment *string
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		var fy uuid.UUID
		err := tx.QueryRow(ctx, `SELECT attachment_key, fiscal_year_id FROM sale_invoices WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&attachment, &fy)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("SALE_NOT_FOUND", "فاکتور یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if err := m.guard(ctx, tx, tenantID, id, "حذف"); err != nil {
			return err
		}
		var allocated bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM treasury_invoice_allocations WHERE tenant_id = $1 AND sale_invoice_id = $2)`, tenantID, id).Scan(&allocated); err != nil {
			return err
		}
		if allocated {
			return apperror.New("SALE_HAS_RECEIPTS", "این فاکتور سابقه دریافت تخصیص‌یافته دارد و قابل حذف نیست؛ در صورت نیاز فاکتور را اصلاح یا برگشت ثبت کنید", 409)
		}
		empty := &invoicing.Resolved{Totals: &invoicing.Totals{}}
		if _, err := invoicing.SyncStock(ctx, tx, m.inv, m.stockSync(tenantID, userID, id, 0, empty, fy)); err != nil {
			return err
		}
		if err := m.poster.Discard(ctx, tx, tenantID, sourceModule, sourceDocType, id.String()); err != nil {
			return err
		}
		if err := m.tax.Withdraw(ctx, tx, tenantID, contract.SourceSaleInvoice, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM sale_invoices WHERE id = $1 AND tenant_id = $2`, id, tenantID)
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

// Quote — جمع‌های فاکتور فروش با همان محاسبه‌گر ثبت، بدون ذخیره (تراکنش همیشه برگردانده می‌شود)؛
// صندوق جمع دقیق سرور را پیش از پرداخت نشان می‌دهد تا با فاکتور ثبت‌شده یک ریال هم فرق نکند.
func (m *Manager) Quote(ctx context.Context, tenantID uuid.UUID, in *Input) (*invoicing.Totals, error) {
	tx, err := m.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	r, err := m.resolve(ctx, tx, tenantID, in)
	if err != nil {
		return nil, err
	}
	return r.Totals, nil
}
