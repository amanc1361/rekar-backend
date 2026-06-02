// Package documents — pricing integration interface
//
// این فایل interface را برای ادغام با ماژول pricing تعریف می‌کند.
// برای جلوگیری از circular dependency، sales به pricing مستقیم import نمی‌کند؛
// بلکه از این interface استفاده می‌کند که در container پیاده می‌شود.
package documents

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PricingIntegration — interface مورد نیاز sales برای دسترسی به pricing
type PricingIntegration interface {
	// ResolvePrice — قیمت یک محصول را از price list استخراج می‌کند.
	// اگر price list خالی یا محصول نبود، قیمت پایه برمی‌گردد.
	ResolvePrice(
		ctx context.Context,
		tenantID uuid.UUID,
		priceListID *uuid.UUID,
		productID uuid.UUID,
		basePrice decimal.Decimal,
		quantity decimal.Decimal,
	) (decimal.Decimal, error)

	// ValidateCoupon — کوپن را به صورت کامل تست می‌کند.
	// خروجی: (couponID اگر معتبر است، نوع، مقدار، خطا یا nil)
	ValidateCoupon(
		ctx context.Context,
		tenantID uuid.UUID,
		code string,
		customerID uuid.UUID,
		invoiceAmount decimal.Decimal,
	) (*CouponValidation, error)

	// CalculateCouponDiscount — مبلغ تخفیف کوپن را محاسبه می‌کند با اعمال max_discount
	CalculateCouponDiscount(
		ctx context.Context,
		tenantID uuid.UUID,
		couponID uuid.UUID,
		baseAmount decimal.Decimal,
	) (decimal.Decimal, error)

	// RecordCouponUsage — یک استفاده ثبت می‌کند (هنگام Confirm)
	RecordCouponUsage(
		ctx context.Context,
		tenantID, couponID, salesDocID, customerID uuid.UUID,
		discountApplied decimal.Decimal,
	) error

	// RemoveCouponUsage — استفاده‌ها را حذف می‌کند (هنگام Void/Delete)
	RemoveCouponUsage(
		ctx context.Context,
		tenantID, salesDocID uuid.UUID,
	) error

	// GetCustomerPriceList — لیست قیمت پیش‌فرض مشتری را برمی‌گرداند (اگر تنظیم شده باشد)
	GetCustomerPriceList(
		ctx context.Context,
		tenantID, customerID uuid.UUID,
	) (*uuid.UUID, error)
}

// CouponValidation — نتیجه‌ی validation کوپن
type CouponValidation struct {
	CouponID          uuid.UUID
	DiscountType      string // "percentage" یا "fixed"
	DiscountValue     decimal.Decimal
	DiscountAmount    decimal.Decimal // مبلغ تخفیف محاسبه‌شده
	MaxDiscountAmount decimal.Decimal // اگر تعریف شده
}
