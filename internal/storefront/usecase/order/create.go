// Package order — منطق ثبت سفارش آنلاین (guest checkout)
//
// تفاوت با pos/checkout:
//   - بدون session/cashier (مهمان)
//   - بدون inventory deduction (موجودی بعد از تأیید پرداخت و در زمان
//     fulfillment کم می‌شود — نه هنگام ثبت سفارش)
//   - بدون journal entry (تا تأیید پرداخت)
//   - وضعیت اولیه: pending_payment یا COD → paid
//
// چرخه‌ی کامل سفارش:
//   ۱. مشتری سفارش می‌دهد (status=pending_payment یا paid اگر COD)
//   ۲. مدیر تأیید می‌کند → status=preparing (در فاز بعد)
//   ۳. ارسال → status=shipped
//   ۴. تحویل → status=delivered + sales_document ساخته می‌شود
package order

import (
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/shopspring/decimal"
)

// CreateUseCase — ساخت سفارش جدید توسط مشتری
type CreateUseCase struct {
	settings domain.StorefrontSettingsRepository
	products domain.PublicProductRepository
	orders   domain.CustomerOrderRepository
	shipping domain.ShippingMethodRepository // اختیاری — با setter تزریق می‌شود
	coupons  CouponValidator                 // اختیاری — با setter تزریق می‌شود
	options  invdomain.ProductOptionRepository // اختیاری — محصول پارامتری (SetOptionRepo)
}

// SetOptionRepo — تزریق repository گزینه‌ها برای قیمت‌گذاری پارامتری سمت سرور
func (uc *CreateUseCase) SetOptionRepo(r invdomain.ProductOptionRepository) { uc.options = r }

// CouponValidator — اعتبارسنجی و محاسبه‌ی تخفیف کوپن (adapter به ماژول pricing)
type CouponValidator interface {
	ValidateCoupon(ctx context.Context, tenantID uuid.UUID, code string, customerID *uuid.UUID, cartAmount decimal.Decimal) (valid bool, discount decimal.Decimal, message string)
}

// SetShipping — تزریق اختیاری مخزن روش‌های ارسال
func (uc *CreateUseCase) SetShipping(s domain.ShippingMethodRepository) {
	uc.shipping = s
}

// SetCoupons — تزریق اختیاری اعتبارسنج کوپن
func (uc *CreateUseCase) SetCoupons(c CouponValidator) {
	uc.coupons = c
}

func NewCreate(
	settings domain.StorefrontSettingsRepository,
	products domain.PublicProductRepository,
	orders domain.CustomerOrderRepository,
) *CreateUseCase {
	return &CreateUseCase{settings: settings, products: products, orders: orders}
}

