package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/treasury/delivery/dto"
	"github.com/saas-accounting/backend/internal/treasury/domain"
	"github.com/saas-accounting/backend/internal/treasury/usecase"
)

type Handler struct {
	cashBoxes    *usecase.CashBoxUseCase
	banks        *usecase.BankAccountUseCase
	cheques      *usecase.ChequeUseCase
	chequeBooks  *usecase.ChequeBookUseCase
	transactions *usecase.TransactionUseCase
	transfers    *usecase.TransferUseCase
	statements   *usecase.StatementUseCase
	settings     *usecase.SettingsUseCase
}

func NewHandler(
	cb *usecase.CashBoxUseCase,
	b *usecase.BankAccountUseCase,
	ch *usecase.ChequeUseCase,
	cbook *usecase.ChequeBookUseCase,
	tx *usecase.TransactionUseCase,
	tr *usecase.TransferUseCase,
	st *usecase.StatementUseCase,
	s *usecase.SettingsUseCase,
) *Handler {
	return &Handler{
		cashBoxes: cb, banks: b, cheques: ch, chequeBooks: cbook,
		transactions: tx, transfers: tr, statements: st, settings: s,
	}
}

func decode(r *http.Request, target interface{}) error {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_UUID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

func parseUUIDQuery(r *http.Request, k string) *uuid.UUID {
	v := r.URL.Query().Get(k)
	if v == "" {
		return nil
	}
	id, err := uuid.Parse(v)
	if err != nil {
		return nil
	}
	return &id
}

func parseInt(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

func parseBool(s string) *bool {
	if s == "" {
		return nil
	}
	b := s == "true" || s == "1"
	return &b
}

// ── Cash Box Handlers ────────────────────────────────────────

func (h *Handler) CreateCashBox(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateCashBoxRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	in := &domain.CreateCashBoxInput{
		TenantID: tenantID, Code: req.Code, Name: req.Name, Description: req.Description,
		CurrencyCode: req.CurrencyCode, LedgerAccountID: req.LedgerAccountID,
		CustodianName: req.CustodianName, Location: req.Location, IsDefault: req.IsDefault,
	}
	cb, err := h.cashBoxes.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.CashBoxToResponse(cb))
}

func (h *Handler) GetCashBox(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	cb, err := h.cashBoxes.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	resp := dto.CashBoxToResponse(cb)
	if bal, err := h.cashBoxes.GetBalance(r.Context(), id, tenantID); err == nil {
		resp.Balance = bal.String()
	}
	response.OK(w, resp)
}

func (h *Handler) ListCashBoxes(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	f := &domain.ListCashBoxesFilter{TenantID: tenantID, IsActive: parseBool(r.URL.Query().Get("is_active"))}
	list, err := h.cashBoxes.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.CashBoxResponse, 0, len(list))
	for _, c := range list {
		resp := dto.CashBoxToResponse(c)
		if bal, err := h.cashBoxes.GetBalance(r.Context(), c.ID, tenantID); err == nil {
			resp.Balance = bal.String()
		}
		out = append(out, resp)
	}
	response.OK(w, out)
}

