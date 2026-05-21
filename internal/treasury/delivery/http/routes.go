package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW, tenantMW)

		// ── Cash Boxes ──────────────────────────────────────
		r.With(middleware.RequirePermission("treasury:cash_box:read")).Get("/treasury/cash-boxes", h.ListCashBoxes)
		r.With(middleware.RequirePermission("treasury:cash_box:read")).Get("/treasury/cash-boxes/{id}", h.GetCashBox)
		r.With(middleware.RequirePermission("treasury:cash_box:create")).Post("/treasury/cash-boxes", h.CreateCashBox)
		r.With(middleware.RequirePermission("treasury:cash_box:update")).Put("/treasury/cash-boxes/{id}", h.UpdateCashBox)
		r.With(middleware.RequirePermission("treasury:cash_box:delete")).Delete("/treasury/cash-boxes/{id}", h.DeleteCashBox)

		// ── Bank Accounts ───────────────────────────────────
		r.With(middleware.RequirePermission("treasury:bank:read")).Get("/treasury/banks", h.ListBanks)
		r.With(middleware.RequirePermission("treasury:bank:read")).Get("/treasury/banks/{id}", h.GetBank)
		r.With(middleware.RequirePermission("treasury:bank:create")).Post("/treasury/banks", h.CreateBank)
		r.With(middleware.RequirePermission("treasury:bank:update")).Put("/treasury/banks/{id}", h.UpdateBank)
		r.With(middleware.RequirePermission("treasury:bank:delete")).Delete("/treasury/banks/{id}", h.DeleteBank)

		// ── Cheque Books ────────────────────────────────────
		r.With(middleware.RequirePermission("treasury:bank:read")).Get("/treasury/cheque-books", h.ListChequeBooks)
		r.With(middleware.RequirePermission("treasury:bank:update")).Post("/treasury/cheque-books", h.CreateChequeBook)
		r.With(middleware.RequirePermission("treasury:bank:update")).Delete("/treasury/cheque-books/{id}", h.DeleteChequeBook)

		// ── Cheques ─────────────────────────────────────────
		r.With(middleware.RequirePermission("treasury:cheque:read")).Get("/treasury/cheques", h.ListCheques)
		r.With(middleware.RequirePermission("treasury:cheque:read")).Get("/treasury/cheques/{id}", h.GetCheque)
		r.With(middleware.RequirePermission("treasury:cheque:create")).Post("/treasury/cheques", h.CreateCheque)
		r.With(middleware.RequirePermission("treasury:cheque:delete")).Delete("/treasury/cheques/{id}", h.DeleteCheque)

		// State transitions
		r.With(middleware.RequirePermission("treasury:cheque:change_status")).Post("/treasury/cheques/{id}/deposit", h.DepositCheque)
		r.With(middleware.RequirePermission("treasury:cheque:change_status")).Post("/treasury/cheques/{id}/clear", h.ClearCheque)
		r.With(middleware.RequirePermission("treasury:cheque:change_status")).Post("/treasury/cheques/{id}/bounce", h.BounceCheque)
		r.With(middleware.RequirePermission("treasury:cheque:change_status")).Post("/treasury/cheques/{id}/return-to-payer", h.ReturnChequeToPayer)
		r.With(middleware.RequirePermission("treasury:cheque:change_status")).Post("/treasury/cheques/{id}/issue", h.IssueCheque)
		r.With(middleware.RequirePermission("treasury:cheque:change_status")).Post("/treasury/cheques/{id}/pay", h.PayCheque)
		r.With(middleware.RequirePermission("treasury:cheque:change_status")).Post("/treasury/cheques/{id}/bounce-issued", h.BounceIssuedCheque)
		r.With(middleware.RequirePermission("treasury:cheque:change_status")).Post("/treasury/cheques/{id}/cancel", h.CancelCheque)

		// ── Transactions ────────────────────────────────────
		r.With(middleware.RequirePermission("treasury:transaction:read")).Get("/treasury/transactions", h.ListTransactions)
		r.With(middleware.RequirePermission("treasury:transaction:read")).Get("/treasury/transactions/{id}", h.GetTransaction)
		r.With(middleware.RequirePermission("treasury:transaction:create")).Post("/treasury/transactions", h.CreateTransaction)
		r.With(middleware.RequirePermission("treasury:transaction:void")).Post("/treasury/transactions/{id}/void", h.VoidTransaction)
		r.With(middleware.RequirePermission("treasury:reconcile:match")).Post("/treasury/transactions/{id}/reconcile", h.ReconcileTransaction)
		r.With(middleware.RequirePermission("treasury:reconcile:match")).Post("/treasury/transactions/{id}/unreconcile", h.UnreconcileTransaction)

		// ── Transfers ───────────────────────────────────────
		r.With(middleware.RequirePermission("treasury:transfer:read")).Get("/treasury/transfers", h.ListTransfers)
		r.With(middleware.RequirePermission("treasury:transfer:read")).Get("/treasury/transfers/{id}", h.GetTransfer)
		r.With(middleware.RequirePermission("treasury:transfer:create")).Post("/treasury/transfers", h.CreateTransfer)
		r.With(middleware.RequirePermission("treasury:transfer:void")).Post("/treasury/transfers/{id}/void", h.VoidTransfer)

		// ── Bank Statements ─────────────────────────────────
		r.With(middleware.RequirePermission("treasury:reconcile:read")).Get("/treasury/statements", h.ListStatements)
		r.With(middleware.RequirePermission("treasury:reconcile:read")).Get("/treasury/statements/{id}", h.GetStatement)
		r.With(middleware.RequirePermission("treasury:reconcile:create")).Post("/treasury/statements", h.CreateStatement)
		r.With(middleware.RequirePermission("treasury:reconcile:create")).Delete("/treasury/statements/{id}", h.DeleteStatement)
		r.With(middleware.RequirePermission("treasury:reconcile:match")).Post("/treasury/statements/{id}/suggest-matches", h.SuggestStatementMatches)
		r.With(middleware.RequirePermission("treasury:reconcile:match")).Post("/treasury/statement-lines/{lineId}/match", h.MatchStatementLine)
		r.With(middleware.RequirePermission("treasury:reconcile:match")).Post("/treasury/statement-lines/{lineId}/unmatch", h.UnmatchStatementLine)

		// ── Settings ────────────────────────────────────────
		r.With(middleware.RequirePermission("treasury:settings:read")).Get("/treasury/settings", h.GetSettings)
		r.With(middleware.RequirePermission("treasury:settings:update")).Put("/treasury/settings", h.UpdateSettings)
	})
}
