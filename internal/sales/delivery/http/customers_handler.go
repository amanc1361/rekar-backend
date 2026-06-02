package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/delivery/dto"
	"github.com/saas-accounting/backend/internal/sales/domain"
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
	customers, err := h.customers.List(r.Context(), tenantID, opts)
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
