package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── محصول پارامتری: گزینه‌ها و قیمت‌گذاری با الگوی آماده ─────────────
//
// یک مفهوم برای چاپ بنر (عرض×ارتفاع)، پوشاک (رنگ/سایز)، خدمات (ساعت×نرخ)، تولیدی.
// قیمت با «الگوی آماده» (PricingMode) محاسبه می‌شود — نه فرمول آزاد — تا کاربرپسند بماند.

type PricingMode string

const (
	PricingFixed     PricingMode = "fixed"      // قیمت ثابت (رفتار قبلی)
	PricingPerUnit   PricingMode = "per_unit"   // base × گزینه‌ی quantity (ساعت، تعداد)
	PricingPerArea   PricingMode = "per_area"   // base × width × height (بنر، شیشه، کاشی)
	PricingPerLength PricingMode = "per_length" // base × length (پارچه، کابل، پروفیل)
)

func (m PricingMode) IsParametric() bool { return m != "" && m != PricingFixed }

type OptionKind string

const (
	OptionSelect OptionKind = "select" // رنگ، سایز، جنس
	OptionNumber OptionKind = "number" // عرض، ارتفاع، تعداد ساعت
	OptionAddon  OptionKind = "addon"  // لمینت، نصب، طراحی (تیک‌خور)
)

// OptionRole — نقش گزینه‌ی عددی در فرمول قیمت
type OptionRole string

const (
	RoleNone     OptionRole = ""
	RoleWidth    OptionRole = "width"
	RoleHeight   OptionRole = "height"
	RoleLength   OptionRole = "length"
	RoleQuantity OptionRole = "quantity"
)

type PriceDeltaMode string

const (
	DeltaFixed   PriceDeltaMode = "fixed"    // مبلغ ثابت
	DeltaPerBase PriceDeltaMode = "per_base" // per واحد مبنا (مترمربع/ساعت/متر) — همان مبنای محصول
)

type ProductOptionValue struct {
	ID         uuid.UUID
	OptionID   uuid.UUID
	Value      string
	PriceDelta decimal.Decimal
	DeltaMode  PriceDeltaMode
	SortOrder  int
	IsActive   bool
}

type ProductOption struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	ProductID  uuid.UUID
	Key        string
	Label      string
	Kind       OptionKind
	Role       OptionRole
	IsRequired bool
	SortOrder  int
	// number
	MinValue     *decimal.Decimal
	MaxValue     *decimal.Decimal
	StepValue    *decimal.Decimal
	DefaultValue *decimal.Decimal
	UnitLabel    string
	// addon
	AddonPrice     decimal.Decimal
	AddonPriceMode PriceDeltaMode
	// select
	Values    []*ProductOptionValue
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ProductOptionInput — ورودی ذخیره (ReplaceForProduct)
type ProductOptionInput struct {
	Key            string
	Label          string
	Kind           OptionKind
	Role           OptionRole
	IsRequired     bool
	SortOrder      int
	MinValue       *decimal.Decimal
	MaxValue       *decimal.Decimal
	StepValue      *decimal.Decimal
	DefaultValue   *decimal.Decimal
	UnitLabel      string
	AddonPrice     decimal.Decimal
	AddonPriceMode PriceDeltaMode
	Values         []ProductOptionValueInput
}

type ProductOptionValueInput struct {
	Value      string
	PriceDelta decimal.Decimal
	DeltaMode  PriceDeltaMode
	SortOrder  int
}

// ── انتخاب کاربر و محاسبه ────────────────────────────────────────

// OptionSelection — چیزی که کاربر برای یک خط فاکتور انتخاب کرده
type OptionSelection struct {
	Key   string          // کلید گزینه
	Value string          // برای select: مقدار انتخابی؛ برای addon: "1" یعنی تیک‌خورده
	Num   decimal.Decimal // برای number
}

// PriceBreakdown — نتیجه‌ی محاسبه (هم برای فاکتور هم برای نمایش زنده در فروشگاه آنلاین)
type PriceBreakdown struct {
	Mode        PricingMode
	BaseUnits   decimal.Decimal // مبنا: مساحت / طول / تعداد (۱ برای fixed)
	BasePrice   decimal.Decimal // قیمت پایه‌ی محصول per مبنا
	BaseAmount  decimal.Decimal // BasePrice × BaseUnits
	Adjustments []PriceAdjustment
	UnitPrice   decimal.Decimal // قیمت نهایی یک واحد فاکتور (یک بنر، یک ساعت، یک عدد)
	Summary     string          // متن آماده‌ی چاپ: «۲×۳ = ۶ مترمربع · لمینت · نصب»
}

type PriceAdjustment struct {
	Label  string
	Amount decimal.Decimal
}

