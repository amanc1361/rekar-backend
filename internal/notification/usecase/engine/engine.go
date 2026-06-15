// Package engine — موتور اجرای alert rules
//
// منطق:
//   1. Run() قوانین due را پیدا می‌کند
//   2. برای هر قانون، executor مناسب را صدا می‌زند
//   3. executor مستقیماً به DB query می‌زند (نه از طریق dashboard repo)
//      تا coupling کمتری داشته باشیم
//   4. نتایج → CreateIfNotDeduped تا duplicate نشود

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/notification/domain"
	"github.com/saas-accounting/backend/internal/notification/usecase/crud"
)

type Engine struct {
	db   *pgxpool.Pool
	repo domain.Repository
}

func New(db *pgxpool.Pool, repo domain.Repository) *Engine {
	return &Engine{db: db, repo: repo}
}

// RunResult — خلاصه یک اجرای engine
type RunResult struct {
	RulesEvaluated       int
	NotificationsCreated int
	Errors               []string
}

// RunDueRules — موتور اصلی: قوانین due را پیدا و اجرا می‌کند
// این متد باید از یک scheduler (cron) صدا زده شود
func (e *Engine) RunDueRules(ctx context.Context) (*RunResult, error) {
	result := &RunResult{}
	now := time.Now()

	rules, err := e.repo.ListDueRules(ctx, now)
	if err != nil {
		return result, err
	}

	for _, rule := range rules {
		result.RulesEvaluated++
		created, err := e.executeRule(ctx, rule)
		if err != nil {
			result.Errors = append(result.Errors,
				fmt.Sprintf("rule %s: %v", rule.ID, err))
			slog.Warn("rule execution failed",
				slog.String("rule_id", rule.ID.String()),
				slog.String("rule_type", string(rule.RuleType)),
				slog.Any("error", err))
			continue
		}
		result.NotificationsCreated += created

		// به‌روزرسانی last_run / next_run
		nextRun := crud.CalcNextRun(rule.Schedule, now)
		var nr time.Time
		if nextRun != nil {
			nr = *nextRun
		}
		if err := e.repo.MarkRuleRun(ctx, rule.ID, now, nr); err != nil {
			slog.Warn("failed to mark rule run", slog.Any("error", err))
		}
	}
	return result, nil
}

// RunRuleNow — اجرای دستی یک قانون مشخص (برای دکمه «اجرای الان» در UI)
func (e *Engine) RunRuleNow(ctx context.Context, tenantID, ruleID uuid.UUID) (int, error) {
	rule, err := e.repo.GetRule(ctx, tenantID, ruleID)
	if err != nil {
		return 0, err
	}
	created, err := e.executeRule(ctx, rule)
	if err != nil {
		return created, err
	}
	// update last_run
	now := time.Now()
	nextRun := crud.CalcNextRun(rule.Schedule, now)
	var nr time.Time
	if nextRun != nil {
		nr = *nextRun
	}
	_ = e.repo.MarkRuleRun(ctx, rule.ID, now, nr)
	return created, nil
}

// executeRule — router بر اساس rule_type
func (e *Engine) executeRule(
	ctx context.Context, rule *domain.AlertRule,
) (int, error) {
	switch rule.RuleType {
	case domain.RuleChequeDueSoon:
		return e.runChequeDueSoon(ctx, rule)
	case domain.RuleChequeOverdue:
		return e.runChequeOverdue(ctx, rule)
	case domain.RuleBudgetOverrun:
		return e.runBudgetOverrun(ctx, rule)
	case domain.RuleUnreconciledBank:
		return e.runUnreconciledBank(ctx, rule)
	case domain.RuleOpenEntriesAged:
		return e.runOpenEntriesAged(ctx, rule)
	case domain.RulePendingAdjustments:
		return e.runPendingAdjustments(ctx, rule)
	case domain.RuleInvoiceOverdue:
		return e.runInvoiceOverdue(ctx, rule)
	case domain.RuleLowStock:
		return e.runLowStock(ctx, rule)
	default:
		return 0, fmt.Errorf("unknown rule_type: %s", rule.RuleType)
	}
}

// ════════════════════════════════════════════════════════════════
// Executors
// ════════════════════════════════════════════════════════════════

