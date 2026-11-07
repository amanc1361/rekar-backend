// Package pos — صندوق فروشگاهی (ساختار جدید فروشگاه).
// هر فروش صندوق = فاکتور فروش استاندارد فروشگاه (ثبت سند با موتور ثبت، خروج کالا از انبار) + قبض دریافت خزانه‌داری
// برای بخش نقد و کارت؛ باقی‌مانده نسیه روی حساب مشتری. این بسته سند مالی جدا ندارد؛ فقط صندوق، شیفت، پیوند فروش و
// فاکتورهای معلق را نگه می‌دارد. تکرار درخواست (قطع شبکه، دوبار زدن) با شناسه‌ی درخواست کلاینت بی‌اثر است.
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
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/internal/store/sale"
)

// SaleManager — فاکتور فروش استاندارد فروشگاه
type SaleManager interface {
	Create(ctx context.Context, tenantID, userID uuid.UUID, in *sale.Input) (*sale.Invoice, error)
	Delete(ctx context.Context, tenantID, userID, id uuid.UUID) (string, error)
	Quote(ctx context.Context, tenantID uuid.UUID, in *sale.Input) (*invoicing.Totals, error)
}

// ReceiptInput — قبض دریافت خزانه‌داری (تزریق در container؛ فروشگاه به خزانه‌داری وابسته نمی‌شود)
type ReceiptInput struct {
	ClientRequestID uuid.UUID
	Date            string
	PartyID         uuid.UUID
	Description     string
	Cash            decimal.Decimal
	CashAccountID   uuid.UUID
	Card            decimal.Decimal
	CardAccountID   *uuid.UUID
	CardReference   string
}
type ReceiptFunc func(ctx context.Context, tenantID, userID uuid.UUID, in ReceiptInput) (uuid.UUID, error)

// WalkInFunc — ساخت طرف حساب «مشتری متفرقه» برای صندوق
type WalkInFunc func(ctx context.Context, tenantID, userID uuid.UUID, name string) (uuid.UUID, error)

type Service struct {
	db      *pgxpool.Pool
	sales   SaleManager
	receipt ReceiptFunc
	walkIn  WalkInFunc
	tz      *time.Location
	// برگشت از فروش در صندوق (returns.go)
	returns ReturnManager
	refund  RefundFunc
}

func NewService(db *pgxpool.Pool, sales SaleManager, receipt ReceiptFunc, walkIn WalkInFunc) *Service {
	tz, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		tz = time.FixedZone("IRST", 3*3600+1800)
	}
	return &Service{db: db, sales: sales, receipt: receipt, walkIn: walkIn, tz: tz}
}

func rule(code, msg string) error { return apperror.New(code, msg, 422) }

var notFound = apperror.New("NOT_FOUND", "یافت نشد", 404)

// ── صندوق‌ها ─────────────────────────────────────────────────────────

type Register struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	WarehouseID   uuid.UUID  `json:"warehouse_id"`
	CashAccountID uuid.UUID  `json:"cash_account_id"`
	CardAccountID *uuid.UUID `json:"card_account_id"`
	WalkInPartyID *uuid.UUID `json:"walk_in_party_id"`
	VATEnabled    bool       `json:"vat_enabled"`
	SendToTax     bool       `json:"send_to_tax"`
	ReceiptPaper  string     `json:"receipt_paper"`
	PriceListID   *uuid.UUID `json:"price_list_id"` // خالی = فهرست قیمت پیش‌فرض
	// MaxDiscountPercent — سقف تخفیف کل فاکتور (درصد از مبلغ فهرست) بدون مجوز «تخفیف بیش از سقف»
	MaxDiscountPercent decimal.Decimal `json:"max_discount_percent"`
	IsActive           bool            `json:"is_active"`
	// شیفت باز (اگر هست)
	OpenShift *Shift `json:"open_shift"`
}

type RegisterInput struct {
	Name               string          `json:"name"`
	WarehouseID        uuid.UUID       `json:"warehouse_id"`
	CashAccountID      uuid.UUID       `json:"cash_account_id"`
	CardAccountID      *uuid.UUID      `json:"card_account_id"`
	WalkInPartyID      *uuid.UUID      `json:"walk_in_party_id"`
	VATEnabled         bool            `json:"vat_enabled"`
	SendToTax          bool            `json:"send_to_tax"`
	ReceiptPaper       string          `json:"receipt_paper"`
	PriceListID        *uuid.UUID      `json:"price_list_id"`
	MaxDiscountPercent decimal.Decimal `json:"max_discount_percent"`
	IsActive           *bool           `json:"is_active"`
}

const regCols = `id, name, warehouse_id, cash_account_id, card_account_id, walk_in_party_id, vat_enabled, send_to_tax, receipt_paper, price_list_id, max_discount_percent, is_active`

