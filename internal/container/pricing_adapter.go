package container

import (
	"context"
	"errors"

	"github.com/google/uuid"
	pricingdomain "github.com/saas-accounting/backend/internal/pricing/domain"
	pricingcoupon "github.com/saas-accounting/backend/internal/pricing/usecase/coupon"
	pricinglist "github.com/saas-accounting/backend/internal/pricing/usecase/pricelist"
	salesdocuments "github.com/saas-accounting/backend/internal/sales/usecase/documents"
	"github.com/shopspring/decimal"
)

// pricingAdapter — interface ای که sales/documents انتظار دارد را به ماژول pricing
// متصل می‌کند. این روش از circular dependency جلوگیری می‌کند: sales به pricing
// مستقیم import نمی‌کند، فقط interface را می‌داند.
type pricingAdapter struct {
	priceListUC *pricinglist.UseCase
	couponUC    *pricingcoupon.UseCase
	repo        pricingdomain.Repository
}

// compile-time assertion که interface را پیاده می‌کند
var _ salesdocuments.PricingIntegration = (*pricingAdapter)(nil)

// ResolvePrice — قیمت یک محصول را از price list محاسبه می‌کند
func (a *pricingAdapter) ResolvePrice(
	ctx context.Context,
	tenantID uuid.UUID,
	priceListID *uuid.UUID,
	productID uuid.UUID,
	basePrice decimal.Decimal,
	quantity decimal.Decimal,
) (decimal.Decimal, error) {
	plID := uuid.Nil
	if priceListID != nil {
		plID = *priceListID
	}
	res, err := a.priceListUC.ResolvePrice(ctx, tenantID, plID, productID, basePrice, quantity)
	if err != nil {
		return basePrice, err // fail-safe: قیمت پایه برگردان
	}
	return res.ResolvedPrice, nil
}

// ValidateCoupon — کوپن را validate می‌کند
func (a *pricingAdapter) ValidateCoupon(
	ctx context.Context,
	tenantID uuid.UUID,
	code string,
	customerID uuid.UUID,
	invoiceAmount decimal.Decimal,
) (*salesdocuments.CouponValidation, error) {
	res, err := a.couponUC.Validate(ctx, tenantID, code, customerID, invoiceAmount)
	if err != nil {
		return nil, err
	}
	if !res.Valid {
		return nil, errors.New(res.ErrorMessage)
	}
	out := &salesdocuments.CouponValidation{
		CouponID:       res.Coupon.ID,
		DiscountType:   string(res.Coupon.DiscountType),
		DiscountValue:  res.Coupon.DiscountValue,
		DiscountAmount: res.CalculatedDiscount,
	}
	if res.Coupon.MaxDiscountAmount != nil {
		out.MaxDiscountAmount = *res.Coupon.MaxDiscountAmount
	}
	return out, nil
}

// CalculateCouponDiscount — مبلغ تخفیف کوپن برای یک baseAmount مشخص
func (a *pricingAdapter) CalculateCouponDiscount(
	ctx context.Context,
	tenantID uuid.UUID,
	couponID uuid.UUID,
	baseAmount decimal.Decimal,
) (decimal.Decimal, error) {
	c, err := a.repo.GetCoupon(ctx, tenantID, couponID)
	if err != nil {
		return decimal.Zero, err
	}
	return pricingcoupon.CalculateDiscount(c, baseAmount), nil
}

// RecordCouponUsage — هنگام confirm فاکتور
func (a *pricingAdapter) RecordCouponUsage(
	ctx context.Context,
	tenantID, couponID, salesDocID, customerID uuid.UUID,
	discountApplied decimal.Decimal,
) error {
	return a.couponUC.RecordUsage(ctx, tenantID, couponID, salesDocID, customerID, discountApplied)
}

// RemoveCouponUsage — هنگام void/delete فاکتور
func (a *pricingAdapter) RemoveCouponUsage(
	ctx context.Context,
	tenantID, salesDocID uuid.UUID,
) error {
	return a.couponUC.RemoveUsage(ctx, tenantID, salesDocID)
}

// GetCustomerPriceList — لیست قیمت پیش‌فرض مشتری (از floating_subs.price_list_id)
func (a *pricingAdapter) GetCustomerPriceList(
	ctx context.Context,
	tenantID, customerID uuid.UUID,
) (*uuid.UUID, error) {
	return a.repo.GetCustomerPriceListID(ctx, tenantID, customerID)
}
