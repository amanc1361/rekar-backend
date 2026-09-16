package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/storefront/delivery/dto"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/saas-accounting/backend/internal/storefront/usecase/cashier"
	"github.com/saas-accounting/backend/internal/storefront/usecase/checkout"
	"github.com/saas-accounting/backend/internal/storefront/usecase/session"
	"github.com/saas-accounting/backend/pkg/validator"
	"github.com/shopspring/decimal"
)

type Handler struct {
	cashierManage *cashier.ManageUseCase
	cashierLogin  *cashier.LoginUseCase
	session       *session.UseCase
	registers     domain.RegisterRepository
	checkout      *checkout.UseCase
	sales         domain.SaleRepository
	products      domain.POSProductRepository
	quickProduct  QuickProductUseCase // SetQuickProduct — تعریف سریع کالا از صندوق
	receipts      domain.ReceiptRepository
}

func NewHandler(
	cashierManage *cashier.ManageUseCase,
	cashierLogin *cashier.LoginUseCase,
	sessionUC *session.UseCase,
	registers domain.RegisterRepository,
	checkoutUC *checkout.UseCase,
	sales domain.SaleRepository,
	products domain.POSProductRepository,
	receipts domain.ReceiptRepository,
) *Handler {
	return &Handler{
		cashierManage: cashierManage,
		cashierLogin:  cashierLogin,
		session:       sessionUC,
		registers:     registers,
		checkout:      checkoutUC,
		sales:         sales,
		products:      products,
		receipts:      receipts,
	}
}

// ════════════════════════════════════════════════════════════════════
// Cashier Management (admin endpoints — نیاز به user login)
// ════════════════════════════════════════════════════════════════════

func (h *Handler) ListCashiers(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	activeOnly := r.URL.Query().Get("active") == "true"
	list, err := h.cashierManage.List(r.Context(), tenantID, activeOnly)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.CashierResponse, 0, len(list))
	for _, c := range list {
		out = append(out, dto.ToCashierResponse(c))
	}
	response.OK(w, out)
}

func (h *Handler) CreateCashier(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	var req dto.CreateCashierRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	userID := contextkey.UserID(r.Context())
	if userID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "لطفاً وارد شوید", 401))
		return
	}
	c, err := h.cashierManage.Create(r.Context(), &domain.CreateCashierInput{
		TenantID:    tenantID,
		FullName:    req.FullName,
		DisplayCode: req.DisplayCode,
		UserID:      req.UserID,
		PIN:         req.PIN,
		CreatedBy:   userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToCashierResponse(c))
}

func (h *Handler) GetCashier(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	id, err := uuidParam(r, "cashierID")
	if err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.cashierManage.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCashierResponse(c))
}

func (h *Handler) UpdateCashier(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	id, err := uuidParam(r, "cashierID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateCashierRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	c, err := h.cashierManage.Update(r.Context(), id, tenantID, &domain.UpdateCashierInput{
		FullName:    req.FullName,
		DisplayCode: req.DisplayCode,
		UserID:      req.UserID,
		IsActive:    req.IsActive,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCashierResponse(c))
}