func scanReg(row pgx.Row) (*Register, error) {
	r := &Register{}
	return r, row.Scan(&r.ID, &r.Name, &r.WarehouseID, &r.CashAccountID, &r.CardAccountID, &r.WalkInPartyID, &r.VATEnabled, &r.SendToTax, &r.ReceiptPaper, &r.PriceListID, &r.MaxDiscountPercent, &r.IsActive)
}

func (s *Service) Registers(ctx context.Context, tenantID uuid.UUID) ([]*Register, error) {
	rows, err := s.db.Query(ctx, `SELECT `+regCols+` FROM cash_registers WHERE tenant_id = $1 ORDER BY is_active DESC, name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Register{}
	for rows.Next() {
		r, err := scanReg(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	for _, r := range out {
		r.OpenShift, _ = s.openShift(ctx, tenantID, r.ID)
	}
	return out, nil
}

func (s *Service) register(ctx context.Context, tenantID, id uuid.UUID) (*Register, error) {
	r, err := scanReg(s.db.QueryRow(ctx, `SELECT `+regCols+` FROM cash_registers WHERE tenant_id = $1 AND id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("REGISTER_NOT_FOUND", "صندوق یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r, nil
}

// SaveRegister — تعریف/ویرایش صندوق؛ «مشتری متفرقه» اگر انتخاب نشده باشد خودکار ساخته می‌شود
func (s *Service) SaveRegister(ctx context.Context, tenantID, userID uuid.UUID, id *uuid.UUID, in RegisterInput) (*Register, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 80 {
		return nil, rule("REGISTER_NAME", "نام صندوق الزامی است (حداکثر ۸۰ نویسه)")
	}
	if in.ReceiptPaper == "" {
		in.ReceiptPaper = "receipt"
	}
	if in.ReceiptPaper != "receipt" && in.ReceiptPaper != "a5" && in.ReceiptPaper != "a4" {
		return nil, rule("REGISTER_PAPER", "کاغذ چاپ نامعتبر است")
	}
	var ok bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2)`, in.WarehouseID, tenantID).Scan(&ok); err != nil || !ok {
		return nil, rule("REGISTER_WAREHOUSE", "انبار صندوق را انتخاب کنید")
	}
	if !s.accountKind(ctx, tenantID, in.CashAccountID, "cash") {
		return nil, rule("REGISTER_CASH_ACCOUNT", "حساب صندوق (نقد) باید یکی از صندوق‌های فعال خزانه‌داری باشد")
	}
	if in.CardAccountID != nil && !s.accountKind(ctx, tenantID, *in.CardAccountID, "bank") {
		return nil, rule("REGISTER_CARD_ACCOUNT", "حساب کارت‌خوان باید یکی از حساب‌های بانکی فعال خزانه‌داری باشد")
	}
	if in.WalkInPartyID != nil {
		if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM parties WHERE id = $1 AND tenant_id = $2)`, *in.WalkInPartyID, tenantID).Scan(&ok); err != nil || !ok {
			return nil, rule("REGISTER_PARTY", "مشتری پیش‌فرض نامعتبر است")
		}
	} else if s.walkIn != nil {
		// مشتری متفرقه‌ی موجود شرکت (صندوق‌های دیگر) یا ساخت آن
		var pid uuid.UUID
		if s.db.QueryRow(ctx, `SELECT walk_in_party_id FROM cash_registers WHERE tenant_id = $1 AND walk_in_party_id IS NOT NULL LIMIT 1`, tenantID).Scan(&pid) == nil {
			in.WalkInPartyID = &pid
		} else {
			pid, err := s.walkIn(ctx, tenantID, userID, "مشتری متفرقه")
			if err != nil {
				return nil, err
			}
			in.WalkInPartyID = &pid
		}
	}
	if in.PriceListID != nil {
		if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM price_lists WHERE id = $1 AND tenant_id = $2 AND is_active)`, *in.PriceListID, tenantID).Scan(&ok); err != nil || !ok {
			return nil, rule("REGISTER_PRICE_LIST", "فهرست قیمت صندوق نامعتبر است")
		}
	}
	if in.MaxDiscountPercent.IsNegative() || in.MaxDiscountPercent.GreaterThan(decimal.NewFromInt(100)) {
		return nil, rule("REGISTER_DISCOUNT", "سقف تخفیف صندوق باید بین ۰ تا ۱۰۰ درصد باشد")
	}
	active := in.IsActive == nil || *in.IsActive
	var rid uuid.UUID
	var err error
	if id == nil {
		err = s.db.QueryRow(ctx, `INSERT INTO cash_registers (tenant_id, name, warehouse_id, cash_account_id, card_account_id, walk_in_party_id, vat_enabled, send_to_tax, receipt_paper, is_active, price_list_id, max_discount_percent)
		      VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING id`,
			tenantID, in.Name, in.WarehouseID, in.CashAccountID, in.CardAccountID, in.WalkInPartyID, in.VATEnabled, in.SendToTax, in.ReceiptPaper, active, in.PriceListID, in.MaxDiscountPercent).Scan(&rid)
	} else {
		rid = *id
		err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			var oldCash uuid.UUID
			e := tx.QueryRow(ctx, `SELECT cash_account_id FROM cash_registers WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, rid).Scan(&oldCash)
			if errors.Is(e, pgx.ErrNoRows) {
				return apperror.New("REGISTER_NOT_FOUND", "صندوق یافت نشد", 404)
			}
			if e != nil {
				return e
			}
			if oldCash != in.CashAccountID {
				var open bool
				if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM register_shifts WHERE tenant_id=$1 AND register_id=$2 AND status='open')`, tenantID, rid).Scan(&open); e != nil {
					return e
				}
				if open {
					return rule("REGISTER_OPEN_SHIFT_ACCOUNT", "برای تغییر حساب نقدی صندوق، ابتدا شیفت باز آن را ببندید")
				}
			}
			var tag interface{ RowsAffected() int64 }
			tag, err = tx.Exec(ctx, `UPDATE cash_registers SET name = $3, warehouse_id = $4, cash_account_id = $5, card_account_id = $6, walk_in_party_id = $7,
		      vat_enabled = $8, send_to_tax = $9, receipt_paper = $10, is_active = $11, price_list_id = $12, max_discount_percent = $13 WHERE tenant_id = $1 AND id = $2`,
				tenantID, rid, in.Name, in.WarehouseID, in.CashAccountID, in.CardAccountID, in.WalkInPartyID, in.VATEnabled, in.SendToTax, in.ReceiptPaper, active, in.PriceListID, in.MaxDiscountPercent)
			if err == nil && tag.RowsAffected() == 0 {
				return apperror.New("REGISTER_NOT_FOUND", "صندوق یافت نشد", 404)
			}
			return err
		})
	}
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			return nil, err
		}
		if strings.Contains(err.Error(), "cash_registers_tenant_id_name_key") {
			return nil, rule("REGISTER_NAME_TAKEN", "صندوقی با این نام وجود دارد")
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.register(ctx, tenantID, rid)
}

func (s *Service) accountKind(ctx context.Context, tenantID, id uuid.UUID, kind string) bool {
	var ok bool
	_ = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cash_accounts WHERE id = $1 AND tenant_id = $2 AND kind = $3 AND is_active)`, id, tenantID, kind).Scan(&ok)
	return ok
}

