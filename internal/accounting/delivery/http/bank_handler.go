package http

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/bank"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Bank Accounts
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListBankAccounts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	accs, err := h.bankCRUD.ListAccounts(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.BankAccountResponse, len(accs))
	for i, a := range accs {
		out[i] = dto.ToBankAccountResponse(a)
	}
	response.OK(w, out)
}

func (h *Handler) GetBankAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	a, err := h.bankCRUD.GetAccount(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToBankAccountResponse(a))
}

func (h *Handler) CreateBankAccount(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateBankAccountRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	in, err := req.ToDomain(tenantID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده نامعتبر: "+err.Error(), 400))
		return
	}
	a, err := h.bankCRUD.CreateAccount(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToBankAccountResponse(a))
}

func (h *Handler) UpdateBankAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateBankAccountRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	a, err := h.bankCRUD.UpdateAccount(r.Context(), tenantID, id, req.ToDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToBankAccountResponse(a))
}

func (h *Handler) DeleteBankAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.bankCRUD.DeleteAccount(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ════════════════════════════════════════════════════════════════
// Statements
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListBankStatements(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	accIDStr := r.URL.Query().Get("bank_account_id")
	if accIDStr == "" {
		response.Error(w, apperror.New("MISSING_ACC", "bank_account_id الزامی است", 400))
		return
	}
	accID, err := uuid.Parse(accIDStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_ACC", "bank_account_id نامعتبر", 400))
		return
	}
	items, err := h.bankCRUD.ListStatements(r.Context(), tenantID, accID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.BankStatementResponse, len(items))
	for i, s := range items {
		out[i] = dto.ToBankStatementResponse(s)
	}
	response.OK(w, out)
}

func (h *Handler) GetBankStatement(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.bankCRUD.GetStatement(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToBankStatementResponse(s))
}

func (h *Handler) CreateBankStatement(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateStatementRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	in, err := req.ToDomain(tenantID, userID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده نامعتبر: "+err.Error(), 400))
		return
	}
	s, err := h.bankCRUD.CreateStatement(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToBankStatementResponse(s))
}

func (h *Handler) DeleteBankStatement(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.bankCRUD.DeleteStatement(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ════════════════════════════════════════════════════════════════
// Transactions
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListBankTransactions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	stmtIDStr := r.URL.Query().Get("statement_id")
	if stmtIDStr == "" {
		response.Error(w, apperror.New("MISSING_STMT", "statement_id الزامی است", 400))
		return
	}
	stmtID, err := uuid.Parse(stmtIDStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_STMT", "statement_id نامعتبر", 400))
		return
	}
	var status *domain.BankMatchStatus
	if s := r.URL.Query().Get("status"); s != "" {
		st := domain.BankMatchStatus(s)
		status = &st
	}
	items, err := h.bankCRUD.ListTransactions(r.Context(), tenantID, stmtID, status)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.BankTransactionResponse, len(items))
	for i, t := range items {
		out[i] = dto.ToBankTxResponse(t)
	}
	response.OK(w, out)
}

func (h *Handler) GetBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	t, err := h.bankCRUD.GetTransaction(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToBankTxResponse(t))
}

func (h *Handler) IgnoreBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.bankCRUD.IgnoreTransaction(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"ignored": true})
}

// ════════════════════════════════════════════════════════════════
// Matching
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListMatchesForTx(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	items, err := h.bankCRUD.ListMatches(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.BankMatchResponse, len(items))
	for i, m := range items {
		out[i] = dto.ToMatchResponse(m)
	}
	response.OK(w, out)
}

func (h *Handler) CreateMatch(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateMatchRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	amt, err := decimal.NewFromString(req.MatchedAmount)
	if err != nil {
		response.Error(w, apperror.New("INVALID_AMOUNT", "مبلغ نامعتبر", 400))
		return
	}
	mType := domain.BankMatchType(req.MatchType)
	if mType == "" {
		mType = domain.BankMatchManual
	}

	m, err := h.bankCRUD.CreateMatch(r.Context(), bank.CreateMatchInput{
		TenantID: tenantID, BankTransactionID: req.BankTransactionID,
		JournalLineID: req.JournalLineID, MatchedAmount: amt,
		MatchType: mType, UserID: userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToMatchResponse(m))
}

func (h *Handler) DeleteMatch(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.bankCRUD.DeleteMatch(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ════════════════════════════════════════════════════════════════
// Suggestions
// ════════════════════════════════════════════════════════════════

func (h *Handler) SuggestMatches(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	items, err := h.bankCRUD.SuggestMatches(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.MatchSuggestionResponse, len(items))
	for i, s := range items {
		out[i] = dto.ToSuggestionResponse(s)
	}
	response.OK(w, out)
}

func (h *Handler) ListUnmatchedLedgerLines(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	accID, err := uuid.Parse(q.Get("bank_account_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ACC", "bank_account_id نامعتبر", 400))
		return
	}
	fromDate, err := time.Parse("2006-01-02", q.Get("from_date"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "from_date نامعتبر", 400))
		return
	}
	toDate, err := time.Parse("2006-01-02", q.Get("to_date"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "to_date نامعتبر", 400))
		return
	}
	items, err := h.bankCRUD.ListUnmatchedLedgerLines(r.Context(), tenantID, accID, fromDate, toDate)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.UnmatchedLineResponse, len(items))
	for i, u := range items {
		out[i] = dto.ToUnmatchedLineResponse(u)
	}
	response.OK(w, out)
}

// ════════════════════════════════════════════════════════════════
// Reconciliation
// ════════════════════════════════════════════════════════════════

func (h *Handler) Reconcile(w http.ResponseWriter, r *http.Request) {
	var req dto.ReconcileRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	rec, err := h.bankCRUD.Reconcile(r.Context(), bank.ReconcileInput{
		TenantID: tenantID, StatementID: req.StatementID,
		Notes: req.Notes, UserID: userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToReconciliationResponse(rec))
}

func (h *Handler) ListReconciliations(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	accIDStr := r.URL.Query().Get("bank_account_id")
	if accIDStr == "" {
		response.Error(w, apperror.New("MISSING_ACC", "bank_account_id الزامی است", 400))
		return
	}
	accID, err := uuid.Parse(accIDStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_ACC", "bank_account_id نامعتبر", 400))
		return
	}
	items, err := h.bankCRUD.ListReconciliations(r.Context(), tenantID, accID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ReconciliationResponse, len(items))
	for i, rc := range items {
		out[i] = dto.ToReconciliationResponse(rc)
	}
	response.OK(w, out)
}