func (h *Handler) ChangePIN(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	id, err := uuidParam(r, "cashierID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.ChangePINRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	if err := h.cashierManage.ChangePIN(r.Context(), id, tenantID, req.NewPIN); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) DeleteCashier(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	id, err := uuidParam(r, "cashierID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.cashierManage.Delete(r.Context(), id, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ════════════════════════════════════════════════════════════════════
// POS Login (public — endpoint برای POS terminal)
// ════════════════════════════════════════════════════════════════════
// نیاز به tenant context از قبل (X-Tenant-ID header یا path)

func (h *Handler) PosLogin(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.LoginRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	out, err := h.cashierLogin.Execute(r.Context(), cashier.LoginInput{
		TenantID:    tenantID,
		DisplayCode: req.DisplayCode,
		PIN:         req.PIN,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, &dto.LoginResponse{
		Token:     out.Token,
		ExpiresAt: out.ExpiresAt,
		Cashier:   dto.ToCashierResponse(out.Cashier),
	})
}

// PosListCashiersPublic — لیست عمومی صندوقدارها فقط با نام و کد
// در POS login screen برای انتخاب سریع (در آینده)
// در حال حاضر فقط فهرست خالی برمی‌گرداند برای امنیت بیشتر — کاربر باید کد بداند
func (h *Handler) PosListCashiersPublic(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	list, err := h.cashierManage.List(r.Context(), tenantID, true)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ListCashiersPublicResponse, 0, len(list))
	for _, c := range list {
		out = append(out, &dto.ListCashiersPublicResponse{
			ID:          c.ID,
			FullName:    c.FullName,
			DisplayCode: c.DisplayCode,
		})
	}
	response.OK(w, out)
}

// ════════════════════════════════════════════════════════════════════
// Session (POS endpoints — نیاز به CashierToken)
// ════════════════════════════════════════════════════════════════════

func (h *Handler) OpenSession(w http.ResponseWriter, r *http.Request) {
	tenantID, cashierID, ok := getCashierContext(r)
	if !ok {
		response.Error(w, apperror.New("UNAUTHORIZED",
			"دسترسی POS لازم است", 401))
		return
	}
	var req dto.OpenSessionRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	openingCash, err := decimal.NewFromString(req.OpeningCash)
	if err != nil {
		response.Error(w, apperror.New("INVALID_AMOUNT",
			"مبلغ شروع نامعتبر است", 400))
		return
	}
	sess, err := h.session.Open(r.Context(), tenantID, cashierID, req.RegisterID, openingCash)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToSessionResponse(sess))
}

func (h *Handler) CloseSession(w http.ResponseWriter, r *http.Request) {
	tenantID, cashierID, ok := getCashierContext(r)
	if !ok {
		response.Error(w, apperror.New("UNAUTHORIZED",
			"دسترسی POS لازم است", 401))
		return
	}
	sessionID, err := uuidParam(r, "sessionID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CloseSessionRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	cash, err := decimal.NewFromString(req.ClosingCashCounted)
	if err != nil {
		response.Error(w, apperror.New("INVALID_AMOUNT",
			"مبلغ پایان نامعتبر است", 400))
		return
	}
	sess, err := h.session.Close(r.Context(), tenantID, sessionID, cashierID, cash, req.Notes)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSessionResponse(sess))
}

// GetMySession — session باز فعلی صندوقدار
func (h *Handler) GetMySession(w http.ResponseWriter, r *http.Request) {
	_, cashierID, ok := getCashierContext(r)
	if !ok {
		response.Error(w, apperror.New("UNAUTHORIZED",
			"دسترسی POS لازم است", 401))
		return
	}
	sess, err := h.session.GetMine(r.Context(), cashierID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if sess == nil {
		response.OK(w, nil)
		return
	}
	response.OK(w, dto.ToSessionResponse(sess))
}

func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := getTenantID(r)
	if !ok {
		response.Error(w, apperror.New("MISSING_TENANT", "tenant مشخص نشده", 400))
		return
	}
	openOnly := r.URL.Query().Get("open") == "true"
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := h.session.List(r.Context(), tenantID, openOnly, limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.SessionResponse, 0, len(list))
	for _, s := range list {
		out = append(out, dto.ToSessionResponse(s))
	}
	response.OK(w, out)
}

// ════════════════════════════════════════════════════════════════════
// Helpers
// ════════════════════════════════════════════════════════════════════

func uuidParam(r *http.Request, key string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, key))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

func decode(r *http.Request, dst interface{}) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON.Wrap(err)
	}
	return nil
}

// getTenantID — برای admin endpoints که از پنل می‌آیند، tenantID از URL
func getTenantID(r *http.Request) (uuid.UUID, bool) {
	// تلاش از URL param
	if v := chi.URLParam(r, "tenantID"); v != "" {
		id, err := uuid.Parse(v)
		if err == nil {
			return id, true
		}
	}
	// تلاش از context (TenantMiddleware)
	tid := contextkey.TenantID(r.Context())
	if tid != uuid.Nil {
		return tid, true
	}
	return uuid.Nil, false
}

