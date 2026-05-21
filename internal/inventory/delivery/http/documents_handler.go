package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/delivery/dto"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
	"github.com/shopspring/decimal"
)

func (h *Handler) ListDocuments(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	opts := domain.ListDocumentOptions{
		Limit:  50,
		Offset: 0,
	}
	if fy := q.Get("fiscal_year_id"); fy != "" {
		if id, err := uuid.Parse(fy); err == nil {
			opts.FiscalYearID = &id
		}
	}
	if dt := q.Get("type"); dt != "" {
		t := domain.InvDocType(dt)
		opts.DocumentType = &t
	}
	if st := q.Get("status"); st != "" {
		s := domain.InvDocStatus(st)
		opts.Status = &s
	}
	if wh := q.Get("warehouse_id"); wh != "" {
		if id, err := uuid.Parse(wh); err == nil {
			opts.WarehouseID = &id
		}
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

	docs, err := h.documents.List(r.Context(), tenantID, opts)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.DocumentResponse, 0, len(docs))
	for _, d := range docs {
		out = append(out, dto.ToDocumentResponse(d))
	}
	response.OK(w, out)
}

func (h *Handler) GetDocument(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	d, err := h.documents.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDocumentResponse(d))
}

func (h *Handler) CreateDocument(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateDocumentRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	docDate, err := time.Parse("2006-01-02", req.DocumentDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "invalid document_date", 400))
		return
	}

	in := buildCreateDocInput(tenantID, userID, &req, docDate)
	if in == nil {
		response.Error(w, apperror.New("INVALID_INPUT", "could not parse decimals", 400))
		return
	}

	d, err := h.documents.Create(r.Context(), in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToDocumentResponse(d))
}

func (h *Handler) UpdateDocument(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.CreateDocumentRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	docDate, err := time.Parse("2006-01-02", req.DocumentDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "invalid document_date", 400))
		return
	}

	in := buildCreateDocInput(tenantID, userID, &req, docDate)
	if in == nil {
		response.Error(w, apperror.New("INVALID_INPUT", "could not parse decimals", 400))
		return
	}

	d, err := h.documents.Update(r.Context(), tenantID, id, in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDocumentResponse(d))
}

func (h *Handler) DeleteDocument(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.documents.Delete(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) ConfirmDocument(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	d, err := h.documents.Confirm(r.Context(), tenantID, id, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDocumentResponse(d))
}

func (h *Handler) VoidDocument(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req struct {
		Reason string `json:"reason"`
	}
	_ = decode(r, &req)

	if err := h.documents.Void(r.Context(), tenantID, id, req.Reason, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// helper
func buildCreateDocInput(tenantID, userID uuid.UUID, req *dto.CreateDocumentRequest, docDate time.Time) *domain.CreateDocumentInput {
	lines := make([]domain.DocumentLineInput, 0, len(req.Lines))
	for _, l := range req.Lines {
		productID, err := uuid.Parse(l.ProductID)
		if err != nil {
			return nil
		}
		qty, err := decimal.NewFromString(l.Quantity)
		if err != nil {
			return nil
		}
		cost := decimal.Zero
		if l.UnitCost != "" {
			c, err := decimal.NewFromString(l.UnitCost)
			if err == nil {
				cost = c
			}
		}
		lines = append(lines, domain.DocumentLineInput{
			ProductID:   productID,
			Quantity:    qty,
			UnitCost:    cost,
			Description: l.Description,
		})
	}
	fyID, err := uuid.Parse(req.FiscalYearID)
	if err != nil {
		return nil
	}
	sourceWarehouseID := optionalUUID(req.SourceWarehouseID)
	destinationWarehouseID := optionalUUID(req.DestinationWarehouseID)
	counterpartyID := optionalUUID(req.CounterpartyID)
	return &domain.CreateDocumentInput{
		TenantID: tenantID, FiscalYearID: fyID,
		DocumentType:           domain.InvDocType(req.DocumentType),
		DocumentDate:           docDate,
		SourceWarehouseID:      sourceWarehouseID,
		DestinationWarehouseID: destinationWarehouseID,
		Reference:              req.Reference,
		CounterpartyID:         counterpartyID,
		Description:            req.Description,
		Lines:                  lines,
		CreatedBy:              userID,
	}
}

func optionalUUID(value *string) *uuid.UUID {
	if value == nil || *value == "" {
		return nil
	}
	id, err := uuid.Parse(*value)
	if err != nil {
		return nil
	}
	return &id
}
