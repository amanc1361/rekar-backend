package http

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/delivery/dto"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/sales/usecase/documents"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
	"github.com/shopspring/decimal"
)

func (h *Handler) ListSalesDocs(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	opts := domain.ListSalesDocOptions{Limit: 50, Offset: 0}
	// صفحه‌بندی امن: limit با سقف ۲۰۰ تا پاسخ‌های عظیم در حجم بالا رخ ندهد
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			if n > 200 {
				n = 200
			}
			opts.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			opts.Offset = n
		}
	}
	if v := q.Get("fiscal_year_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			opts.FiscalYearID = &id
		}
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
		if id, err := uuid.Parse(v); err == nil {
			opts.CustomerID = &id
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

	// پشتیبانی از page/per_page (علاوه بر limit/offset قدیمی)
	page := 1
	usePaging := false
	if v := q.Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			page = n
		}
	}
	if v := q.Get("per_page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			if n > 200 {
				n = 200
			}
			opts.Limit = n
			opts.Offset = (page - 1) * n
			usePaging = true
		}
	}

	docs, total, err := h.documents.List(r.Context(), tenantID, opts)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.SalesDocResponse, 0, len(docs))
	for _, d := range docs {
		out = append(out, dto.ToSalesDocResponse(d))
	}
	if usePaging {
		response.OKWithMeta(w, out, response.NewMeta(page, opts.Limit, total))
	} else {
		response.OK(w, out)
	}
}

func (h *Handler) GetSalesDoc(w http.ResponseWriter, r *http.Request) {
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
	response.OK(w, dto.ToSalesDocResponse(d))
}

func (h *Handler) CreateSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateSalesDocRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in, err := buildCreateInput(tenantID, userID, &req)
	if err != nil {
		response.Error(w, err)
		return
	}

	d, err := h.documents.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToSalesDocResponse(d))
}

func (h *Handler) UpdateSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.CreateSalesDocRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in, err := buildCreateInput(tenantID, userID, &req)
	if err != nil {
		response.Error(w, err)
		return
	}

	d, err := h.documents.Update(r.Context(), tenantID, id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSalesDocResponse(d))
}

func (h *Handler) DeleteSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.documents.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) ConfirmSalesDoc(w http.ResponseWriter, r *http.Request) {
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
	response.OK(w, dto.ToSalesDocResponse(d))
}

func (h *Handler) VoidSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.VoidSalesDocRequest
	_ = decode(r, &req)

	if err := h.documents.Void(r.Context(), tenantID, id, userID, req.Reason); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func buildCreateInput(tenantID, userID uuid.UUID, req *dto.CreateSalesDocRequest) (*domain.CreateSalesDocInput, error) {
	docDate, err := time.Parse("2006-01-02", req.DocumentDate)
	if err != nil {
		return nil, apperror.New("INVALID_DATE", "تاریخ سند نامعتبر است", 400)
	}
	var dueDate *time.Time
	if req.DueDate != "" {
		t, err := time.Parse("2006-01-02", req.DueDate)
		if err == nil {
			dueDate = &t
		}
	}

	lines := make([]domain.SalesLineInput, 0, len(req.Lines))
	for _, l := range req.Lines {
		qty, err := decimal.NewFromString(l.Quantity)
		if err != nil {
			return nil, apperror.New("INVALID_QTY", "تعداد نامعتبر است", 400)
		}
		price, err := decimal.NewFromString(l.UnitPrice)
		if err != nil {
			return nil, apperror.New("INVALID_PRICE", "قیمت واحد نامعتبر است", 400)
		}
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
		// Phase 1: item discount
		itemDiscValue := decimal.Zero
		if l.ItemDiscountValue != "" {
			itemDiscValue, _ = decimal.NewFromString(l.ItemDiscountValue)
		}
		// واحد فرعی
		unitQty := decimal.Zero
		if l.UnitQuantity != "" {
			unitQty, _ = decimal.NewFromString(l.UnitQuantity)
		}
		convFactor := decimal.NewFromInt(1)
		if l.ConversionFactor != "" {
			if cf, err := decimal.NewFromString(l.ConversionFactor); err == nil && cf.IsPositive() {
				convFactor = cf
			}
		}
		lines = append(lines, domain.SalesLineInput{
			ProductID:         l.ProductID,
			Quantity:          qty,
			UnitPrice:         price,
			DiscountPct:       discPct,
			DiscountAmount:    discAmt,
			TaxRate:           taxRate,
			Description:       l.Description,
			ItemDiscountType:  l.ItemDiscountType,
			ItemDiscountValue: itemDiscValue,
			UnitName:          l.UnitName,
			UnitQuantity:      unitQty,
			ConversionFactor:  convFactor,
			OptionsSnapshot:   l.OptionsSnapshot,
			OptionsSummary:    l.OptionsSummary,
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
	// Phase 1: doc discount
	docDiscValue := decimal.Zero
	if req.DocDiscountValue != "" {
		docDiscValue, _ = decimal.NewFromString(req.DocDiscountValue)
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
		// Phase 1
		PriceListID:      req.PriceListID,
		DocDiscountType:  req.DocDiscountType,
		DocDiscountValue: docDiscValue,
		CouponCode:       req.CouponCode,
		// Phase 3
		SalesAgentID:        req.SalesAgentID,
		SettlementMethod:    domain.SettlementMethod(req.SettlementMethod),
		SettlementLines:     toSettlementLines(req.SettlementLines),
		SettlementAccountID: req.SettlementAccountID,
		CommissionShares:    buildCommissionShares(req.CommissionShares),
		Lines:               lines,
		CreatedBy:           userID,
	}, nil
}

func buildCommissionShares(reqs []dto.CommissionShareRequest) []domain.CommissionShare {
	if len(reqs) == 0 {
		return nil
	}
	out := make([]domain.CommissionShare, 0, len(reqs))
	for _, r := range reqs {
		pct, err := decimal.NewFromString(r.SharePercent)
		if err != nil {
			continue
		}
		out = append(out, domain.CommissionShare{
			AgentID:      r.AgentID,
			SharePercent: pct,
		})
	}
	return out
}

// ConvertToInvoice
type ConvertToInvoiceRequest struct {
	WarehouseID *uuid.UUID `json:"warehouse_id"`
}

func (h *Handler) ConvertSalesDocToInvoice(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req ConvertToInvoiceRequest
	_ = decode(r, &req)

	invoice, err := h.documents.ConvertToInvoice(r.Context(), tenantID, id, userID, req.WarehouseID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToSalesDocResponse(invoice))
}

func (h *Handler) DuplicateSalesDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	d, err := h.documents.Duplicate(r.Context(), tenantID, id, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToSalesDocResponse(d))
}

// ── Phase 2: Returns Workflow ─────────────────────────────────────

type CreateReturnRequest struct {
	Reason string                  `json:"reason"`
	Lines  []CreateReturnLineInput `json:"lines"`
}

type CreateReturnLineInput struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  string    `json:"quantity"`
}

// CreateReturnFromInvoice — برگشت از یک فاکتور confirmed موجود
func (h *Handler) CreateReturnFromInvoice(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req CreateReturnRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	lines := make([]documents.ReturnLineInput, 0, len(req.Lines))
	for _, l := range req.Lines {
		qty, err := decimal.NewFromString(l.Quantity)
		if err != nil {
			response.Error(w, apperror.New("INVALID_QTY", "مقدار نامعتبر", 400))
			return
		}
		lines = append(lines, documents.ReturnLineInput{
			ProductID: l.ProductID,
			Quantity:  qty,
		})
	}

	d, err := h.documents.CreateReturnFromInvoice(r.Context(), tenantID, id, userID, lines, req.Reason)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToSalesDocResponse(d))
}

