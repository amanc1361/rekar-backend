package pos

// کنترل‌های سمت سرور صندوق: قیمت از فهرست قیمت صندوق (تغییر فقط با مجوز)، سقف تخفیف صندوق (بیش از آن فقط با مجوز)،
// سابقه‌ی تغییرها. پیش‌نمایش مبلغ و ثبت فروش هر دو از enforce می‌گذرند.

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/store/invoicing"
)

const (
	PermPriceOverride    = "store:pos:price_override"
	PermDiscountOverride = "store:pos:discount_override"
	PermReturn           = "store:pos:return"
)

func can(ctx context.Context, perm string) bool {
	return contextkey.IsOwner(ctx) || contextkey.HasPermission(ctx, perm)
}

// override — یک تغییر ثبت‌شدنی (قیمت یک ردیف یا تخفیف کل)
type override struct {
	Kind      string
	VariantID *uuid.UUID
	List      decimal.Decimal
	Applied   decimal.Decimal
}

var hundred = decimal.NewFromInt(100)

// listPrice — قیمت گونه در فهرست قیمت صندوق (خالی = پیش‌فرض) برای واحد ردیف: قیمت همان واحد، وگرنه قیمت واحد اصلی × ضریب
func (s *Service) listPrice(ctx context.Context, tenantID uuid.UUID, reg *Register, variantID uuid.UUID, unitID *uuid.UUID) (*decimal.Decimal, error) {
	const pl = `JOIN price_lists pl ON pl.id = vp.price_list_id AND pl.is_active AND pl.tenant_id = $1
	   AND (($2::uuid IS NULL AND pl.is_default) OR pl.id = $2::uuid)`
	const active = ` AND vp.is_active AND (vp.start_date IS NULL OR vp.start_date <= CURRENT_DATE) AND (vp.end_date IS NULL OR vp.end_date >= CURRENT_DATE)
	 ORDER BY vp.start_date DESC NULLS LAST LIMIT 1`
	// واحد فرعی؟ (product_units با واحد ردیف که اصلی نیست)
	var puID *uuid.UUID
	var factor decimal.Decimal
	if unitID != nil {
		var id uuid.UUID
		var base bool
		err := s.db.QueryRow(ctx, `SELECT pu.id, pu.conversion_factor, pu.is_base FROM product_units pu JOIN product_variants v ON v.product_id = pu.product_id
		      WHERE v.id = $1 AND pu.unit_id = $2 AND pu.is_active`, variantID, *unitID).Scan(&id, &factor, &base)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil && !base {
			puID = &id
		}
	}
	var p decimal.Decimal
	if puID != nil {
		err := s.db.QueryRow(ctx, `SELECT vp.price FROM product_variant_prices vp `+pl+` WHERE vp.variant_id = $3 AND vp.product_unit_id = $4`+active,
			tenantID, reg.PriceListID, variantID, *puID).Scan(&p)
		if err == nil {
			return &p, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	err := s.db.QueryRow(ctx, `SELECT vp.price FROM product_variant_prices vp `+pl+`
	      LEFT JOIN product_units pu ON pu.id = vp.product_unit_id
	     WHERE vp.variant_id = $3 AND (vp.product_unit_id IS NULL OR pu.is_base)`+active, tenantID, reg.PriceListID, variantID).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if puID != nil && factor.IsPositive() {
		p = p.Mul(factor)
	}
	return &p, nil
}

// enforce — ردیف‌ها با قیمت فهرست؛ قیمت متفاوت/کالای بی‌قیمت فقط با مجوز؛ تخفیف کل (ردیف‌ها + فاکتور) تا سقف صندوق یا با مجوز
func (s *Service) enforce(ctx context.Context, tenantID uuid.UUID, reg *Register, lines []invoicing.LineInput, invoiceDiscount decimal.Decimal) ([]invoicing.LineInput, []override, error) {
	out := make([]invoicing.LineInput, len(lines))
	var ovs []override
	listGross, discount := decimal.Zero, invoiceDiscount
	for i, l := range lines {
		if l.LineType != invoicing.LineGoods || l.VariantID == nil {
			return nil, nil, rule("POS_LINE", "در صندوق فقط کالا فروخته می‌شود")
		}
		if !l.Quantity.IsPositive() || l.UnitPrice.IsNegative() || l.DiscountAmount.IsNegative() || l.DiscountPercent.IsNegative() || l.DiscountPercent.GreaterThan(hundred) {
			return nil, nil, rule("POS_LINE", "مقدار، قیمت یا تخفیف ردیف نامعتبر است")
		}
		lp, err := s.listPrice(ctx, tenantID, reg, *l.VariantID, l.UnitID)
		if err != nil {
			return nil, nil, err
		}
		switch {
		case lp == nil:
			if !can(ctx, PermPriceOverride) {
				return nil, nil, rule("POS_NO_PRICE", "این کالا در فهرست قیمت صندوق قیمت ندارد")
			}
			ovs = append(ovs, override{Kind: "price", VariantID: l.VariantID, List: decimal.Zero, Applied: l.UnitPrice})
			listGross = listGross.Add(l.UnitPrice.Mul(l.Quantity))
		case !l.UnitPrice.Equal(*lp):
			if !can(ctx, PermPriceOverride) {
				return nil, nil, rule("POS_PRICE_CHANGED", fmt.Sprintf("قیمت کالا در فهرست قیمت %s است؛ تغییر قیمت در صندوق مجوز می‌خواهد", lp.StringFixed(0)))
			}
			ovs = append(ovs, override{Kind: "price", VariantID: l.VariantID, List: *lp, Applied: l.UnitPrice})
			listGross = listGross.Add(lp.Mul(l.Quantity))
		default:
			listGross = listGross.Add(lp.Mul(l.Quantity))
		}
		gross := l.UnitPrice.Mul(l.Quantity)
		if l.DiscountMode == invoicing.DiscountByPercent {
			discount = discount.Add(gross.Mul(l.DiscountPercent).Div(hundred))
		} else {
			if l.DiscountAmount.GreaterThan(gross) {
				return nil, nil, rule("POS_LINE", "تخفیف ردیف از مبلغ آن بیشتر است")
			}
			discount = discount.Add(l.DiscountAmount)
		}
		out[i] = l
	}
	if discount.IsPositive() && listGross.IsPositive() {
		pct := discount.Mul(hundred).Div(listGross)
		if pct.GreaterThan(reg.MaxDiscountPercent) {
			if !can(ctx, PermDiscountOverride) {
				return nil, nil, rule("POS_DISCOUNT_LIMIT", fmt.Sprintf("تخفیف (%s٪) از سقف تخفیف این صندوق (%s٪) بیشتر است", pct.StringFixed(1), reg.MaxDiscountPercent.StringFixed(1)))
			}
			ovs = append(ovs, override{Kind: "discount", List: listGross, Applied: discount})
		}
	}
	return out, ovs, nil
}

// logOverrides — سابقه‌ی تغییر قیمت و تخفیف بیش از سقف (پس از ثبت موفق فروش)
func (s *Service) logOverrides(ctx context.Context, tenantID, userID uuid.UUID, reg *Register, shiftID, reqID uuid.UUID, ovs []override, reason string) {
	var done bool
	if s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pos_overrides WHERE tenant_id = $1 AND request_id = $2)`, tenantID, reqID).Scan(&done) == nil && done {
		return // تکرار همان درخواست
	}
	for _, o := range ovs {
		_, _ = s.db.Exec(ctx, `INSERT INTO pos_overrides (tenant_id, register_id, shift_id, request_id, user_id, kind, variant_id, list_amount, applied, reason)
		      VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, tenantID, reg.ID, shiftID, reqID, userID, o.Kind, o.VariantID, o.List, o.Applied, reason)
	}
}
