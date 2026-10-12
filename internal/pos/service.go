// Package pos — صندوق فروشگاهی (بازسازی‌شده؛ docs/pos-rebuild.md).
// صندوق سند مالی جدا ندارد: فروش = فاکتور فروش استاندارد فروشگاه، دریافت = قبض دریافت خزانه‌داری.
// این بسته به فروشگاه/خزانه‌داری/طرف حساب وابسته نیست؛ container آن‌ها را از راه رابط‌های زیر تزریق می‌کند.
package pos

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ── رابط‌های تزریقی ─────────────────────────────────────────────────

// SaleLine — ردیف کالای فاکتور فروش
type SaleLine struct {
	VariantID uuid.UUID
	UnitID    *uuid.UUID
	Quantity  decimal.Decimal
	UnitPrice decimal.Decimal
	Discount  decimal.Decimal // مبلغ تخفیف ردیف
}

// SaleInput — فاکتور فروش استاندارد فروشگاه (ClientRequestID = شناسه‌ی فروش صندوق ← تکرار، همان فاکتور)
type SaleInput struct {
	ClientRequestID uuid.UUID
	FiscalYearID    uuid.UUID
	Date            time.Time
	PartyID         uuid.UUID
	WarehouseID     uuid.UUID
	Settlement      string // cash | credit | mixed (فقط برچسب سامانه‌ی مودیان؛ اثری در سند ندارد)
	VATEnabled      bool
	SendToTax       bool
	Description     string
	Lines           []SaleLine
}

type Invoicer interface {
	CreateSale(ctx context.Context, tenantID, userID uuid.UUID, in SaleInput) (id uuid.UUID, number int64, final decimal.Decimal, err error)
}

// ReceiptLine — ردیف قبض دریافت (cash: حساب صندوق، pos: حساب بانکی کارت‌خوان)
type ReceiptLine struct {
	Method    string
	AccountID uuid.UUID
	Amount    decimal.Decimal
	Reference string
}

type ReceiptInput struct {
	ClientRequestID uuid.UUID
	Date            time.Time
	PartyID         uuid.UUID
	Description     string
	Lines           []ReceiptLine
}

type Receiver interface {
	CreateReceipt(ctx context.Context, tenantID, userID uuid.UUID, in ReceiptInput) (uuid.UUID, error)
}

// Parties — «مشتری متفرقه» (پیدا یا ساخته می‌شود)
type Parties interface {
	WalkIn(ctx context.Context, tenantID, userID uuid.UUID) (uuid.UUID, error)
}

type FiscalFinder func(ctx context.Context, tenantID uuid.UUID) (uuid.UUID, error)

type Service struct {
	db       *pgxpool.Pool
	invoicer Invoicer
	receiver Receiver
	parties  Parties
	fiscal   FiscalFinder
}

func NewService(db *pgxpool.Pool, inv Invoicer, rec Receiver, parties Parties, fiscal FiscalFinder) *Service {
	return &Service{db: db, invoicer: inv, receiver: rec, parties: parties, fiscal: fiscal}
}

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

func conflict(code, msg string) error { return apperror.New(code, msg, 409) }

func notFound(msg string) error { return apperror.New("NOT_FOUND", msg, 404) }

func internal(err error) error { return apperror.ErrInternal.Wrap(err) }

// ── صندوق ─────────────────────────────────────────────────────────

