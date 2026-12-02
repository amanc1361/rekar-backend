package shop

import (
	"context"
	"errors"
	pricingdomain "github.com/saas-accounting/backend/internal/pricing/domain"
	pricingcoupon "github.com/saas-accounting/backend/internal/pricing/usecase/coupon"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type Coupon struct {
	ID               uuid.UUID        `json:"id"`
	Code             string           `json:"code"`
	Title            string           `json:"title"`
	Kind             string           `json:"kind"`
	Value            decimal.Decimal  `json:"value"`
	MinimumSubtotal  decimal.Decimal  `json:"minimum_subtotal"`
	MaximumDiscount  *decimal.Decimal `json:"maximum_discount"`
	StartsAt         time.Time        `json:"starts_at"`
	EndsAt           *time.Time       `json:"ends_at"`
	UsageLimit       *int             `json:"usage_limit"`
	PerCustomerLimit int              `json:"per_customer_limit"`
	IsActive         bool             `json:"is_active"`
}

const couponCols = `id,code,name,CASE discount_type WHEN 'percentage' THEN 'percent' ELSE 'fixed' END,discount_value,COALESCE(min_invoice_amount,0),max_discount_amount,
 COALESCE(storefront_starts_at,valid_from::timestamp AT TIME ZONE 'Asia/Tehran'),CASE WHEN valid_to>='9999-12-30'::date THEN NULL ELSE COALESCE(storefront_ends_at,(valid_to+1)::timestamp AT TIME ZONE 'Asia/Tehran') END,max_usage_total,COALESCE(max_usage_per_customer,1),is_active`

func scanCoupon(row pgx.Row) (*Coupon, error) {
	var c Coupon
	err := row.Scan(&c.ID, &c.Code, &c.Title, &c.Kind, &c.Value, &c.MinimumSubtotal, &c.MaximumDiscount, &c.StartsAt, &c.EndsAt, &c.UsageLimit, &c.PerCustomerLimit, &c.IsActive)
	return &c, err
}

var couponCodePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,49}$`)

func (s *Service) SaveCoupon(ctx context.Context, tenant uuid.UUID, in Coupon) (*Coupon, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Title = strings.TrimSpace(in.Title)
	if !couponCodePattern.MatchString(in.Code) || in.Title == "" || len([]rune(in.Title)) > 100 || (in.Kind != "fixed" && in.Kind != "percent") || !in.Value.IsPositive() || in.Value.GreaterThan(decimal.NewFromInt(1000000000000)) || (in.Kind == "percent" && in.Value.GreaterThan(decimal.NewFromInt(100))) || in.MinimumSubtotal.IsNegative() || in.PerCustomerLimit < 1 || (in.UsageLimit != nil && *in.UsageLimit < 1) || (in.MaximumDiscount != nil && !in.MaximumDiscount.IsPositive()) {
		return nil, rule("COUPON_INVALID", "مشخصات کد تخفیف معتبر نیست")
	}
	if in.StartsAt.IsZero() {
		in.StartsAt = time.Now()
	}
	if in.EndsAt != nil && !in.EndsAt.After(in.StartsAt) {
		return nil, rule("COUPON_DATE", "پایان اعتبار باید بعد از شروع باشد")
	}
	if in.ID == uuid.Nil {
		in.ID = uuid.New()
	}
	// Updating by ID cannot overwrite a coupon belonging to another tenant.
	kind := "fixed"
	if in.Kind == "percent" {
		kind = "percentage"
	}
	end := in.EndsAt
	if end == nil {
		value := time.Date(9999, 12, 30, 0, 0, 0, 0, time.UTC)
		end = &value
	}
	out, err := scanCoupon(s.db.QueryRow(ctx, `INSERT INTO discount_coupons(id,tenant_id,code,name,discount_type,discount_value,min_invoice_amount,max_discount_amount,valid_from,valid_to,max_usage_total,max_usage_per_customer,is_active,storefront_starts_at,storefront_ends_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,($9::timestamptz AT TIME ZONE 'Asia/Tehran')::date,($10::timestamptz AT TIME ZONE 'Asia/Tehran')::date,$11,$12,$13,$9,$10)
 ON CONFLICT(id) DO UPDATE SET code=$3,name=$4,discount_type=$5,discount_value=$6,min_invoice_amount=$7,max_discount_amount=$8,
 valid_from=($9::timestamptz AT TIME ZONE 'Asia/Tehran')::date,valid_to=($10::timestamptz AT TIME ZONE 'Asia/Tehran')::date,max_usage_total=$11,max_usage_per_customer=$12,is_active=$13,storefront_starts_at=$9,storefront_ends_at=$10,updated_at=NOW()
 WHERE discount_coupons.tenant_id=$2 RETURNING `+couponCols, in.ID, tenant, in.Code, in.Title, kind, in.Value, in.MinimumSubtotal, in.MaximumDiscount, in.StartsAt, end, in.UsageLimit, in.PerCustomerLimit, in.IsActive))
	if err != nil {
		return nil, rule("COUPON_SAVE", "ذخیره کد ممکن نشد؛ تکراری‌بودن کد و مالکیت آن را بررسی کنید")
	}
	return out, nil
}
func (s *Service) Coupons(ctx context.Context, tenant uuid.UUID) ([]Coupon, error) {
	rows, err := s.db.Query(ctx, `SELECT `+couponCols+` FROM discount_coupons WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 300`, tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Coupon{}
	for rows.Next() {
		c, err := scanCoupon(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}
func (s *Service) couponDiscount(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, mobile, code string, subtotal decimal.Decimal) (*uuid.UUID, decimal.Decimal, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return nil, decimal.Zero, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE shop_orders SET status='expired',updated_at=NOW() WHERE tenant_id=$1 AND payment_method='online' AND status='pending_payment' AND expires_at<NOW()`, tenant); err != nil {
		return nil, decimal.Zero, err
	}
	c, err := scanCoupon(tx.QueryRow(ctx, `SELECT `+couponCols+` FROM discount_coupons WHERE tenant_id=$1 AND code=$2 FOR UPDATE`, tenant, code))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, decimal.Zero, rule("COUPON_INVALID", "کد تخفیف معتبر نیست")
	}
	if err != nil {
		return nil, decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	now := time.Now()
	if !c.IsActive || now.Before(c.StartsAt) || (c.EndsAt != nil && !now.Before(*c.EndsAt)) || subtotal.LessThan(c.MinimumSubtotal) {
		return nil, decimal.Zero, rule("COUPON_UNAVAILABLE", "شرایط یا مهلت استفاده از این کد برقرار نیست")
	}
	var total, customer int
	err = tx.QueryRow(ctx, `SELECT current_usage_count FROM discount_coupons WHERE id=$1`, c.ID).Scan(&total)
	if err != nil {
		return nil, decimal.Zero, err
	}
	err = tx.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM storefront_coupon_uses WHERE coupon_id=$1 AND mobile=$2 AND active)+
 (SELECT COUNT(*) FROM coupon_usages u JOIN parties cu ON cu.id=u.customer_id AND cu.tenant_id=u.tenant_id WHERE u.coupon_id=$1 AND cu.mobile=$2)`, c.ID, mobile).Scan(&customer)
	if err != nil {
		return nil, decimal.Zero, err
	}
	if (c.UsageLimit != nil && total >= *c.UsageLimit) || (c.PerCustomerLimit > 0 && customer >= c.PerCustomerLimit) {
		return nil, decimal.Zero, rule("COUPON_LIMIT", "سقف استفاده از کد تخفیف تکمیل شده است")
	}
	kind := pricingdomain.DiscountFixed
	if c.Kind == "percent" {
		kind = pricingdomain.DiscountPercentage
	}
	discount := pricingcoupon.CalculateDiscount(&pricingdomain.Coupon{DiscountType: kind, DiscountValue: c.Value, MaxDiscountAmount: c.MaximumDiscount}, subtotal).Round(0)
	discount = decimal.Min(discount, subtotal)
	return &c.ID, discount, nil
}

type OrderQuote struct {
	Lines          []OrderLine     `json:"lines"`
	Subtotal       decimal.Decimal `json:"subtotal"`
	ShippingCost   decimal.Decimal `json:"shipping_cost"`
	ShippingName   string          `json:"shipping_name"`
	DiscountAmount decimal.Decimal `json:"discount_amount"`
	Total          decimal.Decimal `json:"total"`
	CouponID       *uuid.UUID      `json:"-"`
}

func (s *Service) QuoteOrder(ctx context.Context, sub, secret string, in OrderInput) (*OrderQuote, error) {
	tenant, st, err := s.shopTenant(ctx, sub)
	if err != nil {
		return nil, err
	}
	if in.CouponCode != "" {
		mobile, err := s.customerSession(ctx, sub, secret)
		if err != nil {
			return nil, err
		}
		in.Mobile = mobile
		in.VerifiedMobile = mobile
	}
	if len(in.Lines) == 0 || len(in.Lines) > 100 {
		return nil, rule("ORDER_EMPTY", "سبد خرید خالی یا بیش از حد بزرگ است")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	return s.priceCart(ctx, tx, tenant, st, in)
}

// Allocate the exact rounded discount once. The same allocation is copied to
// the sales invoice, so tax, returns and treasury use the existing core engines.
func allocateDiscount(lines []OrderLine, total, discount decimal.Decimal) []OrderLine {
	remaining := discount
	for i := range lines {
		amount := decimal.Zero
		if total.IsPositive() {
			amount = discount.Mul(lines[i].LineTotal).Div(total).Round(0)
		}
		if i == len(lines)-1 {
			amount = remaining
		}
		amount = decimal.Min(amount, decimal.Min(remaining, lines[i].LineTotal))
		lines[i].DiscountAmount = amount
		lines[i].LineTotal = lines[i].LineTotal.Sub(amount)
		remaining = remaining.Sub(amount)
	}
	// A final small line may be unable to absorb rounding residue.
	for i := range lines {
		if !remaining.IsPositive() {
			break
		}
		amount := decimal.Min(remaining, lines[i].LineTotal)
		lines[i].DiscountAmount = lines[i].DiscountAmount.Add(amount)
		lines[i].LineTotal = lines[i].LineTotal.Sub(amount)
		remaining = remaining.Sub(amount)
	}
	return lines
}
