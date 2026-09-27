package journal

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// validateLines قواعد دامنه روی ردیف‌های یک سند را بررسی می‌کند
//  1. account_id باید postable باشد
//  2. هر ردیف یا debit یا credit (نه هر دو، نه هیچ‌کدام)
//  3. تفصیلی‌ها اختیاری‌اند؛ اگر داده شوند، هر کدام باید روی معین همان
//     ردیف مجاز باشد (وابسته به همان معین، یا نوعش در انواع مجاز معین)
//     و در یک ردیف تکرار نشوند
//  4. اگر line ارز خارجی دارد، نرخ × مبلغ ≈ ارز پایه (با ۱٪ تلرانس)
func validateLines(
	ctx context.Context,
	accounts domain.AccountRepository,
	tafsilis domain.TafsiliRepository,
	tenantID uuid.UUID,
	lines []domain.CreateLineInput,
	opts lineRules,
) error {
	// انواع مجاز هر معین — یک‌بار برای هر معین در این سند
	moenTypes := map[uuid.UUID][]int16{}
	if len(lines) < 2 {
		return apperror.New("INVALID_LINES", "سند حسابداری باید حداقل ۲ ردیف داشته باشد", 400)
	}

	for idx, line := range lines {
		// قاعده ۲
		zeroDeb := line.Debit.IsZero()
		zeroCred := line.Credit.IsZero()
		if zeroDeb == zeroCred {
			return apperror.New("INVALID_LINE",
				lineErr(idx, "must have either debit OR credit (not both, not zero)"), 400)
		}

		// قاعده ۱: account postable
		acc, err := accounts.GetByID(ctx, tenantID, line.AccountID)
		if err != nil {
			return apperror.New("ACCOUNT_NOT_FOUND",
				lineErr(idx, "account not found"), 400)
		}
		if !acc.IsPostable {
			return apperror.New("ACCOUNT_NOT_POSTABLE",
				lineErr(idx, "account is not postable (must be a leaf account)"), 400)
		}
		if !acc.IsActive {
			return apperror.New("ACCOUNT_INACTIVE",
				lineErr(idx, "account is not active"), 400)
		}

		// قاعده ۳: تفصیلی‌ها
		seen := make(map[uuid.UUID]bool, len(line.TafsiliIDs))
		for _, id := range line.TafsiliIDs {
			if seen[id] {
				return apperror.New("DUPLICATE_TAFSILI",
					lineErr(idx, "یک تفصیلی دو بار در این ردیف آمده است"), 400)
			}
			seen[id] = true
		}
		if !opts.System {
			// مجاز بودن روی معین + حداکثر یکی از هر نوع
			typesByID, err := tafsilis.AccessibleTypes(ctx, tenantID, line.AccountID, line.TafsiliIDs)
			if err != nil {
				return err
			}
			perType := map[int16]bool{}
			for _, id := range line.TafsiliIDs {
				t, ok := typesByID[id]
				if !ok {
					return apperror.New("TAFSILI_NOT_ALLOWED",
						lineErr(idx, "تفصیلی انتخاب‌شده روی این معین مجاز نیست یا غیرفعال است"), 400)
				}
				if perType[t] {
					return apperror.New("TAFSILI_TYPE_REPEATED",
						lineErr(idx, "از هر نوع تفصیلی حداکثر یکی در هر ردیف مجاز است"), 400)
				}
				perType[t] = true
			}
			// سند دستی: اگر معین نوع تفصیلی دارد، دست‌کم یک تفصیلی از همان انواع
			if opts.RequireTafsili {
				types, ok := moenTypes[line.AccountID]
				if !ok {
					if types, err = tafsilis.MoenTypes(ctx, tenantID, line.AccountID); err != nil {
						return err
					}
					moenTypes[line.AccountID] = types
				}
				if len(types) > 0 {
					has := false
					for _, t := range types {
						if perType[t] {
							has = true
							break
						}
					}
					if !has {
						return apperror.New("TAFSILI_REQUIRED",
							lineErr(idx, "این معین تفصیلی دارد؛ انتخاب یک تفصیلی از انواع مجاز آن الزامی است"), 400)
					}
				}
			}
		}

		// قاعده ۴: ارز خارجی
		if line.CurrencyCode != "" && line.CurrencyCode != "IRR" {
			if line.FCAmount.IsZero() || line.ExchangeRate.IsZero() {
				return apperror.New("INVALID_FC",
					lineErr(idx, "foreign currency requires fc_amount and exchange_rate"), 400)
			}
			// چک: ارز پایه باید ≈ fc × rate باشد (با ۱٪ تلرانس به خاطر گرد کردن)
			expected := line.FCAmount.Mul(line.ExchangeRate)
			actual := line.Debit.Add(line.Credit)
			tolerance := expected.Mul(decimal.NewFromFloat(0.01))
			if expected.Sub(actual).Abs().GreaterThan(tolerance) {
				return apperror.New("FC_AMOUNT_MISMATCH",
					lineErr(idx, "fc_amount × exchange_rate does not match base amount"), 400)
			}
		}
	}

	return nil
}

func lineErr(idx int, msg string) string {
	return "line " + intToStr(idx+1) + ": " + msg
}

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		digits = append([]byte{'-'}, digits...)
	}
	return string(digits)
}

// lineRules — قواعد تفصیلی بسته به منبع سند:
//
//	دستی، کپی           → Require (اجباری اگر معین نوع دارد) + قواعد عادی
//	خودکار ماژول‌ها       → قواعد عادی (مجاز بودن، یکی از هر نوع)؛ اجباری نیست
//	                        تا هر ماژول هنگام اتصالش به تفصیلی آن را بگیرد
//	معکوس، تجمیعی،
//	اختتامیه،
//	افتتاحیه             → System: قرینه/انتقال ردیف‌های ثبت‌شده؛ بدون بررسی
type lineRules struct {
	System         bool
	RequireTafsili bool
}

// rulesFor — قواعد تفصیلی برای منبع سند
func rulesFor(src domain.JournalSource) lineRules {
	switch src {
	case domain.SourceClosing, domain.SourceOpening, domain.SourceReversal, domain.SourceAggregated:
		return lineRules{System: true}
	case domain.SourceManual, domain.SourceCopy:
		return lineRules{RequireTafsili: true}
	}
	return lineRules{}
}