// Execute سفارش را می‌سازد و در DB ثبت می‌کند.
//
// مراحل:
//   ۱. validation ورودی
//   ۲. اطمینان از فعال بودن storefront
//   ۳. تأیید payment_method (COD یا online بر اساس settings)
//   ۴. snapshot هر product (نام، قیمت، موجودی) از public_products
//   ۵. validation موجودی و حداقل سفارش
//   ۶. محاسبه‌ی subtotal، tax، total
//   ۷. ثبت سفارش با شماره خودکار
func (uc *CreateUseCase) Execute(
	ctx context.Context, in *domain.CreateOrderInput,
) (*domain.CustomerOrder, error) {
	// ─── ۱. validation ─────────────────────────────────────────────
	if err := validateInput(in); err != nil {
		return nil, err
	}

	// ─── ۲. settings ──────────────────────────────────────────────
	settings, err := uc.settings.GetByTenant(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	if !settings.IsEnabled {
		return nil, apperror.New("STOREFRONT_DISABLED",
			"این فروشگاه در حال حاضر بسته است", 403)
	}

	// ─── ۳. payment method ─────────────────────────────────────────
	if err := validatePaymentMethod(in.PaymentMethod, settings); err != nil {
		return nil, err
	}
	if in.CustomerID == nil && !settings.AllowGuestCheckout {
		return nil, apperror.New("GUEST_NOT_ALLOWED",
			"این فروشگاه به مشتریان مهمان اجازه‌ی ثبت سفارش نمی‌دهد. لطفاً ابتدا ثبت‌نام کنید.",
			403)
	}

	// ─── ۴. snapshot products + ۵. validation موجودی ──────────────
	lines, subtotal, taxAmount, err := uc.buildLines(ctx, in.TenantID, in.Items)
	if err != nil {
		return nil, err
	}

	// ─── ۶. محاسبه‌ی total + min order check ──────────────────────
	total := subtotal.Add(taxAmount)
	if settings.MinOrderAmount.IsPositive() && total.LessThan(settings.MinOrderAmount) {
		return nil, apperror.New("MIN_ORDER_NOT_MET",
			fmt.Sprintf("حداقل سفارش %s %s است",
				settings.MinOrderAmount.StringFixed(0),
				settings.CurrencyLabel,
			),
			400)
	}

	// ─── ۶.۳. کد تخفیف ───────────────────────────────────────────
	discountAmount := decimal.Zero
	if uc.coupons != nil && strings.TrimSpace(in.CouponCode) != "" {
		valid, discount, msg := uc.coupons.ValidateCoupon(
			ctx, in.TenantID, strings.TrimSpace(in.CouponCode), in.CustomerID, subtotal)
		if !valid {
			if msg == "" {
				msg = "کد تخفیف معتبر نیست"
			}
			return nil, apperror.New("INVALID_COUPON", msg, 400)
		}
		discountAmount = discount
		// تخفیف نباید از جمع سبد بیشتر شود
		if discountAmount.GreaterThan(total) {
			discountAmount = total
		}
		total = total.Sub(discountAmount)
	}

	// ─── ۶.۵. هزینه‌ی ارسال ───────────────────────────────────────
	shippingAmount := decimal.Zero
	var shippingMethodID *uuid.UUID
	shippingMethodName := ""
	if uc.shipping != nil && in.ShippingMethodID != nil {
		method, mErr := uc.shipping.GetByID(ctx, in.TenantID, *in.ShippingMethodID)
		if mErr != nil {
			return nil, apperror.New("INVALID_SHIPPING", "روش ارسال انتخاب‌شده نامعتبر است", 400)
		}
		if !method.IsActive {
			return nil, apperror.New("SHIPPING_INACTIVE", "روش ارسال انتخاب‌شده غیرفعال است", 400)
		}
		// هزینه بر اساس جمع سبد (قبل از مالیات) محاسبه می‌شود
		shippingAmount = method.CalcCost(subtotal)
		shippingMethodID = &method.ID
		shippingMethodName = method.Name
	}
	total = total.Add(shippingAmount)

	// ─── ۷. ساخت سفارش ────────────────────────────────────────────
	orderNumber, err := uc.orders.NextOrderNumber(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}

	initialStatus := domain.OrderPendingPayment
	if in.PaymentMethod == domain.OrderPaymentCOD {
		// COD یعنی پرداخت در محل — سفارش paid محسوب می‌شود (پول هنوز نگرفته‌ایم،
		// ولی منتظر پرداخت آنلاین نیستیم). در عمل اکثر فروشگاه‌ها این را
		// مستقیماً confirmed می‌برند.
		initialStatus = domain.OrderPaid
	}

	method := in.PaymentMethod
	order := &domain.CustomerOrder{
		TenantID:    in.TenantID,
		OrderNumber: orderNumber,
		Status:      initialStatus,

		CustomerID:    in.CustomerID,
		CustomerName:  strings.TrimSpace(in.CustomerName),
		CustomerPhone: strings.TrimSpace(in.CustomerPhone),
		CustomerEmail: strings.TrimSpace(in.CustomerEmail),

		ShippingAddress:    strings.TrimSpace(in.ShippingAddress),
		ShippingCity:       strings.TrimSpace(in.ShippingCity),
		ShippingProvince:   strings.TrimSpace(in.ShippingProvince),
		ShippingPostalCode: strings.TrimSpace(in.ShippingPostalCode),

		CustomerNote: strings.TrimSpace(in.CustomerNote),

		Subtotal:       subtotal,
		DiscountAmount: discountAmount,
		TaxAmount:      taxAmount,
		ShippingAmount: shippingAmount,
		ShippingMethodID:   shippingMethodID,
		ShippingMethodName: shippingMethodName,
		TotalAmount:    total,

		PaymentMethod: &method,

		Lines: lines,
	}
	if initialStatus == domain.OrderPaid {
		now := time.Now()
		order.PaidAt = &now
	}

	if err := uc.orders.Create(ctx, order); err != nil {
		return nil, err
	}

	return order, nil
}

// ─── helpers ──────────────────────────────────────────────────────

func validateInput(in *domain.CreateOrderInput) error {
	if in == nil {
		return apperror.New("INVALID_INPUT", "ورودی خالی است", 400)
	}
	if in.TenantID == uuid.Nil {
		return apperror.New("INVALID_INPUT", "شناسه فروشگاه لازم است", 400)
	}
	if strings.TrimSpace(in.CustomerName) == "" {
		return apperror.New("MISSING_NAME", "نام و نام خانوادگی لازم است", 400)
	}
	if strings.TrimSpace(in.CustomerPhone) == "" {
		return apperror.New("MISSING_PHONE", "شماره تماس لازم است", 400)
	}
	if strings.TrimSpace(in.ShippingAddress) == "" {
		return apperror.New("MISSING_ADDRESS", "آدرس تحویل لازم است", 400)
	}
	if len(in.Items) == 0 {
		return apperror.New("EMPTY_CART", "سبد خرید خالی است", 400)
	}
	for i, item := range in.Items {
		if item.ProductID == uuid.Nil {
			return apperror.New("INVALID_ITEM",
				fmt.Sprintf("ردیف %d: محصول مشخص نشده", i+1), 400)
		}
		if !item.Quantity.IsPositive() {
			return apperror.New("INVALID_QUANTITY",
				fmt.Sprintf("ردیف %d: تعداد باید مثبت باشد", i+1), 400)
		}
	}
	return nil
}

func validatePaymentMethod(
	method domain.OrderPaymentMethod,
	settings *domain.StorefrontSettings,
) error {
	switch method {
	case domain.OrderPaymentCOD:
		if !settings.CashOnDelivery {
			return apperror.New("COD_NOT_ALLOWED",
				"پرداخت در محل برای این فروشگاه فعال نیست", 400)
		}
	case domain.OrderPaymentOnlineGateway:
		if !settings.OnlinePayment {
			return apperror.New("ONLINE_PAYMENT_NOT_ALLOWED",
				"پرداخت آنلاین برای این فروشگاه فعال نیست", 400)
		}
	case domain.OrderPaymentCardToCard, domain.OrderPaymentManual:
		// همیشه مجاز
	default:
		return apperror.New("INVALID_PAYMENT_METHOD",
			"روش پرداخت نامعتبر است", 400)
	}
	return nil
}

// buildLines — برای هر item:
//   ۱. product را از public_products fetch می‌کند (snapshot قیمت)
//   ۲. موجودی را چک می‌کند
//   ۳. line را با snapshot می‌سازد
//   ۴. tax هر خط را محاسبه می‌کند
func (uc *CreateUseCase) buildLines(
	ctx context.Context, tenantID uuid.UUID, items []domain.OrderItemInput,
) ([]domain.CustomerOrderLine, decimal.Decimal, decimal.Decimal, error) {
	lines := make([]domain.CustomerOrderLine, 0, len(items))
	subtotal := decimal.Zero
	taxAmount := decimal.Zero

	for i, item := range items {
		p, err := uc.products.GetByID(ctx, tenantID, item.ProductID)
		if err != nil {
			return nil, decimal.Zero, decimal.Zero, err
		}
		// موجودی
		if !p.InStock {
			return nil, decimal.Zero, decimal.Zero, apperror.New(
				"OUT_OF_STOCK",
				fmt.Sprintf("«%s» موجود نیست", p.Name), 400)
		}
		if p.Stock.LessThan(item.Quantity) {
			return nil, decimal.Zero, decimal.Zero, apperror.New(
				"INSUFFICIENT_STOCK",
				fmt.Sprintf("موجودی «%s» کافی نیست (موجود: %s)",
					p.Name, p.Stock.StringFixed(0)),
				400)
		}
		// محصول پارامتری: قیمت واحد از گزینه‌های مشتری سمت سرور محاسبه می‌شود (به قیمت کلاینت اعتماد نمی‌شود)
		unitPrice := p.Price
		displayName := p.Name
		unitLabel := p.BaseUnit
		if uc.options != nil && (p.PricingMode != "" && p.PricingMode != "fixed" || len(item.Selections) > 0) {
			opts, oerr := uc.options.ListByProduct(ctx, tenantID, p.ProductID)
			if oerr == nil && (len(opts) > 0 || p.PricingMode != "fixed") {
				base := p.BasePrice
				if p.PricingMode == "" || p.PricingMode == "fixed" {
					base = p.Price
				}
				sel := make([]invdomain.OptionSelection, 0, len(item.Selections))
				for _, sl := range item.Selections {
					sel = append(sel, invdomain.OptionSelection{Key: sl.Key, Value: sl.Value, Num: sl.Num})
				}
				bd, cerr := invdomain.ComputePrice(&invdomain.Product{PricingMode: invdomain.PricingMode(p.PricingMode), BasePrice: base, PricingUnitLabel: p.PricingUnitLabel}, opts, sel)
				if cerr != nil {
					return nil, decimal.Zero, decimal.Zero, apperror.New("INVALID_OPTIONS", fmt.Sprintf("«%s»: %s", p.Name, cerr.Error()), 400)
				}
				unitPrice = bd.UnitPrice
				if bd.Summary != "" {
					displayName = p.Name + " — " + bd.Summary
				}
				if bd.Mode != invdomain.PricingFixed {
					unitLabel = "عدد"
				}
			}
		}

		// قیمت صفر = محصول قیمت‌گذاری نشده
		if !unitPrice.IsPositive() {
			return nil, decimal.Zero, decimal.Zero, apperror.New(
				"NO_PRICE",
				fmt.Sprintf("«%s» قیمتی ندارد — با فروشگاه تماس بگیرید", p.Name),
				400)
		}

		// محاسبه
		lineSub := item.Quantity.Mul(unitPrice)
		lineTax := lineSub.Mul(p.TaxRate).Div(decimal.NewFromInt(100)).Round(2)
		lineTotal := lineSub.Add(lineTax)

		lines = append(lines, domain.CustomerOrderLine{
			LineNo:         i + 1,
			ProductID:      p.ProductID,
			ProductName:    displayName,
			ProductCode:    p.Code,
			UnitLabel:      unitLabel,
			Quantity:       item.Quantity,
			UnitPrice:      unitPrice,
			DiscountAmount: decimal.Zero,
			TaxRate:        p.TaxRate,
			LineTotal:      lineTotal,
		})

		subtotal = subtotal.Add(lineSub)
		taxAmount = taxAmount.Add(lineTax)
	}

	return lines, subtotal, taxAmount, nil
}
