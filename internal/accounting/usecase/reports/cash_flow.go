// Package reports — Cash Flow Statement
//
// صورت جریان وجوه نقد (Cash Flow Statement) — سومین صورت مالی اصلی
// طبق استاندارد ۲ حسابداری ایران و IFRS.
//
// منطق محاسبه:
//   ۱. تشخیص حساب‌های نقد (is_cash = true) و محاسبه مانده ابتدا/پایان دوره
//   ۲. تحلیل تغییرات در سایر حساب‌ها به تفکیک activity (operating/investing/financing)
//   ۳. مجموع تغییرات = تغییر خالص نقد (که باید با CashAtEnd-CashAtBeginning برابر باشد)
//
// روش غیرمستقیم (پیش‌فرض):
//   - سود/زیان خالص دوره
//   + تعدیلات غیرنقدی (استهلاک، ذخایر)
//   + تغییرات حساب‌های جاری
//   = جریان نقد عملیاتی
//
//   + جریان سرمایه‌گذاری (تغییرات دارایی‌های ثابت/بلندمدت)
//   + جریان تأمین مالی (تغییرات تسهیلات/سرمایه)
//
// روش مستقیم: بر اساس تحلیل مستقیم cash flows از دفتر حساب‌های نقد

package reports

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type CashFlowUseCase struct {
	reports  domain.ReportRepository
	accounts domain.AccountRepository
}

func NewCashFlowUseCase(
	reports domain.ReportRepository,
	accounts domain.AccountRepository,
) *CashFlowUseCase {
	return &CashFlowUseCase{reports: reports, accounts: accounts}
}

type CashFlowInput struct {
	TenantID     uuid.UUID
	FiscalYearID uuid.UUID
	FromDate     time.Time
	ToDate       time.Time
	Method       domain.CashFlowMethod // direct | indirect
}

func (uc *CashFlowUseCase) Execute(
	ctx context.Context, in CashFlowInput,
) (*domain.CashFlowReport, error) {
	if in.ToDate.Before(in.FromDate) {
		return nil, apperror.New("INVALID_RANGE", "بازه تاریخ نامعتبر", 400)
	}
	if in.Method == "" {
		in.Method = domain.CashFlowMethodIndirect
	}

	report := &domain.CashFlowReport{
		Method:   in.Method,
		FromDate: in.FromDate,
		ToDate:   in.ToDate,
	}

	// ۱) محاسبه مانده وجه نقد ابتدا و پایان دوره
	cashStart, cashEnd, err := uc.calculateCashBalances(ctx, in)
	if err != nil {
		return nil, err
	}
	report.CashAtBeginning = cashStart
	report.CashAtEnd = cashEnd
	report.CalculatedNetChange = cashEnd.Sub(cashStart)

	// ۲) محاسبه به روش مناسب
	if in.Method == domain.CashFlowMethodIndirect {
		if err := uc.buildIndirect(ctx, in, report); err != nil {
			return nil, err
		}
	} else {
		if err := uc.buildDirect(ctx, in, report); err != nil {
			return nil, err
		}
	}

	// ۳) جمع نهایی + بررسی موازنه
	report.NetCashChange = decimal.Zero
	if report.Operating != nil {
		report.NetCashChange = report.NetCashChange.Add(report.Operating.Subtotal)
	}
	if report.Investing != nil {
		report.NetCashChange = report.NetCashChange.Add(report.Investing.Subtotal)
	}
	if report.Financing != nil {
		report.NetCashChange = report.NetCashChange.Add(report.Financing.Subtotal)
	}

	report.Difference = report.NetCashChange.Sub(report.CalculatedNetChange)
	// اختلاف کمتر از یک ریال را موازنه می‌گیریم
	report.IsBalanced = report.Difference.Abs().LessThan(decimal.NewFromInt(1))

	return report, nil
}

// ── Cash balance helpers ─────────────────────────────────────────

