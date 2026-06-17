package reports

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// AccountBalanceUseCase — مانده‌ی یک حساب خاص (برای فرم دریافت/پرداخت)
type AccountBalanceUseCase struct {
	reports domain.ReportRepository
}

func NewAccountBalanceUseCase(reports domain.ReportRepository) *AccountBalanceUseCase {
	return &AccountBalanceUseCase{reports: reports}
}

// AccountBalanceResult — خلاصه‌ی مانده‌ی یک حساب
type AccountBalanceResult struct {
	AccountID     uuid.UUID       `json:"account_id"`
	ClosingDebit  decimal.Decimal `json:"closing_debit"`
	ClosingCredit decimal.Decimal `json:"closing_credit"`
	// مانده‌ی خالص: مثبت = بدهکار، منفی = بستانکار
	NetBalance decimal.Decimal `json:"net_balance"`
	// nature: "debit" (بدهکار) | "credit" (بستانکار) | "zero" (تسویه)
	Nature string `json:"nature"`
}

// Execute — مانده‌ی بسته‌ی یک حساب در یک سال مالی را برمی‌گرداند
func (uc *AccountBalanceUseCase) Execute(
	ctx context.Context,
	filter domain.ReportFilter,
	accountID uuid.UUID,
) (*AccountBalanceResult, error) {
	rows, err := uc.reports.AccountBalances(ctx, filter, &accountID)
	if err != nil {
		return nil, err
	}

	res := &AccountBalanceResult{
		AccountID:     accountID,
		ClosingDebit:  decimal.Zero,
		ClosingCredit: decimal.Zero,
		NetBalance:    decimal.Zero,
		Nature:        "zero",
	}

	// مجموع همه‌ی ردیف‌های مرتبط با این حساب (معمولاً یک ردیف)
	for _, r := range rows {
		res.ClosingDebit = res.ClosingDebit.Add(r.ClosingDebit)
		res.ClosingCredit = res.ClosingCredit.Add(r.ClosingCredit)
	}

	res.NetBalance = res.ClosingDebit.Sub(res.ClosingCredit)
	if res.NetBalance.IsPositive() {
		res.Nature = "debit"
	} else if res.NetBalance.IsNegative() {
		res.Nature = "credit"
	}

	return res, nil
}
