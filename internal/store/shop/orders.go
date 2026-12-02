package shop

// سفارش فروشگاه آنلاین: ثبت با رزرو موجودی (قیمت و هزینه‌ی ارسال سمت سرور)، چرخه‌ی وضعیت، فاکتور فروش و قبض دریافت.
// آنلاین: پرداخت ← فاکتور + قبض بانکی. در محل: ارسال ← فاکتور، تحویل ← قبض. همه‌ی گام‌ها تکرارپذیر.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	storereturns "github.com/saas-accounting/backend/internal/store/returns"
	"github.com/saas-accounting/backend/internal/store/sale"
)

// SaleCreator — فاکتور فروش استاندارد فروشگاه (sale.Manager)
type SaleCreator interface {
	Create(ctx context.Context, tenantID, userID uuid.UUID, in *sale.Input) (*sale.Invoice, error)
}

// ReceiptInput — قبض دریافت خزانه‌داری (بانک: transfer، نقد: cash)
type ReceiptInput struct {
	ClientRequestID uuid.UUID
	Date            string
	PartyID         uuid.UUID
	AccountID       uuid.UUID
	Method          string
	Amount          decimal.Decimal
	Reference       string
	Description     string
}

type ReceiptFunc func(ctx context.Context, tenantID, userID uuid.UUID, in ReceiptInput) (uuid.UUID, error)

type RefundInput struct {
	ClientRequestID uuid.UUID
	Date            string
	PartyID         uuid.UUID
	AccountID       uuid.UUID
	Amount          decimal.Decimal
	Reference       string
	Description     string
}

type RefundFunc func(ctx context.Context, tenantID, userID uuid.UUID, in RefundInput) (uuid.UUID, error)

// PartyFunc — طرف حساب مشتری (نام و موبایل؛ ساخته می‌شود)
type PartyFunc func(ctx context.Context, tenantID uuid.UUID, name, mobile string) (uuid.UUID, error)

// SetFulfillment — اتصال فاکتور، قبض و ساخت طرف حساب (container)
func (s *Service) SetFulfillment(sales SaleCreator, receipt ReceiptFunc, party PartyFunc) {
	s.sales, s.receipt, s.party = sales, receipt, party
}

func (s *Service) SetReturns(manager *storereturns.Manager, refund RefundFunc) {
	s.returns, s.refund = manager, refund
}

var mobileRe = regexp.MustCompile(`^09\d{9}$`)

func normMobile(m string) string {
	r := strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9", " ", "", "-", "")
	m = r.Replace(strings.TrimSpace(m))
	if strings.HasPrefix(m, "+98") {
		m = "0" + m[3:]
	} else if strings.HasPrefix(m, "98") && len(m) == 12 {
		m = "0" + m[2:]
	}
	return m
}

type OrderLineInput struct {
	VariantID uuid.UUID       `json:"variant_id"`
	Quantity  decimal.Decimal `json:"quantity"`
}

type OrderInput struct {
	ClientRequestID  uuid.UUID        `json:"client_request_id"`
	CustomerName     string           `json:"customer_name"`
	Mobile           string           `json:"mobile"`
	Email            string           `json:"email"`
	Province         string           `json:"province"`
	City             string           `json:"city"`
	Address          string           `json:"address"`
	PostalCode       string           `json:"postal_code"`
	Note             string           `json:"note"`
	ShippingMethodID *uuid.UUID       `json:"shipping_method_id"`
	PaymentMethod    string           `json:"payment_method"` // online | cod
	OTPCode          string           `json:"otp_code"`       // کد تأیید پیامکی (الزامی برای پرداخت در محل)
	Lines            []OrderLineInput `json:"lines"`
	CouponCode       string           `json:"coupon_code"`
	VerifiedMobile   string           `json:"-"`
}

type OrderLine struct {
	VariantID      uuid.UUID       `json:"variant_id"`
	ItemName       string          `json:"item_name"`
	Quantity       decimal.Decimal `json:"quantity"`
	UnitPrice      decimal.Decimal `json:"unit_price"`
	LineTotal      decimal.Decimal `json:"line_total"`
	DiscountAmount decimal.Decimal `json:"discount_amount"`
}

