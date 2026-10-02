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
	"strings"
	"time"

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
	ReviseInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, in *invdomain.SaveTransactionInput) (*transactions.FinalizeResult, error)
	RemoveInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID) error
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

// ── خطاها ──────────────────────────────────────────────────────────────

func ruleErr(code, msg string) error { return apperror.New(code, msg, 400) }
func lineErr(i int, msg string) error {
	return ruleErr("PURCHASE_LINE_INVALID", fmt.Sprintf("ردیف %d: %s", i+1, msg))
}
func chargeErr(k ChargeKind, i int, msg string) error {
	title := map[ChargeKind]string{Addition: "اضافات", Deduction: "کسورات"}[k]
	return ruleErr("PURCHASE_CHARGE_INVALID", fmt.Sprintf("%s ردیف %d: %s", title, i+1, msg))
}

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

// ── ورودی ──────────────────────────────────────────────────────────────

type LineType string

const (
	LineGoods   LineType = "goods"
	LineService LineType = "service"
)

type Settlement string

const (
	SettleCash   Settlement = "cash"
	SettleCredit Settlement = "credit"
	SettleMixed  Settlement = "mixed"
)

type LineInput struct {
	LineType        LineType        `json:"line_type"`
	VariantID       *uuid.UUID      `json:"variant_id"`
	WarehouseID     *uuid.UUID      `json:"warehouse_id"`
	UnitID          *uuid.UUID      `json:"unit_id"`
	ServiceID       *uuid.UUID      `json:"service_id"`
	Quantity        decimal.Decimal `json:"quantity"`
	UnitPrice       decimal.Decimal `json:"unit_price"`
	DiscountMode    DiscountMode    `json:"discount_mode"` // percent | amount
	DiscountPercent decimal.Decimal `json:"discount_percent"`
	DiscountAmount  decimal.Decimal `json:"discount_amount"`
	Description     string          `json:"description"`
}

