// Package budget — مدیریت بودجه و کنترل آن
//
// منطق:
//   - هر حساب می‌تواند یک بودجه per fiscal_year داشته باشد (upsert)
//   - بودجه می‌تواند ساده (annual) یا با توزیع ماهانه باشد
//   - گزارش variance با مقایسه actual ←→ budget
//
// نوع بودجه:
//   - soft: فقط راهنمایی (نمایش هشدار در گزارش)
//   - hard: اجباری (در نسخه‌های آینده می‌توان جلوی ثبت سند تجاوزگر را گرفت)

package budget

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type CRUDUseCase struct {
	budgets     domain.BudgetRepository
	accounts    domain.AccountRepository
	fiscalYears domain.FiscalYearRepository
}

func NewCRUDUseCase(
	b domain.BudgetRepository,
	a domain.AccountRepository,
	fy domain.FiscalYearRepository,
) *CRUDUseCase {
	return &CRUDUseCase{budgets: b, accounts: a, fiscalYears: fy}
}

// Upsert — ساخت یا به‌روزرسانی بودجه
func (uc *CRUDUseCase) Upsert(
	ctx context.Context, in *domain.CreateAccountBudgetInput,
) (*domain.AccountBudget, error) {
	// validation
	if in.AnnualBudget.IsNegative() {
		return nil, apperror.New("BUDGET_NEGATIVE", "بودجه نمی‌تواند منفی باشد", 400)
	}

	// چک FY
	fy, err := uc.fiscalYears.GetByID(ctx, in.TenantID, in.FiscalYearID)
	if err != nil {
		return nil, err
	}
	if fy.Status == domain.FYClosed || fy.Status == domain.FYArchived {
		return nil, apperror.New("FY_CLOSED",
			"ویرایش بودجه در سال مالی بسته/بایگانی مجاز نیست", 400)
	}

	// چک account
	acc, err := uc.accounts.GetByID(ctx, in.TenantID, in.AccountID)
	if err != nil {
		return nil, apperror.New("ACCOUNT_NOT_FOUND", "حساب یافت نشد", 400)
	}
	if !acc.IsPostable {
		return nil, apperror.New("ACC_NOT_POSTABLE",
			"بودجه فقط برای حساب‌های قابل ثبت معنا دارد", 400)
	}
	// بودجه‌گذاری معمولاً برای حساب‌های revenue/expense
	if acc.AccountType != domain.AccountTypeRevenue &&
		acc.AccountType != domain.AccountTypeExpense {
		return nil, apperror.New("INVALID_ACCOUNT_TYPE",
			"بودجه فقط برای حساب‌های درآمد/هزینه قابل تعریف است", 400)
	}

	// چک monthly_budget اگر داده شده
	if len(in.MonthlyBudget) > 0 {
		if len(in.MonthlyBudget) != 12 {
			return nil, apperror.New("INVALID_MONTHLY",
				"توزیع ماهانه باید دقیقاً ۱۲ مقدار باشد", 400)
		}
		// مجموع ماهانه نباید با سالانه تفاوت زیاد داشته باشد
		var sum decimal.Decimal
		for _, m := range in.MonthlyBudget {
			if m.IsNegative() {
				return nil, apperror.New("NEGATIVE_MONTHLY",
					"مقادیر ماهانه نمی‌توانند منفی باشند", 400)
			}
			sum = sum.Add(m)
		}
		diff := sum.Sub(in.AnnualBudget).Abs()
		if diff.GreaterThan(decimal.NewFromInt(1)) {
			return nil, apperror.New("MONTHLY_MISMATCH",
				"مجموع توزیع ماهانه باید برابر بودجه سالانه باشد", 400)
		}
	}

	return uc.budgets.Upsert(ctx, in)
}

func (uc *CRUDUseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.AccountBudget, error) {
	return uc.budgets.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Delete(
	ctx context.Context, tenantID, id uuid.UUID,
) error {
	return uc.budgets.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(
	ctx context.Context, tenantID, fyID uuid.UUID,
) ([]*domain.AccountBudget, error) {
	return uc.budgets.ListByFy(ctx, tenantID, fyID)
}

// BulkUpsert — برای import چندتایی
func (uc *CRUDUseCase) BulkUpsert(
	ctx context.Context, inputs []*domain.CreateAccountBudgetInput,
) ([]*domain.AccountBudget, []error) {
	results := make([]*domain.AccountBudget, 0, len(inputs))
	errs := make([]error, 0)
	for _, in := range inputs {
		b, err := uc.Upsert(ctx, in)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		results = append(results, b)
	}
	return results, errs
}

// ── Variance Report ─────────────────────────────────────────

type VarianceInput struct {
	TenantID     uuid.UUID
	FiscalYearID uuid.UUID
	AsOfDate     time.Time
	AccountType  *domain.AccountType // فیلتر اختیاری (revenue/expense)
}

func (uc *CRUDUseCase) VarianceReport(
	ctx context.Context, in VarianceInput,
) (*domain.VarianceReport, error) {
	return uc.budgets.GetVarianceReport(ctx, in.TenantID, in.FiscalYearID, in.AsOfDate, in.AccountType)
}