type Register struct {
	ID            uuid.UUID  `json:"id"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	WarehouseID   uuid.UUID  `json:"warehouse_id"`
	WarehouseName string     `json:"warehouse_name"`
	CashAccountID uuid.UUID  `json:"cash_account_id"`
	CashAccount   string     `json:"cash_account_name"`
	CardAccountID *uuid.UUID `json:"card_account_id"`
	CardAccount   string     `json:"card_account_name"`
	PriceListID   *uuid.UUID `json:"price_list_id"`
	ReceiptPaper  string     `json:"receipt_paper"`
	IsActive      bool       `json:"is_active"`
	OpenShiftID   *uuid.UUID `json:"open_shift_id"`
}

type RegisterInput struct {
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	WarehouseID   uuid.UUID  `json:"warehouse_id"`
	CashAccountID uuid.UUID  `json:"cash_account_id"`
	CardAccountID *uuid.UUID `json:"card_account_id"`
	PriceListID   *uuid.UUID `json:"price_list_id"`
	ReceiptPaper  string     `json:"receipt_paper"`
	IsActive      *bool      `json:"is_active"`
}

const registerCols = `r.id, r.code, r.name, r.warehouse_id, w.name, r.cash_account_id, ca.title, r.card_account_id, COALESCE(cb.title, ''),
	r.price_list_id, r.receipt_paper, r.is_active,
	(SELECT s.id FROM pos_shifts s WHERE s.register_id = r.id AND s.closed_at IS NULL)`

const registerFrom = ` FROM pos_registers r JOIN warehouses w ON w.id = r.warehouse_id JOIN cash_accounts ca ON ca.id = r.cash_account_id
	LEFT JOIN cash_accounts cb ON cb.id = r.card_account_id`

func scanRegister(row pgx.Row) (*Register, error) {
	r := &Register{}
	err := row.Scan(&r.ID, &r.Code, &r.Name, &r.WarehouseID, &r.WarehouseName, &r.CashAccountID, &r.CashAccount, &r.CardAccountID, &r.CardAccount,
		&r.PriceListID, &r.ReceiptPaper, &r.IsActive, &r.OpenShiftID)
	return r, err
}

func (s *Service) ListRegisters(ctx context.Context, tenantID uuid.UUID) ([]*Register, error) {
	rows, err := s.db.Query(ctx, `SELECT `+registerCols+registerFrom+` WHERE r.tenant_id = $1 ORDER BY r.code`, tenantID)
	if err != nil {
		return nil, internal(err)
	}
	defer rows.Close()
	out := []*Register{}
	for rows.Next() {
		r, err := scanRegister(rows)
		if err != nil {
			return nil, internal(err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) GetRegister(ctx context.Context, tenantID, id uuid.UUID) (*Register, error) {
	r, err := scanRegister(s.db.QueryRow(ctx, `SELECT `+registerCols+registerFrom+` WHERE r.tenant_id = $1 AND r.id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("صندوق یافت نشد")
	}
	if err != nil {
		return nil, internal(err)
	}
	return r, nil
}

// validateRegister — انبار، حساب صندوق (نوع cash)، حساب بانکی کارت‌خوان (نوع bank) و فهرست قیمت از همین شرکت
func (s *Service) validateRegister(ctx context.Context, tenantID uuid.UUID, in *RegisterInput) error {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return bad("INVALID_INPUT", "کد و نام صندوق الزامی است")
	}
	if in.ReceiptPaper == "" {
		in.ReceiptPaper = "receipt"
	}
	if in.ReceiptPaper != "receipt" && in.ReceiptPaper != "a5" && in.ReceiptPaper != "a4" {
		return bad("INVALID_INPUT", "کاغذ فیش نامعتبر است")
	}
	var ok bool
	_ = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE tenant_id = $1 AND id = $2)`, tenantID, in.WarehouseID).Scan(&ok)
	if !ok {
		return bad("INVALID_WAREHOUSE", "انبار صندوق را انتخاب کنید")
	}
	_ = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cash_accounts WHERE tenant_id = $1 AND id = $2 AND kind = 'cash' AND is_active)`, tenantID, in.CashAccountID).Scan(&ok)
	if !ok {
		return bad("INVALID_CASH_ACCOUNT", "حساب نقدی صندوق باید یک صندوق فعال خزانه‌داری باشد")
	}
	if in.CardAccountID != nil {
		_ = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cash_accounts WHERE tenant_id = $1 AND id = $2 AND kind = 'bank' AND is_active)`, tenantID, *in.CardAccountID).Scan(&ok)
		if !ok {
			return bad("INVALID_CARD_ACCOUNT", "حساب کارت‌خوان باید یک حساب بانکی فعال خزانه‌داری باشد")
		}
	}
	if in.PriceListID != nil {
		_ = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM price_lists WHERE tenant_id = $1 AND id = $2 AND is_active)`, tenantID, *in.PriceListID).Scan(&ok)
		if !ok {
			return bad("INVALID_PRICE_LIST", "فهرست قیمت نامعتبر است")
		}
	}
	return nil
}