// ── شیفت‌ها ──────────────────────────────────────────────────────────

type Shift struct {
	ID           uuid.UUID        `json:"id"`
	RegisterID   uuid.UUID        `json:"register_id"`
	UserID       uuid.UUID        `json:"user_id"`
	OpenedAt     time.Time        `json:"opened_at"`
	OpeningFloat decimal.Decimal  `json:"opening_float"`
	ClosedAt     *time.Time       `json:"closed_at"`
	CountedCash  *decimal.Decimal `json:"counted_cash"`
	ExpectedCash *decimal.Decimal `json:"expected_cash"`
	Note         string           `json:"note"`
	Status       string           `json:"status"`
}

const shiftCols = `id, register_id, user_id, opened_at, opening_float, closed_at, counted_cash, expected_cash, note, status`

func scanShift(row pgx.Row) (*Shift, error) {
	x := &Shift{}
	return x, row.Scan(&x.ID, &x.RegisterID, &x.UserID, &x.OpenedAt, &x.OpeningFloat, &x.ClosedAt, &x.CountedCash, &x.ExpectedCash, &x.Note, &x.Status)
}

func (s *Service) openShift(ctx context.Context, tenantID, registerID uuid.UUID) (*Shift, error) {
	x, err := scanShift(s.db.QueryRow(ctx, `SELECT `+shiftCols+` FROM register_shifts WHERE tenant_id = $1 AND register_id = $2 AND status = 'open'`, tenantID, registerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return x, err
}

type reportQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s *Service) shift(ctx context.Context, tenantID, id uuid.UUID) (*Shift, error) {
	return shiftWith(ctx, s.db, tenantID, id)
}
func shiftWith(ctx context.Context, q reportQuerier, tenantID, id uuid.UUID) (*Shift, error) {
	x, err := scanShift(q.QueryRow(ctx, `SELECT `+shiftCols+` FROM register_shifts WHERE tenant_id = $1 AND id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHIFT_NOT_FOUND", "شیفت یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return x, nil
}

// OpenShift — باز کردن شیفت صندوق با موجودی اولیه‌ی نقد (هر صندوق حداکثر یک شیفت باز)
func (s *Service) OpenShift(ctx context.Context, tenantID, userID, registerID uuid.UUID, float decimal.Decimal) (*Shift, error) {
	if float.IsNegative() {
		return nil, rule("SHIFT_FLOAT", "موجودی اولیه نمی‌تواند منفی باشد")
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var active bool
		err := tx.QueryRow(ctx, `SELECT is_active FROM cash_registers WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, registerID).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("REGISTER_NOT_FOUND", "صندوق یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if !active {
			return rule("REGISTER_INACTIVE", "این صندوق غیرفعال است")
		}
		return tx.QueryRow(ctx, `INSERT INTO register_shifts (tenant_id, register_id, user_id, opening_float) VALUES ($1,$2,$3,$4) RETURNING id`, tenantID, registerID, userID, float).Scan(&id)
	})
	if err != nil {
		if strings.Contains(err.Error(), "register_shifts_open_uq") {
			return nil, rule("SHIFT_ALREADY_OPEN", "این صندوق شیفت باز دارد؛ ابتدا آن را ببندید")
		}
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			return nil, err
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.shift(ctx, tenantID, id)
}

// Report — گزارش Z شیفت: تعداد و جمع فروش، تفکیک نقد/کارت/نسیه، باقی‌مانده‌ی داده‌شده، نقد مورد انتظار و کسری/اضافه
type Report struct {
	Shift            *Shift           `json:"shift"`
	RegisterName     string           `json:"register_name"`
	SalesCount       int              `json:"sales_count"`
	Total            decimal.Decimal  `json:"total"`
	Cash             decimal.Decimal  `json:"cash"`
	Card             decimal.Decimal  `json:"card"`
	Credit           decimal.Decimal  `json:"credit"`
	Change           decimal.Decimal  `json:"change"`
	ExpectedCash     decimal.Decimal  `json:"expected_cash"`
	Difference       *decimal.Decimal `json:"difference"`
	ReturnsCount     int              `json:"returns_count"`
	CashMovementsIn  decimal.Decimal  `json:"cash_movements_in"`
	CashMovementsOut decimal.Decimal  `json:"cash_movements_out"`
	Refunds          decimal.Decimal  `json:"refunds"` // استرداد نقدی برگشت‌ها
}

func (s *Service) Report(ctx context.Context, tenantID, shiftID uuid.UUID) (*Report, error) {
	return s.report(ctx, s.db, tenantID, shiftID)
}

func (s *Service) report(ctx context.Context, q reportQuerier, tenantID, shiftID uuid.UUID) (*Report, error) {
	x, err := shiftWith(ctx, q, tenantID, shiftID)
	if err != nil {
		return nil, err
	}
	r := &Report{Shift: x}
	if err := q.QueryRow(ctx, `SELECT name FROM cash_registers WHERE id = $1 AND tenant_id=$2`, x.RegisterID, tenantID).Scan(&r.RegisterName); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	err = q.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(total), 0), COALESCE(SUM(cash), 0), COALESCE(SUM(card), 0), COALESCE(SUM(credit), 0), COALESCE(SUM(change_given), 0)
	      FROM register_sales WHERE tenant_id = $1 AND shift_id = $2 AND status = 'completed'`, tenantID, shiftID).
		Scan(&r.SalesCount, &r.Total, &r.Cash, &r.Card, &r.Credit, &r.Change)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	// استرداد نقدی برگشت‌ها از صندوق کم می‌شود
	err = q.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(refund_cash), 0) FROM register_returns WHERE tenant_id = $1 AND shift_id = $2 AND status = 'completed'`,
		tenantID, shiftID).Scan(&r.ReturnsCount, &r.Refunds)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	err = q.QueryRow(ctx, `SELECT COALESCE(SUM(c.cash_amount) FILTER (WHERE v.kind='receipt'),0),
 COALESCE(SUM(c.cash_amount) FILTER (WHERE v.kind='payment'),0)
 FROM treasury_shift_cash c JOIN treasury_vouchers v ON v.id=c.voucher_id AND v.tenant_id=c.tenant_id
 WHERE c.tenant_id=$1 AND c.shift_id=$2 AND v.status='posted'`, tenantID, shiftID).Scan(&r.CashMovementsIn, &r.CashMovementsOut)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	r.ExpectedCash = x.OpeningFloat.Add(r.Cash).Sub(r.Refunds).Add(r.CashMovementsIn).Sub(r.CashMovementsOut)
	if x.CountedCash != nil {
		d := x.CountedCash.Sub(r.ExpectedCash)
		r.Difference = &d
	}
	return r, nil
}