type Order struct {
	ID                   uuid.UUID       `json:"id"`
	OrderNumber          int64           `json:"order_number"`
	Status               string          `json:"status"`
	PartyID              *uuid.UUID      `json:"party_id"`
	CustomerName         string          `json:"customer_name"`
	Mobile               string          `json:"mobile"`
	Email                string          `json:"email"`
	Province             string          `json:"province"`
	City                 string          `json:"city"`
	Address              string          `json:"address"`
	PostalCode           string          `json:"postal_code"`
	Note                 string          `json:"note"`
	ShippingName         string          `json:"shipping_name"`
	ShippingCost         decimal.Decimal `json:"shipping_cost"`
	Subtotal             decimal.Decimal `json:"subtotal"`
	Total                decimal.Decimal `json:"total"`
	PaymentMethod        string          `json:"payment_method"`
	PaidAt               *time.Time      `json:"paid_at"`
	InvoiceID            *uuid.UUID      `json:"invoice_id"`
	ReceiptID            *uuid.UUID      `json:"receipt_id"`
	ReturnID             *uuid.UUID      `json:"return_id"`
	RefundID             *uuid.UUID      `json:"refund_id"`
	RefundStatus         string          `json:"refund_status"`
	RefundAmount         decimal.Decimal `json:"refund_amount"`
	RefundReference      string          `json:"refund_reference"`
	ExpiresAt            *time.Time      `json:"expires_at"`
	CreatedAt            time.Time       `json:"created_at"`
	Lines                []OrderLine     `json:"lines"`
	ShippingCarrier      string          `json:"shipping_carrier"`
	ShippingTrackingCode string          `json:"shipping_tracking_code"`
	ShippingTrackingURL  string          `json:"shipping_tracking_url"`
	ShippedAt            *time.Time      `json:"shipped_at"`
	CouponCode           string          `json:"coupon_code"`
	DiscountAmount       decimal.Decimal `json:"discount_amount"`
}

const orderCols = `id, order_number, status, party_id, customer_name, mobile, email, province, city, address, postal_code, note,
	shipping_name, shipping_cost, subtotal, total, payment_method, paid_at, invoice_id, receipt_id,
	return_id, refund_id, refund_status, refund_amount, refund_reference, expires_at, created_at,shipping_carrier,shipping_tracking_code,shipped_at,coupon_code,discount_amount`

func scanOrder(row pgx.Row) (*Order, error) {
	o := &Order{Lines: []OrderLine{}}
	err := row.Scan(&o.ID, &o.OrderNumber, &o.Status, &o.PartyID, &o.CustomerName, &o.Mobile, &o.Email, &o.Province, &o.City, &o.Address, &o.PostalCode, &o.Note,
		&o.ShippingName, &o.ShippingCost, &o.Subtotal, &o.Total, &o.PaymentMethod, &o.PaidAt, &o.InvoiceID, &o.ReceiptID,
		&o.ReturnID, &o.RefundID, &o.RefundStatus, &o.RefundAmount, &o.RefundReference, &o.ExpiresAt, &o.CreatedAt, &o.ShippingCarrier, &o.ShippingTrackingCode, &o.ShippedAt, &o.CouponCode, &o.DiscountAmount)
	o.ShippingTrackingURL = trackingURL(o.ShippingCarrier, o.ShippingTrackingCode)
	return o, err
}