func (uc *CashFlowUseCase) calculateCashBalances(
	ctx context.Context, in CashFlowInput,
) (start, end decimal.Decimal, err error) {
	// دریافت همه حساب‌ها برای پیدا کردن cash accounts
	allAccounts, err := uc.accounts.List(ctx, in.TenantID, domain.AccountFilter{})
	if err != nil {
		return decimal.Zero, decimal.Zero, err
	}

	cashAccountIDs := map[uuid.UUID]bool{}
	for _, a := range allAccounts {
		if a.IsCash {
			cashAccountIDs[a.ID] = true
		}
	}

	if len(cashAccountIDs) == 0 {
		// هیچ حساب نقدی نشانه‌گذاری نشده است
		return decimal.Zero, decimal.Zero, nil
	}

	// محاسبه مانده ابتدای دوره (مجموع تا قبل از from_date)
	// و مانده پایان دوره (تا to_date)
	beforeFrom := in.FromDate
	rowsStart, err := uc.reports.AccountBalances(ctx, domain.ReportFilter{
		TenantID: in.TenantID, FiscalYearID: in.FiscalYearID,
		ToDate: &beforeFrom, IncludeNonFinal: false,
	}, nil)
	if err != nil {
		return decimal.Zero, decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	for _, r := range rowsStart {
		if !cashAccountIDs[r.AccountID] {
			continue
		}
		// مانده نقد = debit - credit (طبیعت asset)
		balance := r.OpeningDebit.Add(r.PeriodDebit).Sub(r.OpeningCredit.Add(r.PeriodCredit))
		start = start.Add(balance)
	}

	rowsEnd, err := uc.reports.AccountBalances(ctx, domain.ReportFilter{
		TenantID: in.TenantID, FiscalYearID: in.FiscalYearID,
		ToDate: &in.ToDate, IncludeNonFinal: false,
	}, nil)
	if err != nil {
		return decimal.Zero, decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	for _, r := range rowsEnd {
		if !cashAccountIDs[r.AccountID] {
			continue
		}
		balance := r.OpeningDebit.Add(r.PeriodDebit).Sub(r.OpeningCredit.Add(r.PeriodCredit))
		end = end.Add(balance)
	}

	return start, end, nil
}

// ── Indirect Method ──────────────────────────────────────────────

func (uc *CashFlowUseCase) buildIndirect(
	ctx context.Context, in CashFlowInput, report *domain.CashFlowReport,
) error {
	// همه حساب‌ها را دریافت کن
	allAccounts, err := uc.accounts.List(ctx, in.TenantID, domain.AccountFilter{})
	if err != nil {
		return err
	}

	// دریافت مانده‌های دوره برای محاسبه تغییرات
	rows, err := uc.reports.AccountBalances(ctx, domain.ReportFilter{
		TenantID: in.TenantID, FiscalYearID: in.FiscalYearID,
		FromDate: &in.FromDate, ToDate: &in.ToDate, IncludeNonFinal: false,
	}, nil)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// نگاشت account_id → account برای دسترسی به cash_flow_category
	accMap := map[uuid.UUID]*domain.LedgerAccount{}
	for _, a := range allAccounts {
		accMap[a.ID] = a
	}

	// محاسبه سود/زیان خالص دوره (مجموع تغییرات revenue - expense)
	netIncome := decimal.Zero
	for _, r := range rows {
		if !r.AccountType.IsIncomeStatement() {
			continue
		}
		// تغییر دوره
		change := r.PeriodCredit.Sub(r.PeriodDebit) // credit-balance = revenue
		if r.AccountType == domain.AccountTypeExpense {
			change = r.PeriodDebit.Sub(r.PeriodCredit).Neg() // expense reduces income
		}
		netIncome = netIncome.Add(change)
	}

	// ── Operating Section ───────────────────────────────────
	operating := &domain.CashFlowSection{
		Category: domain.CFOperating,
		Title:    "جریان وجوه نقد ناشی از فعالیت‌های عملیاتی",
		Lines:    []*domain.CashFlowLine{},
	}
	operating.Lines = append(operating.Lines, &domain.CashFlowLine{
		Label:      "سود (زیان) خالص دوره",
		Amount:     netIncome,
		IsNegative: netIncome.IsNegative(),
	})

	// تعدیلات (تغییرات حساب‌های جاری به جز نقد)
	operatingChange := uc.aggregateChanges(rows, accMap, domain.CFOperating)
	for _, l := range operatingChange {
		operating.Lines = append(operating.Lines, l)
	}

	operating.Subtotal = netIncome
	for _, l := range operatingChange {
		operating.Subtotal = operating.Subtotal.Add(l.Amount)
	}
	operating.Lines = append(operating.Lines, &domain.CashFlowLine{
		Label:      "جمع جریان وجوه نقد عملیاتی",
		Amount:     operating.Subtotal,
		IsSubtotal: true,
		IsNegative: operating.Subtotal.IsNegative(),
	})

	// ── Investing Section ───────────────────────────────────
	investingLines := uc.aggregateChanges(rows, accMap, domain.CFInvesting)
	investing := &domain.CashFlowSection{
		Category: domain.CFInvesting,
		Title:    "جریان وجوه نقد ناشی از فعالیت‌های سرمایه‌گذاری",
		Lines:    investingLines,
	}
	for _, l := range investingLines {
		investing.Subtotal = investing.Subtotal.Add(l.Amount)
	}
	investing.Lines = append(investing.Lines, &domain.CashFlowLine{
		Label:      "جمع جریان وجوه نقد سرمایه‌گذاری",
		Amount:     investing.Subtotal,
		IsSubtotal: true,
		IsNegative: investing.Subtotal.IsNegative(),
	})

	// ── Financing Section ───────────────────────────────────
	financingLines := uc.aggregateChanges(rows, accMap, domain.CFFinancing)
	financing := &domain.CashFlowSection{
		Category: domain.CFFinancing,
		Title:    "جریان وجوه نقد ناشی از فعالیت‌های تأمین مالی",
		Lines:    financingLines,
	}
	for _, l := range financingLines {
		financing.Subtotal = financing.Subtotal.Add(l.Amount)
	}
	financing.Lines = append(financing.Lines, &domain.CashFlowLine{
		Label:      "جمع جریان وجوه نقد تأمین مالی",
		Amount:     financing.Subtotal,
		IsSubtotal: true,
		IsNegative: financing.Subtotal.IsNegative(),
	})

	report.Operating = operating
	report.Investing = investing
	report.Financing = financing
	return nil
}

// aggregateChanges تجمیع تغییرات حساب‌های یک دسته
// منطق: برای حساب با ماهیت debit (asset): افزایش = منفی برای cash
//        برای حساب با ماهیت credit (liability/equity/revenue): افزایش = مثبت
func (uc *CashFlowUseCase) aggregateChanges(
	rows []*domain.TrialBalanceRow,
	accMap map[uuid.UUID]*domain.LedgerAccount,
	category domain.CashFlowCategory,
) []*domain.CashFlowLine {
	type item struct {
		code, name string
		change     decimal.Decimal
	}
	items := []item{}

	for _, r := range rows {
		acc, ok := accMap[r.AccountID]
		if !ok {
			continue
		}
		if acc.CashFlowCategory != string(category) {
			continue
		}
		if acc.IsCash {
			continue // cash خودش معیار است
		}
		// تغییر دوره
		periodDebit := r.PeriodDebit
		periodCredit := r.PeriodCredit
		if periodDebit.IsZero() && periodCredit.IsZero() {
			continue
		}

		// منطق:
		// - برای دارایی (debit nature): debit↑ = cash↓ (مصرف نقد)
		// - برای بدهی/سرمایه (credit nature): credit↑ = cash↑ (دریافت نقد)
		// - برای revenue (credit): credit↑ = sales (تأثیر مثبت بر سود، نه مستقیم نقد)
		// - برای expense (debit): debit↑ = cost (تأثیر منفی)
		var change decimal.Decimal
		netChange := periodCredit.Sub(periodDebit) // credit positive
		if acc.AccountType == domain.AccountTypeAsset ||
			acc.AccountType == domain.AccountTypeExpense ||
			acc.AccountType == domain.AccountTypeContraAsset {
			// debit nature: افزایش = -cash
			change = netChange // credit-debit (negative if debit increases)
		} else {
			// credit nature: افزایش = +cash
			change = netChange
		}

		if change.IsZero() {
			continue
		}
		items = append(items, item{
			code: acc.Code, name: acc.Name, change: change,
		})
	}

	// مرتب‌سازی بر اساس کد
	sort.Slice(items, func(i, j int) bool {
		return items[i].code < items[j].code
	})

	out := make([]*domain.CashFlowLine, 0, len(items))
	for _, it := range items {
		out = append(out, &domain.CashFlowLine{
			Label:       formatCFLabel(it.name, it.change, string(category)),
			Amount:      it.change,
			AccountCode: it.code,
			IsNegative:  it.change.IsNegative(),
		})
	}
	return out
}

func formatCFLabel(name string, amount decimal.Decimal, category string) string {
	prefix := ""
	if category == "operating" {
		if amount.IsNegative() {
			prefix = "افزایش "
		} else if amount.IsPositive() {
			prefix = "کاهش "
		}
		return prefix + name
	}
	// for investing/financing
	if amount.IsNegative() {
		prefix = "خرید/پرداخت "
	} else if amount.IsPositive() {
		prefix = "فروش/دریافت "
	}
	return prefix + name
}

// ── Direct Method ────────────────────────────────────────────────

func (uc *CashFlowUseCase) buildDirect(
	ctx context.Context, in CashFlowInput, report *domain.CashFlowReport,
) error {
	// روش مستقیم بر اساس تحلیل تراکنش‌های حساب‌های نقدی است.
	// ساده‌ترین پیاده‌سازی: همه ورودی‌ها و خروجی‌های نقدی را به تفکیک طرف مقابل
	// گروه‌بندی کنیم بر اساس cash_flow_category

	allAccounts, err := uc.accounts.List(ctx, in.TenantID, domain.AccountFilter{})
	if err != nil {
		return err
	}
	accMap := map[uuid.UUID]*domain.LedgerAccount{}
	for _, a := range allAccounts {
		accMap[a.ID] = a
	}

	rows, err := uc.reports.AccountBalances(ctx, domain.ReportFilter{
		TenantID: in.TenantID, FiscalYearID: in.FiscalYearID,
		FromDate: &in.FromDate, ToDate: &in.ToDate, IncludeNonFinal: false,
	}, nil)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// در روش مستقیم: همان aggregate ولی با labels متفاوت + بدون net income
	operatingLines := uc.aggregateChanges(rows, accMap, domain.CFOperating)
	investingLines := uc.aggregateChanges(rows, accMap, domain.CFInvesting)
	financingLines := uc.aggregateChanges(rows, accMap, domain.CFFinancing)

	operating := &domain.CashFlowSection{
		Category: domain.CFOperating,
		Title:    "جریان وجوه نقد ناشی از فعالیت‌های عملیاتی (روش مستقیم)",
		Lines:    operatingLines,
	}
	for _, l := range operatingLines {
		operating.Subtotal = operating.Subtotal.Add(l.Amount)
	}
	operating.Lines = append(operating.Lines, &domain.CashFlowLine{
		Label:      "جمع جریان نقد عملیاتی",
		Amount:     operating.Subtotal,
		IsSubtotal: true, IsNegative: operating.Subtotal.IsNegative(),
	})

	investing := &domain.CashFlowSection{
		Category: domain.CFInvesting,
		Title:    "جریان وجوه نقد ناشی از فعالیت‌های سرمایه‌گذاری",
		Lines:    investingLines,
	}
	for _, l := range investingLines {
		investing.Subtotal = investing.Subtotal.Add(l.Amount)
	}
	investing.Lines = append(investing.Lines, &domain.CashFlowLine{
		Label: "جمع جریان نقد سرمایه‌گذاری", Amount: investing.Subtotal,
		IsSubtotal: true, IsNegative: investing.Subtotal.IsNegative(),
	})

	financing := &domain.CashFlowSection{
		Category: domain.CFFinancing,
		Title:    "جریان وجوه نقد ناشی از فعالیت‌های تأمین مالی",
		Lines:    financingLines,
	}
	for _, l := range financingLines {
		financing.Subtotal = financing.Subtotal.Add(l.Amount)
	}
	financing.Lines = append(financing.Lines, &domain.CashFlowLine{
		Label: "جمع جریان نقد تأمین مالی", Amount: financing.Subtotal,
		IsSubtotal: true, IsNegative: financing.Subtotal.IsNegative(),
	})

	report.Operating = operating
	report.Investing = investing
	report.Financing = financing
	return nil
}