func (h *Handler) UpdateCashBox(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req dto.UpdateCashBoxRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	cb, err := h.cashBoxes.Update(r.Context(), id, tenantID, &domain.UpdateCashBoxInput{
		Name: req.Name, Description: req.Description,
		LedgerAccountID: req.LedgerAccountID, CustodianName: req.CustodianName,
		Location: req.Location, IsActive: req.IsActive, IsDefault: req.IsDefault,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.CashBoxToResponse(cb))
}

func (h *Handler) DeleteCashBox(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.cashBoxes.Delete(r.Context(), id, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Bank Account Handlers ─────────────────────────────────────

func (h *Handler) CreateBank(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateBankAccountRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	in := &domain.CreateBankAccountInput{
		TenantID: tenantID, Code: req.Code, Name: req.Name, Description: req.Description,
		BankName: req.BankName, BranchName: req.BranchName, BranchCode: req.BranchCode,
		AccountNumber: req.AccountNumber, IBAN: req.IBAN, CardNumber: req.CardNumber,
		SwiftCode: req.SwiftCode, AccountType: req.AccountType, CurrencyCode: req.CurrencyCode,
		LedgerAccountID: req.LedgerAccountID, HolderName: req.HolderName,
		OpeningBalance: dto.ParseDecimal(req.OpeningBalance), IsDefault: req.IsDefault, Notes: req.Notes,
	}
	b, err := h.banks.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.BankAccountToResponse(b))
}

func (h *Handler) GetBank(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	b, err := h.banks.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	resp := dto.BankAccountToResponse(b)
	if bal, err := h.banks.GetBalance(r.Context(), id, tenantID); err == nil {
		resp.Balance = bal.String()
	}
	response.OK(w, resp)
}

func (h *Handler) ListBanks(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	list, err := h.banks.List(r.Context(), &domain.ListBankAccountsFilter{TenantID: tenantID, IsActive: parseBool(r.URL.Query().Get("is_active"))})
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.BankAccountResponse, 0, len(list))
	for _, b := range list {
		resp := dto.BankAccountToResponse(b)
		if bal, err := h.banks.GetBalance(r.Context(), b.ID, tenantID); err == nil {
			resp.Balance = bal.String()
		}
		out = append(out, resp)
	}
	response.OK(w, out)
}

func (h *Handler) UpdateBank(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req dto.UpdateBankAccountRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	b, err := h.banks.Update(r.Context(), id, tenantID, &domain.UpdateBankAccountInput{
		Name: req.Name, Description: req.Description,
		BranchName: req.BranchName, BranchCode: req.BranchCode,
		IBAN: req.IBAN, CardNumber: req.CardNumber, SwiftCode: req.SwiftCode,
		AccountType: req.AccountType, LedgerAccountID: req.LedgerAccountID,
		HolderName: req.HolderName, IsActive: req.IsActive, IsDefault: req.IsDefault, Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.BankAccountToResponse(b))
}

func (h *Handler) DeleteBank(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.banks.Delete(r.Context(), id, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Cheque Handlers ────────────────────────────────────────────

func (h *Handler) CreateCheque(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateChequeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	issueDate, _ := dto.ParseDate(req.IssueDate)
	dueDate, _ := dto.ParseDate(req.DueDate)

	in := &domain.CreateChequeInput{
		TenantID: tenantID, Direction: req.Direction,
		ChequeNumber: req.ChequeNumber, SerialNumber: req.SerialNumber,
		BankAccountID: req.BankAccountID, ChequeBookID: req.ChequeBookID,
		BankName: req.BankName, BranchName: req.BranchName,
		IssueDate: issueDate, DueDate: dueDate,
		Amount: dto.ParseDecimal(req.Amount), CurrencyCode: req.CurrencyCode,
		PayerName: req.PayerName, PayerIDNo: req.PayerIDNo, PayeeName: req.PayeeName,
		CustomerID: req.CustomerID, SupplierID: req.SupplierID,
		Description: req.Description, Notes: req.Notes,
		CreatedBy: userID,
	}
	c, err := h.cheques.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

func (h *Handler) GetCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	c, err := h.cheques.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

func (h *Handler) ListCheques(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	f := &domain.ListChequesFilter{
		TenantID:   tenantID,
		CustomerID: parseUUIDQuery(r, "customer_id"),
		SupplierID: parseUUIDQuery(r, "supplier_id"),
		Search:     q.Get("search"),
		Page:       parseInt(q.Get("page"), 1),
		PerPage:    parseInt(q.Get("per_page"), 50),
	}
	if d := q.Get("direction"); d != "" {
		dir := domain.ChequeDirection(d)
		f.Direction = &dir
	}
	if s := q.Get("status"); s != "" {
		st := domain.ChequeStatus(s)
		f.Status = &st
	}
	if v := q.Get("from"); v != "" {
		if t, err := dto.ParseDate(v); err == nil {
			f.FromDate = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := dto.ParseDate(v); err == nil {
			f.ToDate = &t
		}
	}
	if v := q.Get("due_from"); v != "" {
		if t, err := dto.ParseDate(v); err == nil {
			f.DueFrom = &t
		}
	}
	if v := q.Get("due_to"); v != "" {
		if t, err := dto.ParseDate(v); err == nil {
			f.DueTo = &t
		}
	}

	list, total, err := h.cheques.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ChequeResponse, 0, len(list))
	for _, c := range list {
		out = append(out, dto.ChequeToResponse(c))
	}
	response.OK(w, map[string]any{
		"data": out, "total": total, "page": f.Page, "per_page": f.PerPage,
	})
}

func (h *Handler) DeleteCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.cheques.Delete(r.Context(), id, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// State transitions

func (h *Handler) DepositCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req dto.ChequeDepositRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	depositDate, _ := dto.ParseDate(req.DepositDate)
	c, err := h.cheques.Deposit(r.Context(), id, tenantID, req.BankAccountID, req.FiscalYearID, userID, depositDate)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

func (h *Handler) ClearCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req dto.ChequeClearRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	clearedDate, _ := dto.ParseDate(req.ClearedDate)
	c, err := h.cheques.Clear(r.Context(), id, tenantID, clearedDate)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

func (h *Handler) BounceCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req dto.ChequeBounceRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	bouncedDate, _ := dto.ParseDate(req.BouncedDate)
	c, err := h.cheques.Bounce(r.Context(), id, tenantID, req.CustomerAccountID, req.FiscalYearID, userID, bouncedDate, req.Reason)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

func (h *Handler) ReturnChequeToPayer(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req dto.ChequeReasonRequest
	_ = decode(r, &req)
	c, err := h.cheques.ReturnToPayer(r.Context(), id, tenantID, req.Reason)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

func (h *Handler) IssueCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	c, err := h.cheques.Issue(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

func (h *Handler) PayCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req dto.ChequeClearRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	paidDate, _ := dto.ParseDate(req.ClearedDate)
	c, err := h.cheques.Pay(r.Context(), id, tenantID, paidDate)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

func (h *Handler) BounceIssuedCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req dto.ChequeBounceRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	bouncedDate, _ := dto.ParseDate(req.BouncedDate)
	c, err := h.cheques.BounceIssued(r.Context(), id, tenantID, bouncedDate, req.Reason)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

func (h *Handler) CancelCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req dto.ChequeReasonRequest
	_ = decode(r, &req)
	c, err := h.cheques.Cancel(r.Context(), id, tenantID, req.Reason)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeToResponse(c))
}

// ── Cheque Book Handlers ────────────────────────────────────────

func (h *Handler) CreateChequeBook(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateChequeBookRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	received, _ := dto.ParseDate(req.ReceivedDate)
	cb, err := h.chequeBooks.Create(r.Context(), &domain.CreateChequeBookInput{
		TenantID: tenantID, BankAccountID: req.BankAccountID,
		SeriesNumber: req.SeriesNumber, StartNumber: req.StartNumber, EndNumber: req.EndNumber,
		ReceivedDate: received, Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ChequeBookToResponse(cb))
}

func (h *Handler) ListChequeBooks(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	bankID := parseUUIDQuery(r, "bank_account_id")
	if bankID == nil {
		response.Error(w, apperror.New("MISSING_BANK", "شناسه بانک الزامی است", 400))
		return
	}
	list, err := h.chequeBooks.ListByBank(r.Context(), tenantID, *bankID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ChequeBookResponse, 0, len(list))
	for _, b := range list {
		out = append(out, dto.ChequeBookToResponse(b))
	}
	response.OK(w, out)
}

func (h *Handler) DeleteChequeBook(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.chequeBooks.Delete(r.Context(), id, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Treasury Transaction Handlers ────────────────────────────────

func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateTreasuryTxRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	txDate, _ := dto.ParseDate(req.TransactionDate)

	tx, err := h.transactions.Create(r.Context(), &domain.CreateTreasuryTxInput{
		TenantID: tenantID, FiscalYearID: req.FiscalYearID,
		TransactionDate: txDate, Direction: req.Direction, Method: req.Method,
		AccountType: req.AccountType, CashBoxID: req.CashBoxID, BankAccountID: req.BankAccountID,
		Amount: dto.ParseDecimal(req.Amount), CurrencyCode: req.CurrencyCode,
		CounterpartyAccountID: req.CounterpartyAccountID,
		Reference: req.Reference, Description: req.Description, ChequeID: req.ChequeID,
		CreatedBy: userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.TreasuryTxToResponse(tx))
}

func (h *Handler) GetTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	tx, err := h.transactions.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.TreasuryTxToResponse(tx))
}

func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	f := &domain.ListTreasuryTxFilter{
		TenantID:      tenantID,
		FiscalYearID:  parseUUIDQuery(r, "fiscal_year_id"),
		CashBoxID:     parseUUIDQuery(r, "cash_box_id"),
		BankAccountID: parseUUIDQuery(r, "bank_account_id"),
		Search:        q.Get("search"),
		Page:          parseInt(q.Get("page"), 1),
		PerPage:       parseInt(q.Get("per_page"), 50),
		IsReconciled:  parseBool(q.Get("is_reconciled")),
		IsVoided:      parseBool(q.Get("is_voided")),
	}
	if v := q.Get("account_type"); v != "" {
		at := domain.TreasuryAccountType(v)
		f.AccountType = &at
	}
	if v := q.Get("direction"); v != "" {
		dir := domain.TreasuryDirection(v)
		f.Direction = &dir
	}
	if v := q.Get("method"); v != "" {
		m := domain.TreasuryMethod(v)
		f.Method = &m
	}
	if v := q.Get("from"); v != "" {
		if t, err := dto.ParseDate(v); err == nil {
			f.FromDate = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := dto.ParseDate(v); err == nil {
			f.ToDate = &t
		}
	}
	list, total, err := h.transactions.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.TreasuryTxResponse, 0, len(list))
	for _, t := range list {
		out = append(out, dto.TreasuryTxToResponse(t))
	}
	response.OK(w, map[string]any{
		"data": out, "total": total, "page": f.Page, "per_page": f.PerPage,
	})
}

func (h *Handler) VoidTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req dto.VoidRequest
	_ = decode(r, &req)
	if err := h.transactions.Void(r.Context(), id, tenantID, userID, req.Reason); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) ReconcileTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req dto.ReconcileRequest
	_ = decode(r, &req)
	if err := h.transactions.MarkReconciled(r.Context(), id, tenantID, req.Reference); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) UnreconcileTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.transactions.UnmarkReconciled(r.Context(), id, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Internal Transfer Handlers ──────────────────────────────────

func (h *Handler) CreateTransfer(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateTransferRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	transferDate, _ := dto.ParseDate(req.TransferDate)

	t, err := h.transfers.Create(r.Context(), &domain.CreateInternalTransferInput{
		TenantID: tenantID, FiscalYearID: req.FiscalYearID,
		TransferDate: transferDate,
		FromType: req.FromType, FromCashBoxID: req.FromCashBoxID, FromBankID: req.FromBankID,
		ToType: req.ToType, ToCashBoxID: req.ToCashBoxID, ToBankID: req.ToBankID,
		Amount: dto.ParseDecimal(req.Amount), Fee: dto.ParseDecimal(req.Fee),
		FeeAccountID: req.FeeAccountID, Method: req.Method,
		Reference: req.Reference, Description: req.Description, CreatedBy: userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.TransferToResponse(t))
}

func (h *Handler) GetTransfer(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	t, err := h.transfers.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.TransferToResponse(t))
}

func (h *Handler) ListTransfers(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	f := &domain.ListTransfersFilter{
		TenantID:     tenantID,
		FiscalYearID: parseUUIDQuery(r, "fiscal_year_id"),
		Page:         parseInt(q.Get("page"), 1),
		PerPage:      parseInt(q.Get("per_page"), 50),
	}
	if v := q.Get("from"); v != "" {
		if t, err := dto.ParseDate(v); err == nil {
			f.FromDate = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := dto.ParseDate(v); err == nil {
			f.ToDate = &t
		}
	}
	list, total, err := h.transfers.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.InternalTransferResponse, 0, len(list))
	for _, t := range list {
		out = append(out, dto.TransferToResponse(t))
	}
	response.OK(w, map[string]any{
		"data": out, "total": total, "page": f.Page, "per_page": f.PerPage,
	})
}

func (h *Handler) VoidTransfer(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req dto.VoidRequest
	_ = decode(r, &req)
	if err := h.transfers.Void(r.Context(), id, tenantID, userID, req.Reason); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Bank Statement Handlers ─────────────────────────────────────

func (h *Handler) CreateStatement(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateBankStatementRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	stmtDate, _ := dto.ParseDate(req.StatementDate)
	from, _ := dto.ParseDate(req.PeriodStart)
	to, _ := dto.ParseDate(req.PeriodEnd)

	in := &domain.CreateBankStatementInput{
		TenantID: tenantID, BankAccountID: req.BankAccountID,
		StatementDate: stmtDate, PeriodStart: from, PeriodEnd: to,
		OpeningBalance: dto.ParseDecimal(req.OpeningBalance),
		ClosingBalance: dto.ParseDecimal(req.ClosingBalance),
		Notes:          req.Notes,
		CreatedBy:      userID,
	}
	for _, l := range req.Lines {
		lineDate, _ := dto.ParseDate(l.LineDate)
		in.Lines = append(in.Lines, domain.CreateBankStatementLineInput{
			LineDate: lineDate, Description: l.Description, Reference: l.Reference,
			Debit: dto.ParseDecimal(l.Debit), Credit: dto.ParseDecimal(l.Credit),
		})
	}
	s, err := h.statements.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.StatementToResponse(s))
}

func (h *Handler) GetStatement(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.statements.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.StatementToResponse(s))
}

func (h *Handler) ListStatements(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	bankID := parseUUIDQuery(r, "bank_account_id")
	if bankID == nil {
		response.Error(w, apperror.New("MISSING_BANK", "شناسه بانک الزامی است", 400))
		return
	}
	list, err := h.statements.ListByBank(r.Context(), tenantID, *bankID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.BankStatementResponse, 0, len(list))
	for _, s := range list {
		out = append(out, dto.StatementToResponse(s))
	}
	response.OK(w, out)
}

func (h *Handler) DeleteStatement(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.statements.Delete(r.Context(), id, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) MatchStatementLine(w http.ResponseWriter, r *http.Request) {
	lineID, err := uuidParam(r, "lineId")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	var req dto.MatchLineRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.statements.MatchLine(r.Context(), lineID, req.TransactionID, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) UnmatchStatementLine(w http.ResponseWriter, r *http.Request) {
	lineID, err := uuidParam(r, "lineId")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.statements.UnmatchLine(r.Context(), lineID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) SuggestStatementMatches(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	suggestions, err := h.statements.SuggestMatches(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.MatchSuggestion, 0, len(suggestions))
	for lineID, txs := range suggestions {
		txResps := make([]*dto.TreasuryTxResponse, 0, len(txs))
		for _, tx := range txs {
			txResps = append(txResps, dto.TreasuryTxToResponse(tx))
		}
		out = append(out, &dto.MatchSuggestion{
			LineID: lineID.String(), Transactions: txResps,
		})
	}
	response.OK(w, out)
}

// ── Settings Handlers ───────────────────────────────────────────

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.settings.Get(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.SettingsToResponse(s))
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req dto.UpdateSettingsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	s := &domain.TreasurySettings{
		TenantID:                         tenantID,
		DefaultCashBoxID:                 req.DefaultCashBoxID,
		DefaultBankAccountID:             req.DefaultBankAccountID,
		DefaultChequeReceivableAccountID: req.DefaultChequeReceivableAccountID,
		DefaultChequePayableAccountID:    req.DefaultChequePayableAccountID,
		DefaultBankFeeAccountID:          req.DefaultBankFeeAccountID,
	}
	if err := h.settings.Update(r.Context(), s); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.SettingsToResponse(s))
}
