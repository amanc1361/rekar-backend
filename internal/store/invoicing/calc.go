package invoicing

import (
	"github.com/shopspring/decimal"
)

// ═══════════════════════════════════════════════════════════════════════
// محاسبات فاکتور خرید — تنها منبع حقیقت مبالغ (سرور). فرانت فقط پیش‌نمایش می‌دهد.
// همه‌ی مبالغ decimal و به ریال کامل گرد می‌شوند.
//
//   ناخالص ردیف    = مقدار × فی
//   تخفیف ردیف     = درصد × ناخالص  یا  مبلغ (درصد از آن محاسبه می‌شود)
//   خالص ردیف      = ناخالص − تخفیف
//   اضافه/کسر درصدی = درصد × جمع خالص ردیف‌ها
//   سهم ردیف از (اضافات − کسورات) به نسبت خالص ردیف (باقی‌مانده‌ی گرد کردن به ردیف آخر)
//   مالیات ردیف    = (خالص + سهم) × نرخ   (فقط اگر محاسبه‌ی مالیات روشن است)
//   مبلغ نهایی     = جمع خالص + اضافات − کسورات + مالیات
// ═══════════════════════════════════════════════════════════════════════

var (
	hundred = decimal.NewFromInt(100)
	zero    = decimal.Zero
)

func money(d decimal.Decimal) decimal.Decimal { return d.Round(0) }
func moneyAt(d decimal.Decimal, precision int32) decimal.Decimal {
	if precision <= 0 {
		return money(d)
	}
	return d.Truncate(precision)
}

type DiscountMode string

const (
	DiscountByPercent DiscountMode = "percent"
	DiscountByAmount  DiscountMode = "amount"
)

// CalcLine — ورودی محاسبه‌ی یک ردیف
type CalcLine struct {
	Goods           bool
	Quantity        decimal.Decimal
	UnitPrice       decimal.Decimal
	DiscountMode    DiscountMode
	DiscountPercent decimal.Decimal
	DiscountAmount  decimal.Decimal
	VATRate         decimal.Decimal // درصد
}

// LineResult — خروجی محاسبه‌ی یک ردیف
type LineResult struct {
	Gross, DiscountPercent, DiscountAmount, Net, Allocated, VAT decimal.Decimal
}

type ChargeKind string

const (
	Addition  ChargeKind = "addition"
	Deduction ChargeKind = "deduction"
)

type CalcType string

const (
	Percentage CalcType = "percentage"
	Fixed      CalcType = "fixed"
)

type CalcCharge struct {
	Kind     ChargeKind
	CalcType CalcType
	Percent  decimal.Decimal
	Amount   decimal.Decimal
}

// Totals — جمع‌ها و مبالغ سند حسابداری
type Totals struct {
	Lines      []LineResult
	Charges    []decimal.Decimal // مبلغ نهایی هر اضافه/کسر
	Gross      decimal.Decimal
	Discount   decimal.Decimal
	LinesNet   decimal.Decimal
	Additions  decimal.Decimal
	Deductions decimal.Decimal
	VAT        decimal.Decimal
	Final      decimal.Decimal
	// برای موتور سند
	GoodsAmount    decimal.Decimal
	ServicesAmount decimal.Decimal
}

// Calculate — محاسبه‌ی کامل؛ خطای قاعده‌ای با پیام فارسی (اعتبارسنجی نهایی مقادیر)
func Calculate(lines []CalcLine, charges []CalcCharge, vatEnabled bool) (*Totals, error) {
	return CalculateAtPrecision(lines, charges, vatEnabled, 0)
}