// CloseShift — بستن شیفت با شمارش نقد؛ نقد مورد انتظار = موجودی اولیه + نقد دریافتی فروش‌ها
func (s *Service) CloseShift(ctx context.Context, tenantID, shiftID uuid.UUID, counted decimal.Decimal, note string) (*Report, error) {
	if counted.IsNegative() {
		return nil, rule("SHIFT_COUNT", "مبلغ شمارش‌شده نمی‌تواند منفی باشد")
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var locked uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM register_shifts WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, shiftID).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("SHIFT_NOT_FOUND", "شیفت یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		r, err := s.report(ctx, tx, tenantID, shiftID)
		if err != nil {
			return err
		}
		if r.Shift.Status != "open" {
			return rule("SHIFT_CLOSED", "این شیفت قبلاً بسته شده است")
		}
		var pending int
		err = tx.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM register_sales WHERE tenant_id=$1 AND shift_id=$2 AND status='pending') +
   (SELECT COUNT(*) FROM register_returns WHERE tenant_id=$1 AND shift_id=$2 AND status='pending')`, tenantID, shiftID).Scan(&pending)
		if err != nil {
			return err
		}
		if pending > 0 {
			return rule("SHIFT_PENDING_SALES", "فروش یا برگشتی در این شیفت نیمه‌کاره مانده است؛ ابتدا آن را تکمیل کنید")
		}
		_, err = tx.Exec(ctx, `UPDATE register_shifts SET status='closed', closed_at=NOW(), counted_cash=$3, expected_cash=$4, note=$5
   WHERE tenant_id=$1 AND id=$2 AND status='open'`, tenantID, shiftID, counted, r.ExpectedCash, strings.TrimSpace(note))
		return err
	})
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			return nil, err
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.Report(ctx, tenantID, shiftID)
}

// Shifts — شیفت‌های اخیر یک صندوق (گزارش)
func (s *Service) Shifts(ctx context.Context, tenantID, registerID uuid.UUID, limit int) ([]*Shift, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Query(ctx, `SELECT `+shiftCols+` FROM register_shifts WHERE tenant_id = $1 AND register_id = $2 ORDER BY opened_at DESC LIMIT $3`, tenantID, registerID, limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Shift{}
	for rows.Next() {
		x, err := scanShift(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ── فروش ─────────────────────────────────────────────────────────────

type CheckoutInput struct {
	ShiftID         uuid.UUID             `json:"shift_id"`
	ClientRequestID uuid.UUID             `json:"client_request_id"`
	PartyID         *uuid.UUID            `json:"party_id"` // خالی = مشتری متفرقه‌ی صندوق
	Lines           []invoicing.LineInput `json:"lines"`
	InvoiceDiscount decimal.Decimal       `json:"invoice_discount"`
	CashReceived    decimal.Decimal       `json:"cash_received"` // نقد دریافتی از مشتری (ممکن است بیش از مانده باشد ← باقی‌مانده)
	Card            decimal.Decimal       `json:"card"`
	CardReference   string                `json:"card_reference"`
	ExpectedTotal   decimal.Decimal       `json:"expected_total"` // جمع نمایش‌داده‌شده به صندوقدار (کنترل پیش از ثبت)
	// OverrideReason — دلیل تغییر قیمت یا تخفیف بیش از سقف (الزامی در این حالت؛ ثبت در سابقه)
	OverrideReason string `json:"override_reason"`
	Note           string `json:"note"`
}

type CheckoutResult struct {
	SaleID        uuid.UUID       `json:"sale_id"`
	InvoiceID     uuid.UUID       `json:"invoice_id"`
	InvoiceNumber int64           `json:"invoice_number"`
	ReceiptID     *uuid.UUID      `json:"receipt_id"`
	Total         decimal.Decimal `json:"total"`
	Cash          decimal.Decimal `json:"cash"`
	Card          decimal.Decimal `json:"card"`
	Credit        decimal.Decimal `json:"credit"`
	Change        decimal.Decimal `json:"change"`
}

// saleInput — ورودی مشترک پیش‌محاسبه و ثبت (همان مشتری، انبار، مالیات، تخفیف فاکتور و دوره‌ی مالی)
func (s *Service) saleInput(ctx context.Context, tenantID uuid.UUID, reg *Register, partyID *uuid.UUID, lines []invoicing.LineInput, discount decimal.Decimal,
	settle invoicing.Settlement, req *uuid.UUID, desc string) (*sale.Input, error) {
	party := reg.WalkInPartyID
	if partyID != nil {
		party = partyID
	}
	if party == nil {
		return nil, rule("POS_PARTY", "مشتری پیش‌فرض صندوق تعریف نشده است")
	}
	today := time.Now().In(s.tz).Format("2006-01-02")
	var fy uuid.UUID
	if err := s.db.QueryRow(ctx, `SELECT id FROM fiscal_years WHERE tenant_id = $1 AND status = 'open' AND $2::date BETWEEN start_date AND end_date
	      ORDER BY start_date DESC LIMIT 1`, tenantID, today).Scan(&fy); err != nil {
		return nil, rule("POS_FISCAL_YEAR", "دوره‌ی مالی باز برای امروز وجود ندارد")
	}
	ls := make([]invoicing.LineInput, len(lines))
	for i, l := range lines {
		if l.WarehouseID == nil {
			l.WarehouseID = &reg.WarehouseID
		}
		ls[i] = l
	}
	var charges []invoicing.ChargeInput
	if discount.IsPositive() {
		charges = append(charges, invoicing.ChargeInput{Kind: invoicing.Deduction, Description: "تخفیف فاکتور", CalcType: invoicing.Fixed, Amount: discount})
	}
	return &sale.Input{ClientRequestID: req, FiscalYearID: fy, InvoiceDate: today, PartyID: *party, SettlementType: settle,
		DefaultWarehouseID: &reg.WarehouseID, VATEnabled: reg.VATEnabled, SendToTaxpayerSystem: reg.SendToTax,
		Description: desc, Lines: ls, Charges: charges}, nil
}

type QuoteInput struct {
	RegisterID      uuid.UUID             `json:"register_id"`
	PartyID         *uuid.UUID            `json:"party_id"`
	Lines           []invoicing.LineInput `json:"lines"`
	InvoiceDiscount decimal.Decimal       `json:"invoice_discount"`
}

type QuoteResult struct {
	Gross      decimal.Decimal `json:"gross"`
	Discount   decimal.Decimal `json:"discount"`
	Deductions decimal.Decimal `json:"deductions"`
	VAT        decimal.Decimal `json:"vat"`
	Final      decimal.Decimal `json:"final"`
}

// Quote — جمع دقیق سرور برای سبد (بدون ثبت)
func (s *Service) Quote(ctx context.Context, tenantID uuid.UUID, in QuoteInput) (*QuoteResult, error) {
	if len(in.Lines) == 0 {
		return &QuoteResult{}, nil
	}
	reg, err := s.register(ctx, tenantID, in.RegisterID)
	if err != nil {
		return nil, err
	}
	lines, _, err := s.enforce(ctx, tenantID, reg, in.Lines, in.InvoiceDiscount)
	if err != nil {
		return nil, err
	}
	si, err := s.saleInput(ctx, tenantID, reg, in.PartyID, lines, in.InvoiceDiscount, invoicing.SettleCash, nil, "")
	if err != nil {
		return nil, err
	}
	t, err := s.sales.Quote(ctx, tenantID, si)
	if err != nil {
		return nil, err
	}
	return &QuoteResult{Gross: t.Gross, Discount: t.Discount, Deductions: t.Deductions, VAT: t.VAT, Final: t.Final}, nil
}

// Checkout — فاکتور فروش + قبض دریافت (نقد/کارت) + پیوند شیفت. هر گام با شناسه‌ی درخواست کلاینت بی‌تکرار است؛
// تکرار پس از خطای میانی فقط گام ناتمام را کامل می‌کند.
func (s *Service) Checkout(ctx context.Context, tenantID, userID uuid.UUID, in CheckoutInput) (*CheckoutResult, error) {
	if in.ClientRequestID == uuid.Nil {
		return nil, rule("POS_REQUEST_ID", "شناسه‌ی درخواست لازم است")
	}
	// تکرار درخواست کامل‌شده ← همان نتیجه
	if done, err := s.completed(ctx, tenantID, in.ClientRequestID); err != nil || done != nil {
		return done, err
	}
	sh, err := s.shift(ctx, tenantID, in.ShiftID)
	if err != nil {
		return nil, err
	}
	if sh.Status != "open" {
		return nil, rule("SHIFT_CLOSED", "شیفت بسته است؛ برای فروش شیفت جدید باز کنید")
	}
	reg, err := s.register(ctx, tenantID, sh.RegisterID)
	if err != nil {
		return nil, err
	}
	if len(in.Lines) == 0 {
		return nil, rule("POS_EMPTY", "سبد خالی است")
	}
	if in.CashReceived.IsNegative() || in.Card.IsNegative() || in.InvoiceDiscount.IsNegative() {
		return nil, rule("POS_AMOUNT", "مبلغ‌ها نمی‌توانند منفی باشند")
	}
	if in.Card.IsPositive() && reg.CardAccountID == nil {
		return nil, rule("POS_NO_CARD_ACCOUNT", "برای این صندوق حساب کارت‌خوان تعریف نشده است")
	}
	party := reg.WalkInPartyID
	if in.PartyID != nil {
		party = in.PartyID
	}
	if party == nil {
		return nil, rule("POS_PARTY", "مشتری پیش‌فرض صندوق تعریف نشده است")
	}
	walkIn := reg.WalkInPartyID != nil && *party == *reg.WalkInPartyID
	// کنترل پیش از ثبت: مشتری متفرقه نسیه ندارد
	if walkIn && in.CashReceived.Add(in.Card).LessThan(in.ExpectedTotal) {
		return nil, rule("POS_WALKIN_CREDIT", "مبلغ دریافتی کمتر از جمع فاکتور است؛ برای فروش نسیه مشتری را انتخاب کنید")
	}
	if in.Card.GreaterThan(in.ExpectedTotal) && in.ExpectedTotal.IsPositive() {
		return nil, rule("POS_CARD_EXCEEDS", "مبلغ کارت از جمع فاکتور بیشتر است")
	}
	today := time.Now().In(s.tz).Format("2006-01-02")
	// ردیف فروش (در انتظار) پیش از فاکتور: شیفت تا تکمیل آن بسته نمی‌شود
	var saleID uuid.UUID
	if err := s.db.QueryRow(ctx, `INSERT INTO register_sales (tenant_id, shift_id, register_id, client_request_id) VALUES ($1, $2, $3, $4)
	      ON CONFLICT (tenant_id, client_request_id) DO UPDATE SET shift_id = register_sales.shift_id RETURNING id`,
		tenantID, sh.ID, reg.ID, in.ClientRequestID).Scan(&saleID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	settle := invoicing.SettleMixed
	switch {
	case in.CashReceived.Add(in.Card).GreaterThanOrEqual(in.ExpectedTotal):
		settle = invoicing.SettleCash
	case in.CashReceived.Add(in.Card).IsZero():
		settle = invoicing.SettleCredit
	}
	req := in.ClientRequestID
	desc := "فروش صندوق «" + reg.Name + "»"
	if n := strings.TrimSpace(in.Note); n != "" {
		desc += " — " + n
	}
	// قیمت از فهرست قیمت صندوق و سقف تخفیف (سمت سرور؛ تغییر فقط با مجوز و ثبت سابقه)
	lines, ovs, err := s.enforce(ctx, tenantID, reg, in.Lines, in.InvoiceDiscount)
	if err != nil {
		return nil, err
	}
	if len(ovs) > 0 && len([]rune(strings.TrimSpace(in.OverrideReason))) < 3 {
		return nil, rule("POS_OVERRIDE_REASON", "برای تغییر قیمت یا تخفیف بیش از سقف، دلیل را بنویسید")
	}
	si, err := s.saleInput(ctx, tenantID, reg, party, lines, in.InvoiceDiscount, settle, &req, desc)
	if err != nil {
		return nil, err
	}
	inv, err := s.sales.Create(ctx, tenantID, userID, si)
	if err != nil {
		return nil, err
	}
	s.logOverrides(ctx, tenantID, userID, reg, in.ShiftID, req, ovs, strings.TrimSpace(in.OverrideReason))
	final := inv.FinalAmount
	card := in.Card
	cash := decimal.Min(in.CashReceived, decimal.Max(final.Sub(card), decimal.Zero))
	change := in.CashReceived.Sub(cash)
	credit := final.Sub(card).Sub(cash)
	if card.GreaterThan(final) || (walkIn && credit.IsPositive()) {
		// جمع سرور با جمع نمایش‌داده‌شده فرق کرد (مثلاً قیمت هم‌زمان تغییر کرد): فاکتور برمی‌گردد تا دریافت ناقص ثبت نشود
		_, _ = s.sales.Delete(ctx, tenantID, userID, inv.ID)
		_, _ = s.db.Exec(ctx, `DELETE FROM register_sales WHERE id = $1 AND status = 'pending'`, saleID)
		return nil, rule("POS_TOTAL_CHANGED", "جمع فاکتور در سرور "+final.StringFixed(0)+" شد و با مبلغ دریافتی نمی‌خواند؛ سبد را دوباره بررسی کنید")
	}
	res := &CheckoutResult{SaleID: saleID, InvoiceID: inv.ID, InvoiceNumber: inv.InvoiceNumber, Total: final, Cash: cash, Card: card, Credit: credit, Change: change}
	if cash.Add(card).IsPositive() {
		rid, err := s.receipt(ctx, tenantID, userID, ReceiptInput{
			ClientRequestID: uuid.NewSHA1(req, []byte("pos-receipt")), Date: today, PartyID: *party,
			Description: "دریافت فاکتور فروش " + decimal.NewFromInt(inv.InvoiceNumber).String() + " — صندوق «" + reg.Name + "»",
			Cash:        cash, CashAccountID: reg.CashAccountID, Card: card, CardAccountID: reg.CardAccountID, CardReference: strings.TrimSpace(in.CardReference),
		})
		if err != nil {
			// فاکتور ثبت شده و ردیف فروش «در انتظار» می‌ماند: تکرار همین درخواست فقط قبض را کامل می‌کند
			return nil, apperror.New("POS_RECEIPT_FAILED", "فاکتور ثبت شد ولی ثبت دریافت ناموفق بود؛ دوباره «پرداخت» را بزنید تا کامل شود: "+err.Error(), 502)
		}
		res.ReceiptID = &rid
	}
	if _, err := s.db.Exec(ctx, `UPDATE register_sales SET invoice_id = $2, receipt_id = $3, invoice_number = $4, total = $5, cash = $6, card = $7, credit = $8,
	      change_given = $9, card_reference = $10, status = 'completed' WHERE id = $1`,
		saleID, inv.ID, res.ReceiptID, inv.InvoiceNumber, final, cash, card, credit, change, strings.TrimSpace(in.CardReference)); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return res, nil
}

func (s *Service) completed(ctx context.Context, tenantID, req uuid.UUID) (*CheckoutResult, error) {
	r := &CheckoutResult{}
	err := s.db.QueryRow(ctx, `SELECT id, invoice_id, invoice_number, receipt_id, total, cash, card, credit, change_given FROM register_sales
	      WHERE tenant_id = $1 AND client_request_id = $2 AND status = 'completed'`, tenantID, req).
		Scan(&r.SaleID, &r.InvoiceID, &r.InvoiceNumber, &r.ReceiptID, &r.Total, &r.Cash, &r.Card, &r.Credit, &r.Change)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r, nil
}

// ShiftSales — فروش‌های یک شیفت (تازه‌ترین اول)
type SaleRow struct {
	ID            uuid.UUID       `json:"id"`
	InvoiceID     *uuid.UUID      `json:"invoice_id"`
	InvoiceNumber *int64          `json:"invoice_number"`
	Total         decimal.Decimal `json:"total"`
	Cash          decimal.Decimal `json:"cash"`
	Card          decimal.Decimal `json:"card"`
	Credit        decimal.Decimal `json:"credit"`
	Status        string          `json:"status"`
	CreatedAt     time.Time       `json:"created_at"`
}

func (s *Service) ShiftSales(ctx context.Context, tenantID, shiftID uuid.UUID) ([]*SaleRow, error) {
	rows, err := s.db.Query(ctx, `SELECT id, invoice_id, invoice_number, total, cash, card, credit, status, created_at FROM register_sales
	      WHERE tenant_id = $1 AND shift_id = $2 ORDER BY created_at DESC LIMIT 500`, tenantID, shiftID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*SaleRow{}
	for rows.Next() {
		r := &SaleRow{}
		if err := rows.Scan(&r.ID, &r.InvoiceID, &r.InvoiceNumber, &r.Total, &r.Cash, &r.Card, &r.Credit, &r.Status, &r.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ── فاکتورهای معلق ───────────────────────────────────────────────────

type Hold struct {
	ID        uuid.UUID       `json:"id"`
	Label     string          `json:"label"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}

