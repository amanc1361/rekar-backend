package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/purchases/delivery/dto"
	"github.com/saas-accounting/backend/internal/purchases/domain"
	"github.com/saas-accounting/backend/internal/purchases/usecase"
	"github.com/saas-accounting/backend/internal/purchases/usecase/reports"
	supplieruc "github.com/saas-accounting/backend/internal/purchases/usecase/suppliers"
	"github.com/saas-accounting/backend/internal/purchases/usecase/statements"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
	"github.com/shopspring/decimal"
)

type Handler struct {
	suppliers  *usecase.SupplierCRUDUseCase
	documents  *usecase.DocumentCRUDUseCase
	payments   *usecase.PaymentCRUDUseCase
	settings   *usecase.SettingsUseCase
	reports    *reports.UseCase
	statements *statements.UseCase
	ensureSub  *supplieruc.EnsureSubUseCase // اختیاری — با Setter تزریق می‌شود
}

func NewHandler(
	s *usecase.SupplierCRUDUseCase,
	d *usecase.DocumentCRUDUseCase,
	p *usecase.PaymentCRUDUseCase,
	st *usecase.SettingsUseCase,
	rep *reports.UseCase,
	stmt *statements.UseCase,
) *Handler {
	return &Handler{suppliers: s, documents: d, payments: p, settings: st, reports: rep, statements: stmt}
}

func decode(r *http.Request, target interface{}) error {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	v := chi.URLParam(r, name)
	id, err := uuid.Parse(v)
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

func parseDecimal(s string) decimal.Decimal {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func parseDate(s string) (time.Time, error) {
	return time.Parse("2006-01-02", s)
}

func optionalUUID(s string) *uuid.UUID {
	if s == "" {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &id
}

// ═══════════════════════════════════════════════════════════════════
//   Supplier Handlers
// ═══════════════════════════════════════════════════════════════════

func (h *Handler) CreateSupplier(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateSupplierRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	in := &domain.CreateSupplierInput{
		TenantID: tenantID, Code: req.Code, Name: req.Name,
		SupplierType: domain.SupplierType(req.SupplierType),
		Phone:        req.Phone, Email: req.Email, Address: req.Address,
		PostalCode: req.PostalCode, City: req.City,
		NationalID: req.NationalID, TaxID: req.TaxID, EconomicCode: req.EconomicCode,
		PaymentTermsDays: req.PaymentTermsDays,
		Notes:            req.Notes,
	}
	if req.PayableAccountID != nil {
		in.PayableAccountID = optionalUUID(*req.PayableAccountID)
	}

	s, err := h.suppliers.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToSupplierResponse(s))
}

func (h *Handler) ListSuppliers(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	f := &domain.ListSuppliersFilter{
		TenantID: tenantID,
		Search:   r.URL.Query().Get("search"),
	}
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil {
		f.Page = p
	}
	if pp, err := strconv.Atoi(r.URL.Query().Get("per_page")); err == nil {
		f.PerPage = pp
	}
	if act := r.URL.Query().Get("is_active"); act != "" {
		b := act == "true"
		f.IsActive = &b
	}

	items, total, err := h.suppliers.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.SupplierResponse, len(items))
	for i, s := range items {
		out[i] = dto.ToSupplierResponse(s)
	}
	if f.PerPage > 0 {
		response.OKWithMeta(w, out, response.NewMeta(f.Page, f.PerPage, total))
	} else {
		response.OK(w, out)
	}
}

func (h *Handler) SearchSuppliers(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query().Get("q")
	items, err := h.suppliers.Search(r.Context(), tenantID, q, 10)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.SupplierResponse, len(items))
	for i, s := range items {
		out[i] = dto.ToSupplierResponse(s)
	}
	response.OK(w, out)
}

func (h *Handler) GetSupplier(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	s, err := h.suppliers.Get(r.Context(), id, contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSupplierResponse(s))
}