func (s *Service) order(ctx context.Context, tenantID, id uuid.UUID) (*Order, error) {
	o, err := scanOrder(s.db.QueryRow(ctx, `SELECT `+orderCols+` FROM shop_orders WHERE tenant_id = $1 AND id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_FOUND", "سفارش یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	rows, err := s.db.Query(ctx, `SELECT variant_id, item_name, quantity, unit_price, line_total,discount_amount FROM shop_order_lines WHERE order_id = $1 ORDER BY item_name`, id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var l OrderLine
		if err := rows.Scan(&l.VariantID, &l.ItemName, &l.Quantity, &l.UnitPrice, &l.LineTotal, &l.DiscountAmount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		o.Lines = append(o.Lines, l)
	}
	// انقضای تنبل: سفارش آنلاین پرداخت‌نشده پس از مهلت
	if o.Status == "pending_payment" && o.ExpiresAt != nil && time.Now().After(*o.ExpiresAt) {
		_, _ = s.db.Exec(ctx, `UPDATE shop_orders SET status = 'expired', updated_at = NOW() WHERE id = $1 AND status = 'pending_payment'`, id)
		o.Status = "expired"
	}
	return o, rows.Err()
}

// PlaceOrder — ثبت سفارش عمومی: قیمت از فهرست قیمت فروشگاه، موجودی قابل فروش، هزینه‌ی ارسال؛ ثبت‌ها در هر شرکت پشت سر هم
func (s *Service) PlaceOrder(ctx context.Context, subdomain string, in OrderInput) (*Order, error) {
	tenantID, st, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	in.CustomerName, in.Mobile = strings.TrimSpace(in.CustomerName), normMobile(in.Mobile)
	in.VerifiedMobile = normMobile(in.VerifiedMobile)
	if in.ClientRequestID == uuid.Nil {
		return nil, rule("ORDER_REQUEST", "شناسه‌ی درخواست الزامی است")
	}
	if in.CustomerName == "" || len([]rune(in.CustomerName)) > 150 {
		return nil, rule("ORDER_NAME", "نام و نام خانوادگی را وارد کنید")
	}
	if !mobileRe.MatchString(in.Mobile) {
		return nil, rule("ORDER_MOBILE", "شماره‌ی موبایل معتبر نیست (مثل ۰۹۱۲۳۴۵۶۷۸۹)")
	}
	if in.VerifiedMobile != "" && in.VerifiedMobile != in.Mobile {
		return nil, rule("CUSTOMER_MOBILE_MISMATCH", "شماره موبایل سفارش با حساب واردشده یکسان نیست")
	}
	if strings.TrimSpace(in.Address) == "" || strings.TrimSpace(in.City) == "" {
		return nil, rule("ORDER_ADDRESS", "شهر و نشانی کامل را وارد کنید")
	}
	switch in.PaymentMethod {
	case "online":
		if !st.OnlinePayment || st.BankAccountID == nil {
			return nil, rule("ORDER_PAYMENT", "پرداخت آنلاین در این فروشگاه فعال نیست")
		}
	case "cod":
		if !st.CashOnDelivery || st.CODCashAccountID == nil {
			return nil, rule("ORDER_PAYMENT", "پرداخت در محل در این فروشگاه فعال نیست")
		}
	default:
		return nil, rule("ORDER_PAYMENT", "روش پرداخت را انتخاب کنید")
	}
	if len(in.Lines) == 0 || len(in.Lines) > 100 {
		return nil, rule("ORDER_EMPTY", "سبد خرید خالی است")
	}
	// تکرار ← همان سفارش
	var existing uuid.UUID
	if s.db.QueryRow(ctx, `SELECT id FROM shop_orders WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, in.ClientRequestID).Scan(&existing) == nil {
		return s.order(ctx, tenantID, existing)
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// ثبت‌های یک شرکت پشت سر هم (رزرو موجودی و شماره‌ی سفارش بدون رقابت)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('shop-order:' || $1::text))`, tenantID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	// سقف سفارش باز هر موبایل؛ پرداخت در محل فقط با کد تأیید پیامکی موبایل
	if err := s.checkOpenOrders(ctx, tx, tenantID, in.Mobile); err != nil {
		return nil, err
	}
	if in.PaymentMethod == "cod" && in.VerifiedMobile == "" {
		if err := s.consumeOTP(ctx, tx, tenantID, in.Mobile, in.OTPCode); err != nil {
			return nil, err
		}
	}
	quote, err := s.priceCart(ctx, tx, tenantID, st, in)
	if err != nil {
		return nil, err
	}
	lines, subtotal, shipCost, shipName := quote.Lines, quote.Subtotal, quote.ShippingCost, quote.ShippingName
	var number int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(order_number), 0) + 1 FROM shop_orders WHERE tenant_id = $1`, tenantID).Scan(&number); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	status := "processing"
	var expires *time.Time
	if in.PaymentMethod == "online" {
		status = "pending_payment"
		e := time.Now().Add(time.Duration(st.OrderExpiryMinutes) * time.Minute)
		expires = &e
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO shop_orders (tenant_id, order_number, status, customer_name, mobile, email, province, city, address, postal_code, note,
	        shipping_method_id, shipping_name, shipping_cost, subtotal, total, payment_method, expires_at, client_request_id,coupon_code,discount_amount)
	      VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19,$20,$21) RETURNING id`,
		tenantID, number, status, in.CustomerName, in.Mobile, strings.TrimSpace(in.Email), strings.TrimSpace(in.Province), strings.TrimSpace(in.City),
		strings.TrimSpace(in.Address), strings.TrimSpace(in.PostalCode), strings.TrimSpace(in.Note), in.ShippingMethodID, shipName, shipCost,
		subtotal, quote.Total, in.PaymentMethod, expires, in.ClientRequestID, strings.ToUpper(strings.TrimSpace(in.CouponCode)), quote.DiscountAmount).Scan(&id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	for _, l := range lines {
		if _, err := tx.Exec(ctx, `INSERT INTO shop_order_lines (tenant_id, order_id, variant_id, item_name, quantity, unit_price, line_total,discount_amount) VALUES ($1, $2, $3, $4, $5, $6, $7,$8)`,
			tenantID, id, l.VariantID, l.ItemName, l.Quantity, l.UnitPrice, l.LineTotal, l.DiscountAmount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	if quote.CouponID != nil && quote.DiscountAmount.IsPositive() {
		if _, err := tx.Exec(ctx, `INSERT INTO storefront_coupon_uses(order_id,coupon_id,tenant_id,mobile,discount_amount) VALUES($1,$2,$3,$4,$5)`, id, *quote.CouponID, tenantID, in.Mobile, quote.DiscountAmount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE storefront_customer_state SET cart_ordered_at=NOW() WHERE tenant_id=$1 AND mobile=$2`, tenantID, in.Mobile); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.order(ctx, tenantID, id)
}

// Track — پیگیری عمومی سفارش با شماره و موبایل
func (s *Service) Track(ctx context.Context, subdomain string, number int64, mobile string) (*Order, error) {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	if err := s.db.QueryRow(ctx, `SELECT id FROM shop_orders WHERE tenant_id = $1 AND order_number = $2 AND mobile = $3`, tenantID, number, normMobile(mobile)).Scan(&id); err != nil {
		return nil, apperror.New("NOT_FOUND", "سفارشی با این شماره و موبایل یافت نشد", 404)
	}
	return s.order(ctx, tenantID, id)
}

// ── انجام سفارش: فاکتور و قبض ─────────────────────────────────────

func (s *Service) ownerUser(ctx context.Context, tenantID uuid.UUID) uuid.UUID {
	var u uuid.UUID
	_ = s.db.QueryRow(ctx, `SELECT user_id FROM tenant_users WHERE tenant_id = $1 AND is_owner LIMIT 1`, tenantID).Scan(&u)
	return u
}

// ensureParty — طرف حساب مشتری: با موبایل پیدا یا ساخته می‌شود
func (s *Service) ensureParty(ctx context.Context, tenantID uuid.UUID, o *Order) (uuid.UUID, error) {
	if o.PartyID != nil {
		return *o.PartyID, nil
	}
	var id uuid.UUID
	err := s.db.QueryRow(ctx, `SELECT id FROM parties WHERE tenant_id = $1 AND mobile = $2 ORDER BY created_at LIMIT 1`, tenantID, o.Mobile).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		if s.party == nil {
			return uuid.Nil, rule("SHOP_PARTY", "ساخت مشتری فعال نیست")
		}
		if id, err = s.party(ctx, tenantID, o.CustomerName, o.Mobile); err != nil {
			return uuid.Nil, err
		}
	} else if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE shop_orders SET party_id = $2 WHERE id = $1`, o.ID, id); err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	o.PartyID = &id
	return id, nil
}

// ensureInvoice — فاکتور فروش استاندارد سفارش (ClientRequestID = شناسه‌ی سفارش) با هزینه‌ی ارسال به‌عنوان اضافه
func (s *Service) ensureInvoice(ctx context.Context, tenantID, userID uuid.UUID, o *Order, settle invoicing.Settlement) error {
	if o.InvoiceID != nil {
		return nil
	}
	if s.sales == nil {
		return rule("SHOP_SALES", "ساخت فاکتور فعال نیست")
	}
	st, err := s.Settings(ctx, tenantID)
	if err != nil {
		return err
	}
	if st.WarehouseID == nil {
		return rule("SHOP_WAREHOUSE", "انبار فروشگاه تعریف نشده است")
	}
	party, err := s.ensureParty(ctx, tenantID, o)
	if err != nil {
		return err
	}
	today := time.Now().In(tehran).Format("2006-01-02")
	var fy uuid.UUID
	if err := s.db.QueryRow(ctx, `SELECT id FROM fiscal_years WHERE tenant_id = $1 AND status = 'open' AND $2::date BETWEEN start_date AND end_date ORDER BY start_date DESC LIMIT 1`,
		tenantID, today).Scan(&fy); err != nil {
		return rule("SHOP_FISCAL_YEAR", "دوره‌ی مالی باز برای امروز وجود ندارد")
	}
	wh := *st.WarehouseID
	lines := make([]invoicing.LineInput, len(o.Lines))
	for i, l := range o.Lines {
		v, w := l.VariantID, wh
		lines[i] = invoicing.LineInput{LineType: invoicing.LineGoods, VariantID: &v, WarehouseID: &w, Quantity: l.Quantity, UnitPrice: l.UnitPrice, DiscountMode: invoicing.DiscountByAmount, DiscountAmount: l.DiscountAmount}
	}
	var charges []invoicing.ChargeInput
	if o.ShippingCost.IsPositive() {
		charges = append(charges, invoicing.ChargeInput{Kind: invoicing.Addition, Description: "هزینه‌ی ارسال — " + o.ShippingName, CalcType: invoicing.Fixed, Amount: o.ShippingCost})
	}
	req := o.ID
	inv, err := s.sales.Create(ctx, tenantID, userID, &sale.Input{ClientRequestID: &req, FiscalYearID: fy, InvoiceDate: today, PartyID: party,
		SettlementType: settle, DefaultWarehouseID: &wh, ReservationOrderID: &o.ID,
		Description: fmt.Sprintf("سفارش آنلاین %d", o.OrderNumber), Lines: lines, Charges: charges})
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `UPDATE shop_orders SET invoice_id = $2, updated_at = NOW() WHERE id = $1`, o.ID, inv.ID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	o.InvoiceID = &inv.ID
	return nil
}

// ensureReceipt — قبض دریافت مبلغ سفارش (شناسه‌ی مشتق از سفارش)
func (s *Service) ensureReceipt(ctx context.Context, tenantID, userID uuid.UUID, o *Order, accountID uuid.UUID, ref string) error {
	if o.ReceiptID != nil {
		return nil
	}
	if s.receipt == nil {
		return rule("SHOP_RECEIPT", "ثبت قبض فعال نیست")
	}
	party, err := s.ensureParty(ctx, tenantID, o)
	if err != nil {
		return err
	}
	var kind string
	_ = s.db.QueryRow(ctx, `SELECT kind FROM cash_accounts WHERE id = $1`, accountID).Scan(&kind)
	method := "transfer"
	if kind == "cash" {
		method = "cash"
	}
	amount := o.Total
	if o.PaymentMethod == "cod" && o.InvoiceID != nil {
		var returned decimal.Decimal
		if err := s.db.QueryRow(ctx, `SELECT COALESCE(SUM(final_amount),0) FROM sale_returns WHERE tenant_id=$1 AND original_invoice_id=$2`, tenantID, *o.InvoiceID).Scan(&returned); err != nil {
			return err
		}
		amount = decimal.Max(decimal.Zero, amount.Sub(returned))
	}
	if !amount.IsPositive() {
		return nil
	}
	rid, err := s.receipt(ctx, tenantID, userID, ReceiptInput{ClientRequestID: uuid.NewSHA1(o.ID, []byte("shop-receipt")), Date: time.Now().In(tehran).Format("2006-01-02"),
		PartyID: party, AccountID: accountID, Method: method, Amount: amount, Reference: ref, Description: fmt.Sprintf("دریافت سفارش آنلاین %d", o.OrderNumber)})
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `UPDATE shop_orders SET receipt_id = $2, updated_at = NOW() WHERE id = $1`, o.ID, rid); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	o.ReceiptID = &rid
	return nil
}

var tehran = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Tehran"); err == nil {
		return l
	}
	return time.FixedZone("IRST", 3*3600+1800)
}()

// MarkPaid — پرداخت آنلاین تأییدشده (ماژول پرداخت): پرداخت‌شده ← فاکتور + قبض بانکی؛ تکرار بی‌اثر
func (s *Service) MarkPaid(ctx context.Context, tenantID, orderID uuid.UUID, reference string) (*Order, error) {
	o, err := s.order(ctx, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	if o.PaymentMethod != "online" {
		return nil, rule("ORDER_NOT_ONLINE", "این سفارش پرداخت آنلاین ندارد")
	}
	if o.Status == "pending_payment" || o.Status == "expired" {
		// پرداخت پس از انقضا هم پذیرفته می‌شود (پول گرفته شده)؛ موجودی هنگام فاکتور کنترل می‌شود
		if _, err := s.db.Exec(ctx, `UPDATE shop_orders SET status = 'paid', paid_at = NOW(), updated_at = NOW() WHERE id = $1 AND status IN ('pending_payment', 'expired')`, orderID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		o.Status = "paid"
	} else if o.Status == "cancelled" {
		return nil, rule("ORDER_CANCELLED", "سفارش لغو شده است")
	}
	st, err := s.Settings(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	user := s.ownerUser(ctx, tenantID)
	if err := s.ensureInvoice(ctx, tenantID, user, o, invoicing.SettleCash); err != nil {
		return nil, err
	}
	if st.BankAccountID == nil {
		return nil, rule("SHOP_BANK_ACCOUNT", "حساب بانکی دریافت پرداخت آنلاین تعریف نشده است")
	}
	if err := s.ensureReceipt(ctx, tenantID, user, o, *st.BankAccountID, reference); err != nil {
		return nil, err
	}
	return s.order(ctx, tenantID, orderID)
}

// مراحل مجاز سفارش
var transitions = map[string][]string{
	"pending_payment": {"cancelled"},
	"paid":            {"processing", "shipped"},
	"processing":      {"shipped", "cancelled"},
	"shipped":         {"delivered"},
}

// SetStatus — تغییر مرحله در پنل: ارسال سفارش پرداخت در محل ← فاکتور؛ تحویل آن ← قبض نقد؛ لغو فقط پیش از فاکتور
func (s *Service) SetStatus(ctx context.Context, tenantID, userID, orderID uuid.UUID, to string) (*Order, error) {
	o, err := s.order(ctx, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	ok := false
	for _, t := range transitions[o.Status] {
		if t == to {
			ok = true
		}
	}
	if !ok {
		return nil, rule("ORDER_TRANSITION", "این تغییر وضعیت برای سفارش در این مرحله مجاز نیست")
	}
	if to != "cancelled" {
		if err := s.completeOnline(ctx, tenantID, userID, o); err != nil {
			return nil, err
		}
	}
	switch to {
	case "shipped":
		if err := s.ensureInvoice(ctx, tenantID, userID, o, invoicing.SettleCredit); err != nil {
			return nil, err
		}
	case "delivered":
		if o.PaymentMethod == "cod" {
			st, err := s.Settings(ctx, tenantID)
			if err != nil {
				return nil, err
			}
			if st.CODCashAccountID == nil {
				return nil, rule("SHOP_COD_ACCOUNT", "حساب دریافت پرداخت در محل تعریف نشده است")
			}
			if err := s.ensureReceipt(ctx, tenantID, userID, o, *st.CODCashAccountID, ""); err != nil {
				return nil, err
			}
		}
	case "cancelled":
		if o.InvoiceID != nil {
			return nil, rule("ORDER_INVOICED", "برای سفارش فاکتور صادر شده است؛ لغو با برگشت از فروش انجام شود")
		}
	}
	if _, err := s.db.Exec(ctx, `UPDATE shop_orders SET status = $2, updated_at = NOW() WHERE id = $1`, orderID, to); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.order(ctx, tenantID, orderID)
}

// ReturnOrder creates a full sale-return for the invoiced order. The existing
// returns engine owns stock receipt, COGS reversal, accounting and tax effects.
// Money is intentionally left pending until an operator confirms the real
// bank/cash refund through ConfirmRefund.
func (s *Service) ReturnOrder(ctx context.Context, tenantID, userID, orderID, requestID uuid.UUID, description string) (*Order, error) {
	var hasSelected bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM storefront_return_requests WHERE tenant_id=$1 AND order_id=$2 AND jsonb_array_length(lines)>0 AND return_id IS NOT NULL)`, tenantID, orderID).Scan(&hasSelected); err != nil {
		return nil, err
	}
	if hasSelected {
		return nil, rule("RETURN_REQUEST_FLOW", "این سفارش مرجوعی جزئی دارد؛ درخواست اقلام باقی‌مانده را از بخش مرجوعی ثبت کنید")
	}

	o, err := s.order(ctx, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	if o.ReturnID != nil {
		return o, nil
	}
	if requestID == uuid.Nil {
		return nil, rule("ORDER_RETURN_REQUEST", "شناسه‌ی درخواست برگشت الزامی است")
	}
	if o.InvoiceID == nil {
		return nil, rule("ORDER_RETURN_INVOICE", "برای این سفارش هنوز فاکتور فروش صادر نشده است")
	}
	if s.returns == nil {
		return nil, rule("ORDER_RETURN_DISABLED", "سرویس برگشت از فروش فعال نیست")
	}
	returnable, err := s.returns.Returnable(ctx, tenantID, *o.InvoiceID, nil)
	if err != nil {
		return nil, err
	}
	if !returnable.HasReturnableGoods {
		return nil, rule("ORDER_RETURN_EMPTY", "کالای قابل برگشتی برای این سفارش باقی نمانده است")
	}
	var fiscalYearID uuid.UUID
	if err := s.db.QueryRow(ctx, `SELECT fiscal_year_id FROM sale_invoices WHERE tenant_id=$1 AND id=$2`, tenantID, *o.InvoiceID).Scan(&fiscalYearID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	lines := make([]storereturns.LineInput, 0, len(returnable.Lines))
	for _, line := range returnable.Lines {
		if !line.RemainingReturnable.IsPositive() {
			continue
		}
		lines = append(lines, storereturns.LineInput{
			OriginalLineID:  line.OriginalLineID,
			Quantity:        line.RemainingReturnable,
			UnitPrice:       line.OriginalUnitPrice,
			DiscountMode:    invoicing.DiscountByPercent,
			DiscountPercent: line.OriginalDiscountRate,
		})
	}
	ret, err := s.returns.Create(ctx, tenantID, userID, &storereturns.Input{
		ClientRequestID:      &requestID,
		FiscalYearID:         fiscalYearID,
		ReturnDate:           time.Now().In(tehran).Format("2006-01-02"),
		OriginalInvoiceID:    *o.InvoiceID,
		VATEnabled:           returnable.VATEnabled,
		SendToTaxpayerSystem: returnable.SendToTaxpayer,
		Description:          strings.TrimSpace(description),
		Lines:                lines,
	})
	if err != nil {
		return nil, err
	}
	refundAmount := ret.FinalAmount
	refundStatus := "pending"
	if o.PaymentMethod == "cod" && o.ReceiptID == nil {
		refundAmount = decimal.Zero
		refundStatus = "none"
	}
	cmd, err := s.db.Exec(ctx, `UPDATE shop_orders
		SET return_id=$3, refund_status=$5, refund_amount=$4, status='returned', updated_at=NOW()
		WHERE id=$1 AND tenant_id=$2 AND return_id IS NULL`, orderID, tenantID, ret.ID, refundAmount, refundStatus)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return s.order(ctx, tenantID, orderID)
	}
	return s.order(ctx, tenantID, orderID)
}

// ConfirmRefund records a refund only after the operator has actually returned
// the money. It creates a treasury payment and then marks the gateway
// transaction refunded for audit; it does not pretend to call a provider API.
func (s *Service) ConfirmRefund(ctx context.Context, tenantID, userID, orderID uuid.UUID, reference string) (*Order, error) {
	var selectedCount int
	var selectedID uuid.UUID
	rows, queryErr := s.db.Query(ctx, `SELECT id FROM storefront_return_requests WHERE tenant_id=$1 AND order_id=$2 AND status='approved' AND jsonb_array_length(lines)>0 AND refund_id IS NULL`, tenantID, orderID)
	if queryErr != nil {
		return nil, queryErr
	}
	for rows.Next() {
		if err := rows.Scan(&selectedID); err != nil {
			rows.Close()
			return nil, err
		}
		selectedCount++
	}
	queryErr = rows.Err()
	rows.Close()
	if queryErr != nil {
		return nil, queryErr
	}
	if selectedCount > 1 {
		return nil, rule("RETURN_REFUND_SELECT", "بازپرداخت هر درخواست را جداگانه در بخش مرجوعی تأیید کنید")
	}
	if selectedCount == 1 {
		if _, err := s.ConfirmRequestRefund(ctx, tenantID, userID, selectedID, reference); err != nil {
			return nil, err
		}
		return s.order(ctx, tenantID, orderID)
	}

	o, err := s.order(ctx, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	if o.RefundStatus == "completed" && o.RefundID != nil {
		return o, nil
	}
	if o.ReturnID == nil || o.RefundStatus != "pending" || !o.RefundAmount.IsPositive() {
		return nil, rule("ORDER_REFUND_STATE", "این سفارش بازپرداخت در انتظار تأیید ندارد")
	}
	if o.PaymentMethod == "online" && strings.TrimSpace(reference) == "" {
		return nil, rule("ORDER_REFUND_REFERENCE", "شماره پیگیری بازپرداخت بانکی الزامی است")
	}
	if o.PartyID == nil {
		return nil, rule("ORDER_REFUND_PARTY", "طرف حساب سفارش مشخص نیست")
	}
	if s.refund == nil {
		return nil, rule("ORDER_REFUND_DISABLED", "ثبت قبض بازپرداخت فعال نیست")
	}
	settings, err := s.Settings(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	accountID := settings.BankAccountID
	if o.PaymentMethod == "cod" {
		accountID = settings.CODCashAccountID
	}
	if accountID == nil {
		return nil, rule("ORDER_REFUND_ACCOUNT", "حساب نقدی یا بانکی بازپرداخت تنظیم نشده است")
	}
	refundID, err := s.refund(ctx, tenantID, userID, RefundInput{
		ClientRequestID: uuid.NewSHA1(o.ID, []byte("shop-refund")),
		Date:            time.Now().In(tehran).Format("2006-01-02"),
		PartyID:         *o.PartyID,
		AccountID:       *accountID,
		Amount:          o.RefundAmount,
		Reference:       strings.TrimSpace(reference),
		Description:     fmt.Sprintf("استرداد وجه سفارش آنلاین %d", o.OrderNumber),
	})
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(ctx, `UPDATE shop_orders SET refund_id=$3, refund_status='completed', refund_reference=$4,
		status='refunded', updated_at=NOW() WHERE id=$1 AND tenant_id=$2 AND refund_status='pending'`, orderID, tenantID, refundID, strings.TrimSpace(reference)); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if o.PaymentMethod == "online" {
		_, _ = s.db.Exec(ctx, `UPDATE payment_transactions SET status='refunded', version=version+1
			WHERE tenant_id=$1 AND order_id=$2 AND status='succeeded'`, tenantID, orderID)
	}
	return s.order(ctx, tenantID, orderID)
}

// Orders — فهرست سفارش‌ها برای پنل (اختیاری: وضعیت)
func (s *Service) Orders(ctx context.Context, tenantID uuid.UUID, status string, limit int) ([]*Order, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	// انقضای تنبل سفارش‌های آنلاین پرداخت‌نشده
	_, _ = s.db.Exec(ctx, `UPDATE shop_orders SET status = 'expired', updated_at = NOW() WHERE tenant_id = $1 AND status = 'pending_payment' AND expires_at < NOW()`, tenantID)
	rows, err := s.db.Query(ctx, `SELECT `+orderCols+` FROM shop_orders WHERE tenant_id = $1 AND ($2 = '' OR status = $2) ORDER BY created_at DESC LIMIT $3`, tenantID, status, limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// Order — جزئیات سفارش برای پنل
func (s *Service) Order(ctx context.Context, tenantID, id uuid.UUID) (*Order, error) {
	return s.order(ctx, tenantID, id)
}

// TenantBySubdomain — شرکت فروشگاه فعال از زیردامنه (درگاه پرداخت)
func (s *Service) TenantBySubdomain(ctx context.Context, subdomain string) (uuid.UUID, error) {
	id, _, err := s.shopTenant(ctx, subdomain)
	return id, err
}

// completeOnline — سفارش آنلاین پرداخت‌شده: فاکتور (نقدی) و قبض بانکی اگر هنوز ساخته نشده (مثلاً شکست هنگام پرداخت)
func (s *Service) completeOnline(ctx context.Context, tenantID, userID uuid.UUID, o *Order) error {
	if o.PaymentMethod != "online" || o.PaidAt == nil || (o.InvoiceID != nil && o.ReceiptID != nil) {
		return nil
	}
	st, err := s.Settings(ctx, tenantID)
	if err != nil {
		return err
	}
	if err := s.ensureInvoice(ctx, tenantID, userID, o, invoicing.SettleCash); err != nil {
		return err
	}
	if st.BankAccountID == nil {
		return rule("SHOP_BANK_ACCOUNT", "حساب بانکی دریافت پرداخت آنلاین تعریف نشده است")
	}
	return s.ensureReceipt(ctx, tenantID, userID, o, *st.BankAccountID, "")
}

type ShippingOption struct {
	ID            uuid.UUID        `json:"id"`
	Name          string           `json:"name"`
	Description   string           `json:"description"`
	CostType      string           `json:"cost_type"`
	BaseCost      decimal.Decimal  `json:"base_cost"`
	FreeAbove     *decimal.Decimal `json:"free_above"`
	EstimatedDays string           `json:"estimated_days"`
}

// ShippingOptions — روش‌های ارسال فعال فروشگاه (عمومی)
func (s *Service) ShippingOptions(ctx context.Context, subdomain string) ([]*ShippingOption, error) {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT id, name, COALESCE(description, ''), cost_type, base_cost, free_above, COALESCE(estimated_days, '')
	      FROM shipping_methods WHERE tenant_id = $1 AND is_active ORDER BY sort_order, name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*ShippingOption{}
	for rows.Next() {
		o := &ShippingOption{}
		if err := rows.Scan(&o.ID, &o.Name, &o.Description, &o.CostType, &o.BaseCost, &o.FreeAbove, &o.EstimatedDays); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Service) priceCart(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, st *Settings, in OrderInput) (*OrderQuote, error) {
	avail := strings.ReplaceAll(availableSQL, "%s", "$3")
	price := strings.ReplaceAll(priceSQL, "%s", "$4")
	lines := make([]OrderLine, 0, len(in.Lines))
	subtotal := decimal.Zero
	seen := map[uuid.UUID]bool{}
	for _, l := range in.Lines {
		if !l.Quantity.IsPositive() || seen[l.VariantID] {
			return nil, rule("ORDER_LINE", "ردیف نامعتبر در سبد خرید")
		}
		seen[l.VariantID] = true
		var name string
		var p *decimal.Decimal
		var available decimal.Decimal
		err := tx.QueryRow(ctx, `SELECT p.name || CASE WHEN COALESCE(v.sku, '') <> '' AND (SELECT COUNT(*) FROM product_variants x WHERE x.product_id = p.id AND x.is_active) > 1
	            THEN ' — ' || v.sku ELSE '' END, `+price+`, `+avail+`
		  FROM product_variants v JOIN products p ON p.id = v.product_id AND p.is_active
		  LEFT JOIN product_storefront ps ON ps.product_id = p.id AND ps.tenant_id = p.tenant_id
	         WHERE v.tenant_id = $1 AND v.id = $2 AND v.is_active
	           AND COALESCE(ps.is_listed, (SELECT auto_list_products FROM storefront_settings WHERE tenant_id = $1), FALSE)`,
			tenantID, l.VariantID, st.WarehouseID, st.PriceListID).Scan(&name, &p, &available)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, rule("ORDER_ITEM", "کالایی از سبد دیگر در فروشگاه موجود نیست")
		}
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if p == nil || !p.IsPositive() {
			return nil, rule("ORDER_PRICE", "«"+name+"» قیمت فروش ندارد")
		}
		if l.Quantity.GreaterThan(available) {
			return nil, rule("ORDER_STOCK", fmt.Sprintf("موجودی «%s» کافی نیست (موجود: %s)", name, available.String()))
		}
		total := p.Mul(l.Quantity).Round(0)
		subtotal = subtotal.Add(total)
		lines = append(lines, OrderLine{VariantID: l.VariantID, ItemName: name, Quantity: l.Quantity, UnitPrice: *p, LineTotal: total})
	}
	// هزینه‌ی ارسال (ثابت/رایگان/رایگان بالای آستانه)
	shipCost, shipName := decimal.Zero, ""
	if in.ShippingMethodID != nil {
		var costType string
		var base decimal.Decimal
		var freeAbove *decimal.Decimal
		err := tx.QueryRow(ctx, `SELECT name, cost_type, base_cost, free_above FROM shipping_methods WHERE tenant_id = $1 AND id = $2 AND is_active`,
			tenantID, *in.ShippingMethodID).Scan(&shipName, &costType, &base, &freeAbove)
		if err != nil {
			return nil, rule("ORDER_SHIPPING", "روش ارسال نامعتبر است")
		}
		if costType != "free" && !(freeAbove != nil && subtotal.GreaterThanOrEqual(*freeAbove)) {
			shipCost = base
		}
	}

	if in.CouponCode != "" && in.VerifiedMobile == "" {
		return nil, rule("COUPON_LOGIN", "برای استفاده از کد تخفیف وارد حساب مشتری شوید")
	}
	couponID, discount, err := s.couponDiscount(ctx, tx, tenantID, in.Mobile, in.CouponCode, subtotal)
	if err != nil {
		return nil, err
	}
	lines = allocateDiscount(lines, subtotal, discount)
	return &OrderQuote{Lines: lines, Subtotal: subtotal, ShippingCost: shipCost, ShippingName: shipName, DiscountAmount: discount, Total: subtotal.Sub(discount).Add(shipCost), CouponID: couponID}, nil
}