// runChequeDueSoon — چک‌هایی که N روز تا سررسید دارند
func (e *Engine) runChequeDueSoon(
	ctx context.Context, rule *domain.AlertRule,
) (int, error) {
	var params domain.ChequeDueSoonParams
	if err := json.Unmarshal(rule.Params, &params); err != nil {
		return 0, err
	}
	if params.DaysAhead == 0 {
		params.DaysAhead = 7
	}

	rows, err := e.db.Query(ctx, `
		SELECT id, direction, cheque_number, amount, due_date, counterparty_name,
		       (due_date - CURRENT_DATE)::INT AS days
		FROM checks
		WHERE tenant_id = $1
		  AND status IN ('in_hand', 'deposited', 'issued')
		  AND due_date BETWEEN CURRENT_DATE AND CURRENT_DATE + ($2 || ' days')::INTERVAL`,
		rule.TenantID, params.DaysAhead,
	)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var (
			id           uuid.UUID
			direction    string
			chequeNum    string
			amount       string
			dueDate      time.Time
			counterparty string
			days         int
		)
		if err := rows.Scan(&id, &direction, &chequeNum, &amount, &dueDate, &counterparty, &days); err != nil {
			continue
		}

		// build notification
		dirLabel := "دریافتی از"
		if direction == "issued" {
			dirLabel = "پرداختی به"
		}
		dueLabel := fmt.Sprintf("%d روز دیگر", days)
		if days == 0 {
			dueLabel = "امروز"
		} else if days == 1 {
			dueLabel = "فردا"
		}

		title := fmt.Sprintf("سررسید چک %s — %s", chequeNum, dueLabel)
		message := fmt.Sprintf("چک %s %s %s، به مبلغ %s، تاریخ سررسید %s",
			chequeNum, dirLabel, counterparty, amount, dueDate.Format("2006-01-02"))

		dedupKey := fmt.Sprintf("cheque_due:%s:%d", id.String(), days)

		_, created, _ := e.repo.CreateIfNotDeduped(ctx, &domain.CreateNotificationInput{
			TenantID:    rule.TenantID,
			Category:    domain.CategoryCheque,
			Type:        "cheque_due_soon",
			Severity:    rule.Severity,
			Title:       title,
			Message:     message,
			RelatedType: "cheque",
			RelatedID:   &id,
			ActionURL:   fmt.Sprintf("/accounting/cheques/%s", id),
			ActionLabel: "مشاهده چک",
			Source:      fmt.Sprintf("rule:%s", rule.ID),
			DedupKey:    dedupKey,
		}, 20*time.Hour) // dedup در پنجره ۲۰ ساعته (روزانه فقط یک بار)
		if created {
			count++
		}
	}
	return count, nil
}

// runChequeOverdue — چک‌هایی که سررسید آن‌ها گذشته اما هنوز clear نشده‌اند
func (e *Engine) runChequeOverdue(
	ctx context.Context, rule *domain.AlertRule,
) (int, error) {
	rows, err := e.db.Query(ctx, `
		SELECT id, direction, cheque_number, amount, due_date, counterparty_name,
		       (CURRENT_DATE - due_date)::INT AS days_overdue
		FROM checks
		WHERE tenant_id = $1
		  AND status IN ('in_hand', 'deposited', 'issued')
		  AND due_date < CURRENT_DATE`,
		rule.TenantID,
	)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var (
			id           uuid.UUID
			direction    string
			chequeNum    string
			amount       string
			dueDate      time.Time
			counterparty string
			daysOverdue  int
		)
		if err := rows.Scan(&id, &direction, &chequeNum, &amount, &dueDate, &counterparty, &daysOverdue); err != nil {
			continue
		}

		dirLabel := "دریافتی از"
		if direction == "issued" {
			dirLabel = "پرداختی به"
		}
		title := fmt.Sprintf("چک معوق %s — %d روز گذشته", chequeNum, daysOverdue)
		message := fmt.Sprintf("چک %s %s %s، به مبلغ %s، %d روز از سررسید آن گذشته است",
			chequeNum, dirLabel, counterparty, amount, daysOverdue)

		// dedup با bucket روز معوق (هر افزایش یک روز = یک اعلان جدید)
		dedupKey := fmt.Sprintf("cheque_overdue:%s:%d", id.String(), daysOverdue/3)

		_, created, _ := e.repo.CreateIfNotDeduped(ctx, &domain.CreateNotificationInput{
			TenantID:    rule.TenantID,
			Category:    domain.CategoryCheque,
			Type:        "cheque_overdue",
			Severity:    domain.SeverityDanger,
			Title:       title,
			Message:     message,
			RelatedType: "cheque",
			RelatedID:   &id,
			ActionURL:   fmt.Sprintf("/accounting/cheques/%s", id),
			ActionLabel: "بررسی چک",
			Source:      fmt.Sprintf("rule:%s", rule.ID),
			DedupKey:    dedupKey,
		}, 3*24*time.Hour) // هر ۳ روز یک بار
		if created {
			count++
		}
	}
	return count, nil
}