func (h *Handler) GetSupplierBalance(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	bal, err := h.suppliers.GetBalance(r.Context(), id, contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"balance": bal.String()})
}

func (h *Handler) UpdateSupplier(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateSupplierRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := &domain.UpdateSupplierInput{
		Name:         req.Name,
		SupplierType: domain.SupplierType(req.SupplierType),
		Phone:        req.Phone, Email: req.Email, Address: req.Address,
		PostalCode: req.PostalCode, City: req.City,
		NationalID: req.NationalID, TaxID: req.TaxID, EconomicCode: req.EconomicCode,
		PaymentTermsDays: req.PaymentTermsDays,
		IsActive:         req.IsActive,
		Notes:            req.Notes,
	}
	if req.PayableAccountID != nil {
		in.PayableAccountID = optionalUUID(*req.PayableAccountID)
	}

	s, err := h.suppliers.Update(r.Context(), id, contextkey.TenantID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSupplierResponse(s))
}

func (h *Handler) DeleteSupplier(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.suppliers.Delete(r.Context(), id, contextkey.TenantID(r.Context())); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ═══════════════════════════════════════════════════════════════════
//   Document Handlers
// ═══════════════════════════════════════════════════════════════════

func (h *Handler) CreatePurchaseDoc(w http.ResponseWriter, r *http.Request) {
	var req dto.CreatePurchaseDocRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	fyID, err := uuid.Parse(req.FiscalYearID)
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	supplierID, err := uuid.Parse(req.SupplierID)
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	docDate, err := parseDate(req.DocumentDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ سند نامعتبر است", 400))
		return
	}
	var dueDate *time.Time
	if req.DueDate != "" {
		dd, err := parseDate(req.DueDate)
		if err == nil {
			dueDate = &dd
		}
	}

	in := &domain.CreatePurchaseDocInput{
		TenantID:           tenantID,
		FiscalYearID:       fyID,
		DocumentType:       domain.PurchaseDocType(req.DocumentType),
		DocumentDate:       docDate,
		DueDate:            dueDate,
		SupplierID:         supplierID,
		WarehouseID:        optionalUUID(req.WarehouseID),
		Reference:          req.Reference,
		Description:        req.Description,
		ParentDocumentID:   optionalUUID(req.ParentDocumentID),
		OverallDiscount:    parseDecimal(req.OverallDiscount),
		OverallDiscountPct: parseDecimal(req.OverallDiscountPct),
		CreatedBy:          userID,
	}
	for _, l := range req.Lines {
		productID, err := uuid.Parse(l.ProductID)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		in.Lines = append(in.Lines, domain.CreatePurchaseDocLineInput{
			ProductID:   productID,
			Description: l.Description,
			Quantity:    parseDecimal(l.Quantity),
			UnitPrice:   parseDecimal(l.UnitPrice),
			DiscountPct: parseDecimal(l.DiscountPct),
			TaxRate:     parseDecimal(l.TaxRate),
		})
	}

	doc, err := h.documents.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToPurchaseDocResponse(doc))
}

func (h *Handler) ListPurchaseDocs(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	f := &domain.ListPurchaseDocsFilter{
		TenantID: tenantID,
		Search:   q.Get("search"),
	}
	if v := q.Get("fiscal_year_id"); v != "" {
		f.FiscalYearID = optionalUUID(v)
	}
	if v := q.Get("type"); v != "" {
		t := domain.PurchaseDocType(v)
		f.Type = &t
	}
	if v := q.Get("status"); v != "" {
		s := domain.PurchaseDocStatus(v)
		f.Status = &s
	}
	if v := q.Get("supplier_id"); v != "" {
		f.SupplierID = optionalUUID(v)
	}
	if v := q.Get("from_date"); v != "" {
		if t, err := parseDate(v); err == nil {
			f.FromDate = &t
		}
	}
	if v := q.Get("to_date"); v != "" {
		if t, err := parseDate(v); err == nil {
			f.ToDate = &t
		}
	}
	if p, err := strconv.Atoi(q.Get("page")); err == nil {
		f.Page = p
	}
	if pp, err := strconv.Atoi(q.Get("per_page")); err == nil {
		f.PerPage = pp
	}

	items, total, err := h.documents.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.PurchaseDocResponse, len(items))
	for i, d := range items {
		out[i] = dto.ToPurchaseDocResponse(d)
	}
	if f.PerPage > 0 {
		response.OKWithMeta(w, out, response.NewMeta(f.Page, f.PerPage, total))
	} else {
		response.OK(w, out)
	}
}

