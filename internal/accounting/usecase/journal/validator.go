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
//  3. اگر سرفصل required_dimensions دارد، همه‌ی آن‌ها در dimensions ردیف باشند
//  4. dimensions نباید تکراری باشد (DimensionTypeID یکتا در هر ردیف)
//  5. اگر allowed_dimensions ست شده، dimensions ردیف باید زیرمجموعه باشد
//  6. اگر line ارز خارجی دارد، نرخ × مبلغ ≈ ارز پایه (با ۱٪ تلرانس)
func validateLines(
	ctx context.Context,
	accounts domain.AccountRepository,
	dimTypes domain.DimensionTypeRepository,
	tenantID uuid.UUID,
	lines []domain.CreateLineInput,
	skipRequiredDims bool,
) error {
	if len(lines) < 2 {
		return apperror.New("INVALID_LINES", "سند حسابداری باید حداقل ۲ ردیف داشته باشد", 400)
	}

	// dimension type ID → code (برای validation با required_dimensions)
	dimMap := map[uuid.UUID]string{}
	allDims, err := dimTypes.List(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, dt := range allDims {
		dimMap[dt.ID] = dt.Code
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

		// قاعده ۴: dimensions بدون تکرار
		seenDims := map[uuid.UUID]bool{}
		dimCodes := make(map[string]bool, len(line.Dimensions))
		for _, d := range line.Dimensions {
			if seenDims[d.DimensionTypeID] {
				return apperror.New("DUPLICATE_DIMENSION",
					lineErr(idx, "duplicate dimension type"), 400)
			}
			seenDims[d.DimensionTypeID] = true

			code, ok := dimMap[d.DimensionTypeID]
			if !ok {
				return apperror.New("DIMENSION_TYPE_NOT_FOUND",
					lineErr(idx, "dimension type not found"), 400)
			}
			dimCodes[code] = true
		}

		// قاعده ۳: required dimensions
		// سندهای بستن/افتتاحیه از این قاعده معاف‌اند، چون مانده‌ی تجمعی
		// همه‌ی تفصیلی‌ها را یکجا می‌بندند و نمی‌توانند یک تفصیلی مشخص داشته باشند.
		if !skipRequiredDims {
			for _, req := range acc.RequiredDimensions {
				if !dimCodes[req] {
					return apperror.New("MISSING_REQUIRED_DIMENSION",
						lineErr(idx, "missing required dimension: "+req), 400)
				}
			}
		}

		// قاعده ۵: allowed dimensions
		if len(acc.AllowedDimensions) > 0 {
			allowed := map[string]bool{}
			for _, a := range acc.AllowedDimensions {
				allowed[a] = true
			}
			for code := range dimCodes {
				if !allowed[code] {
					return apperror.New("DIMENSION_NOT_ALLOWED",
						lineErr(idx, "dimension not allowed for this account: "+code), 400)
				}
			}
		}

		// قاعده ۶: ارز خارجی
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
