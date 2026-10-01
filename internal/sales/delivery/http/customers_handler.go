package http

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/delivery/dto"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/sales/usecase/customers"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
	"github.com/shopspring/decimal"
)

func (h *Handler) ListCustomers(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	opts := domain.ListCustomerOptions{}
	if r.URL.Query().Get("active") == "true" {
		opts.ActiveOnly = true
	}
	if t := r.URL.Query().Get("type"); t != "" {
		ct := domain.CustomerType(t)
		opts.CustomerType = &ct
	}
	opts.Search = r.URL.Query().Get("search")

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if perPage > 0 {
		opts.Limit = perPage
		opts.Offset = (page - 1) * perPage
	}

	customers, total, err := h.customers.List(r.Context(), tenantID, opts)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.CustomerResponse, 0, len(customers))
	for _, c := range customers {
		out = append(out, dto.ToCustomerResponse(c))
	}
	if perPage > 0 {
		response.OKWithMeta(w, out, response.NewMeta(page, perPage, total))
	} else {
		response.OK(w, out)
	}
}

// NextCustomerCode — GET /sales/customers/next-code
func (h *Handler) NextCustomerCode(w http.ResponseWriter, r *http.Request) {
	code, err := h.customers.NextCode(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
	response.OK(w, map[string]string{"code": code})
}

func (h *Handler) SearchCustomers(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query().Get("q")
	customers, err := h.customers.Search(r.Context(), tenantID, q)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.CustomerResponse, 0, len(customers))
	for _, c := range customers {
		out = append(out, dto.ToCustomerResponse(c))
	}
	response.OK(w, out)
}

func (h *Handler) GetCustomer(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	c, err := h.customers.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCustomerResponse(c))
}

func (h *Handler) CreateCustomer(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req dto.CreateCustomerRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	creditLimit := decimal.Zero
	if req.CreditLimit != "" {
		creditLimit, _ = decimal.NewFromString(req.CreditLimit)
	}
	ctype := domain.CustomerTypePerson
	if req.CustomerType != "" {
		ctype = domain.CustomerType(req.CustomerType)
	}

	c, err := h.customers.Create(r.Context(), &domain.CreateCustomerInput{
		TenantID: tenantID, Code: req.Code, Name: req.Name,
		CustomerType: ctype,
		Phone:        req.Phone, Email: req.Email, Address: req.Address,
		PostalCode: req.PostalCode, City: req.City,
		NationalID: req.NationalID, TaxID: req.TaxID, EconomicCode: req.EconomicCode,
		CreditLimit: creditLimit, PaymentTermsDays: req.PaymentTermsDays,
		ReceivableAccountID: req.ReceivableAccountID,
		Notes:               req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToCustomerResponse(c))
}

func (h *Handler) UpdateCustomer(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.UpdateCustomerRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	creditLimit := decimal.Zero
	if req.CreditLimit != "" {
		creditLimit, _ = decimal.NewFromString(req.CreditLimit)
	}
	ctype := domain.CustomerTypePerson
	if req.CustomerType != "" {
		ctype = domain.CustomerType(req.CustomerType)
	}

	c, err := h.customers.Update(r.Context(), tenantID, id, &domain.UpdateCustomerInput{
		Name: req.Name, CustomerType: ctype,
		Phone: req.Phone, Email: req.Email, Address: req.Address,
		PostalCode: req.PostalCode, City: req.City,
		NationalID: req.NationalID, TaxID: req.TaxID, EconomicCode: req.EconomicCode,
		CreditLimit: creditLimit, PaymentTermsDays: req.PaymentTermsDays,
		ReceivableAccountID: req.ReceivableAccountID,
		IsActive:            req.IsActive, Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCustomerResponse(c))
}

func (h *Handler) DeleteCustomer(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.customers.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) GetCustomerBalance(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	totalInv, totalPaid, err := h.documents.GetCustomerBalance(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}

	totalInvD, _ := decimal.NewFromString(totalInv)
	totalPaidD, _ := decimal.NewFromString(totalPaid)
	balance := totalInvD.Sub(totalPaidD)

	response.OK(w, &dto.CustomerBalanceResponse{
		TotalInvoices: totalInv,
		TotalPaid:     totalPaid,
		Balance:       balance.String(),
	})
}

// CheckCreditLimit GET /sales/customers/{id}/credit-check?amount=...
// بررسی سقف اعتبار مشتری برای یک مبلغ فاکتور جدید
func (h *Handler) CheckCreditLimit(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	amount, _ := decimal.NewFromString(r.URL.Query().Get("amount"))
	result, err := h.documents.CheckCreditLimit(r.Context(), tenantID, id, amount)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{
		"credit_limit":      result.CreditLimit.String(),
		"current_balance":   result.CurrentBalance.String(),
		"new_invoice_total": result.NewInvoiceTotal.String(),
		"projected_balance": result.ProjectedBalance.String(),
		"has_limit":         result.HasLimit,
		"exceeded":          result.Exceeded,
		"available_credit":  result.AvailableCredit.String(),
	})
}

// ── EnsureCustomerSub — تضمین تفصیلی شناور مشتری ──────────────────
// POST /sales/customers/{id}/ensure-floating-sub
// برای انتخاب‌گر تفصیلی در سند دستی: اگر مشتری تفصیلی ندارد، می‌سازد.

func (h *Handler) SetEnsureSubUseCase(uc *customers.EnsureSubUseCase) {
	h.ensureSub = uc
}

func (h *Handler) EnsureCustomerSub(w http.ResponseWriter, r *http.Request) {
	if h.ensureSub == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس در دسترس نیست", 500))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	sub, err := h.ensureSub.Execute(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{
		"id":                sub.ID,
		"dimension_type_id": sub.DimensionTypeID,
		"code":              sub.Code,
		"name":              sub.Name,
	})
}
