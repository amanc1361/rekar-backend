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

func (h *Handler) ListSalesDocs(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	opts := domain.ListSalesDocOptions{Limit: 100, Offset: 0}
	if v := q.Get("fiscal_year_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil { opts.FiscalYearID = &id }
	}
	if v := q.Get("type"); v != "" {
		t := domain.SalesDocType(v)
		opts.DocumentType = &t
	}
	if v := q.Get("status"); v != "" {
		s := domain.SalesDocStatus(v)
		opts.Status = &s
	}
	if v := q.Get("customer_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil { opts.CustomerID = &id }
	}
	if v := q.Get("from_date"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil { opts.FromDate = &t }
	}
	if v := q.Get("to_date"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil { opts.ToDate = &t }
	}

	docs, err := h.documents.List(r.Context(), tenantID, opts)
	if err != nil { response.Error(w, err); return }
	out := make([]*dto.SalesDocResponse, 0, len(docs))
	for _, d := range docs { out = append(out, dto.ToSalesDocResponse(d)) }
	response.OK(w, out)
}

func (h *Handler) GetSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil { response.Error(w, apperror.ErrInvalidJSON); return }
	d, err := h.documents.Get(r.Context(), tenantID, id)
	if err != nil { response.Error(w, err); return }
	response.OK(w, dto.ToSalesDocResponse(d))
}

func (h *Handler) CreateSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateSalesDocRequest
	if err := decode(r, &req); err != nil { response.Error(w, err); return }
	if errs := validator.Validate(&req); errs != nil { response.ValidationError(w, errs); return }

	in, err := buildCreateInput(tenantID, userID, &req)
	if err != nil { response.Error(w, err); return }

	d, err := h.documents.Create(r.Context(), in)
	if err != nil { response.Error(w, err); return }
	response.Created(w, dto.ToSalesDocResponse(d))
}

func (h *Handler) UpdateSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil { response.Error(w, apperror.ErrInvalidJSON); return }

	var req dto.CreateSalesDocRequest
	if err := decode(r, &req); err != nil { response.Error(w, err); return }
	if errs := validator.Validate(&req); errs != nil { response.ValidationError(w, errs); return }

	in, err := buildCreateInput(tenantID, userID, &req)
	if err != nil { response.Error(w, err); return }

	d, err := h.documents.Update(r.Context(), tenantID, id, in)
	if err != nil { response.Error(w, err); return }
	response.OK(w, dto.ToSalesDocResponse(d))
}

func (h *Handler) DeleteSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil { response.Error(w, apperror.ErrInvalidJSON); return }
	if err := h.documents.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err); return
	}
	response.NoContent(w)
}

func (h *Handler) ConfirmSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil { response.Error(w, apperror.ErrInvalidJSON); return }

	d, err := h.documents.Confirm(r.Context(), tenantID, id, userID)
	if err != nil { response.Error(w, err); return }
	response.OK(w, dto.ToSalesDocResponse(d))
}

func (h *Handler) VoidSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil { response.Error(w, apperror.ErrInvalidJSON); return }

	var req dto.VoidSalesDocRequest
	_ = decode(r, &req)

	if err := h.documents.Void(r.Context(), tenantID, id, userID, req.Reason); err != nil {
		response.Error(w, err); return
	}
	response.NoContent(w)
}

func buildCreateInput(tenantID, userID uuid.UUID, req *dto.CreateSalesDocRequest) (*domain.CreateSalesDocInput, error) {
	docDate, err := time.Parse("2006-01-02", req.DocumentDate)
	if err != nil {
		return nil, apperror.New("INVALID_DATE", "invalid document_date", 400)
	}
	var dueDate *time.Time
	if req.DueDate != "" {
		t, err := time.Parse("2006-01-02", req.DueDate)
		if err == nil { dueDate = &t }
	}

	lines := make([]domain.SalesLineInput, 0, len(req.Lines))
	for _, l := range req.Lines {
		qty, err := decimal.NewFromString(l.Quantity)
		if err != nil { return nil, apperror.New("INVALID_QTY", "invalid quantity", 400) }
		price, err := decimal.NewFromString(l.UnitPrice)
		if err != nil { return nil, apperror.New("INVALID_PRICE", "invalid unit_price", 400) }
		discPct := decimal.Zero
		if l.DiscountPct != "" {
			discPct, _ = decimal.NewFromString(l.DiscountPct)
		}
		discAmt := decimal.Zero
		if l.DiscountAmount != "" {
			discAmt, _ = decimal.NewFromString(l.DiscountAmount)
		}
		taxRate := decimal.Zero
		if l.TaxRate != "" {
			taxRate, _ = decimal.NewFromString(l.TaxRate)
		}
		lines = append(lines, domain.SalesLineInput{
			ProductID:      l.ProductID,
			Quantity:       qty,
			UnitPrice:      price,
			DiscountPct:    discPct,
			DiscountAmount: discAmt,
			TaxRate:        taxRate,
			Description:    l.Description,
		})
	}

	overallDisc := decimal.Zero
	if req.OverallDiscount != "" {
		overallDisc, _ = decimal.NewFromString(req.OverallDiscount)
	}
	overallDiscPct := decimal.Zero
	if req.OverallDiscountPct != "" {
		overallDiscPct, _ = decimal.NewFromString(req.OverallDiscountPct)
	}

	return &domain.CreateSalesDocInput{
		TenantID:           tenantID,
		FiscalYearID:       req.FiscalYearID,
		DocumentType:       domain.SalesDocType(req.DocumentType),
		DocumentDate:       docDate,
		DueDate:            dueDate,
		CustomerID:         req.CustomerID,
		WarehouseID:        req.WarehouseID,
		Reference:          req.Reference,
		Description:        req.Description,
		ParentDocumentID:   req.ParentDocumentID,
		OverallDiscount:    overallDisc,
		OverallDiscountPct: overallDiscPct,
		Lines:              lines,
		CreatedBy:          userID,
	}, nil
}

// ConvertToInvoice
type ConvertToInvoiceRequest struct {
	WarehouseID *uuid.UUID `json:"warehouse_id"`
}

func (h *Handler) ConvertSalesDocToInvoice(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil { response.Error(w, apperror.ErrInvalidJSON); return }

	var req ConvertToInvoiceRequest
	_ = decode(r, &req)

	invoice, err := h.documents.ConvertToInvoice(r.Context(), tenantID, id, userID, req.WarehouseID)
	if err != nil { response.Error(w, err); return }
	response.Created(w, dto.ToSalesDocResponse(invoice))
}

func (h *Handler) DuplicateSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil { response.Error(w, apperror.ErrInvalidJSON); return }

	d, err := h.documents.Duplicate(r.Context(), tenantID, id, userID)
	if err != nil { response.Error(w, err); return }
	response.Created(w, dto.ToSalesDocResponse(d))
}
