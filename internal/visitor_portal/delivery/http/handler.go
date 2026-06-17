// Package http — Visitor Portal proxy handlers
//
// این پکیج endpoint های اختصاصی PWA visitor را فراهم می‌کند:
//   - tenant_id از token visitor خوانده می‌شود
//   - sales_agent_id خودکار از token ست می‌شود (هرگز از body)
//   - فاکتور: status اولیه draft است
//   - لیست‌ها: فقط داده‌های مرتبط با خود visitor
package http

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	salesdomain "github.com/saas-accounting/backend/internal/sales/domain"
	salescustomers "github.com/saas-accounting/backend/internal/sales/usecase/customers"
	salesdocuments "github.com/saas-accounting/backend/internal/sales/usecase/documents"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

type Handler struct {
	customers *salescustomers.CRUDUseCase
	documents *salesdocuments.CRUDUseCase
	products  ProductReader
	visits    VisitWriter
}

// ProductReader — interface کوچک تا visitor_portal به products module مستقیم وابسته نشود
type ProductReader interface {
	List(ctx context.Context, tenantID uuid.UUID, opts ProductListOptions) ([]ProductDTO, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*ProductDTO, error)
}

// VisitWriter — Phase 4.3: interface برای ثبت ویزیت توسط visitor
type VisitWriter interface {
	Create(ctx context.Context, in *VisitInput) (*VisitDTO, error)
	ListMine(ctx context.Context, tenantID, agentID uuid.UUID, fromDate, toDate *time.Time, limit int) ([]VisitDTO, error)
}

// VisitInput — input برای ساخت visit
type VisitInput struct {
	TenantID          uuid.UUID
	AgentID           uuid.UUID
	CustomerID        uuid.UUID
	VisitDate         time.Time
	VisitTime         *time.Time
	DurationMinutes   *int
	Outcome           string
	RelatedSalesDocID *uuid.UUID
	Notes             string
	LocationAddress   string
	Latitude          *decimal.Decimal
	Longitude         *decimal.Decimal
	AccuracyMeters    *int
}