func (s *Service) Holds(ctx context.Context, tenantID, registerID uuid.UUID) ([]*Hold, error) {
	rows, err := s.db.Query(ctx, `SELECT id, label, payload, created_at FROM register_holds WHERE tenant_id = $1 AND register_id = $2 ORDER BY created_at`, tenantID, registerID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Hold{}
	for rows.Next() {
		h := &Hold{}
		if err := rows.Scan(&h.ID, &h.Label, &h.Payload, &h.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Service) SaveHold(ctx context.Context, tenantID, userID, registerID uuid.UUID, label string, payload json.RawMessage) (*Hold, error) {
	if len(payload) == 0 || len(payload) > 256<<10 {
		return nil, rule("HOLD_PAYLOAD", "سبد معلق نامعتبر است")
	}
	if _, err := s.register(ctx, tenantID, registerID); err != nil {
		return nil, err
	}
	h := &Hold{Label: strings.TrimSpace(label), Payload: payload}
	err := s.db.QueryRow(ctx, `INSERT INTO register_holds (tenant_id, register_id, user_id, label, payload) VALUES ($1, $2, $3, $4, $5::jsonb) RETURNING id, created_at`,
		tenantID, registerID, userID, h.Label, string(payload)).Scan(&h.ID, &h.CreatedAt)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return h, nil
}

func (s *Service) DeleteHold(ctx context.Context, tenantID, id uuid.UUID) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM register_holds WHERE tenant_id = $1 AND id = $2`, tenantID, id); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ── جست‌وجوی کالای صندوق ─────────────────────────────────────────────
// همان جست‌وجوی کالای فاکتور فروش (واحدها، موجودی انبار صندوق) با قیمت از فهرست قیمت صندوق (خالی = پیش‌فرض)

func (s *Service) SearchItems(ctx context.Context, tenantID, registerID uuid.UUID, q string, limit int) ([]invoicing.GoodsItem, error) {
	reg, err := s.register(ctx, tenantID, registerID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	wh := reg.WarehouseID
	items, err := invoicing.SearchGoods(ctx, s.db, tenantID, strings.TrimSpace(q), limit, invoicing.PriceList(reg.PriceListID), &wh)
	if err != nil {
		return nil, err
	}
	refs := make([]*invoicing.GoodsItem, len(items))
	for i := range items {
		refs[i] = &items[i]
	}
	if err := s.applyOnlineAvailability(ctx, tenantID, wh, refs...); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Service) FindBarcode(ctx context.Context, tenantID, registerID uuid.UUID, code string) (*ScanResult, error) {
	reg, err := s.register(ctx, tenantID, registerID)
	if err != nil {
		return nil, err
	}
	code = strings.TrimSpace(code)
	// بارکد ترازو (اگر برای شرکت فعال است و قالب می‌خواند)، وگرنه بارکد/کد معمولی
	if r, err := s.scaleLookup(ctx, tenantID, reg, code); err != nil || r != nil {
		if err == nil && r != nil {
			err = s.applyOnlineAvailability(ctx, tenantID, reg.WarehouseID, r.Item)
		}
		return r, err
	}
	wh := reg.WarehouseID
	item, err := invoicing.FindByBarcode(ctx, s.db, tenantID, code, invoicing.PriceList(reg.PriceListID), &wh)
	if err != nil || item == nil {
		return nil, err
	}
	if err := s.applyOnlineAvailability(ctx, tenantID, wh, item); err != nil {
		return nil, err
	}
	return &ScanResult{Item: item}, nil
}
