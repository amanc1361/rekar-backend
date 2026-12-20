package domain

import (
	"fmt"
	"strings"
)

// NormalizeCostBasis provides a single decimal calculation for every entry path.
// This is an operational wage/cost basis, not a personnel or payroll subsystem.
func (in *AddProductionCostInput) NormalizeCostBasis() error {
	if in.CalculationBasis == "" {
		in.CalculationBasis = "amount"
	}
	in.WorkLabel = strings.TrimSpace(in.WorkLabel)
	if len(in.WorkLabel) > 200 {
		return fmt.Errorf("شرح نیروی اجرایی یا گروه حداکثر ۲۰۰ حرف است")
	}
	switch in.CalculationBasis {
	case "amount":
		if !in.BasisQuantity.IsZero() || !in.UnitRate.IsZero() {
			return fmt.Errorf("برای مبلغ مستقیم، تعداد و فی مبنا را وارد نکنید")
		}
	case "hours", "units":
		if !in.BasisQuantity.IsPositive() || !in.UnitRate.IsPositive() || !in.BasisQuantity.Equal(in.BasisQuantity.Round(4)) || !in.UnitRate.Equal(in.UnitRate.Round(4)) {
			return fmt.Errorf("ساعت/تعداد و فی باید مثبت و حداکثر چهار رقم اعشار باشند")
		}
		calculated := in.BasisQuantity.Mul(in.UnitRate).Round(2)
		if !in.Amount.IsZero() && !in.Amount.Equal(calculated) {
			return fmt.Errorf("مبلغ با حاصل تعداد یا ساعت ضرب‌در فی هم‌خوانی ندارد")
		}
		in.Amount = calculated
	default:
		return fmt.Errorf("مبنای محاسبه هزینه معتبر نیست")
	}
	return nil
}
