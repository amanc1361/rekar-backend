// Package dashboard — تجمیع داده‌های مالی برای داشبورد مدیریتی
//
// طراحی:
//   - یک متد بزرگ GetSnapshot که همه چیز را در یک fetch می‌گیرد (parallel)
//   - alerts با بازی روی counts ساخته می‌شوند
//   - URL های action برای navigation از داشبورد به صفحه مرتبط

package dashboard

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

type SnapshotUseCase struct {
	dashboard   domain.DashboardRepository
	fiscalYears domain.FiscalYearRepository
}

func NewSnapshotUseCase(
	d domain.DashboardRepository,
	fy domain.FiscalYearRepository,
) *SnapshotUseCase {
	return &SnapshotUseCase{dashboard: d, fiscalYears: fy}
}

type SnapshotInput struct {
	TenantID     uuid.UUID
	FiscalYearID uuid.UUID
	AsOfDate     time.Time
}

// GetSnapshot — دریافت همه داده‌ها به صورت موازی
func (uc *SnapshotUseCase) GetSnapshot(
	ctx context.Context, in SnapshotInput,
) (*domain.DashboardSnapshot, error) {
	if in.AsOfDate.IsZero() {
		in.AsOfDate = time.Now()
	}

	// بررسی FY
	fy, err := uc.fiscalYears.GetByID(ctx, in.TenantID, in.FiscalYearID)
	if err != nil {
		return nil, err
	}

	snap := &domain.DashboardSnapshot{
		TenantID:       in.TenantID,
		FiscalYearID:   in.FiscalYearID,
		FiscalYearName: fy.Name,
		AsOfDate:       in.AsOfDate,
		// همه slice ها به empty initialize می‌شوند تا در JSON `null` نشوند
		MonthlyRevenueExpense: []domain.MonthlyDataPoint{},
		MonthlyCashBalance:    []domain.MonthlyDataPoint{},
		ExpenseDistribution:   []domain.DistributionItem{},
		RevenueDistribution:   []domain.DistributionItem{},
		TopReceivables:        []domain.EntityBalance{},
		TopPayables:           []domain.EntityBalance{},
		Alerts:                []domain.DashboardAlert{},
	}

	// همه queries را موازی اجرا می‌کنیم
	var (
		wg             sync.WaitGroup
		kpisErr        error
		monthlyREErr   error
		monthlyCashErr error
		expenseDistErr error
		revenueDistErr error
		receivablesErr error
		payablesErr    error
	)

	wg.Add(7)

	go func() {
		defer wg.Done()
		kpis, err := uc.dashboard.GetKPIs(ctx, in.TenantID, in.FiscalYearID, in.AsOfDate)
		if err != nil {
			kpisErr = err
			return
		}
		snap.KPIs = *kpis
	}()

	go func() {
		defer wg.Done()
		data, err := uc.dashboard.GetMonthlyRevenueExpense(ctx, in.TenantID, in.FiscalYearID)
		if err != nil {
			monthlyREErr = err
			return
		}
		snap.MonthlyRevenueExpense = data
	}()

	go func() {
		defer wg.Done()
		data, err := uc.dashboard.GetMonthlyCashBalance(ctx, in.TenantID, in.FiscalYearID)
		if err != nil {
			monthlyCashErr = err
			return
		}
		snap.MonthlyCashBalance = data
	}()

	go func() {
		defer wg.Done()
		data, err := uc.dashboard.GetExpenseDistribution(ctx, in.TenantID, in.FiscalYearID, 8)
		if err != nil {
			expenseDistErr = err
			return
		}
		snap.ExpenseDistribution = data
	}()

	go func() {
		defer wg.Done()
		data, err := uc.dashboard.GetRevenueDistribution(ctx, in.TenantID, in.FiscalYearID, 8)
		if err != nil {
			revenueDistErr = err
			return
		}
		snap.RevenueDistribution = data
	}()

	go func() {
		defer wg.Done()
		data, err := uc.dashboard.GetTopReceivables(ctx, in.TenantID, 5)
		if err != nil {
			receivablesErr = err
			return
		}
		snap.TopReceivables = data
	}()

	go func() {
		defer wg.Done()
		data, err := uc.dashboard.GetTopPayables(ctx, in.TenantID, 5)
		if err != nil {
			payablesErr = err
			return
		}
		snap.TopPayables = data
	}()

	wg.Wait()

	// اگر KPIs خطا داشت، حیاتی است
	if kpisErr != nil {
		return nil, kpisErr
	}
	// بقیه non-fatal — اگر خطا داشتند، فقط خالی می‌مانند
	_ = monthlyREErr
	_ = monthlyCashErr
	_ = expenseDistErr
	_ = revenueDistErr
	_ = receivablesErr
	_ = payablesErr

	// alerts را بر اساس داده‌ها می‌سازیم
	snap.Alerts = uc.buildAlerts(ctx, in)

	return snap, nil
}