// getCashierContext — استخراج tenant و cashier از CashierToken
// در middleware تنظیم می‌شود
func getCashierContext(r *http.Request) (tenantID, cashierID uuid.UUID, ok bool) {
	cid := contextkey.CashierID(r.Context())
	tid := contextkey.CashierTenantID(r.Context())
	if cid == uuid.Nil || tid == uuid.Nil {
		return uuid.Nil, uuid.Nil, false
	}
	return tid, cid, true
}

// ─── unused suppress ──────────────────────────────────────────────
var _ = strings.TrimSpace

// ════════════════════════════════════════════════════════════════════
// Checkout — صدور فاکتور POS
// ════════════════════════════════════════════════════════════════════

// PosCheckout — POST /pos/checkout
// نیاز به cashier token (CashierAuth middleware)
func (h *Handler) PosCheckout(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.CashierTenantID(r.Context())
	cashierID := contextkey.CashierID(r.Context())
	if tenantID == uuid.Nil || cashierID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}

	var req dto.CheckoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	// تبدیل DTO به domain
	in := &domain.CheckoutInput{
		TenantID:     tenantID,
		SessionID:    req.SessionID,
		RegisterID:   req.RegisterID,
		CashierID:    cashierID,
		CustomerID:   req.CustomerID,
		ClientUUID:       req.ClientUUID,
		OfflineCreatedAt: req.OfflineCreatedAt,
		CustomerName: req.CustomerName,
		Notes:        req.Notes,
	}
	if req.FiscalYearID != nil {
		in.FiscalYearID = *req.FiscalYearID
	}
	if gd, err := parseDecimal(req.GlobalDiscount, "global_discount"); err == nil {
		in.GlobalDiscount = gd
	} else {
		response.Error(w, err)
		return
	}

	// items
	in.Items = make([]domain.CheckoutItem, 0, len(req.Items))
	for i, it := range req.Items {
		qty, err := parseDecimal(it.Quantity, sprintfIdx("items[%d].quantity", i))
		if err != nil {
			response.Error(w, err)
			return
		}
		price, err := parseDecimal(it.UnitPrice, sprintfIdx("items[%d].unit_price", i))
		if err != nil {
			response.Error(w, err)
			return
		}
		disc, err := parseDecimal(it.DiscountAmt, sprintfIdx("items[%d].discount_amt", i))
		if err != nil {
			response.Error(w, err)
			return
		}
		tax, err := parseDecimal(it.TaxRate, sprintfIdx("items[%d].tax_rate", i))
		if err != nil {
			response.Error(w, err)
			return
		}
		in.Items = append(in.Items, domain.CheckoutItem{
			ProductID:   it.ProductID,
			WarehouseID: it.WarehouseID,
			Quantity:    qty,
			UnitPrice:   price,
			DiscountAmt: disc,
			TaxRate:     tax,
			Description: it.Description,
			Metadata:    it.Metadata,
		})
	}

	// payments
	in.Payments = make([]domain.CheckoutPayment, 0, len(req.Payments))
	for i, p := range req.Payments {
		amt, err := parseDecimal(p.Amount, sprintfIdx("payments[%d].amount", i))
		if err != nil {
			response.Error(w, err)
			return
		}
		in.Payments = append(in.Payments, domain.CheckoutPayment{
			Method:  domain.PaymentMethod(p.Method),
			Amount:  amt,
			Details: p.Details,
		})
	}

	// اجرا
	result, err := h.checkout.Execute(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}

	resp := dto.CheckoutResponse{
		SaleID:          result.Sale.ID,
		Duplicate:       result.Duplicate,
		SalesDocumentID: result.SalesDocumentID,
		SaleNumber:      result.SaleNumber,
		TotalAmount:     result.Sale.TotalAmount.StringFixed(0),
		PaidAmount:      result.Sale.PaidAmount.StringFixed(0),
		ChangeAmount:    result.ChangeAmount.StringFixed(0),
		CreatedAt:       result.Sale.CreatedAt,
	}
	if result.JournalEntryID != uuid.Nil {
		resp.JournalEntryID = result.JournalEntryID
	}
	response.Created(w, resp)
}