// runBudgetOverrun — حساب‌هایی که از بودجه خود گذشته‌اند
// منطق: مقایسه actual با budget * threshold_pct/100
func (e *Engine) runBudgetOverrun(
	ctx context.Context, rule *domain.AlertRule,
) (int, error) {
	var params domain.BudgetOverrunParams
	if err := json.Unmarshal(rule.Params, &params); err != nil {
		return 0, err
	}
	if params.ThresholdPct == 0 {
		params.ThresholdPct = 100
	}

	rows, err := e.db.Query(ctx, `
		WITH actuals AS (
			SELECT
				a.id AS account_id, a.code, a.name,
				SUM(jl.debit - jl.credit) AS actual
			FROM journal_lines jl
			JOIN journal_entries je ON je.id = jl.entry_id
			JOIN ledger_accounts a ON a.id = jl.account_id
			JOIN fiscal_years fy ON fy.id = je.fiscal_year_id
			WHERE je.tenant_id = $1
			  AND fy.status = 'open'
			  AND je.status = 'final'
			  AND je.deleted_at IS NULL
			  AND a.account_type = 'expense'
			GROUP BY a.id, a.code, a.name
		)
		SELECT b.account_id, ac.code, ac.name,
		       b.annual_budget, ac.actual,
		       (ac.actual * 100 / NULLIF(b.annual_budget, 0))::NUMERIC(10,2) AS pct
		FROM account_budgets b
		JOIN actuals ac ON ac.account_id = b.account_id
		JOIN fiscal_years fy ON fy.id = b.fiscal_year_id
		WHERE b.tenant_id = $1
		  AND fy.status = 'open'
		  AND b.annual_budget > 0
		  AND (ac.actual * 100 / b.annual_budget) >= $2`,
		rule.TenantID, params.ThresholdPct,
	)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var (
			accountID uuid.UUID
			code      string
			name      string
			budget    string
			actual    string
			pct       string
		)
		if err := rows.Scan(&accountID, &code, &name, &budget, &actual, &pct); err != nil {
			continue
		}

		title := fmt.Sprintf("تجاوز از بودجه: %s", name)
		message := fmt.Sprintf("حساب %s — %s به %s%% از بودجه خود رسیده (بودجه: %s، عملکرد: %s)",
			code, name, pct, budget, actual)

		dedupKey := fmt.Sprintf("budget_overrun:%s", accountID.String())

		_, created, _ := e.repo.CreateIfNotDeduped(ctx, &domain.CreateNotificationInput{
			TenantID:    rule.TenantID,
			Category:    domain.CategoryBudget,
			Type:        "budget_overrun",
			Severity:    domain.SeverityDanger,
			Title:       title,
			Message:     message,
			RelatedType: "account",
			RelatedID:   &accountID,
			ActionURL:   "/accounting/reports/variance",
			ActionLabel: "گزارش انحراف",
			Source:      fmt.Sprintf("rule:%s", rule.ID),
			DedupKey:    dedupKey,
		}, 7*24*time.Hour) // هر هفته یک بار
		if created {
			count++
		}
	}
	return count, nil
}