// ComputePrice — قیمت یک واحد از محصول با گزینه‌های انتخابی.
// pure — بدون DB. همین منطق در فرانت برای نمایش زنده تکرار می‌شود.
// ComputePrice — قیمت محصول پارامتری. base از سرویس حل قیمت (فهرست قیمت)
// می‌آید؛ pp nil یعنی قیمت ثابت.
func ComputePrice(base decimal.Decimal, pp *ParametricPricing, options []*ProductOption, sel []OptionSelection) (*PriceBreakdown, error) {
	mode, unitLabel := PricingFixed, ""
	if pp != nil {
		mode, unitLabel = pp.Mode, pp.UnitLabel
	}
	byKey := map[string]OptionSelection{}
	for _, s := range sel {
		byKey[s.Key] = s
	}
	find := func(role OptionRole) (decimal.Decimal, *ProductOption, bool) {
		for _, o := range options {
			if o.Kind == OptionNumber && o.Role == role {
				if s, ok := byKey[o.Key]; ok {
					return s.Num, o, true
				}
				if o.DefaultValue != nil {
					return *o.DefaultValue, o, true
				}
				return decimal.Zero, o, false
			}
		}
		return decimal.Zero, nil, false
	}

	bd := &PriceBreakdown{Mode: mode, BasePrice: base, BaseUnits: decimal.NewFromInt(1)}
	var parts []string

	switch mode {
	case PricingPerArea:
		w, wo, okW := find(RoleWidth)
		h, ho, okH := find(RoleHeight)
		if !okW || !okH {
			return nil, fmt.Errorf("عرض و ارتفاع لازم است")
		}
		if err := validateNum(wo, w); err != nil {
			return nil, err
		}
		if err := validateNum(ho, h); err != nil {
			return nil, err
		}
		bd.BaseUnits = w.Mul(h)
		parts = append(parts, fmt.Sprintf("%s×%s = %s %s", w.String(), h.String(), bd.BaseUnits.String(), nz(unitLabel, "مترمربع")))
	case PricingPerLength:
		l, lo, ok := find(RoleLength)
		if !ok {
			return nil, fmt.Errorf("طول لازم است")
		}
		if err := validateNum(lo, l); err != nil {
			return nil, err
		}
		bd.BaseUnits = l
		parts = append(parts, fmt.Sprintf("%s %s", l.String(), nz(unitLabel, "متر")))
	case PricingPerUnit:
		q, qo, ok := find(RoleQuantity)
		if !ok {
			return nil, fmt.Errorf("مقدار لازم است")
		}
		if err := validateNum(qo, q); err != nil {
			return nil, err
		}
		bd.BaseUnits = q
		parts = append(parts, fmt.Sprintf("%s %s", q.String(), nz(unitLabel, qo.UnitLabel)))
	default:
		bd.Mode = PricingFixed
	}

	bd.BaseAmount = bd.BasePrice.Mul(bd.BaseUnits)
	total := bd.BaseAmount

	// گزینه‌های انتخابی و افزودنی‌ها — به ترتیب sort_order
	sorted := make([]*ProductOption, len(options))
	copy(sorted, options)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].SortOrder < sorted[j].SortOrder })

	for _, o := range sorted {
		s, has := byKey[o.Key]
		switch o.Kind {
		case OptionSelect:
			if !has || s.Value == "" {
				if o.IsRequired {
					return nil, fmt.Errorf("%s را انتخاب کنید", o.Label)
				}
				continue
			}
			var v *ProductOptionValue
			for _, ov := range o.Values {
				if ov.Value == s.Value && ov.IsActive {
					v = ov
					break
				}
			}
			if v == nil {
				return nil, fmt.Errorf("مقدار «%s» برای %s معتبر نیست", s.Value, o.Label)
			}
			parts = append(parts, o.Label+": "+v.Value)
			if !v.PriceDelta.IsZero() {
				amt := v.PriceDelta
				if v.DeltaMode == DeltaPerBase {
					amt = amt.Mul(bd.BaseUnits)
				}
				bd.Adjustments = append(bd.Adjustments, PriceAdjustment{Label: o.Label + " " + v.Value, Amount: amt})
				total = total.Add(amt)
			}
		case OptionAddon:
			if !has || (s.Value != "1" && s.Value != "true") {
				continue
			}
			amt := o.AddonPrice
			if o.AddonPriceMode == DeltaPerBase {
				amt = amt.Mul(bd.BaseUnits)
			}
			parts = append(parts, o.Label)
			bd.Adjustments = append(bd.Adjustments, PriceAdjustment{Label: o.Label, Amount: amt})
			total = total.Add(amt)
		}
	}

	bd.UnitPrice = total.Round(0)
	bd.Summary = strings.Join(parts, " · ")
	return bd, nil
}

func validateNum(o *ProductOption, v decimal.Decimal) error {
	if o == nil {
		return nil
	}
	if !v.IsPositive() {
		return fmt.Errorf("%s باید بزرگ‌تر از صفر باشد", o.Label)
	}
	if o.MinValue != nil && v.LessThan(*o.MinValue) {
		return fmt.Errorf("%s نباید کمتر از %s باشد", o.Label, o.MinValue.String())
	}
	if o.MaxValue != nil && v.GreaterThan(*o.MaxValue) {
		return fmt.Errorf("%s نباید بیشتر از %s باشد", o.Label, o.MaxValue.String())
	}
	return nil
}

func nz(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}