func (h *Handler) GetPurchaseDoc(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	doc, err := h.documents.Get(r.Context(), id, contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPurchaseDocResponse(doc))
}

func (h *Handler) UpdatePurchaseDoc(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdatePurchaseDocRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	supplierID, _ := uuid.Parse(req.SupplierID)
	docDate, err := parseDate(req.DocumentDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ نامعتبر است", 400))
		return
	}
	var dueDate *time.Time
	if req.DueDate != "" {
		dd, err := parseDate(req.DueDate)
		if err == nil {
			dueDate = &dd
		}
	}

	in := &domain.UpdatePurchaseDocInput{
		DocumentDate:       docDate,
		DueDate:            dueDate,
		SupplierID:         supplierID,
		WarehouseID:        optionalUUID(req.WarehouseID),
		Reference:          req.Reference,
		Description:        req.Description,
		OverallDiscount:    parseDecimal(req.OverallDiscount),
		OverallDiscountPct: parseDecimal(req.OverallDiscountPct),
	}
	for _, l := range req.Lines {
		productID, _ := uuid.Parse(l.ProductID)
		in.Lines = append(in.Lines, domain.CreatePurchaseDocLineInput{
			ProductID:   productID,
			Description: l.Description,
			Quantity:    parseDecimal(l.Quantity),
			UnitPrice:   parseDecimal(l.UnitPrice),
			DiscountPct: parseDecimal(l.DiscountPct),
			TaxRate:     parseDecimal(l.TaxRate),
		})
	}

	doc, err := h.documents.Update(r.Context(), id, contextkey.TenantID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPurchaseDocResponse(doc))
}

func (h *Handler) DeletePurchaseDoc(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.documents.Delete(r.Context(), id, contextkey.TenantID(r.Context())); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) ConfirmPurchaseDoc(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	doc, err := h.documents.Confirm(r.Context(), id, contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPurchaseDocResponse(doc))
}

func (h *Handler) VoidPurchaseDoc(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.VoidPurchaseDocRequest
	_ = decode(r, &req)
	if err := h.documents.Void(r.Context(), id, contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), req.Reason); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) ConvertOrderToInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	doc, err := h.documents.ConvertToInvoice(r.Context(), id, contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToPurchaseDocResponse(doc))
}

func (h *Handler) DuplicatePurchaseDoc(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	doc, err := h.documents.Duplicate(r.Context(), id, contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToPurchaseDocResponse(doc))
}

// ═══════════════════════════════════════════════════════════════════
//   Payment Handlers
// ═══════════════════════════════════════════════════════════════════

func (h *Handler) CreatePurchasePayment(w http.ResponseWriter, r *http.Request) {
	var req dto.CreatePurchasePaymentRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	fyID, _ := uuid.Parse(req.FiscalYearID)
	supplierID, _ := uuid.Parse(req.SupplierID)
	payDate, err := parseDate(req.PaymentDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ نامعتبر است", 400))
		return
	}

	in := &domain.CreatePurchasePaymentInput{
		TenantID:           tenantID,
		FiscalYearID:       fyID,
		PaymentDate:        payDate,
		SupplierID:         supplierID,
		PurchaseDocumentID: optionalUUID(req.PurchaseDocumentID),
		Method:             domain.PurchasePaymentMethod(req.Method),
		Amount:             parseDecimal(req.Amount),
		Reference:          req.Reference,
		Description:        req.Description,
		CashAccountID:      optionalUUID(req.CashAccountID),
		CreatedBy:          userID,
	}
	for _, a := range req.Allocations {
		docID, _ := uuid.Parse(a.PurchaseDocumentID)
		in.Allocations = append(in.Allocations, domain.CreatePurchasePaymentAllocInput{
			PurchaseDocumentID: docID,
			Amount:             parseDecimal(a.Amount),
		})
	}

	p, err := h.payments.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToPurchasePaymentResponse(p))
}

