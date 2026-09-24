package http

import (
	"net/http"
	"strconv"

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

func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	opts := domain.ListProductOptions{
		ActiveOnly: q.Get("active") == "true",
		Search:     q.Get("search"),
	}
	if cat := q.Get("category"); cat != "" {
		if id, err := uuid.Parse(cat); err == nil {
			opts.CategoryID = &id
		}
	}
	if pt := q.Get("type"); pt != "" {
		t := domain.ProductType(pt)
		opts.ProductType = &t
	}

	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if perPage > 0 {
		opts.Limit = perPage
		opts.Offset = (page - 1) * perPage
	}

	products, total, err := h.products.List(r.Context(), tenantID, opts)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ProductResponse, 0, len(products))
	for _, p := range products {
		out = append(out, dto.ToProductResponse(p))
	}
	if perPage > 0 {
		response.OKWithMeta(w, out, response.NewMeta(page, perPage, total))
	} else {
		response.OK(w, out)
	}
}

func (h *Handler) SearchProducts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	query := r.URL.Query().Get("q")
	products, err := h.products.Search(r.Context(), tenantID, query)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ProductResponse, 0, len(products))
	for _, p := range products {
		out = append(out, dto.ToProductResponse(p))
	}
	response.OK(w, out)
}

// GET /inventory/products/next-code?category_id=… — کد پیشنهادی کالای جدید
func (h *Handler) NextProductCode(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var categoryID *uuid.UUID
	if raw := r.URL.Query().Get("category_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.Error(w, apperror.New("INVALID_CATEGORY", "شناسه‌ی گروه کالا نامعتبر است", 400))
			return
		}
		categoryID = &id
	}
	code, err := h.products.NextCode(r.Context(), tenantID, categoryID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"code": code})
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
	response.OK(w, dto.ToProductResponse(p))
}

func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req dto.CreateProductRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := &domain.CreateProductInput{
		TenantID: tenantID, CategoryID: req.CategoryID,
		Code: req.Code, Name: req.Name, Description: req.Description,
		ProductType:     domain.ProductType(req.ProductType),
		BaseUnit:        req.BaseUnit,
		ValuationMethod: domain.ValuationMethod(req.ValuationMethod),
		TrackStock:      req.TrackStock,
		TrackingMode:    domain.TrackingMode(req.TrackingMode),
		Barcode:         req.Barcode, SKU: req.SKU,
		InventoryAccountID: req.InventoryAccountID,
		COGSAccountID:      req.CogsAccountID,
		RevenueAccountID:   req.RevenueAccountID,
	}
	if v, err := decimal.NewFromString(req.MinStockLevel); err == nil {
		in.MinStockLevel = v
	}
	if req.MaxStockLevel != nil {
		if v, err := decimal.NewFromString(*req.MaxStockLevel); err == nil {
			in.MaxStockLevel = &v
		}
	}
	if req.ReorderPoint != nil {
		if v, err := decimal.NewFromString(*req.ReorderPoint); err == nil {
			in.ReorderPoint = &v
		}
	}
	if v, err := decimal.NewFromString(req.TaxRate); err == nil {
		in.TaxRate = v
	}

	p, err := h.products.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToProductResponse(p))
}

func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.UpdateProductRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := &domain.UpdateProductInput{
		CategoryID: req.CategoryID, Code: req.Code, Name: req.Name, Description: req.Description,
		BaseUnit:     req.BaseUnit,
		TrackingMode: domain.TrackingMode(req.TrackingMode),
		Barcode:      req.Barcode, SKU: req.SKU,
		InventoryAccountID: req.InventoryAccountID,
		COGSAccountID:      req.CogsAccountID,
		RevenueAccountID:   req.RevenueAccountID,
		IsActive:           req.IsActive,
	}
	if v, err := decimal.NewFromString(req.MinStockLevel); err == nil {
		in.MinStockLevel = v
	}
	if req.MaxStockLevel != nil {
		if v, err := decimal.NewFromString(*req.MaxStockLevel); err == nil {
			in.MaxStockLevel = &v
		}
	}
	if req.ReorderPoint != nil {
		if v, err := decimal.NewFromString(*req.ReorderPoint); err == nil {
			in.ReorderPoint = &v
		}
	}
	if v, err := decimal.NewFromString(req.TaxRate); err == nil {
		in.TaxRate = v
	}

	p, err := h.products.Update(r.Context(), tenantID, id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToProductResponse(p))
}

func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.products.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// GET /inventory/products/{id}/units — لیست واحدهای فرعی کالا
func (h *Handler) ListProductUnits(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	units, err := h.products.ListUnits(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.ProductUnitResponse, 0, len(units))
	for _, u := range units {
		out = append(out, dto.ToProductUnitResponse(u))
	}
	response.OK(w, out)
}

// PUT /inventory/products/{id}/units — جایگزینی کامل واحدهای فرعی کالا
func (h *Handler) ReplaceProductUnits(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.ReplaceProductUnitsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	units := make([]domain.ProductUnitInput, 0, len(req.Units))
	for _, item := range req.Units {
		conv, convErr := decimal.NewFromString(item.ConversionToBase)
		if convErr != nil {
			response.Error(w, apperror.New("INVALID_INPUT", "ضریب تبدیل نامعتبر است", 400))
			return
		}
		units = append(units, domain.ProductUnitInput{
			UnitName:         item.UnitName,
			ConversionToBase: conv,
			Barcode:          item.Barcode,
		})
	}

	if err := h.products.ReplaceUnits(r.Context(), tenantID, id, units); err != nil {
		response.Error(w, err)
		return
	}

	// لیست به‌روز را برگردان
	updated, err := h.products.ListUnits(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.ProductUnitResponse, 0, len(updated))
	for _, u := range updated {
		out = append(out, dto.ToProductUnitResponse(u))
	}
	response.OK(w, out)
}