// runUnreconciledBank — تراکنش‌های بانک بدون تطبیق
func (e *Engine) runUnreconciledBank(
	ctx context.Context, rule *domain.AlertRule,
) (int, error) {
	var n int
	err := e.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM bank_transactions
		WHERE tenant_id = $1
		  AND match_status IN ('unmatched', 'partial')
		  AND transaction_date < CURRENT_DATE - INTERVAL '3 days'`,
		rule.TenantID,
	).Scan(&n)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, nil
	}

	title := fmt.Sprintf("%d تراکنش بانکی بدون تطبیق", n)
	message := fmt.Sprintf("تعداد %d تراکنش بانکی بیش از ۳ روز است که هنوز با دفاتر تطبیق داده نشده‌اند", n)

	dedupKey := "unreconciled_bank"

	_, created, _ := e.repo.CreateIfNotDeduped(ctx, &domain.CreateNotificationInput{
		TenantID:    rule.TenantID,
		Category:    domain.CategoryBank,
		Type:        "unreconciled_bank",
		Severity:    rule.Severity,
		Title:       title,
		Message:     message,
		ActionURL:   "/accounting/bank-accounts",
		ActionLabel: "مغایرت‌گیری",
		Source:      fmt.Sprintf("rule:%s", rule.ID),
		DedupKey:    dedupKey,
	}, 3*24*time.Hour)
	if created {
		return 1, nil
	}
	return 0, nil
}

// runOpenEntriesAged — اسنادی که draft هستند و قدیمی شده‌اند
func (e *Engine) runOpenEntriesAged(
	ctx context.Context, rule *domain.AlertRule,
) (int, error) {
	var params domain.OpenEntriesAgedParams
	if err := json.Unmarshal(rule.Params, &params); err != nil {
		return 0, err
	}
	if params.AgedDays == 0 {
		params.AgedDays = 7
	}

	var n int
	err := e.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM journal_entries
		WHERE tenant_id = $1
		  AND status IN ('draft', 'temp')
		  AND deleted_at IS NULL
		  AND created_at < NOW() - ($2 || ' days')::INTERVAL`,
		rule.TenantID, params.AgedDays,
	).Scan(&n)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, nil
	}

	title := fmt.Sprintf("%d سند قدیمی در انتظار تأیید", n)
	message := fmt.Sprintf("تعداد %d سند بیش از %d روز در وضعیت پیش‌نویس یا موقت مانده‌اند", n, params.AgedDays)

	dedupKey := "open_entries_aged"
	_, created, _ := e.repo.CreateIfNotDeduped(ctx, &domain.CreateNotificationInput{
		TenantID:    rule.TenantID,
		Category:    domain.CategoryFiscal,
		Type:        "open_entries_aged",
		Severity:    rule.Severity,
		Title:       title,
		Message:     message,
		ActionURL:   "/accounting/journal?status=draft",
		ActionLabel: "بررسی اسناد",
		Source:      fmt.Sprintf("rule:%s", rule.ID),
		DedupKey:    dedupKey,
	}, 3*24*time.Hour)
	if created {
		return 1, nil
	}
	return 0, nil
}