type ChargeInput struct {
	Kind        ChargeKind      `json:"kind"`
	Description string          `json:"description"`
	CalcType    CalcType        `json:"calc_type"`
	Percent     decimal.Decimal `json:"percent"`
	Amount      decimal.Decimal `json:"amount"`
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

// resolved — ورودی پس از اعتبارسنجی و غنی‌سازی (نام‌ها، نرخ مالیات، تفصیلی طرف حساب)
type resolved struct {
	date        time.Time
	partyDetail uuid.UUID
	partyName   string
	lines       []resolvedLine
	totals      *Totals
}

type resolvedLine struct {
	in               LineInput
	code, name, unit string
	vatRate          decimal.Decimal
	productUnitOK    bool
}

func (m *Manager) resolve(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *Input) (*resolved, error) {
	r := &resolved{}
	var err error
	if r.date, err = time.Parse("2006-01-02", strings.TrimSpace(in.InvoiceDate)); err != nil {
		return nil, ruleErr("PURCHASE_DATE_REQUIRED", "تاریخ فاکتور الزامی است")
	}
	if in.PartyID == uuid.Nil {
		return nil, ruleErr("PURCHASE_PARTY_REQUIRED", "طرف حساب را انتخاب کنید")
	}
	switch in.SettlementType {
	case SettleCash, SettleCredit, SettleMixed:
	default:
		return nil, ruleErr("PURCHASE_SETTLEMENT_REQUIRED", "نوع تسویه را انتخاب کنید")
	}
	if len(in.Lines) == 0 {
		return nil, ruleErr("PURCHASE_LINES_REQUIRED", "فاکتور دست‌کم یک ردیف لازم دارد")
	}
	in.SupplierInvoiceNumber = strings.TrimSpace(in.SupplierInvoiceNumber)
	if len([]rune(in.SupplierInvoiceNumber)) > 50 {
		return nil, ruleErr("PURCHASE_SUPPLIER_NO_TOO_LONG", "شماره‌ی فاکتور فروشنده حداکثر ۵۰ نویسه است")
	}
	// دوره مالی فعال: باز و شامل تاریخ فاکتور
	var start, end time.Time
	var status string
	err = tx.QueryRow(ctx, `SELECT start_date, end_date, status FROM fiscal_years WHERE id = $1 AND tenant_id = $2`, in.FiscalYearID, tenantID).Scan(&start, &end, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ruleErr("FISCAL_YEAR_REQUIRED", "دوره مالی فعال مشخص نیست")
	}
	if err != nil {
		return nil, err
	}
	if status != "open" {
		return nil, ruleErr("FISCAL_YEAR_CLOSED", "دوره مالی فعال بسته است")
	}
	if r.date.Before(start) || r.date.After(end) {
		return nil, ruleErr("DATE_OUTSIDE_FISCAL_YEAR", "تاریخ فاکتور در محدوده‌ی دوره مالی فعال نیست")
	}
	// طرف حساب: همین شرکت و فعال؛ همه‌ی انواع مجاز
	var active bool
	err = tx.QueryRow(ctx, `SELECT accounting_detail_id, name, is_active FROM parties WHERE id = $1 AND tenant_id = $2`, in.PartyID, tenantID).
		Scan(&r.partyDetail, &r.partyName, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ruleErr("PURCHASE_PARTY_INVALID", "طرف حساب یافت نشد")
	}
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, ruleErr("PURCHASE_PARTY_INACTIVE", "طرف حساب غیرفعال است")
	}
	// نرخ مالیات پیش‌فرض (تنظیمات مالیاتی موجود: tax_profiles)
	var defaultRate *decimal.Decimal
	_ = tx.QueryRow(ctx, `SELECT rate FROM tax_profiles WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1`, tenantID).Scan(&defaultRate)

	calcLines := make([]CalcLine, 0, len(in.Lines))
	for i, l := range in.Lines {
		l.Description = strings.TrimSpace(l.Description)
		if len([]rune(l.Description)) > 300 {
			return nil, lineErr(i, "شرح ردیف حداکثر ۳۰۰ نویسه است")
		}
		if !l.Quantity.IsPositive() {
			return nil, lineErr(i, "مقدار باید بیشتر از صفر باشد")
		}
		if l.UnitPrice.IsNegative() {
			return nil, lineErr(i, "فی نمی‌تواند منفی باشد")
		}
		rl := resolvedLine{in: l}
		var rate *decimal.Decimal
		switch l.LineType {
		case LineGoods:
			if l.VariantID == nil {
				return nil, lineErr(i, "کالا را انتخاب کنید")
			}
			if l.WarehouseID == nil {
				return nil, lineErr(i, "انبار ردیف کالا الزامی است")
			}
			if l.ServiceID != nil {
				return nil, lineErr(i, "ردیف کالا نمی‌تواند خدمت داشته باشد")
			}
			var tracking string
			var productActive bool
			var unitName *string
			err := tx.QueryRow(ctx, `
				SELECT c.code, c.display_name, c.tracking_type::text, c.is_active,
				       (SELECT tp.rate FROM products p JOIN tax_profiles tp ON tp.id = p.tax_profile_id AND tp.is_active WHERE p.id = c.product_id),
				       (SELECT u.name FROM product_units pu JOIN units u ON u.id = pu.unit_id
				         WHERE pu.product_id = c.product_id AND pu.is_active AND pu.unit_id = COALESCE($3, c.base_unit_id))
				  FROM variant_catalog c WHERE c.variant_id = $1 AND c.tenant_id = $2`,
				*l.VariantID, tenantID, l.UnitID).Scan(&rl.code, &rl.name, &tracking, &productActive, &rate, &unitName)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, lineErr(i, "کالا یافت نشد")
			}
			if err != nil {
				return nil, err
			}
			if !productActive {
				return nil, lineErr(i, "کالا غیرفعال است")
			}
			if tracking != "none" {
				return nil, lineErr(i, "کالای دارای ردیابی بچ/سریال فعلاً با فاکتور خرید ثبت نمی‌شود؛ از رسید انبار استفاده کنید")
			}
			if unitName == nil {
				return nil, lineErr(i, "واحد انتخاب‌شده متعلق به این کالا نیست")
			}
			rl.unit = *unitName
			if l.UnitID == nil {
				var base uuid.UUID
				_ = tx.QueryRow(ctx, `SELECT base_unit_id FROM variant_catalog WHERE variant_id = $1`, *l.VariantID).Scan(&base)
				rl.in.UnitID = &base
			}
			var whOK bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2 AND is_active)`, *l.WarehouseID, tenantID).Scan(&whOK); err != nil {
				return nil, err
			}
			if !whOK {
				return nil, lineErr(i, "انبار نامعتبر یا غیرفعال است")
			}
		case LineService:
			if l.ServiceID == nil {
				return nil, lineErr(i, "خدمت را انتخاب کنید")
			}
			if l.VariantID != nil || l.WarehouseID != nil || l.UnitID != nil {
				return nil, lineErr(i, "ردیف خدمت کالا، انبار یا واحد کالا ندارد")
			}
			var svcActive bool
			err := tx.QueryRow(ctx, `SELECT code, description, unit, is_active FROM services WHERE id = $1 AND tenant_id = $2`, *l.ServiceID, tenantID).
				Scan(&rl.code, &rl.name, &rl.unit, &svcActive)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, lineErr(i, "خدمت یافت نشد")
			}
			if err != nil {
				return nil, err
			}
			if !svcActive {
				return nil, lineErr(i, "خدمت غیرفعال است")
			}
		default:
			return nil, lineErr(i, "نوع ردیف باید کالا یا خدمت باشد")
		}
		if rate == nil {
			rate = defaultRate
		}
		if in.VATEnabled && rate == nil {
			return nil, ruleErr("VAT_NOT_CONFIGURED", "پروفایل مالیاتی پیش‌فرض تعریف نشده است؛ نرخ ارزش افزوده نامعلوم است")
		}
		if rate != nil {
			rl.vatRate = *rate
		}
		mode := l.DiscountMode
		if mode == "" {
			mode = DiscountByAmount
			if l.DiscountPercent.IsPositive() && l.DiscountAmount.IsZero() {
				mode = DiscountByPercent
			}
		}
		calcLines = append(calcLines, CalcLine{Goods: l.LineType == LineGoods, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			DiscountMode: mode, DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount, VATRate: rl.vatRate})
		r.lines = append(r.lines, rl)
	}
	calcCharges := make([]CalcCharge, 0, len(in.Charges))
	for i := range in.Charges {
		c := &in.Charges[i]
		c.Description = strings.TrimSpace(c.Description)
		if c.Kind != Addition && c.Kind != Deduction {
			return nil, ruleErr("PURCHASE_CHARGE_INVALID", "نوع ردیف باید اضافه یا کسر باشد")
		}
		if c.Description == "" {
			return nil, chargeErr(c.Kind, i, "شرح الزامی است")
		}
		if len([]rune(c.Description)) > 200 {
			return nil, chargeErr(c.Kind, i, "شرح حداکثر ۲۰۰ نویسه است")
		}
		calcCharges = append(calcCharges, CalcCharge{Kind: c.Kind, CalcType: c.CalcType, Percent: c.Percent, Amount: c.Amount})
	}
	if r.totals, err = Calculate(calcLines, calcCharges, in.VATEnabled); err != nil {
		return nil, err
	}
	return r, nil
}

// ── ثبت ────────────────────────────────────────────────────────────────

func nextNumber(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) (int64, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('purchase-invoices:' || $1::text))`, tenantID); err != nil {
		return 0, err
	}
	var n int64
	err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(invoice_number), 0) + 1 FROM purchase_invoices WHERE tenant_id = $1`, tenantID).Scan(&n)
	return n, err
}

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
		number, err := nextNumber(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		t := r.totals
		if err := tx.QueryRow(ctx, `
			INSERT INTO purchase_invoices (tenant_id, fiscal_year_id, invoice_number, invoice_date, supplier_invoice_number, party_id, settlement_type,
			       vat_enabled, description, gross_total, line_discount_total, lines_net_total, additions_total, deductions_total, vat_total,
			       final_amount, line_count, client_request_id, created_by, updated_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, NULLIF($9, ''), $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $19) RETURNING id`,
			tenantID, in.FiscalYearID, number, r.date, in.SupplierInvoiceNumber, in.PartyID, in.SettlementType, in.VATEnabled, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.lines), in.ClientRequestID, userID).Scan(&id); err != nil {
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

func insertDetails(ctx context.Context, tx pgx.Tx, id uuid.UUID, r *resolved, charges []ChargeInput) error {
	for i, l := range r.lines {
		lr := r.totals.Lines[i]
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_invoice_lines (invoice_id, line_no, line_type, variant_id, warehouse_id, unit_id, service_id, item_code, item_name,
			       unit_name, quantity, unit_price, discount_percent, discount_amount, gross_amount, net_amount, allocated_charges, vat_rate, vat_amount, description)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, NULLIF($20, ''))`,
			id, i+1, l.in.LineType, l.in.VariantID, l.in.WarehouseID, l.in.UnitID, l.in.ServiceID, l.code, l.name, l.unit,
			l.in.Quantity, l.in.UnitPrice, lr.DiscountPercent, lr.DiscountAmount, lr.Gross, lr.Net, lr.Allocated, l.vatRate, lr.VAT, l.in.Description); err != nil {
			return err
		}
	}
	for i, c := range charges {
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_invoice_charges (invoice_id, kind, line_no, description, calc_type, percent, amount)
		                          VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, c.Kind, i+1, c.Description, c.CalcType, map[bool]decimal.Decimal{true: c.Percent}[c.CalcType == Percentage], r.totals.Charges[i]); err != nil {
			return err
		}
	}
	return nil
}