func (s *Service) SaveRegister(ctx context.Context, tenantID uuid.UUID, id *uuid.UUID, in RegisterInput) (*Register, error) {
	if err := s.validateRegister(ctx, tenantID, &in); err != nil {
		return nil, err
	}
	active := in.IsActive == nil || *in.IsActive
	var rid uuid.UUID
	var err error
	if id == nil {
		err = s.db.QueryRow(ctx, `INSERT INTO pos_registers (tenant_id, code, name, warehouse_id, cash_account_id, card_account_id, price_list_id, receipt_paper, is_active)
		      VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			tenantID, in.Code, in.Name, in.WarehouseID, in.CashAccountID, in.CardAccountID, in.PriceListID, in.ReceiptPaper, active).Scan(&rid)
	} else {
		rid = *id
		var tag interface{ RowsAffected() int64 }
		tag, err = s.db.Exec(ctx, `UPDATE pos_registers SET code = $3, name = $4, warehouse_id = $5, cash_account_id = $6, card_account_id = $7,
		      price_list_id = $8, receipt_paper = $9, is_active = $10, updated_at = NOW() WHERE tenant_id = $1 AND id = $2`,
			tenantID, rid, in.Code, in.Name, in.WarehouseID, in.CashAccountID, in.CardAccountID, in.PriceListID, in.ReceiptPaper, active)
		if err == nil && tag.RowsAffected() == 0 {
			return nil, notFound("صندوق یافت نشد")
		}
	}
	if err != nil {
		if strings.Contains(err.Error(), "pos_registers_tenant_id_code_key") {
			return nil, conflict("DUPLICATE_CODE", "کد صندوق تکراری است")
		}
		return nil, internal(err)
	}
	return s.GetRegister(ctx, tenantID, rid)
}

// ── صندوقدار ─────────────────────────────────────────────────────────

// cashierOf — صندوقدار فعال کاربر جاری (صندوق فقط با کاربرِ تعریف‌شده به‌عنوان صندوقدار)
func (s *Service) cashierOf(ctx context.Context, tenantID, userID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.db.QueryRow(ctx, `SELECT id FROM pos_cashiers WHERE tenant_id = $1 AND user_id = $2 AND is_active`, tenantID, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, apperror.New("NOT_A_CASHIER", "شما صندوقدار فعال این شرکت نیستید؛ مدیر باید شما را در «صندوقداران» تعریف کند", 403)
	}
	if err != nil {
		return uuid.Nil, internal(err)
	}
	return id, nil
}

// ── شیفت ─────────────────────────────────────────────────────────────

type Shift struct {
	ID           uuid.UUID        `json:"id"`
	RegisterID   uuid.UUID        `json:"register_id"`
	CashierID    uuid.UUID        `json:"cashier_id"`
	CashierName  string           `json:"cashier_name"`
	OpenedAt     time.Time        `json:"opened_at"`
	OpeningCash  decimal.Decimal  `json:"opening_cash"`
	ClosedAt     *time.Time       `json:"closed_at"`
	CountedCash  *decimal.Decimal `json:"counted_cash"`
	ExpectedCash *decimal.Decimal `json:"expected_cash"`
	Difference   *decimal.Decimal `json:"difference"`
	Notes        string           `json:"notes"`
}

const shiftCols = `s.id, s.register_id, s.cashier_id, c.full_name, s.opened_at, s.opening_cash, s.closed_at, s.counted_cash, s.expected_cash, s.difference, s.notes`

func scanShift(row pgx.Row) (*Shift, error) {
	x := &Shift{}
	err := row.Scan(&x.ID, &x.RegisterID, &x.CashierID, &x.CashierName, &x.OpenedAt, &x.OpeningCash, &x.ClosedAt, &x.CountedCash, &x.ExpectedCash, &x.Difference, &x.Notes)
	return x, err
}

func (s *Service) getShift(ctx context.Context, tenantID, id uuid.UUID) (*Shift, error) {
	x, err := scanShift(s.db.QueryRow(ctx, `SELECT `+shiftCols+` FROM pos_shifts s JOIN pos_cashiers c ON c.id = s.cashier_id WHERE s.tenant_id = $1 AND s.id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("شیفت یافت نشد")
	}
	if err != nil {
		return nil, internal(err)
	}
	return x, nil
}

// OpenShift — صندوقدار جاری شیفت صندوق را با موجودی اولیه باز می‌کند
func (s *Service) OpenShift(ctx context.Context, tenantID, userID, registerID uuid.UUID, opening decimal.Decimal) (*Shift, error) {
	reg, err := s.GetRegister(ctx, tenantID, registerID)
	if err != nil {
		return nil, err
	}
	if !reg.IsActive {
		return nil, conflict("REGISTER_INACTIVE", "این صندوق غیرفعال است")
	}
	if reg.OpenShiftID != nil {
		return nil, conflict("SHIFT_ALREADY_OPEN", "این صندوق شیفت باز دارد؛ ابتدا آن را ببندید")
	}
	cashier, err := s.cashierOf(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if opening.IsNegative() {
		return nil, bad("INVALID_AMOUNT", "موجودی اولیه نمی‌تواند منفی باشد")
	}
	var id uuid.UUID
	err = s.db.QueryRow(ctx, `INSERT INTO pos_shifts (tenant_id, register_id, cashier_id, opened_by, opening_cash) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		tenantID, registerID, cashier, userID, opening).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "pos_shifts_open_uq") {
			return nil, conflict("SHIFT_ALREADY_OPEN", "این صندوق شیفت باز دارد")
		}
		return nil, internal(err)
	}
	return s.getShift(ctx, tenantID, id)
}

// ShiftSummary — گزارش Z شیفت
type ShiftSummary struct {
	Shift        *Shift          `json:"shift"`
	SalesCount   int             `json:"sales_count"`
	FailedCount  int             `json:"failed_count"`
	TotalSales   decimal.Decimal `json:"total_sales"`
	CashNet      decimal.Decimal `json:"cash_net"`
	Card         decimal.Decimal `json:"card"`
	Credit       decimal.Decimal `json:"credit"`
	ExpectedCash decimal.Decimal `json:"expected_cash"`
}

func (s *Service) Summary(ctx context.Context, tenantID, shiftID uuid.UUID) (*ShiftSummary, error) {
	sh, err := s.getShift(ctx, tenantID, shiftID)
	if err != nil {
		return nil, err
	}
	out := &ShiftSummary{Shift: sh}
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE status = 'completed'), COUNT(*) FILTER (WHERE status <> 'completed'),
	        COALESCE(SUM(total) FILTER (WHERE status = 'completed'), 0), COALESCE(SUM(paid_cash - change_amount) FILTER (WHERE status = 'completed'), 0),
	        COALESCE(SUM(paid_card) FILTER (WHERE status = 'completed'), 0), COALESCE(SUM(credit_amount) FILTER (WHERE status = 'completed'), 0)
	      FROM pos_sales WHERE tenant_id = $1 AND shift_id = $2`, tenantID, shiftID).
		Scan(&out.SalesCount, &out.FailedCount, &out.TotalSales, &out.CashNet, &out.Card, &out.Credit)
	if err != nil {
		return nil, internal(err)
	}
	out.ExpectedCash = sh.OpeningCash.Add(out.CashNet)
	return out, nil
}

// CloseShift — شمارش نقد و ثبت کسری/اضافه؛ فروش ناتمام مانع بستن است
func (s *Service) CloseShift(ctx context.Context, tenantID, userID, shiftID uuid.UUID, counted decimal.Decimal, notes string) (*ShiftSummary, error) {
	sum, err := s.Summary(ctx, tenantID, shiftID)
	if err != nil {
		return nil, err
	}
	if sum.Shift.ClosedAt != nil {
		return nil, conflict("SHIFT_CLOSED", "این شیفت قبلاً بسته شده است")
	}
	if sum.FailedCount > 0 {
		return nil, conflict("PENDING_SALES", "این شیفت فروش ناتمام دارد؛ پیش از بستن آن‌ها را تکمیل کنید")
	}
	if counted.IsNegative() {
		return nil, bad("INVALID_AMOUNT", "مبلغ شمارش‌شده نمی‌تواند منفی باشد")
	}
	diff := counted.Sub(sum.ExpectedCash)
	tag, err := s.db.Exec(ctx, `UPDATE pos_shifts SET closed_at = NOW(), closed_by = $3, counted_cash = $4, expected_cash = $5, difference = $6, notes = $7
	      WHERE tenant_id = $1 AND id = $2 AND closed_at IS NULL`, tenantID, shiftID, userID, counted, sum.ExpectedCash, diff, strings.TrimSpace(notes))
	if err != nil {
		return nil, internal(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, conflict("SHIFT_CLOSED", "این شیفت قبلاً بسته شده است")
	}
	return s.Summary(ctx, tenantID, shiftID)
}

// ── جست‌وجوی کالا ───────────────────────────────────────────────────

type Item struct {
	VariantID   uuid.UUID       `json:"variant_id"`
	ProductCode string          `json:"product_code"`
	Name        string          `json:"name"`
	SKU         string          `json:"sku"`
	UnitID      *uuid.UUID      `json:"unit_id"`
	UnitName    string          `json:"unit_name"`
	Price       decimal.Decimal `json:"price"`
	HasPrice    bool            `json:"has_price"`
	Stock       decimal.Decimal `json:"stock"`
	Barcode     string          `json:"barcode"`
}

// SearchItems — کالاهای قابل فروش صندوق: بارکد دقیق یا جست‌وجوی نام/کد/SKU؛ قیمت از فهرست قیمت صندوق (یا پیش‌فرض)،
// موجودی از انبار صندوق
func (s *Service) SearchItems(ctx context.Context, tenantID, registerID uuid.UUID, q string, limit int) ([]*Item, error) {
	reg, err := s.GetRegister(ctx, tenantID, registerID)
	if err != nil {
		return nil, err
	}
	q = strings.TrimSpace(q)
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.db.Query(ctx, `
	  WITH pl AS (SELECT COALESCE($3::uuid, (SELECT id FROM price_lists WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1)) AS id)
	  SELECT v.id, p.code, p.name, COALESCE(v.sku, ''), p.base_unit_id, COALESCE(u.name, ''),
	         pr.price, pr.price IS NOT NULL,
	         COALESCE((SELECT SUM(si.quantity) FROM stock_items si WHERE si.variant_id = v.id AND si.warehouse_id = $2), 0),
	         COALESCE((SELECT b.barcode FROM product_barcodes b WHERE b.variant_id = v.id AND b.is_active ORDER BY b.is_primary DESC LIMIT 1), '')
	    FROM product_variants v
	    JOIN products p ON p.id = v.product_id
	    LEFT JOIN units u ON u.id = p.base_unit_id
	    LEFT JOIN LATERAL (SELECT vp.price FROM product_variant_prices vp, pl
	        WHERE vp.variant_id = v.id AND vp.price_list_id = pl.id AND vp.is_active
	          AND (vp.start_date IS NULL OR vp.start_date <= CURRENT_DATE) AND (vp.end_date IS NULL OR vp.end_date >= CURRENT_DATE)
	        ORDER BY vp.product_unit_id NULLS FIRST, vp.start_date DESC NULLS LAST LIMIT 1) pr ON TRUE
	   WHERE v.tenant_id = $1 AND v.is_active AND p.is_active
	     AND ($4 = '' OR EXISTS (SELECT 1 FROM product_barcodes b WHERE b.variant_id = v.id AND b.is_active AND b.barcode = $4)
	          OR p.name ILIKE '%' || $4 || '%' OR p.code ILIKE $4 || '%' OR v.sku ILIKE $4 || '%')
	   ORDER BY (EXISTS (SELECT 1 FROM product_barcodes b WHERE b.variant_id = v.id AND b.barcode = $4)) DESC, p.name, v.sort_order
	   LIMIT $5`, tenantID, reg.WarehouseID, reg.PriceListID, q, limit)
	if err != nil {
		return nil, internal(err)
	}
	defer rows.Close()
	out := []*Item{}
	for rows.Next() {
		it := &Item{}
		var price *decimal.Decimal
		if err := rows.Scan(&it.VariantID, &it.ProductCode, &it.Name, &it.SKU, &it.UnitID, &it.UnitName, &price, &it.HasPrice, &it.Stock, &it.Barcode); err != nil {
			return nil, internal(err)
		}
		if price != nil {
			it.Price = *price
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ── فروش (هماهنگ‌کننده‌ی گام‌های تکرارپذیر) ─────────────────────────

type CartLine struct {
	VariantID uuid.UUID       `json:"variant_id"`
	UnitID    *uuid.UUID      `json:"unit_id"`
	Quantity  decimal.Decimal `json:"quantity"`
	UnitPrice decimal.Decimal `json:"unit_price"`
	Discount  decimal.Decimal `json:"discount"`
}

type CheckoutInput struct {
	ID          uuid.UUID       `json:"id"` // از کلاینت؛ تکرار ← همان فروش
	RegisterID  uuid.UUID       `json:"register_id"`
	PartyID     *uuid.UUID      `json:"party_id"` // خالی = مشتری متفرقه
	Lines       []CartLine      `json:"lines"`
	Cash        decimal.Decimal `json:"cash"` // نقد دریافتی (باقی‌مانده از آن پس داده می‌شود)
	Card        decimal.Decimal `json:"card"`
	CardRef     string          `json:"card_ref"`
	VATEnabled  bool            `json:"vat_enabled"`
	SendToTax   bool            `json:"send_to_tax"`
	Description string          `json:"description"`
	// ExpectedTotal — مبلغ قابل پرداختی که صندوقدار دید (فقط برای نوع تسویه؛ مبالغ از مبلغ نهایی فاکتور)
	ExpectedTotal decimal.Decimal `json:"expected_total"`
}

type Sale struct {
	ID            uuid.UUID       `json:"id"`
	Status        string          `json:"status"`
	ShiftID       uuid.UUID       `json:"shift_id"`
	PartyID       uuid.UUID       `json:"party_id"`
	InvoiceID     *uuid.UUID      `json:"invoice_id"`
	InvoiceNumber *int64          `json:"invoice_number"`
	ReceiptID     *uuid.UUID      `json:"receipt_id"`
	Total         decimal.Decimal `json:"total"`
	PaidCash      decimal.Decimal `json:"paid_cash"`
	PaidCard      decimal.Decimal `json:"paid_card"`
	Credit        decimal.Decimal `json:"credit"`
	Change        decimal.Decimal `json:"change"`
	Error         string          `json:"error"`
	CreatedAt     time.Time       `json:"created_at"`
}

func (s *Service) getSale(ctx context.Context, tenantID, id uuid.UUID) (*Sale, error) {
	x := &Sale{}
	err := s.db.QueryRow(ctx, `SELECT ps.id, ps.status, ps.shift_id, ps.party_id, ps.invoice_id, si.invoice_number, ps.receipt_id, ps.total, ps.paid_cash,
	        ps.paid_card, ps.credit_amount, ps.change_amount, ps.error, ps.created_at
	      FROM pos_sales ps LEFT JOIN sale_invoices si ON si.id = ps.invoice_id WHERE ps.tenant_id = $1 AND ps.id = $2`, tenantID, id).
		Scan(&x.ID, &x.Status, &x.ShiftID, &x.PartyID, &x.InvoiceID, &x.InvoiceNumber, &x.ReceiptID, &x.Total, &x.PaidCash, &x.PaidCard, &x.Credit, &x.Change, &x.Error, &x.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("فروش یافت نشد")
	}
	if err != nil {
		return nil, internal(err)
	}
	return x, nil
}

// receiptRequestID — شناسه‌ی تکرارپذیر قبض هر فروش (مشتق از شناسه‌ی فروش)
func receiptRequestID(saleID uuid.UUID) uuid.UUID {
	return uuid.NewSHA1(saleID, []byte("pos-receipt"))
}

func (in *CheckoutInput) validate() error {
	if in.ID == uuid.Nil {
		return bad("INVALID_INPUT", "شناسه‌ی فروش الزامی است")
	}
	if len(in.Lines) == 0 {
		return bad("EMPTY_CART", "سبد خرید خالی است")
	}
	for i := range in.Lines {
		l := &in.Lines[i]
		if l.VariantID == uuid.Nil || !l.Quantity.IsPositive() || l.UnitPrice.IsNegative() || l.Discount.IsNegative() {
			return bad("INVALID_LINE", "ردیف نامعتبر در سبد خرید")
		}
		if l.Discount.GreaterThan(l.Quantity.Mul(l.UnitPrice)) {
			return bad("INVALID_DISCOUNT", "تخفیف ردیف از مبلغ آن بیشتر است")
		}
	}
	if in.Cash.IsNegative() || in.Card.IsNegative() {
		return bad("INVALID_AMOUNT", "مبلغ پرداخت نمی‌تواند منفی باشد")
	}
	return nil
}

// Checkout — فروش صندوق: (۱) ثبت فروش با شناسه‌ی کلاینت ← (۲) فاکتور فروش ← (۳) قبض دریافت. هر گام تکرارپذیر است؛
// شکست ← وضعیت failed؛ فراخوانی دوباره با همان شناسه ادامه می‌دهد و چیزی تکراری ساخته نمی‌شود.
func (s *Service) Checkout(ctx context.Context, tenantID, userID uuid.UUID, in CheckoutInput) (*Sale, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	if existing, err := s.getSale(ctx, tenantID, in.ID); err == nil {
		if existing.Status == "completed" {
			return existing, nil
		}
		var req CheckoutInput
		var raw []byte
		if err := s.db.QueryRow(ctx, `SELECT request FROM pos_sales WHERE id = $1`, in.ID).Scan(&raw); err == nil && json.Unmarshal(raw, &req) == nil {
			in = req // ادامه با همان درخواست اول (نه درخواست تازه)
		}
		return s.resume(ctx, tenantID, userID, existing.ShiftID, in)
	}
	reg, err := s.GetRegister(ctx, tenantID, in.RegisterID)
	if err != nil {
		return nil, err
	}
	if reg.OpenShiftID == nil {
		return nil, conflict("NO_OPEN_SHIFT", "این صندوق شیفت باز ندارد؛ ابتدا شیفت را باز کنید")
	}
	cashier, err := s.cashierOf(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	var shiftCashier uuid.UUID
	_ = s.db.QueryRow(ctx, `SELECT cashier_id FROM pos_shifts WHERE id = $1`, *reg.OpenShiftID).Scan(&shiftCashier)
	if shiftCashier != cashier {
		return nil, apperror.New("NOT_SHIFT_CASHIER", "شیفت باز این صندوق متعلق به صندوقدار دیگری است", 403)
	}
	if in.Card.IsPositive() && reg.CardAccountID == nil {
		return nil, bad("NO_CARD_ACCOUNT", "برای این صندوق حساب کارت‌خوان تعریف نشده است")
	}
	party := uuid.Nil
	if in.PartyID != nil {
		var ok bool
		_ = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM parties WHERE tenant_id = $1 AND id = $2)`, tenantID, *in.PartyID).Scan(&ok)
		if !ok {
			return nil, bad("INVALID_PARTY", "مشتری یافت نشد")
		}
		party = *in.PartyID
	} else if party, err = s.parties.WalkIn(ctx, tenantID, userID); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(in)
	_, err = s.db.Exec(ctx, `INSERT INTO pos_sales (id, tenant_id, shift_id, register_id, cashier_id, party_id, request, created_by)
	      VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (id) DO NOTHING`, in.ID, tenantID, *reg.OpenShiftID, reg.ID, cashier, party, raw, userID)
	if err != nil {
		return nil, internal(err)
	}
	return s.resume(ctx, tenantID, userID, *reg.OpenShiftID, in)
}

func (s *Service) fail(ctx context.Context, id uuid.UUID, err error) error {
	msg := err.Error()
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		msg = ae.Message
	}
	_, _ = s.db.Exec(ctx, `UPDATE pos_sales SET status = 'failed', error = $2 WHERE id = $1 AND status <> 'completed'`, id, msg)
	return err
}

// resume — گام‌های باقی‌مانده‌ی فروش (فاکتور، سپس قبض)
func (s *Service) resume(ctx context.Context, tenantID, userID, shiftID uuid.UUID, in CheckoutInput) (*Sale, error) {
	sale, err := s.getSale(ctx, tenantID, in.ID)
	if err != nil {
		return nil, err
	}
	reg, err := s.GetRegister(ctx, tenantID, in.RegisterID)
	if err != nil {
		return nil, s.fail(ctx, in.ID, err)
	}
	walkIn := false
	if in.PartyID == nil {
		walkIn = true
	}
	// گام ۲: فاکتور فروش
	if sale.InvoiceID == nil {
		fy, err := s.fiscal(ctx, tenantID)
		if err != nil {
			return nil, s.fail(ctx, in.ID, err)
		}
		lines := make([]SaleLine, len(in.Lines))
		for i, l := range in.Lines {
			lines[i] = SaleLine{VariantID: l.VariantID, UnitID: l.UnitID, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Discount: l.Discount}
		}
		paid := in.Cash.Add(in.Card)
		settlement := "cash"
		switch {
		case paid.IsZero():
			settlement = "credit"
		case in.ExpectedTotal.IsPositive() && paid.LessThan(in.ExpectedTotal):
			settlement = "mixed"
		}
		invID, _, final, err := s.invoicer.CreateSale(ctx, tenantID, userID, SaleInput{
			ClientRequestID: in.ID, FiscalYearID: fy, Date: time.Now(), PartyID: sale.PartyID, WarehouseID: reg.WarehouseID,
			Settlement: settlement, VATEnabled: in.VATEnabled, SendToTax: in.SendToTax,
			Description: strings.TrimSpace("فروش صندوق " + reg.Name + " " + in.Description), Lines: lines,
		})
		if err != nil {
			return nil, s.fail(ctx, in.ID, err)
		}
		// مبالغ نهایی: کارت حداکثر تا مبلغ فاکتور؛ باقی‌مانده فقط از نقد؛ کسری = نسیه (برای مشتری متفرقه مجاز نیست)
		card := decimal.Min(in.Card, final)
		cashDue := final.Sub(card)
		change, creditAmt := decimal.Zero, decimal.Zero
		if in.Cash.GreaterThan(cashDue) {
			change = in.Cash.Sub(cashDue)
		} else {
			creditAmt = cashDue.Sub(in.Cash)
		}
		if creditAmt.IsPositive() && walkIn {
			return nil, s.fail(ctx, in.ID, bad("CREDIT_NEEDS_CUSTOMER", "فروش نسیه فقط با انتخاب مشتری؛ مبلغ پرداختی کمتر از مبلغ فاکتور است"))
		}
		if _, err := s.db.Exec(ctx, `UPDATE pos_sales SET status = 'invoiced', invoice_id = $2, total = $3, paid_cash = $4, paid_card = $5,
		      credit_amount = $6, change_amount = $7, error = '' WHERE id = $1`, in.ID, invID, final, in.Cash, card, creditAmt, change); err != nil {
			return nil, internal(err)
		}
		if sale, err = s.getSale(ctx, tenantID, in.ID); err != nil {
			return nil, err
		}
	}
	// گام ۳: قبض دریافت (نقد خالص + کارت)
	if sale.ReceiptID == nil {
		var lines []ReceiptLine
		if cashNet := sale.PaidCash.Sub(sale.Change); cashNet.IsPositive() {
			lines = append(lines, ReceiptLine{Method: "cash", AccountID: reg.CashAccountID, Amount: cashNet})
		}
		if sale.PaidCard.IsPositive() {
			if reg.CardAccountID == nil {
				return nil, s.fail(ctx, in.ID, bad("NO_CARD_ACCOUNT", "برای این صندوق حساب کارت‌خوان تعریف نشده است"))
			}
			lines = append(lines, ReceiptLine{Method: "pos", AccountID: *reg.CardAccountID, Amount: sale.PaidCard, Reference: strings.TrimSpace(in.CardRef)})
		}
		var receiptID *uuid.UUID
		if len(lines) > 0 {
			num := ""
			if sale.InvoiceNumber != nil {
				num = " فاکتور " + decimal.NewFromInt(*sale.InvoiceNumber).String()
			}
			rid, err := s.receiver.CreateReceipt(ctx, tenantID, userID, ReceiptInput{
				ClientRequestID: receiptRequestID(in.ID), Date: time.Now(), PartyID: sale.PartyID,
				Description: "دریافت صندوق " + reg.Name + num, Lines: lines,
			})
			if err != nil {
				return nil, s.fail(ctx, in.ID, err)
			}
			receiptID = &rid
		}
		if _, err := s.db.Exec(ctx, `UPDATE pos_sales SET status = 'completed', receipt_id = $2, error = '', completed_at = NOW() WHERE id = $1`, in.ID, receiptID); err != nil {
			return nil, internal(err)
		}
	}
	return s.getSale(ctx, tenantID, in.ID)
}

// ShiftSales — فروش‌های شیفت (برای فهرست صندوقدار و تکمیل فروش ناتمام)
func (s *Service) ShiftSales(ctx context.Context, tenantID, shiftID uuid.UUID) ([]*Sale, error) {
	rows, err := s.db.Query(ctx, `SELECT id FROM pos_sales WHERE tenant_id = $1 AND shift_id = $2 ORDER BY created_at DESC LIMIT 200`, tenantID, shiftID)
	if err != nil {
		return nil, internal(err)
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	out := []*Sale{}
	for _, id := range ids {
		if x, err := s.getSale(ctx, tenantID, id); err == nil {
			out = append(out, x)
		}
	}
	return out, nil
}