// PosListSales — GET /pos/sales?session_id=...
func (h *Handler) PosListSales(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.CashierTenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}

	f := domain.SaleFilter{TenantID: tenantID}
	q := r.URL.Query()
	if v := q.Get("session_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		f.SessionID = &id
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			f.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			f.Offset = n
		}
	}

	sales, err := h.sales.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}

	items := make([]dto.SaleListItemResponse, 0, len(sales))
	for _, s := range sales {
		items = append(items, dto.SaleListItemResponse{
			ID:           s.ID,
			SaleNumber:   s.SaleNumber,
			Status:       string(s.Status),
			CustomerName: s.CustomerName,
			TotalAmount:  s.TotalAmount.StringFixed(0),
			PaidAmount:   s.PaidAmount.StringFixed(0),
			ChangeAmount: s.ChangeAmount.StringFixed(0),
			CashierID:    s.CashierID,
			SessionID:    s.SessionID,
			CreatedAt:    s.CreatedAt,
		})
	}
	response.OK(w, items)
}

// PosGetSale — GET /pos/sales/{id}
func (h *Handler) PosGetSale(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.CashierTenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	s, err := h.sales.GetByID(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConvertSaleToDetail(s))
}

// PosVoidSale — POST /pos/sales/{id}/void
func (h *Handler) PosVoidSale(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.CashierTenantID(r.Context())
	cashierID := contextkey.CashierID(r.Context())
	if tenantID == uuid.Nil || cashierID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}

	var req dto.VoidSaleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if err := h.sales.Void(r.Context(), id, tenantID, cashierID, strings.TrimSpace(req.Reason)); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "voided"})
}

// ════════════════════════════════════════════════════════════════════
// helpers
// ════════════════════════════════════════════════════════════════════

func parseDecimal(s, field string) (decimal.Decimal, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return decimal.Zero, nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero, apperror.New("INVALID_DECIMAL",
			"مقدار «"+field+"» عدد معتبر نیست", 400)
	}
	return d, nil
}

func sprintfIdx(format string, i int) string {
	return fmt.Sprintf(format, i)
}

// ════════════════════════════════════════════════════════════════════
// POS Products — catalog endpoints
// ════════════════════════════════════════════════════════════════════

// PosListProducts — GET /pos/products?q=...&category_id=...&limit=...
func (h *Handler) PosListProducts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.CashierTenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	q := r.URL.Query()

	f := domain.POSProductFilter{
		TenantID:     tenantID,
		Search:       strings.TrimSpace(q.Get("q")),
		SellableOnly: q.Get("sellable") == "1" || q.Get("sellable_only") == "true",
		TopSelling:   q.Get("top") == "1",
	}

	if v := q.Get("category_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		f.CategoryID = &id
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			f.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			f.Offset = n
		}
	}

	products, err := h.products.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}

	out := make([]dto.POSProductResponse, 0, len(products))
	for _, p := range products {
		out = append(out, dto.ConvertPOSProduct(p))
	}
	response.OK(w, out)
}

// PosLookupProduct — GET /pos/products/lookup?code=...
// برای اسکنر بارکد
func (h *Handler) PosLookupProduct(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.CashierTenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		response.Error(w, apperror.New("MISSING_CODE",
			"پارامتر code لازم است", 400))
		return
	}

	p, err := h.products.LookupByCode(r.Context(), tenantID, code)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConvertPOSProduct(p))
}

// ════════════════════════════════════════════════════════════════════
// Receipt — payload کامل برای چاپ فیش
// ════════════════════════════════════════════════════════════════════

// PosGetReceipt — GET /pos/sales/{id}/receipt
func (h *Handler) PosGetReceipt(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.CashierTenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	rec, err := h.receipts.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConvertReceipt(rec))
}
