package http

import (
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(tenantMW)
		// مسیرهای موتور ثبت سند (و هر زیربخش دیگر) داخل همین گروه احراز و شرکت
		for _, register := range h.extraRoutes {
			register(r)
		}

		// ── Chart of Accounts ──────────────────────────────────────
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts", h.ListAccounts)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts/tree", h.GetAccountTree)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts/{id}", h.GetAccount)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts/search", h.SearchAccounts)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts/next-code", h.NextCode)

		// سرفصل تفصیلی (سطح چهارم)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/tafsili-types", h.ListTafsiliTypes)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/tafsilis", h.ListTafsilis)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/tafsilis/accessible", h.AccessibleTafsilis)
		r.With(middleware.RequirePermission("acc:account:create")).Post("/accounting/tafsilis", h.CreateTafsili)
		r.With(middleware.RequirePermission("acc:account:update")).Put("/accounting/tafsilis/{id}", h.UpdateTafsili)
		r.With(middleware.RequirePermission("acc:account:delete")).Delete("/accounting/tafsilis/{id}", h.DeleteTafsili)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts/{id}/tafsili-types", h.GetMoenTafsiliTypes)
		r.With(middleware.RequirePermission("acc:account:update")).Put("/accounting/accounts/{id}/tafsili-types", h.SetMoenTafsiliTypes)
		r.With(middleware.RequirePermission("acc:account:create")).Post("/accounting/accounts", h.CreateAccount)
		r.With(middleware.RequirePermission("acc:account:create")).Post("/accounting/accounts/seed-default", h.SeedDefaultAccounts)
		r.With(middleware.RequirePermission("acc:account:update")).Put("/accounting/accounts/{id}", h.UpdateAccount)
		r.With(middleware.RequirePermission("acc:account:delete")).Delete("/accounting/accounts/{id}", h.DeleteAccount)

		// ── Floating Subs ──────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/floating-subs", h.ListFloatingSubs)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/floating-subs/next-code", h.NextFloatingSubCode)
		r.With(middleware.RequirePermission("acc:account:create")).Post("/accounting/floating-subs", h.CreateFloatingSub)
		r.With(middleware.RequirePermission("acc:account:update")).Put("/accounting/floating-subs/{id}", h.UpdateFloatingSub)
		r.With(middleware.RequirePermission("acc:account:delete")).Delete("/accounting/floating-subs/{id}", h.DeleteFloatingSub)

		// ── Dimension Types ────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/dimension-types", h.ListDimensionTypes)

		// ── Journal Entries ────────────────────────────────────────
		// IMPORTANT: /deleted باید قبل از /{id} باشد تا chi درست route کند
		r.With(middleware.RequirePermission("acc:journal:list_deleted")).Get("/accounting/journal/deleted", h.ListDeletedJournals)
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/journal", h.ListJournals)
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/journal", h.CreateJournal)
		r.With(middleware.RequirePermission("acc:journal:post"), autoVoucherConfirm).Post("/accounting/journal/bulk-promote", h.BulkPromoteJournals)
		r.With(middleware.RequirePermission("acc:journal:delete"), autoVoucherConfirm).Post("/accounting/journal/bulk-delete", h.BulkDeleteJournals)
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/journal/{id}", h.GetJournal)
		// پیوست سند: فهرست و دانلود با مجوز خواندن؛ افزودن و حذف با مجوز ویرایش
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/journal/{id}/attachments", h.ListJournalAttachments)
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/journal/{id}/attachments/{attId}", h.DownloadJournalAttachment)
		r.With(middleware.RequirePermission("acc:journal:update"), autoVoucherConfirm).Post("/accounting/journal/{id}/attachments", h.UploadJournalAttachment)
		r.With(middleware.RequirePermission("acc:journal:update"), autoVoucherConfirm).Delete("/accounting/journal/{id}/attachments/{attId}", h.DeleteJournalAttachment)
		r.With(middleware.RequirePermission("acc:journal:update"), autoVoucherConfirm).Put("/accounting/journal/{id}", h.UpdateJournal)
		r.With(middleware.RequirePermission("acc:journal:delete"), autoVoucherConfirm).Delete("/accounting/journal/{id}", h.DeleteJournal)
		r.With(middleware.RequirePermission("acc:journal:promote")).Post("/accounting/journal/{id}/promote-temp", h.PromoteJournalToTemp)
		r.With(middleware.RequirePermission("acc:journal:post"), autoVoucherConfirm).Post("/accounting/journal/{id}/post-final", h.PostJournalFinal)
		r.With(middleware.RequirePermission("acc:journal:update"), autoVoucherConfirm).Post("/accounting/journal/{id}/downgrade-draft", h.DowngradeJournalToDraft)
		r.With(middleware.RequirePermission("acc:journal:void"), autoVoucherConfirm).Post("/accounting/journal/{id}/void", h.VoidJournal)

		// ── Soft Delete & Restore ────────────────────────────────────
		r.With(middleware.RequirePermission("acc:journal:soft_delete"), autoVoucherConfirm).Post("/accounting/journal/{id}/soft-delete", h.SoftDeleteJournal)
		r.With(middleware.RequirePermission("acc:journal:restore")).Post("/accounting/journal/{id}/restore", h.RestoreJournal)

		// ── Numbering: Gaps & Compact ────────────────────────────────

		// ── Fiscal Years ───────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:fiscal_year:read")).Get("/accounting/fiscal-years", h.ListFiscalYears)
		r.With(middleware.RequirePermission("acc:fiscal_year:read")).Get("/accounting/fiscal-years/active", h.GetActiveFiscalYear)
		r.With(middleware.RequirePermission("acc:fiscal_year:read")).Get("/accounting/fiscal-years/{id}", h.GetFiscalYear)
		r.With(middleware.RequirePermission("acc:fiscal_year:create")).Post("/accounting/fiscal-years", h.CreateFiscalYear)
		r.With(middleware.RequirePermission("acc:fiscal_year:update")).Put("/accounting/fiscal-years/{id}", h.UpdateFiscalYear)
		r.With(middleware.RequirePermission("acc:fiscal_year:delete")).Delete("/accounting/fiscal-years/{id}", h.DeleteFiscalYear)
		r.With(middleware.RequirePermission("acc:fiscal_year:close")).Post("/accounting/fiscal-years/{id}/close", h.CloseFiscalYear)
		r.With(middleware.RequirePermission("acc:fiscal_year:close")).Post("/accounting/fiscal-years/{id}/reopen", h.ReopenFiscalYear)

		// ── Closing workflow ──────────────────────────────────────
		r.With(middleware.RequirePermission("acc:fiscal_year:close_re")).Post("/accounting/fiscal-years/{id}/close-revenue-expense", h.CloseRevenueExpense)
		r.With(middleware.RequirePermission("acc:fiscal_year:transfer_pl")).Post("/accounting/fiscal-years/{id}/transfer-profit-loss", h.TransferProfitLoss)
		r.With(middleware.RequirePermission("acc:fiscal_year:close_bs")).Post("/accounting/fiscal-years/{id}/close-balance-sheet", h.CloseBalanceSheet)
		r.With(middleware.RequirePermission("acc:fiscal_year:open_next")).Post("/accounting/fiscal-years/{id}/opening-entry", h.CreateOpeningEntry)

		// ── Closing previews ────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:fiscal_year:read")).Get("/accounting/fiscal-years/{id}/preview-close-re", h.PreviewCloseRevenueExpense)
		r.With(middleware.RequirePermission("acc:fiscal_year:read")).Get("/accounting/fiscal-years/{id}/preview-transfer-pl", h.PreviewTransferProfitLoss)
		r.With(middleware.RequirePermission("acc:fiscal_year:read")).Get("/accounting/fiscal-years/{id}/preview-close-bs", h.PreviewCloseBalanceSheet)

		// ── Closing Checklist & Full Reopen ──────────────────────
		r.With(middleware.RequirePermission("acc:fiscal_year:read")).Get("/accounting/fiscal-years/{id}/closing-checklist", h.GetClosingChecklist)
		r.With(middleware.RequirePermission("acc:fiscal_year:close")).Post("/accounting/fiscal-years/{id}/reopen-full", h.ReopenFiscalYearFull)

		// ── Copy & Reverse ─────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/journal/{id}/copy", h.CopyJournal)
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/journal/{id}/reverse", h.ReverseJournal)

		// ── Templates ──────────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/templates", h.ListTemplates)
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/templates", h.CreateTemplate)
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/templates/{id}", h.GetTemplate)
		r.With(middleware.RequirePermission("acc:journal:update")).Put("/accounting/templates/{id}", h.UpdateTemplate)
		r.With(middleware.RequirePermission("acc:journal:delete")).Delete("/accounting/templates/{id}", h.DeleteTemplate)
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/templates/{id}/expand", h.ExpandTemplate)

		// ── Recurring ──────────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/recurring", h.ListRecurrings)
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/recurring", h.CreateRecurring)
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/recurring/{id}", h.GetRecurring)
		r.With(middleware.RequirePermission("acc:journal:update")).Put("/accounting/recurring/{id}", h.UpdateRecurring)
		r.With(middleware.RequirePermission("acc:journal:delete")).Delete("/accounting/recurring/{id}", h.DeleteRecurring)
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/recurring/run-due", h.RunDueRecurrings)

		// ── Aggregation ────────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/aggregations", h.AggregateEntries)

		// ── Reports ────────────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/trial-balance", h.TrialBalanceReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/general-ledger/{accountId}", h.GeneralLedgerReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/subsidiary-ledger/{accountId}", h.SubsidiaryLedgerReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/journal-ledger", h.JournalLedgerReport)
		// نسخه‌های چاپی: HTML استریمی و PDFِ تولیدشده روی سرور توسط Headless
		// Chrome. هندلرهایشان نوشته شده بود ولی ثبت نشده بودند.
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/journal-ledger/print", h.JournalLedgerPrint)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/journal-ledger/print.pdf", h.JournalLedgerPrintPDF)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/floating-sub-ledger/{floatingSubId}/print", h.FloatingSubLedgerPrint)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/floating-trial-balance", h.FloatingTrialBalanceReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/aging", h.AgingReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/balance-sheet", h.BalanceSheetReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/profit-loss", h.ProfitLossReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/cash-flow", h.CashFlowReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/account-browse", h.AccountBrowseReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/account-balance", h.AccountBalance)
		r.With(middleware.RequirePermission("acc:report:by_dimension")).Get("/accounting/reports/dimensional-pnl", h.DimensionalPnLReport)

		// ── Cost Centers ──────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:cost_center:manage")).Get("/accounting/cost-centers", h.ListCostCenters)
		r.With(middleware.RequirePermission("acc:cost_center:manage")).Post("/accounting/cost-centers", h.CreateCostCenter)
		r.With(middleware.RequirePermission("acc:cost_center:manage")).Get("/accounting/cost-centers/{id}", h.GetCostCenter)
		r.With(middleware.RequirePermission("acc:cost_center:manage")).Put("/accounting/cost-centers/{id}", h.UpdateCostCenter)
		r.With(middleware.RequirePermission("acc:cost_center:manage")).Delete("/accounting/cost-centers/{id}", h.DeleteCostCenter)

		// ── Projects ──────────────────────────────────────────────

		// ── Adjusting Entries (تعدیلات پایان دوره) ────────────────

		// ── Currencies + Exchange Rates ───────────────────────────
		r.With(middleware.RequirePermission("acc:currency:read")).Get("/accounting/currencies", h.ListCurrencies)
		r.With(middleware.RequirePermission("acc:currency:read")).Get("/accounting/exchange-rates", h.ListExchangeRates)
		r.With(middleware.RequirePermission("acc:currency:manage")).Post("/accounting/exchange-rates", h.UpsertExchangeRate)
		r.With(middleware.RequirePermission("acc:currency:manage")).Delete("/accounting/exchange-rates/{id}", h.DeleteExchangeRate)

		// ── FX Settings ──────────────────────────────────────────

		// ── FX Balances + Revaluation ────────────────────────────

		// ── Budgeting ────────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:budget:read")).Get("/accounting/budgets", h.ListBudgets)
		r.With(middleware.RequirePermission("acc:budget:read")).Get("/accounting/budgets/{id}", h.GetBudget)
		r.With(middleware.RequirePermission("acc:budget:manage")).Post("/accounting/budgets", h.UpsertBudget)
		r.With(middleware.RequirePermission("acc:budget:manage")).Delete("/accounting/budgets/{id}", h.DeleteBudget)
		r.With(middleware.RequirePermission("acc:budget:variance")).Get("/accounting/reports/variance", h.VarianceReport)

		// ── Bank Accounts ─────────────────────────────────────────

		// ── Bank Statements ───────────────────────────────────────

		// ── Bank Transactions ─────────────────────────────────────

		// ── Matches ───────────────────────────────────────────────

		// ── Ledger lookup (unmatched) ─────────────────────────────

		// ── Reconciliation ────────────────────────────────────────

		// ── Dashboard ─────────────────────────────────────────────
		// همه permissions حسابداری (هر کسی که حداقل journal:read دارد می‌تواند ببیند)
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/dashboard", h.GetDashboard)

		// ── Cheques (Phase 4.6: moved to /treasury/cheques) ──────
		// نسخه قدیمی در treasury/cheques حذف شد و نسخه کامل با Endorse/Stats/Calendar/Settings اینجا mount می‌شود.
		// مسیر URL از /accounting/cheques به /treasury/cheques تغییر کرد تا با فلسفه domain (چک = ابزار خزانه‌داری) همخوان باشد.
		r.With(middleware.RequirePermission("treasury:cheque:read")).Get("/treasury/cheques", h.ListCheques)
		r.With(middleware.RequirePermission("treasury:cheque:read")).Get("/treasury/cheques/stats", h.GetChequeStats)
		r.With(middleware.RequirePermission("treasury:cheque:read")).Get("/treasury/cheques/calendar", h.GetChequeCalendar)
		r.With(middleware.RequirePermission("treasury:cheque:read")).Get("/treasury/cheques/settings", h.GetChequeSettings)
		r.With(middleware.RequirePermission("treasury:cheque:manage")).Put("/treasury/cheques/settings", h.UpdateChequeSettings)
		r.With(middleware.RequirePermission("treasury:cheque:read")).Get("/treasury/cheques/{id}", h.GetCheque)
		r.With(middleware.RequirePermission("treasury:cheque:read")).Get("/treasury/cheques/{id}/events", h.ListChequeEvents)
		r.With(middleware.RequirePermission("treasury:cheque:manage")).Post("/treasury/cheques", h.CreateCheque)
		r.With(middleware.RequirePermission("treasury:cheque:manage")).Put("/treasury/cheques/{id}", h.UpdateCheque)
		r.With(middleware.RequirePermission("treasury:cheque:delete")).Delete("/treasury/cheques/{id}", h.DeleteCheque)

		// Operations
		r.With(middleware.RequirePermission("treasury:cheque:operate")).Post("/treasury/cheques/{id}/deposit", h.DepositCheque)
		r.With(middleware.RequirePermission("treasury:cheque:operate")).Post("/treasury/cheques/{id}/clear", h.ClearCheque)
		r.With(middleware.RequirePermission("treasury:cheque:operate")).Post("/treasury/cheques/{id}/bounce", h.BounceCheque)
		r.With(middleware.RequirePermission("treasury:cheque:operate")).Post("/treasury/cheques/{id}/endorse", h.EndorseCheque)
		r.With(middleware.RequirePermission("treasury:cheque:operate")).Post("/treasury/cheques/{id}/cancel", h.CancelCheque)
	})
}

// autoVoucherConfirm — کاربر هشدار «سند اتوماتیک» را دیده و تأیید کرده (?confirm_auto=1)؛
// بدون آن ویرایش/حذف/ابطال سند خودکار با AUTO_VOUCHER_CONFIRM_REQUIRED رد می‌شود
func autoVoucherConfirm(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("confirm_auto") == "1" {
			r = r.WithContext(journal.WithAutoVoucherConfirmed(r.Context()))
		}
		next.ServeHTTP(w, r)
	})
}
