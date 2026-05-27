package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(tenantMW)

		// ── Chart of Accounts ──────────────────────────────────────
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts", h.ListAccounts)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts/tree", h.GetAccountTree)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts/{id}", h.GetAccount)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts/search", h.SearchAccounts)
		r.With(middleware.RequirePermission("acc:account:read")).Get("/accounting/accounts/next-code", h.NextCode)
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
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/journal", h.ListJournals)
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/journal", h.CreateJournal)
		r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/journal/{id}", h.GetJournal)
		r.With(middleware.RequirePermission("acc:journal:update")).Put("/accounting/journal/{id}", h.UpdateJournal)
		r.With(middleware.RequirePermission("acc:journal:delete")).Delete("/accounting/journal/{id}", h.DeleteJournal)
		r.With(middleware.RequirePermission("acc:journal:promote")).Post("/accounting/journal/{id}/promote-temp", h.PromoteJournalToTemp)
		r.With(middleware.RequirePermission("acc:journal:post")).Post("/accounting/journal/{id}/post-final", h.PostJournalFinal)
		r.With(middleware.RequirePermission("acc:journal:update")).Post("/accounting/journal/{id}/downgrade-draft", h.DowngradeJournalToDraft)
		r.With(middleware.RequirePermission("acc:journal:void")).Post("/accounting/journal/{id}/void", h.VoidJournal)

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
		r.With(middleware.RequirePermission("acc:journal:delete")).Delete("/accounting/recurring/{id}", h.DeleteRecurring)
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/recurring/run-due", h.RunDueRecurrings)

		// ── Aggregation ────────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:journal:create")).Post("/accounting/aggregations", h.AggregateEntries)

		// ── Reports ────────────────────────────────────────────────
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/trial-balance", h.TrialBalanceReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/general-ledger/{accountId}", h.GeneralLedgerReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/subsidiary-ledger/{accountId}/{dimensionTypeId}", h.SubsidiaryLedgerReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/journal-ledger", h.JournalLedgerReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/balance-sheet", h.BalanceSheetReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/profit-loss", h.ProfitLossReport)
		r.With(middleware.RequirePermission("acc:report:read")).Get("/accounting/reports/account-browse", h.AccountBrowseReport)
	})
}
