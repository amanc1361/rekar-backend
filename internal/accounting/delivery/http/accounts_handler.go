package http

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

// CreateAccount POST /accounting/accounts
func (h *Handler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateAccountRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	var parentID *uuid.UUID
	if req.ParentID != nil && *req.ParentID != "" {
		pid, err := uuid.Parse(*req.ParentID)
		if err != nil {
			response.Error(w, apperror.New("INVALID_PARENT_ID", "شناسه‌ی والد نامعتبر است", 400))
			return
		}
		parentID = &pid
	}

	in := &domain.CreateAccountInput{
		TenantID: tenantID, ParentID: parentID,
		Code: req.Code, Name: req.Name, Description: req.Description,
		Atr:          req.Atr,
		TafsiliTypes: req.TafsiliTypeIDs,
	}
	created, err := h.createAcc.Execute(r.Context(), in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.Created(w, dto.ToAccountResponse(created))
}

// UpdateAccount PUT /accounting/accounts/:id
func (h *Handler) UpdateAccount(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.UpdateAccountRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := &domain.UpdateAccountInput{
		Name: req.Name, Description: req.Description, IsActive: req.IsActive,
		RequiredDimensions: req.RequiredDimensions,
		AllowedDimensions:  req.AllowedDimensions,
		Atr:                req.Atr,
		ConfirmReserved:    req.ConfirmReserved,
	}
	updated, err := h.updateAcc.Execute(r.Context(), tenantID, id, in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.ToAccountResponse(updated))
}

// DeleteAccount DELETE /accounting/accounts/:id
func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	confirm := r.URL.Query().Get("confirm_reserved") == "true"
	if err := h.deleteAcc.Execute(r.Context(), tenantID, id, userID, confirm); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ListAccounts GET /accounting/accounts
func (h *Handler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	filter := domain.AccountFilter{SearchQuery: q.Get("q")}

	if v := q.Get("account_type"); v != "" {
		t := domain.AccountType(v)
		filter.AccountType = &t
	}
	if v := q.Get("postable"); v != "" {
		b := v == "true"
		filter.IsPostable = &b
	}
	if v := q.Get("active"); v != "" {
		b := v == "true"
		filter.IsActive = &b
	}
	if v := q.Get("level"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			filter.Level = &n
		}
	}
	if v := q.Get("parent_id"); v != "" {
		if pid, err := uuid.Parse(v); err == nil {
			filter.ParentID = &pid
		}
	}

	accs, err := h.listAcc.Execute(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAccountListResponse(accs))
}

// GetAccount GET /accounting/accounts/{id}
func (h *Handler) GetAccount(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر است", 400))
		return
	}
	acc, err := h.getAcc.Execute(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAccountResponse(acc))
}

// GetAccountTree GET /accounting/accounts/tree
func (h *Handler) GetAccountTree(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	roots, err := h.treeAcc.Execute(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTreeResponse(roots))
}

// SearchAccounts GET /accounting/accounts/search
func (h *Handler) SearchAccounts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	query := q.Get("q")
	postableOnly := q.Get("postable_only") == "true"
	limit, _ := strconv.Atoi(q.Get("limit"))
	var level *int
	if raw := q.Get("level"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > 20 {
			response.Error(w, apperror.New("ACCOUNT_LEVEL_INVALID", "سطح حساب معتبر نیست", http.StatusBadRequest))
			return
		}
		level = &parsed
	}

	results, err := h.searchAcc.Execute(r.Context(), tenantID, query, postableOnly, level, limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAccountListResponse(results))
}

// SeedDefaultAccounts POST /accounting/accounts/seed-default
// نکته: این endpoint فقط برای owner و فقط اگر هیچ سرفصلی ندارد
func (h *Handler) SeedDefaultAccounts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if err := h.seedAcc.Execute(r.Context(), tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"message": "default chart of accounts seeded successfully"})
}

// NextCode GET /accounting/accounts/next-code?parent_id=...
// کد پیشنهادی بعدی برای فرزند parent (یا ریشه) را برمی‌گرداند
func (h *Handler) NextCode(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var parentID *uuid.UUID
	if v := r.URL.Query().Get("parent_id"); v != "" {
		pid, err := uuid.Parse(v)
		if err != nil {
			response.Error(w, apperror.New("INVALID_PARENT_ID", "parent_id نامعتبر", 400))
			return
		}
		parentID = &pid
	}
	// از repo مستقیم استفاده می‌کنیم؛ NextChildCode باید روی usecase تعریف بشود
	code, err := h.nextCodeAcc.Execute(r.Context(), tenantID, parentID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"code": code})
}
