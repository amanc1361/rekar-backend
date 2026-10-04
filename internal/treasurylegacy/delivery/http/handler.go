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
	"github.com/saas-accounting/backend/internal/treasurylegacy/delivery/dto"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
	"github.com/saas-accounting/backend/internal/treasurylegacy/usecase"
)

type Handler struct {
	cashBoxes *usecase.CashBoxUseCase
	banks     *usecase.BankAccountUseCase
}

// NewHandler — فقط تعریف صندوق و حساب بانکی صندوق فروشگاهی (POS) تا بازطراحی آن
func NewHandler(cb *usecase.CashBoxUseCase, b *usecase.BankAccountUseCase) *Handler {
	return &Handler{cashBoxes: cb, banks: b}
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

// ── Cheque Book Handlers ────────────────────────────────────────

// ── Treasury Transaction Handlers ────────────────────────────────

// ── Internal Transfer Handlers ──────────────────────────────────

// ── Bank Statement Handlers ─────────────────────────────────────

// ── Settings Handlers ───────────────────────────────────────────
