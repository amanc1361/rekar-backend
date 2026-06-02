// Package coupon — مدیریت و validation کوپن‌ها
package coupon

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/pricing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type UseCase struct {
	repo domain.Repository
}

func New(repo domain.Repository) *UseCase {
	return &UseCase{repo: repo}
}

func (uc *UseCase) Create(
	ctx context.Context, in *domain.CreateCouponInput,
) (*domain.Coupon, error) {
	if strings.TrimSpace(in.Code) == "" {
		return nil, apperror.New("MISSING_CODE", "کد کوپن الزامی است", 400)
	}
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("MISSING_NAME", "نام کوپن الزامی است", 400)
	}
	if in.DiscountValue.IsNegative() || in.DiscountValue.IsZero() {
		return nil, apperror.New("INVALID_VALUE", "مقدار تخفیف باید مثبت باشد", 400)
	}
	if in.DiscountType == domain.DiscountPercentage {
		if in.DiscountValue.GreaterThan(decimal.NewFromInt(100)) {
			return nil, apperror.New("INVALID_PERCENTAGE",
				"درصد تخفیف نمی‌تواند بیش از ۱۰۰ باشد", 400)
		}
	}
	if in.ValidTo.Before(in.ValidFrom) {
		return nil, apperror.New("INVALID_DATES",
			"تاریخ پایان نمی‌تواند قبل از شروع باشد", 400)
	}
	if in.MinInvoiceAmount.IsNegative() {
		in.MinInvoiceAmount = decimal.Zero
	}
	// uppercase code
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	return uc.repo.CreateCoupon(ctx, in)
}

func (uc *UseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Coupon, error) {
	return uc.repo.GetCoupon(ctx, tenantID, id)
}

func (uc *UseCase) Update(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateCouponInput,
) (*domain.Coupon, error) {
	if in.DiscountValue.IsNegative() || in.DiscountValue.IsZero() {
		return nil, apperror.New("INVALID_VALUE", "مقدار تخفیف باید مثبت باشد", 400)
	}
	if in.ValidTo.Before(in.ValidFrom) {
		return nil, apperror.New("INVALID_DATES",
			"تاریخ پایان نمی‌تواند قبل از شروع باشد", 400)
	}
	return uc.repo.UpdateCoupon(ctx, tenantID, id, in)
}

func (uc *UseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.DeleteCoupon(ctx, tenantID, id)
}

func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, filters domain.CouponFilters,
) ([]*domain.Coupon, error) {
	return uc.repo.ListCoupons(ctx, tenantID, filters)
}

// ════════════════════════════════════════════════════════════════
// Validation — هنگام اعمال کوپن روی فاکتور
// ════════════════════════════════════════════════════════════════

// Validate — چک می‌کند که آیا کوپن قابل استفاده است + مقدار تخفیف
func (uc *UseCase) Validate(
	ctx context.Context, tenantID uuid.UUID,
	code string, customerID uuid.UUID, invoiceAmount decimal.Decimal,
) (*domain.CouponValidationResult, error) {
	res := &domain.CouponValidationResult{}

	c, err := uc.repo.GetCouponByCode(ctx, tenantID, code)
	if err != nil {
		res.Valid = false
		res.ErrorCode = "COUPON_NOT_FOUND"
		res.ErrorMessage = "کوپن یافت نشد"
		return res, nil
	}
	res.Coupon = c

	// چک‌های اعتبار
	if !c.IsActive {
		res.Valid = false
		res.ErrorCode = "COUPON_INACTIVE"
		res.ErrorMessage = "کوپن غیرفعال است"
		return res, nil
	}

	today := time.Now().Truncate(24 * time.Hour)
	if today.Before(c.ValidFrom) {
		res.Valid = false
		res.ErrorCode = "COUPON_NOT_YET_ACTIVE"
		res.ErrorMessage = "هنوز زمان شروع کوپن نرسیده است"
		return res, nil
	}
	if today.After(c.ValidTo) {
		res.Valid = false
		res.ErrorCode = "COUPON_EXPIRED"
		res.ErrorMessage = "کوپن منقضی شده است"
		return res, nil
	}

	if invoiceAmount.LessThan(c.MinInvoiceAmount) {
		res.Valid = false
		res.ErrorCode = "MIN_AMOUNT_NOT_MET"
		res.ErrorMessage = "مبلغ فاکتور کمتر از حداقل لازم برای این کوپن است"
		return res, nil
	}

	// چک max_usage_total
	if c.MaxUsageTotal != nil && c.CurrentUsageCount >= *c.MaxUsageTotal {
		res.Valid = false
		res.ErrorCode = "USAGE_LIMIT_REACHED"
		res.ErrorMessage = "حداکثر تعداد استفاده از این کوپن به پایان رسیده است"
		return res, nil
	}

	// چک max_usage_per_customer
	if customerID != uuid.Nil && c.MaxUsagePerCustomer > 0 {
		used, err := uc.repo.CountCouponUsageByCustomer(ctx, tenantID, c.ID, customerID)
		if err != nil {
			return nil, err
		}
		if used >= c.MaxUsagePerCustomer {
			res.Valid = false
			res.ErrorCode = "CUSTOMER_USAGE_LIMIT"
			res.ErrorMessage = "شما قبلاً از این کوپن استفاده کرده‌اید"
			return res, nil
		}
	}

	// محاسبه تخفیف
	discount := CalculateDiscount(c, invoiceAmount)
	res.CalculatedDiscount = discount
	res.Valid = true
	return res, nil
}

// CalculateDiscount — مقدار تخفیف کوپن را محاسبه می‌کند
func CalculateDiscount(c *domain.Coupon, invoiceAmount decimal.Decimal) decimal.Decimal {
	var discount decimal.Decimal
	switch c.DiscountType {
	case domain.DiscountPercentage:
		discount = invoiceAmount.Mul(c.DiscountValue).Div(decimal.NewFromInt(100))
	case domain.DiscountFixed:
		discount = c.DiscountValue
	}
	// چک max_discount_amount
	if c.MaxDiscountAmount != nil && discount.GreaterThan(*c.MaxDiscountAmount) {
		discount = *c.MaxDiscountAmount
	}
	// نمی‌تواند بیش از خود فاکتور باشد
	if discount.GreaterThan(invoiceAmount) {
		discount = invoiceAmount
	}
	return discount
}

// RecordUsage — هنگام نهایی شدن فاکتور
func (uc *UseCase) RecordUsage(
	ctx context.Context, tenantID, couponID, salesDocID, customerID uuid.UUID,
	discountApplied decimal.Decimal,
) error {
	return uc.repo.RecordCouponUsage(ctx, tenantID, couponID, salesDocID, customerID, discountApplied)
}

// RemoveUsage — هنگام voide یا حذف فاکتور
func (uc *UseCase) RemoveUsage(
	ctx context.Context, tenantID, salesDocID uuid.UUID,
) error {
	return uc.repo.RemoveCouponUsage(ctx, tenantID, salesDocID)
}