// CalculateAtPrecision keeps sale amounts at the precision accepted by the tax payload.
func CalculateAtPrecision(lines []CalcLine, charges []CalcCharge, vatEnabled bool, precision int32) (*Totals, error) {
	t := &Totals{}
	for i, l := range lines {
		r := LineResult{Gross: moneyAt(l.Quantity.Mul(l.UnitPrice), precision)}
		switch l.DiscountMode {
		case DiscountByPercent:
			if l.DiscountPercent.IsNegative() || l.DiscountPercent.GreaterThan(hundred) {
				return nil, LineErr(i, "درصد تخفیف باید بین ۰ تا ۱۰۰ باشد")
			}
			r.DiscountPercent = l.DiscountPercent
			r.DiscountAmount = moneyAt(r.Gross.Mul(l.DiscountPercent).Div(hundred), precision)
		default:
			if l.DiscountAmount.IsNegative() {
				return nil, LineErr(i, "مبلغ تخفیف نمی‌تواند منفی باشد")
			}
			r.DiscountAmount = moneyAt(l.DiscountAmount, precision)
			if r.DiscountAmount.GreaterThan(r.Gross) {
				return nil, LineErr(i, "تخفیف ردیف از مبلغ ناخالص آن بیشتر است")
			}
			if r.Gross.IsPositive() {
				r.DiscountPercent = r.DiscountAmount.Mul(hundred).Div(r.Gross).Round(4)
			}
		}
		r.Net = r.Gross.Sub(r.DiscountAmount)
		t.Gross, t.Discount, t.LinesNet = t.Gross.Add(r.Gross), t.Discount.Add(r.DiscountAmount), t.LinesNet.Add(r.Net)
		t.Lines = append(t.Lines, r)
	}
	for i, c := range charges {
		var amt decimal.Decimal
		switch c.CalcType {
		case Percentage:
			if !c.Percent.IsPositive() || c.Percent.GreaterThan(hundred) {
				return nil, ChargeErr(c.Kind, i, "درصد باید بیشتر از ۰ و حداکثر ۱۰۰ باشد")
			}
			amt = moneyAt(t.LinesNet.Mul(c.Percent).Div(hundred), precision)
		case Fixed:
			if !c.Amount.IsPositive() {
				return nil, ChargeErr(c.Kind, i, "مبلغ باید بیشتر از صفر باشد")
			}
			amt = moneyAt(c.Amount, precision)
		default:
			return nil, ChargeErr(c.Kind, i, "نوع محاسبه باید درصدی یا مبلغ ثابت باشد")
		}
		t.Charges = append(t.Charges, amt)
		if c.Kind == Addition {
			t.Additions = t.Additions.Add(amt)
		} else {
			t.Deductions = t.Deductions.Add(amt)
		}
	}
	netCharge := t.Additions.Sub(t.Deductions)
	if t.LinesNet.Add(netCharge).IsNegative() {
		return nil, RuleErr("PURCHASE_DEDUCTIONS_TOO_LARGE", "جمع کسورات از جمع خالص ردیف‌ها و اضافات بیشتر است")
	}
	// سرشکن کردن (اضافات − کسورات) به نسبت خالص ردیف‌ها؛ پایه‌ی صفر ← سهم برابر
	if !netCharge.IsZero() && len(t.Lines) > 0 {
		remaining := netCharge
		count := decimal.NewFromInt(int64(len(t.Lines)))
		for i := range t.Lines {
			var share decimal.Decimal
			switch {
			case i == len(t.Lines)-1:
				share = remaining
			case t.LinesNet.IsZero():
				share = moneyAt(netCharge.Div(count), precision)
			default:
				share = moneyAt(netCharge.Mul(t.Lines[i].Net).Div(t.LinesNet), precision)
			}
			t.Lines[i].Allocated = share
			remaining = remaining.Sub(share)
		}
	}
	for i := range t.Lines {
		base := t.Lines[i].Net.Add(t.Lines[i].Allocated)
		if vatEnabled {
			t.Lines[i].VAT = moneyAt(base.Mul(lines[i].VATRate).Div(hundred), precision)
		}
		t.VAT = t.VAT.Add(t.Lines[i].VAT)
		if lines[i].Goods {
			t.GoodsAmount = t.GoodsAmount.Add(base)
		} else {
			t.ServicesAmount = t.ServicesAmount.Add(base)
		}
	}
	t.Final = t.LinesNet.Add(t.Additions).Sub(t.Deductions).Add(t.VAT)
	return t, nil
}

// UnitCost — بهای هر واحد برای رسید انبار (خالص ردیف + سهم اضافات/کسورات، بدون مالیات)
func (r LineResult) UnitCost(quantity decimal.Decimal) decimal.Decimal {
	if !quantity.IsPositive() {
		return zero
	}
	return r.Net.Add(r.Allocated).Div(quantity).Round(4)
}