// syncReceipts — یک رسید برای هر انبار؛ رسید موجود ثبت مجدد، انبار تازه رسید تازه، انبار حذف‌شده حذف رسید
func (m *Manager) syncReceipts(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, number int64, r *resolved, fiscalYearID uuid.UUID) error {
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
	for i, l := range r.lines {
		if l.in.LineType != LineGoods {
			continue
		}
		wh := *l.in.WarehouseID
		if groups[wh] == nil {
			groups[wh] = &group{wh: wh}
			order = append(order, wh)
		}
		groups[wh].lines = append(groups[wh].lines, invdomain.TransactionLineInput{
			VariantID: *l.in.VariantID, UnitID: l.in.UnitID, Quantity: l.in.Quantity,
			UnitCost: r.totals.Lines[i].UnitCost(l.in.Quantity), Description: l.in.Description,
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
			if err := m.inv.RemoveInTx(ctx, tx, tenantID, userID, txID); err != nil {
				return err
			}
		}
	}
	for _, wh := range order {
		in := &invdomain.SaveTransactionInput{TypeID: typeID, WarehouseID: wh, DocumentDate: r.date, FiscalYearID: fiscalYearID,
			CounterpartyDetailID: &r.partyDetail, Description: fmt.Sprintf("رسید خرید — فاکتور خرید شماره %d", number), Lines: groups[wh].lines}
		if txID, ok := existing[wh]; ok {
			if _, err := m.inv.ReviseInTx(ctx, tx, tenantID, userID, txID, in); err != nil {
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
func (m *Manager) post(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, number int64, r *resolved) error {
	t := r.totals
	res, err := m.poster.Post(ctx, tx, tenantID, userID, &pc.Request{
		DocumentTypeCode: postingDocType, DocumentDate: r.date,
		SourceModule: sourceModule, SourceDocumentType: sourceDocType, SourceDocumentID: id.String(), SourceDocumentNumber: fmt.Sprint(number),
		ExtraDescription: "— " + r.partyName,
		Amounts:          map[string]decimal.Decimal{fieldGoods: t.GoodsAmount, fieldServices: t.ServicesAmount, fieldVAT: t.VAT, fieldPayable: t.Final},
		Details:          map[string]uuid.UUID{fieldPartyDetail: r.partyDetail},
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
			return ruleErr("PURCHASE_FISCAL_YEAR_CHANGE", "فاکتور فقط در دوره مالی خودش ویرایش می‌شود؛ همان دوره را در سوییچر انتخاب کنید")
		}
		r, err := m.resolve(ctx, tx, tenantID, in)
		if err != nil {
			return err
		}
		t := r.totals
		if _, err := tx.Exec(ctx, `
			UPDATE purchase_invoices SET invoice_date = $3, supplier_invoice_number = NULLIF($4, ''), party_id = $5, settlement_type = $6, vat_enabled = $7,
			       description = NULLIF($8, ''), gross_total = $9, line_discount_total = $10, lines_net_total = $11, additions_total = $12,
			       deductions_total = $13, vat_total = $14, final_amount = $15, line_count = $16, updated_by = $17, updated_at = NOW()
			 WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, r.date, in.SupplierInvoiceNumber, in.PartyID, in.SettlementType, in.VATEnabled, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.lines), userID); err != nil {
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
			if err := m.inv.RemoveInTx(ctx, tx, tenantID, userID, r); err != nil {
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