// runPendingAdjustments — تعدیلات معوق
func (e *Engine) runPendingAdjustments(
	ctx context.Context, rule *domain.AlertRule,
) (int, error) {
	var n int
	err := e.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM adjusting_entries ae
		JOIN fiscal_years fy ON fy.id = ae.fiscal_year_id
		WHERE ae.tenant_id = $1
		  AND ae.status = 'pending'
		  AND fy.status = 'open'`,
		rule.TenantID,
	).Scan(&n)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, nil
	}

	title := fmt.Sprintf("%d تعدیل در انتظار اجرا", n)
	message := fmt.Sprintf("%d تعدیل پایان دوره در سال مالی باز در حالت pending هستند", n)

	dedupKey := "pending_adjustments"
	_, created, _ := e.repo.CreateIfNotDeduped(ctx, &domain.CreateNotificationInput{
		TenantID:    rule.TenantID,
		Category:    domain.CategoryAdjustment,
		Type:        "pending_adjustments",
		Severity:    rule.Severity,
		Title:       title,
		Message:     message,
		ActionURL:   "/accounting/adjusting-entries?status=pending",
		ActionLabel: "بررسی تعدیلات",
		Source:      fmt.Sprintf("rule:%s", rule.ID),
		DedupKey:    dedupKey,
	}, 7*24*time.Hour)
	if created {
		return 1, nil
	}
	return 0, nil
}
// ════════════════════════════════════════════════════════════════
// قوانین تجاری (فروش و انبار)
// ════════════════════════════════════════════════════════════════

// runInvoiceOverdue — فاکتورهای فروش تأییدشده که سررسید آن‌ها گذشته و کامل پرداخت نشده‌اند
func (e *Engine) runInvoiceOverdue(
	ctx context.Context, rule *domain.AlertRule,
) (int, error) {
	var params domain.InvoiceOverdueParams
	if len(rule.Params) > 0 {
		_ = json.Unmarshal(rule.Params, &params)
	}
	if params.GraceDays < 0 {
		params.GraceDays = 0
	}

	rows, err := e.db.Query(ctx, `
		SELECT sd.id, sd.document_number, sd.due_date,
		       (sd.total_amount - sd.paid_amount) AS remaining,
		       COALESCE(c.name, '—') AS customer_name,
		       (CURRENT_DATE - sd.due_date)::INT AS days_overdue
		FROM sales_documents sd
		LEFT JOIN customers c ON c.id = sd.customer_id
		WHERE sd.tenant_id = $1
		  AND sd.document_type = 'invoice'
		  AND sd.status = 'confirmed'
		  AND sd.due_date IS NOT NULL
		  AND sd.due_date < CURRENT_DATE - make_interval(days => $2::int)
		  AND sd.paid_amount < sd.total_amount
		ORDER BY sd.due_date ASC
		LIMIT 200`,
		rule.TenantID, params.GraceDays,
	)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var (
			id          uuid.UUID
			docNum      int
			dueDate     time.Time
			remaining   string
			customer    string
			daysOverdue int
		)
		if err := rows.Scan(&id, &docNum, &dueDate, &remaining, &customer, &daysOverdue); err != nil {
			continue
		}

		title := fmt.Sprintf("فاکتور معوق #%d — %d روز گذشته", docNum, daysOverdue)
		message := fmt.Sprintf("فاکتور فروش #%d برای «%s»، سررسید %s، مانده پرداخت‌نشده: %s ریال",
			docNum, customer, dueDate.Format("2006-01-02"), remaining)

		// dedup بر اساس فاکتور + هفته (هر ۷ روز یک یادآوری تازه)
		dedupKey := fmt.Sprintf("invoice_overdue:%s:%d", id.String(), daysOverdue/7)

		_, created, cerr := e.repo.CreateIfNotDeduped(ctx, &domain.CreateNotificationInput{
			TenantID:    rule.TenantID,
			Category:    domain.CategorySales,
			Type:        string(domain.RuleInvoiceOverdue),
			Severity:    rule.Severity,
			Title:       title,
			Message:     message,
			RelatedType: "sales_document",
			RelatedID:   &id,
			ActionURL:   fmt.Sprintf("/sales/documents/%s", id),
			ActionLabel: "مشاهده فاکتور",
			Source:      fmt.Sprintf("rule:%s", rule.ID),
			DedupKey:    dedupKey,
		}, 20*time.Hour)
		if cerr != nil {
			slog.Warn("invoice_overdue create failed", slog.Any("error", cerr))
			continue
		}
		if created {
			count++
		}
	}
	return count, nil
}

// runLowStock — کالاهایی که مجموع موجودی آن‌ها به نقطه‌ی سفارش (reorder_point) رسیده یا کمتر است
func (e *Engine) runLowStock(
	ctx context.Context, rule *domain.AlertRule,
) (int, error) {
	var params domain.LowStockParams
	if len(rule.Params) > 0 {
		_ = json.Unmarshal(rule.Params, &params)
	}
	maxItems := params.MaxItems
	if maxItems <= 0 || maxItems > 200 {
		maxItems = 100
	}

	rows, err := e.db.Query(ctx, `
		SELECT p.id, p.code, p.name, p.reorder_point,
		       COALESCE(SUM(si.quantity), 0) AS on_hand
		FROM products p
		LEFT JOIN stock_items si ON si.product_id = p.id AND si.tenant_id = p.tenant_id
		WHERE p.tenant_id = $1
		  AND p.reorder_point > 0
		GROUP BY p.id, p.code, p.name, p.reorder_point
		HAVING COALESCE(SUM(si.quantity), 0) <= p.reorder_point
		ORDER BY (COALESCE(SUM(si.quantity), 0) - p.reorder_point) ASC
		LIMIT $2`,
		rule.TenantID, maxItems,
	)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var (
			id           uuid.UUID
			code         string
			name         string
			reorderPoint string
			onHand       string
		)
		if err := rows.Scan(&id, &code, &name, &reorderPoint, &onHand); err != nil {
			continue
		}

		title := fmt.Sprintf("کم‌موجودی: %s", name)
		message := fmt.Sprintf("کالای «%s» (کد %s) به نقطه‌ی سفارش رسید. موجودی فعلی: %s، نقطه‌ی سفارش: %s",
			name, code, onHand, reorderPoint)

		// dedup روزانه بر اساس کالا
		dedupKey := fmt.Sprintf("low_stock:%s", id.String())

		_, created, _ := e.repo.CreateIfNotDeduped(ctx, &domain.CreateNotificationInput{
			TenantID:    rule.TenantID,
			Category:    domain.CategoryInventory,
			Type:        string(domain.RuleLowStock),
			Severity:    rule.Severity,
			Title:       title,
			Message:     message,
			RelatedType: "product",
			RelatedID:   &id,
			ActionURL:   fmt.Sprintf("/inventory/products/%s", id),
			ActionLabel: "مشاهده کالا",
			Source:      fmt.Sprintf("rule:%s", rule.ID),
			DedupKey:    dedupKey,
		}, 20*time.Hour)
		if created {
			count++
		}
	}
	return count, nil
}
