package http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

// RegisterResponse — خروجی API برای یک صندوق فروشگاه
type RegisterResponse struct {
	ID               uuid.UUID  `json:"id"`
	Name             string     `json:"name"`
	Code             string     `json:"code"`
	CashAccountID    *uuid.UUID `json:"cash_account_id,omitempty"`
	CardAccountID    *uuid.UUID `json:"card_account_id,omitempty"`
	RevenueAccountID *uuid.UUID `json:"revenue_account_id,omitempty"`
	VATAccountID     *uuid.UUID `json:"vat_account_id,omitempty"`
	CashBoxID        *uuid.UUID `json:"cash_box_id,omitempty"`
	BankAccountID    *uuid.UUID `json:"bank_account_id,omitempty"`
	IsActive         bool       `json:"is_active"`
}

func toRegisterResponse(r *domain.Register) *RegisterResponse {
	return &RegisterResponse{
		ID:               r.ID,
		Name:             r.Name,
		Code:             r.Code,
		CashAccountID:    r.CashAccountID,
		CardAccountID:    r.CardAccountID,
		RevenueAccountID: r.RevenueAccountID,
		VATAccountID:     r.VATAccountID,
		CashBoxID:        r.CashBoxID,
		BankAccountID:    r.BankAccountID,
		IsActive:         r.IsActive,
	}
}

// RegisterRequest — ورودی ساخت/ویرایش صندوق
type RegisterRequest struct {
	Name             string     `json:"name"`
	Code             string     `json:"code"`
	CashAccountID    *uuid.UUID `json:"cash_account_id,omitempty"`
	CardAccountID    *uuid.UUID `json:"card_account_id,omitempty"`
	RevenueAccountID *uuid.UUID `json:"revenue_account_id,omitempty"`
	VATAccountID     *uuid.UUID `json:"vat_account_id,omitempty"`
	CashBoxID        *uuid.UUID `json:"cash_box_id,omitempty"`
	BankAccountID    *uuid.UUID `json:"bank_account_id,omitempty"`
	IsActive         *bool      `json:"is_active,omitempty"`
}

// ListRegisters — فهرست صندوق‌های فروشگاه
func (h *Handler) ListRegisters(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	activeOnly := r.URL.Query().Get("active") == "true"
	list, err := h.registers.List(r.Context(), tenantID, activeOnly)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*RegisterResponse, 0, len(list))
	for _, reg := range list {
		out = append(out, toRegisterResponse(reg))
	}
	response.OK(w, out)
}

// GetRegister — جزئیات یک صندوق
func (h *Handler) GetRegister(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "registerID"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	reg, err := h.registers.GetByID(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toRegisterResponse(reg))
}

// CreateRegister — ساخت صندوق جدید
func (h *Handler) CreateRegister(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if req.Name == "" || req.Code == "" {
		response.Error(w, apperror.New("INVALID_INPUT", "نام و کد صندوق الزامی است", 400))
		return
	}
	reg, err := h.registers.Create(r.Context(), &domain.CreateRegisterInput{
		TenantID:         tenantID,
		Name:             req.Name,
		Code:             req.Code,
		CashAccountID:    req.CashAccountID,
		CardAccountID:    req.CardAccountID,
		RevenueAccountID: req.RevenueAccountID,
		VATAccountID:     req.VATAccountID,
		CashBoxID:        req.CashBoxID,
		BankAccountID:    req.BankAccountID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, toRegisterResponse(reg))
}

// UpdateRegister — ویرایش صندوق (شامل اتصال صندوق/بانک خزانه)
func (h *Handler) UpdateRegister(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "registerID"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	// مقادیر فعلی را می‌خوانیم تا فیلدهای ارسال‌نشده حفظ شوند
	current, err := h.registers.GetByID(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	name := current.Name
	if req.Name != "" {
		name = req.Name
	}
	isActive := current.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	// برای فیلدهای حساب: اگر در درخواست آمده‌اند (حتی nil صریح)، اعمال می‌شوند.
	// چون pointer هستند و تشخیص "ارسال‌نشده" از "nil صریح" بدون map سخت است،
	// از مقدار درخواست استفاده می‌کنیم اگر غیر-nil باشد، وگرنه مقدار فعلی.
	pick := func(reqV, curV *uuid.UUID) *uuid.UUID {
		if reqV != nil {
			return reqV
		}
		return curV
	}

	reg, err := h.registers.Update(r.Context(), id, tenantID, name,
		pick(req.CashAccountID, current.CashAccountID),
		pick(req.CardAccountID, current.CardAccountID),
		pick(req.RevenueAccountID, current.RevenueAccountID),
		pick(req.VATAccountID, current.VATAccountID),
		pick(req.CashBoxID, current.CashBoxID),
		pick(req.BankAccountID, current.BankAccountID),
		isActive,
	)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toRegisterResponse(reg))
}