// ListReturnsForInvoice — همه برگشت‌های مرتبط با یک فاکتور
func (h *Handler) ListReturnsForInvoice(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	returns, err := h.documents.ListReturnsByInvoice(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}

	result := make([]*dto.SalesDocResponse, 0, len(returns))
	for _, d := range returns {
		result = append(result, dto.ToSalesDocResponse(d))
	}
	response.OK(w, result)
}

// GetReturnableQuantities — برای هر محصول در فاکتور، مقدار قابل برگشت را برمی‌گرداند
func (h *Handler) GetReturnableQuantities(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	data, err := h.documents.GetReturnableQuantities(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, data)
}

// ── Phase 3.1: Document Agents (split shares) ─────────────────────

type DocumentAgentResponse struct {
	ID           uuid.UUID `json:"id"`
	AgentID      uuid.UUID `json:"agent_id"`
	AgentName    string    `json:"agent_name"`
	AgentCode    string    `json:"agent_code"`
	AgentType    string    `json:"agent_type"`
	SharePercent string    `json:"share_percent"`
	IsPrimary    bool      `json:"is_primary"`
}

// GetDocumentAgents — agents مرتبط با یک سند (برای فرم edit و نمایش)
func (h *Handler) GetDocumentAgents(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	list, err := h.documents.GetDocumentAgents(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*DocumentAgentResponse, 0, len(list))
	for _, da := range list {
		result = append(result, &DocumentAgentResponse{
			ID:           da.ID,
			AgentID:      da.AgentID,
			AgentName:    da.AgentName,
			AgentCode:    da.AgentCode,
			AgentType:    da.AgentType,
			SharePercent: da.SharePercent.String(),
			IsPrimary:    da.IsPrimary,
		})
	}
	response.OK(w, result)
}

// toSettlementLines — تبدیل DTO خطوط تسویه به ورودی domain.
// مبالغ نامعتبر نادیده گرفته می‌شوند؛ اعتبارسنجی نهایی در usecase است.
func toSettlementLines(in []dto.SettlementLineDTO) []domain.SettlementLineInput {
	if len(in) == 0 {
		return nil
	}
	out := make([]domain.SettlementLineInput, 0, len(in))
	for _, l := range in {
		amt, err := decimal.NewFromString(strings.TrimSpace(l.Amount))
		if err != nil || !amt.IsPositive() {
			continue
		}
		out = append(out, domain.SettlementLineInput{
			Method:        domain.SettlementMethod(l.Method),
			Amount:        amt,
			CashAccountID: l.CashAccountID,
			Reference:     strings.TrimSpace(l.Reference),
		})
	}
	return out
}