// VisitDTO — output به PWA
type VisitDTO struct {
	ID                 uuid.UUID  `json:"id"`
	CustomerID         uuid.UUID  `json:"customer_id"`
	CustomerName       string     `json:"customer_name"`
	VisitDate          string     `json:"visit_date"`
	VisitTime          *string    `json:"visit_time"`
	DurationMinutes    *int       `json:"duration_minutes"`
	Outcome            string     `json:"outcome"`
	RelatedSalesDocID  *uuid.UUID `json:"related_sales_doc_id"`
	Notes              string     `json:"notes"`
	LocationAddress    string     `json:"location_address"`
	Latitude           *string    `json:"latitude"`
	Longitude          *string    `json:"longitude"`
	AccuracyMeters     *int       `json:"accuracy_meters"`
	LocationRecordedAt *time.Time `json:"location_recorded_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

// ProductListOptions — سبک‌شده برای visitor
type ProductListOptions struct {
	Search     string
	ActiveOnly bool
	Limit      int
}

// ProductDTO — minimal product representation برای PWA
type ProductDTO struct {
	ID         uuid.UUID  `json:"id"`
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	BaseUnit   string     `json:"base_unit"`
	TaxRate    string     `json:"tax_rate"`
	ImageURL   string     `json:"image_url"`
	CategoryID *uuid.UUID `json:"category_id"`
	IsActive   bool       `json:"is_active"`
}

func NewHandler(
	c *salescustomers.CRUDUseCase,
	d *salesdocuments.CRUDUseCase,
	p ProductReader,
	v VisitWriter,
) *Handler {
	return &Handler{customers: c, documents: d, products: p, visits: v}
}

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// Customers (read + create)
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListCustomers(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	limit := 50
	if l := q.Get("limit"); l != "" {
		if n, _ := strconv.Atoi(l); n > 0 && n <= 200 {
			limit = n
		}
	}

	opts := salesdomain.ListCustomerOptions{
		Search: q.Get("q"),
	}
	_ = limit // limit handled by repo if needed
	list, _, err := h.customers.List(r.Context(), tenantID, opts)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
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
	response.OK(w, c)
}

// CreateCustomer — visitor مشتری جدید ثبت می‌کند
type VisitorCreateCustomerRequest struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	NationalID string `json:"national_id"`
	EconomicID string `json:"economic_id"`
	Phone      string `json:"phone"`
	Email      string `json:"email"`
	Address    string `json:"address"`
	PostalCode string `json:"postal_code"`
	Notes      string `json:"notes"`
}

func (h *Handler) CreateCustomer(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req VisitorCreateCustomerRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if req.Name == "" {
		response.Error(w, apperror.New("MISSING_NAME", "نام مشتری الزامی است", 400))
		return
	}
	in := &salesdomain.CreateCustomerInput{
		TenantID:     tenantID,
		Code:         req.Code,
		Name:         req.Name,
		NationalID:   req.NationalID,
		EconomicCode: req.EconomicID,
		Phone:        req.Phone,
		Email:        req.Email,
		Address:      req.Address,
		PostalCode:   req.PostalCode,
		Notes:        req.Notes,
	}
	c, err := h.customers.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, c)
}

// ════════════════════════════════════════════════════════════════
// Sales Documents (quote + invoice)
// ════════════════════════════════════════════════════════════════

type VisitorCreateDocRequest struct {
	FiscalYearID uuid.UUID            `json:"fiscal_year_id"`
	DocumentType string               `json:"document_type"`
	DocumentDate string               `json:"document_date"`
	DueDate      string               `json:"due_date"`
	CustomerID   uuid.UUID            `json:"customer_id"`
	WarehouseID  *uuid.UUID           `json:"warehouse_id"`
	Reference    string               `json:"reference"`
	Description  string               `json:"description"`
	Lines        []VisitorLineRequest `json:"lines"`
}

type VisitorLineRequest struct {
	ProductID   uuid.UUID `json:"product_id"`
	Quantity    string    `json:"quantity"`
	UnitPrice   string    `json:"unit_price"`
	DiscountPct string    `json:"discount_pct"`
	TaxRate     string    `json:"tax_rate"`
	Description string    `json:"description"`
}

func (h *Handler) CreateDocument(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID := contextkey.VisitorAgentID(r.Context())

	var req VisitorCreateDocRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if req.DocumentType != "quote" && req.DocumentType != "invoice" {
		response.Error(w, apperror.New("INVALID_TYPE",
			"نوع سند باید quote یا invoice باشد", 400))
		return
	}
	if len(req.Lines) == 0 {
		response.Error(w, apperror.New("NO_LINES", "حداقل یک قلم الزامی است", 400))
		return
	}
	if req.DocumentDate == "" {
		response.Error(w, apperror.New("MISSING_DATE", "تاریخ سند الزامی است", 400))
		return
	}
	docDate, err := time.Parse("2006-01-02", req.DocumentDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ نامعتبر", 400))
		return
	}
	var dueDate *time.Time
	if req.DueDate != "" {
		t, err := time.Parse("2006-01-02", req.DueDate)
		if err == nil {
			dueDate = &t
		}
	}

	lines := make([]salesdomain.SalesLineInput, 0, len(req.Lines))
	for _, l := range req.Lines {
		qty, err := decimal.NewFromString(l.Quantity)
		if err != nil || !qty.IsPositive() {
			response.Error(w, apperror.New("INVALID_QTY",
				"تعداد نامعتبر: "+l.Quantity, 400))
			return
		}
		unitPrice, _ := decimal.NewFromString(l.UnitPrice)
		discPct, _ := decimal.NewFromString(l.DiscountPct)
		taxRate, _ := decimal.NewFromString(l.TaxRate)
		lines = append(lines, salesdomain.SalesLineInput{
			ProductID:   l.ProductID,
			Quantity:    qty,
			UnitPrice:   unitPrice,
			DiscountPct: discPct,
			TaxRate:     taxRate,
			Description: l.Description,
		})
	}

	// agent_id از token visitor — هرگز از body
	agentIDCopy := agentID
	in := &salesdomain.CreateSalesDocInput{
		TenantID:     tenantID,
		FiscalYearID: req.FiscalYearID,
		DocumentType: salesdomain.SalesDocType(req.DocumentType),
		DocumentDate: docDate,
		DueDate:      dueDate,
		CustomerID:   req.CustomerID,
		WarehouseID:  req.WarehouseID,
		Reference:    req.Reference,
		Description:  req.Description,
		Lines:        lines,
		SalesAgentID: &agentIDCopy,
	}
	doc, err := h.documents.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, doc)
}

// ListMyDocuments — فاکتورهای ساخته‌شده توسط همین visitor
func (h *Handler) ListMyDocuments(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID := contextkey.VisitorAgentID(r.Context())
	q := r.URL.Query()

	limit := 50
	if l := q.Get("limit"); l != "" {
		if n, _ := strconv.Atoi(l); n > 0 && n <= 200 {
			limit = n
		}
	}
	docType := q.Get("type")

	opts := salesdomain.ListSalesDocOptions{
		Limit:        limit,
		SalesAgentID: &agentID,
	}
	if docType != "" {
		dt := salesdomain.SalesDocType(docType)
		opts.DocumentType = &dt
	}

	list, _, err := h.documents.List(r.Context(), tenantID, opts)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

// GetMyDocument — جزئیات یک سند (با permission gate)
func (h *Handler) GetMyDocument(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID := contextkey.VisitorAgentID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	doc, err := h.documents.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if doc.SalesAgentID == nil || *doc.SalesAgentID != agentID {
		response.Error(w, apperror.New("FORBIDDEN",
			"دسترسی به این سند مجاز نیست", 403))
		return
	}
	response.OK(w, doc)
}

// ════════════════════════════════════════════════════════════════
// Products (visitor scope, read-only)
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	limit := 100
	if l := q.Get("limit"); l != "" {
		if n, _ := strconv.Atoi(l); n > 0 && n <= 500 {
			limit = n
		}
	}

	opts := ProductListOptions{
		Search:     q.Get("q"),
		ActiveOnly: true,
		Limit:      limit,
	}
	list, err := h.products.List(r.Context(), tenantID, opts)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	p, err := h.products.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, p)
}

// ════════════════════════════════════════════════════════════════
// Phase 4.3: Visits (with GPS)
// ════════════════════════════════════════════════════════════════

type VisitorCreateVisitRequest struct {
	CustomerID        uuid.UUID  `json:"customer_id"`
	VisitDate         string     `json:"visit_date"`
	VisitTime         string     `json:"visit_time"`
	DurationMinutes   *int       `json:"duration_minutes"`
	Outcome           string     `json:"outcome"`
	RelatedSalesDocID *uuid.UUID `json:"related_sales_doc_id"`
	Notes             string     `json:"notes"`
	LocationAddress   string     `json:"location_address"`
	Latitude          string     `json:"latitude"`
	Longitude         string     `json:"longitude"`
	AccuracyMeters    *int       `json:"accuracy_meters"`
}

// CreateVisit — visitor یک ویزیت جدید با GPS ثبت می‌کند
// agent_id خودکار از token خوانده می‌شود
func (h *Handler) CreateVisit(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID := contextkey.VisitorAgentID(r.Context())

	var req VisitorCreateVisitRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if req.CustomerID == uuid.Nil {
		response.Error(w, apperror.New("MISSING_CUSTOMER", "مشتری الزامی است", 400))
		return
	}
	if req.Outcome == "" {
		response.Error(w, apperror.New("MISSING_OUTCOME", "نتیجه ویزیت الزامی است", 400))
		return
	}

	// تاریخ پیش‌فرض: امروز
	visitDate := time.Now()
	if req.VisitDate != "" {
		if t, err := time.Parse("2006-01-02", req.VisitDate); err == nil {
			visitDate = t
		}
	}

	in := &VisitInput{
		TenantID:          tenantID,
		AgentID:           agentID,
		CustomerID:        req.CustomerID,
		VisitDate:         visitDate,
		DurationMinutes:   req.DurationMinutes,
		Outcome:           req.Outcome,
		RelatedSalesDocID: req.RelatedSalesDocID,
		Notes:             req.Notes,
		LocationAddress:   req.LocationAddress,
		AccuracyMeters:    req.AccuracyMeters,
	}

	if req.VisitTime != "" {
		if t, err := time.Parse("15:04", req.VisitTime); err == nil {
			in.VisitTime = &t
		}
	}
	if req.Latitude != "" {
		if d, err := decimal.NewFromString(req.Latitude); err == nil {
			in.Latitude = &d
		}
	}
	if req.Longitude != "" {
		if d, err := decimal.NewFromString(req.Longitude); err == nil {
			in.Longitude = &d
		}
	}

	visit, err := h.visits.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, visit)
}

// ListMyVisits — لیست ویزیت‌های خود visitor
func (h *Handler) ListMyVisits(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID := contextkey.VisitorAgentID(r.Context())
	q := r.URL.Query()

	limit := 50
	if l := q.Get("limit"); l != "" {
		if n, _ := strconv.Atoi(l); n > 0 && n <= 200 {
			limit = n
		}
	}

	var fromDate, toDate *time.Time
	if f := q.Get("from"); f != "" {
		if t, err := time.Parse("2006-01-02", f); err == nil {
			fromDate = &t
		}
	}
	if t := q.Get("to"); t != "" {
		if parsed, err := time.Parse("2006-01-02", t); err == nil {
			toDate = &parsed
		}
	}

	list, err := h.visits.ListMine(r.Context(), tenantID, agentID, fromDate, toDate, limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

// ════════════════════════════════════════════════════════════════
// Customer Location Update (Phase 4.3)
// ════════════════════════════════════════════════════════════════

type VisitorUpdateLocationRequest struct {
	Latitude  string `json:"latitude"`
	Longitude string `json:"longitude"`
}

// UpdateCustomerLocation — visitor در محل مشتری موقعیت ثابت را ست می‌کند
// PUT /visitor/portal/customers/{id}/location
func (h *Handler) UpdateCustomerLocation(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req VisitorUpdateLocationRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if req.Latitude == "" || req.Longitude == "" {
		response.Error(w, apperror.New("MISSING_COORDS",
			"latitude و longitude الزامی هستند", 400))
		return
	}
	lat, latErr := decimal.NewFromString(req.Latitude)
	lng, lngErr := decimal.NewFromString(req.Longitude)
	if latErr != nil || lngErr != nil {
		response.Error(w, apperror.New("INVALID_COORDS",
			"latitude/longitude نامعتبر", 400))
		return
	}
	if err := h.customers.UpdateLocation(r.Context(), tenantID, id, &lat, &lng); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ════════════════════════════════════════════════════════════════
// Phase 4.5: Document Signature
// ════════════════════════════════════════════════════════════════

type VisitorSignatureRequest struct {
	SignatureDataURL string `json:"signature_data_url"`
}

// SetDocumentSignature — visitor امضای مشتری را به سند ضمیمه می‌کند
// PUT /visitor/portal/documents/{id}/signature
func (h *Handler) SetDocumentSignature(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID := contextkey.VisitorAgentID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	// permission gate: visitor فقط سندهای خودش
	doc, err := h.documents.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if doc.SalesAgentID == nil || *doc.SalesAgentID != agentID {
		response.Error(w, apperror.New("FORBIDDEN",
			"دسترسی به این سند مجاز نیست", 403))
		return
	}

	var req VisitorSignatureRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.documents.SetSignature(r.Context(), tenantID, id, req.SignatureDataURL); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}
