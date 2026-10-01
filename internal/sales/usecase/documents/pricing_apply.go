// Package documents — calculator-based document total computation (Phase 1)
//
// این فایل منطق جدید محاسبه‌ی فاکتور را پیاده می‌کند که از calculator canonical
// در ماژول pricing استفاده می‌کند. مزایا:
//   - یک‌جا (canonical) برای منطق pricing/discount/coupon
//   - پشتیبانی از price list، item/doc discount، coupon
//   - allocation proportional مالیات با تخفیف
package documents

import (
	"context"

	"github.com/google/uuid"
	pricingdomain "github.com/saas-accounting/backend/internal/pricing/domain"
	"github.com/saas-accounting/backend/internal/pricing/usecase/calculator"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// applyPricingAndCalculate — هسته‌ی Phase 1
//
// مراحل:
//
//	۱) اگر price list داریم: resolve قیمت پایه برای هر ردیف
//	۲) ساخت ItemInput برای calculator
//	۳) اگر کوپن داریم: validate و آماده‌سازی برای calculator
//	۴) Calculate
//	۵) Mapping نتایج روی doc + lines
//
// خطاها: اگر کوپن نامعتبر است، خطا برمی‌گرداند.
// مهم: usage کوپن در این تابع ثبت نمی‌شود (در Confirm انجام می‌شود).
func (uc *CRUDUseCase) applyPricingAndCalculate(
	ctx context.Context,
	doc *domain.SalesDocument,
	in *domain.CreateSalesDocInput,
) error {
	// ── مرحله ۱: تعیین price list مؤثر ──────────────────────
	// اگر کاربر در input مشخص نکرده، از price list پیش‌فرض مشتری استفاده می‌کنیم
	effectivePriceListID := in.PriceListID
	if effectivePriceListID == nil && uc.pricing != nil {
		customerPL, err := uc.pricing.GetCustomerPriceList(ctx, in.TenantID, in.CustomerID)
		if err == nil && customerPL != nil {
			effectivePriceListID = customerPL
		}
	}
	doc.PriceListID = effectivePriceListID

	// ── مرحله ۲: ساخت items برای calculator با resolve قیمت ─
	items := make([]calculator.ItemInput, 0, len(in.Lines))
	baseUnitPrices := make([]decimal.Decimal, 0, len(in.Lines))
	for _, lineIn := range in.Lines {
		basePrice := lineIn.UnitPrice
		// اگر price list داریم و pricing integration در دسترس است، resolve کن
		if effectivePriceListID != nil && uc.pricing != nil {
			resolved, err := uc.pricing.ResolvePrice(
				ctx, in.TenantID, effectivePriceListID,
				lineIn.ProductID, lineIn.UnitPrice, lineIn.Quantity,
			)
			if err == nil && resolved.IsPositive() {
				basePrice = resolved
			}
		}
		baseUnitPrices = append(baseUnitPrices, basePrice)

		// تعیین نوع تخفیف ردیفی
		var itemDiscType pricingdomain.DiscountType
		switch lineIn.ItemDiscountType {
		case "percentage":
			itemDiscType = pricingdomain.DiscountPercentage
		case "fixed":
			itemDiscType = pricingdomain.DiscountFixed
		}

		items = append(items, calculator.ItemInput{
			ProductID:         lineIn.ProductID.String(),
			BaseUnitPrice:     basePrice,
			Quantity:          lineIn.Quantity,
			ItemDiscountType:  itemDiscType,
			ItemDiscountValue: lineIn.ItemDiscountValue,
			TaxRatePercent:    lineIn.TaxRate,
		})
	}

	// ── مرحله ۳: تخفیف سند ─────────────────────────────────
	var docDiscType pricingdomain.DiscountType
	switch in.DocDiscountType {
	case "percentage":
		docDiscType = pricingdomain.DiscountPercentage
	case "fixed":
		docDiscType = pricingdomain.DiscountFixed
	}

	// ── مرحله ۴: کوپن (اگر هست) ────────────────────────────
	var couponDomain *pricingdomain.Coupon
	var couponID *uuid.UUID
	if in.CouponCode != "" && uc.pricing != nil {
		// محاسبه‌ی subtotal تخمینی برای validation
		// (قبل از calculate دقیقاً نداریم، اما کافی است گروس را پاس بدهیم)
		estimatedAmount := decimal.Zero
		for i, it := range items {
			net := it.BaseUnitPrice
			if it.ItemDiscountValue.IsPositive() {
				disc := computeItemDiscountEstimate(it.BaseUnitPrice, it.ItemDiscountType, it.ItemDiscountValue)
				net = it.BaseUnitPrice.Sub(disc)
			}
			estimatedAmount = estimatedAmount.Add(net.Mul(it.Quantity))
			_ = i
		}

		validation, err := uc.pricing.ValidateCoupon(
			ctx, in.TenantID, in.CouponCode, in.CustomerID, estimatedAmount,
		)
		if err != nil {
			return apperror.New("INVALID_COUPON", "coupon validation failed: "+err.Error(), 400)
		}
		couponID = &validation.CouponID

		// ساخت یک ساختار coupon برای calculator
		couponDomain = &pricingdomain.Coupon{
			ID:            validation.CouponID,
			DiscountType:  pricingdomain.DiscountType(validation.DiscountType),
			DiscountValue: validation.DiscountValue,
		}
		if validation.MaxDiscountAmount.IsPositive() {
			couponDomain.MaxDiscountAmount = &validation.MaxDiscountAmount
		}
	}
	doc.CouponID = couponID

	// ── مرحله ۵: Calculate ─────────────────────────────────
	result := calculator.Calculate(calculator.DocumentInput{
		Items:            items,
		DocDiscountType:  docDiscType,
		DocDiscountValue: in.DocDiscountValue,
		Coupon:           couponDomain,
	})

	// ── مرحله ۶: Map نتیجه روی doc + lines ─────────────────
	doc.Lines = make([]*domain.SalesDocumentLine, 0, len(result.Items))
	for i, ir := range result.Items {
		lineIn := in.Lines[i]
		doc.Lines = append(doc.Lines, &domain.SalesDocumentLine{
			LineNo:    i + 1,
			ProductID: lineIn.ProductID,
			Quantity:  ir.Quantity,
			UnitPrice: ir.BaseUnitPrice, // قیمت نهایی پس از price list
			// legacy fields
			DiscountPct:    decimal.Zero,
			DiscountAmount: ir.LineDiscount, // tot disc on this line (incl. share of doc/coupon)
			TaxRate:        ir.LineTaxRate,
			TaxAmount:      ir.LineTaxAmount,
			LineSubtotal:   ir.LineSubtotal,
			LineTotal:      ir.LineNetTotal.Add(ir.LineTaxAmount),
			Description:    lineIn.Description,
			// new fields
			BaseUnitPrice:      baseUnitPrices[i],
			ItemDiscountType:   lineIn.ItemDiscountType,
			ItemDiscountValue:  lineIn.ItemDiscountValue,
			ItemDiscountAmount: ir.LineDiscount,
			UnitName:           lineIn.UnitName,
			UnitQuantity:       lineIn.UnitQuantity,
			ConversionFactor:   lineIn.ConversionFactor,
			OptionsSnapshot:    lineIn.OptionsSnapshot,
			OptionsSummary:     lineIn.OptionsSummary,
		})
	}

	doc.Subtotal = result.Subtotal
	doc.DocDiscountType = in.DocDiscountType
	doc.DocDiscountValue = in.DocDiscountValue
	doc.DocDiscountAmount = result.DocDiscountAmount
	doc.CouponDiscountAmount = result.CouponDiscountAmount
	doc.TotalDiscountAmount = result.TotalDiscountAmount
	// legacy compatibility
	doc.DiscountAmount = result.TotalDiscountAmount
	doc.OverallDiscount = result.DocDiscountAmount
	doc.TaxAmount = result.TaxAmount
	doc.TotalAmount = result.FinalTotal

	return nil
}

// computeItemDiscountEstimate — تخمین تخفیف per unit برای validation
func computeItemDiscountEstimate(
	basePrice decimal.Decimal,
	discountType pricingdomain.DiscountType,
	discountValue decimal.Decimal,
) decimal.Decimal {
	if !discountValue.IsPositive() {
		return decimal.Zero
	}
	switch discountType {
	case pricingdomain.DiscountPercentage:
		return basePrice.Mul(discountValue).Div(decimal.NewFromInt(100))
	case pricingdomain.DiscountFixed:
		return discountValue
	}
	return decimal.Zero
}