func (h *Handler) ListPurchasePayments(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	f := &domain.ListPurchasePaymentsFilter{TenantID: tenantID}
	if v := q.Get("fiscal_year_id"); v != "" {
		f.FiscalYearID = optionalUUID(v)
	}
	if v := q.Get("supplier_id"); v != "" {
		f.SupplierID = optionalUUID(v)
	}
	if v := q.Get("from_date"); v != "" {
		if t, err := parseDate(v); err == nil {
			f.FromDate = &t
		}
	}
	if v := q.Get("to_date"); v != "" {
		if t, err := parseDate(v); err == nil {
			f.ToDate = &t
		}
	}

	items, _, err := h.payments.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.PurchasePaymentResponse, len(items))
	for i, p := range items {
		out[i] = dto.ToPurchasePaymentResponse(p)
	}
	response.OK(w, out)
}

func (h *Handler) GetPurchasePayment(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.payments.Get(r.Context(), id, contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPurchasePaymentResponse(p))
}

func (h *Handler) VoidPurchasePayment(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = decode(r, &req)
	if err := h.payments.Void(r.Context(), id, contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), req.Reason); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ═══════════════════════════════════════════════════════════════════
//   Settings Handlers
// ═══════════════════════════════════════════════════════════════════

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.settings.Get(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSettingsResponse(s))
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req dto.UpdatePurchasesSettingsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	s := &domain.PurchasesSettings{
		TenantID:            tenantID,
		DefaultTaxRate:      parseDecimal(req.DefaultTaxRate),
		RequireSupplierCode: req.RequireSupplierCode,
	}
	if req.DefaultPayableAccountID != nil {
		s.DefaultPayableAccountID = optionalUUID(*req.DefaultPayableAccountID)
	}
	if req.DefaultCashAccountID != nil {
		s.DefaultCashAccountID = optionalUUID(*req.DefaultCashAccountID)
	}
	if req.DefaultPurchaseAccountID != nil {
		s.DefaultPurchaseAccountID = optionalUUID(*req.DefaultPurchaseAccountID)
	}
	if req.DefaultTaxAccountID != nil {
		s.DefaultTaxAccountID = optionalUUID(*req.DefaultTaxAccountID)
	}
	if req.DefaultWarehouseID != nil {
		s.DefaultWarehouseID = optionalUUID(*req.DefaultWarehouseID)
	}
	if req.DefaultSupplierFloatingSubID != nil {
		s.DefaultSupplierFloatingSubID = optionalUUID(*req.DefaultSupplierFloatingSubID)
	}

	if err := h.settings.Update(r.Context(), s); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSettingsResponse(s))
}


// ── EnsureSupplierSub — تضمین تفصیلی شناور تأمین‌کننده ────────────
// POST /purchases/suppliers/{id}/ensure-floating-sub

func (h *Handler) SetEnsureSubUseCase(uc *supplieruc.EnsureSubUseCase) {
	h.ensureSub = uc
}

func (h *Handler) EnsureSupplierSub(w http.ResponseWriter, r *http.Request) {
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

// ListSupplierOutstandingInvoices — GET /purchases/suppliers/{id}/outstanding-invoices
// فاکتورهای باز (پرداخت‌نشده) یک تأمین‌کننده برای تسویه‌ی پرداخت
func (h *Handler) ListSupplierOutstandingInvoices(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	invoices, err := h.payments.ListOutstandingBySupplier(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, invoices)
}