// buildAlerts — ساخت alerts بر اساس counts
func (uc *SnapshotUseCase) buildAlerts(
	ctx context.Context, in SnapshotInput,
) []domain.DashboardAlert {
	alerts := []domain.DashboardAlert{}

	// 1) اسناد در حال تنظیم
	if n, err := uc.dashboard.CountOpenJournalEntries(ctx, in.TenantID, in.FiscalYearID); err == nil && n > 0 {
		alerts = append(alerts, domain.DashboardAlert{
			Type:        domain.AlertOpenEntries,
			Severity:    domain.AlertWarning,
			Title:       "اسناد در انتظار تأیید",
			Description: fmt.Sprintf("%d سند هنوز قطعی نشده‌اند", n),
			Count:       n,
			ActionURL:   "/accounting/journal?status=draft",
		})
	}

	// 2) تراکنش‌های بانک بدون تطبیق
	if n, err := uc.dashboard.CountUnreconciledBankTx(ctx, in.TenantID); err == nil && n > 0 {
		alerts = append(alerts, domain.DashboardAlert{
			Type:        domain.AlertUnreconciledBank,
			Severity:    domain.AlertWarning,
			Title:       "تراکنش‌های بانکی بدون تطبیق",
			Description: fmt.Sprintf("%d تراکنش منتظر تطبیق با دفاتر است", n),
			Count:       n,
			ActionURL:   "/accounting/bank-accounts",
		})
	}

	// 3) تجاوز از بودجه
	if n, err := uc.dashboard.CountBudgetOverruns(ctx, in.TenantID, in.FiscalYearID); err == nil && n > 0 {
		alerts = append(alerts, domain.DashboardAlert{
			Type:        domain.AlertBudgetOverrun,
			Severity:    domain.AlertDanger,
			Title:       "تجاوز از بودجه",
			Description: fmt.Sprintf("%d حساب از بودجه عبور کرده‌اند", n),
			Count:       n,
			ActionURL:   "/accounting/reports/variance",
		})
	}

	// 4) تعدیلات pending
	if n, err := uc.dashboard.CountPendingAdjustments(ctx, in.TenantID, in.FiscalYearID); err == nil && n > 0 {
		alerts = append(alerts, domain.DashboardAlert{
			Type:        domain.AlertPendingAdjustments,
			Severity:    domain.AlertInfo,
			Title:       "تعدیلات در انتظار اجرا",
			Description: fmt.Sprintf("%d تعدیل پایان دوره منتظر اجراست", n),
			Count:       n,
			ActionURL:   "/accounting/adjusting-entries?status=pending",
		})
	}

	// 5) جریان نقد منفی
	// منطق ساده: اگر آخرین ماه balance منفی باشد
	// (به دلیل پیچیدگی، در این نسخه نمی‌سازیم)

	return alerts
}

// ── Helper: محاسبه شاخص رشد دستی ─────────────────────────────────

// CalculateGrowthRate — اگر prev > 0 → (current - prev) / prev * 100
func CalculateGrowthRate(current, prev decimal.Decimal) decimal.Decimal {
	if prev.IsZero() {
		if current.IsZero() {
			return decimal.Zero
		}
		return decimal.NewFromInt(100) // infinite growth
	}
	return current.Sub(prev).Div(prev).Mul(decimal.NewFromInt(100))
}
