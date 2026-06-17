package http

import (
	"net/http"
	"time"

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

func (h *Handler) ListPayments(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	opts := domain.ListPaymentOptions{}
	if v := q.Get("fiscal_year_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			opts.FiscalYearID = &id
		}
	}
	if v := q.Get("customer_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			opts.CustomerID = &id
		}
	}
	if v := q.Get("sales_document_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			opts.SalesDocumentID = &id
		}
	}
	if v := q.Get("method"); v != "" {
		m := domain.PaymentMethod(v)
		opts.Method = &m
	}
	if v := q.Get("from_date"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			opts.FromDate = &t
		}
	}
	if v := q.Get("to_date"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			opts.ToDate = &t
		}
	}

	payments, err := h.payments.List(r.Context(), tenantID, opts)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.PaymentResponse, 0, len(payments))
	for _, p := range payments {
		out = append(out, dto.ToPaymentResponse(p))
	}
	response.OK(w, out)
}

func (h *Handler) GetPayment(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	p, err := h.payments.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPaymentResponse(p))
}

func (h *Handler) CreatePayment(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreatePaymentRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	payDate, err := time.Parse("2006-01-02", req.PaymentDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ پرداخت نامعتبر است", 400))
		return
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil {
		response.Error(w, apperror.New("INVALID_AMOUNT", "مبلغ نامعتبر است", 400))
		return
	}

	// Build allocations if provided
	var allocations []domain.AllocationInput
	if len(req.Allocations) > 0 {
		allocations = make([]domain.AllocationInput, 0, len(req.Allocations))
		for _, a := range req.Allocations {
			amt, _ := decimal.NewFromString(a.Amount)
			allocations = append(allocations, domain.AllocationInput{
				SalesDocumentID: a.SalesDocumentID,
				Amount:          amt,
			})
		}
	}

	p, err := h.payments.Create(r.Context(), &domain.CreatePaymentInput{
		TenantID:        tenantID,
		FiscalYearID:    req.FiscalYearID,
		PaymentDate:     payDate,
		CustomerID:      req.CustomerID,
		SalesDocumentID: req.SalesDocumentID,
		Allocations:     allocations,
		Method:          domain.PaymentMethod(req.Method),
		Amount:          amount,
		Reference:       req.Reference,
		Description:     req.Description,
		CashAccountID:   req.CashAccountID,
		CreatedBy:       userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToPaymentResponse(p))
}

func (h *Handler) VoidPayment(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.VoidPaymentRequest
	_ = decode(r, &req)

	if err := h.payments.Void(r.Context(), tenantID, id, userID, req.Reason); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) GetPaymentAllocations(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	allocs, err := h.payments.GetAllocations(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}

	type item struct {
		ID              string `json:"id"`
		SalesDocumentID string `json:"sales_document_id"`
		Amount          string `json:"amount"`
		CreatedAt       string `json:"created_at"`
	}
	out := make([]item, 0, len(allocs))
	for _, a := range allocs {
		out = append(out, item{
			ID:              a.ID.String(),
			SalesDocumentID: a.SalesDocumentID.String(),
			Amount:          a.Amount.String(),
			CreatedAt:       a.CreatedAt.Format("2006-01-02T15:04:05Z"),
		})
	}
	response.OK(w, out)
}

// ListOutstandingInvoices — GET /sales/customers/{id}/outstanding-invoices
// فاکتورهای باز (پرداخت‌نشده) یک مشتری برای تسویه‌ی دریافت
func (h *Handler) ListOutstandingInvoices(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	customerID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_CUSTOMER", "شناسه مشتری نامعتبر است", 400))
		return
	}
	invoices, err := h.payments.ListOutstandingByCustomer(r.Context(), tenantID, customerID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, invoices)
}
