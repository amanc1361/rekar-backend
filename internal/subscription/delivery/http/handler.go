package http

import (
	"context"
	"encoding/json"
	padomain "github.com/saas-accounting/backend/internal/platformadmin/domain"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/subscription/delivery/dto"
	"github.com/saas-accounting/backend/internal/subscription/domain"
	"github.com/saas-accounting/backend/internal/subscription/usecase"
)

type Handler struct {
	plans         *usecase.PlanUseCase
	subscriptions *usecase.SubscriptionUseCase
	payments      *usecase.PaymentUseCase
	config        *usecase.ConfigUseCase
	// entitlementsFn — اختیاری: وضعیت نهایی ماژول‌های یک شرکت را برمی‌گرداند.
	// با تابع تزریق می‌شود تا coupling مستقیم به ماژول platformadmin نباشد.
	entitlementsFn func(ctx context.Context, tenantID uuid.UUID) (any, error)
	modulePurchase ModuleQuoter      // SetModulePurchase — خرید ماژولی (nil-safe)
	moduleCatalog  ModuleCataloger   // SetModuleCatalog (nil-safe)
	statusProvider SubStatusProvider // SetStatusProvider (nil-safe)
}

// SetEntitlementsProvider — تزریق اختیاری تابع محاسبه‌ی entitlements
func (h *Handler) SetEntitlementsProvider(fn func(ctx context.Context, tenantID uuid.UUID) (any, error)) {
	h.entitlementsFn = fn
}

func NewHandler(
	p *usecase.PlanUseCase, s *usecase.SubscriptionUseCase,
	pay *usecase.PaymentUseCase, c *usecase.ConfigUseCase,
) *Handler {
	return &Handler{plans: p, subscriptions: s, payments: pay, config: c}
}

func decode(r *http.Request, target any) error {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_UUID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

// ── Plans (Public/Authenticated) ──────────────────────

func (h *Handler) ListPlans(w http.ResponseWriter, r *http.Request) {
	onlyActive := r.URL.Query().Get("all") != "true"
	plans, err := h.plans.List(r.Context(), onlyActive)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.PlanResponse, 0, len(plans))
	for _, p := range plans {
		out = append(out, dto.PlanToResponse(p))
	}
	response.OK(w, out)
}

func (h *Handler) GetPlan(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.plans.Get(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.PlanToResponse(p))
}

// ── Plans (Admin) ─────────────────────────────────────

func (h *Handler) CreatePlan(w http.ResponseWriter, r *http.Request) {
	var req dto.CreatePlanRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	limitsJSON, _ := json.Marshal(req.Limits)
	p := &domain.Plan{
		Code: req.Code, Name: req.Name, Description: req.Description,
		DurationDays: req.DurationDays, PriceIRR: req.PriceIRR,
		IsActive: req.IsActive, Limits: limitsJSON,
		DisplayOrder: req.DisplayOrder,
	}
	if err := h.plans.Create(r.Context(), p); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.PlanToResponse(p))
}

func (h *Handler) UpdatePlan(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdatePlanRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	limitsJSON, _ := json.Marshal(req.Limits)
	p := &domain.Plan{
		ID: id, Code: req.Code, Name: req.Name, Description: req.Description,
		DurationDays: req.DurationDays, PriceIRR: req.PriceIRR,
		IsActive: req.IsActive, Limits: limitsJSON,
		DisplayOrder: req.DisplayOrder,
	}
	if err := h.plans.Update(r.Context(), p); err != nil {
		response.Error(w, err)
		return
	}
	updated, _ := h.plans.Get(r.Context(), id)
	response.OK(w, dto.PlanToResponse(updated))
}

func (h *Handler) DeletePlan(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.plans.Delete(r.Context(), id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Subscription (Tenant) ────────────────────────────

func (h *Handler) GetMySubscription(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	sub, err := h.subscriptions.GetByTenant(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	var plan *domain.Plan
	if sub.PlanID != nil {
		plan, _ = h.plans.Get(r.Context(), *sub.PlanID)
	}
	response.OK(w, dto.SubscriptionToResponse(sub, plan))
}

func (h *Handler) CancelSubscription(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req dto.CancelRequest
	_ = decode(r, &req)
	if err := h.subscriptions.Cancel(r.Context(), tenantID, req.Reason); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Payment ──────────────────────────────────────────

func (h *Handler) InitiatePayment(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req dto.InitiatePaymentRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	result, err := h.payments.Initiate(r.Context(), tenantID, req.PlanID, userID, req.Mobile, req.Email)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.InitiatePaymentResponse{
		PaymentID:   result.Payment.ID.String(),
		RedirectURL: result.RedirectURL,
		Authority:   result.Payment.GatewayAuthority,
	})
}

func (h *Handler) VerifyPayment(w http.ResponseWriter, r *http.Request) {
	paymentID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	authority := q.Get("Authority")
	if authority == "" {
		authority = q.Get("authority")
	}
	if authority == "" {
		authority = q.Get("trackId")
	}
	status := q.Get("Status")
	if status == "" {
		status = q.Get("status")
	}

	if q.Get("trackId") != "" {
		status = q.Get("success")
	}
	paymentRecord, err := h.payments.Get(r.Context(), paymentID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if paymentRecord.TenantID != contextkey.TenantID(r.Context()) {
		response.Error(w, apperror.ErrNotFound)
		return
	}
	payment, err := h.payments.Verify(r.Context(), paymentID, authority, status)
	if err != nil {
		response.Error(w, err)
		return
	}

	resp := dto.VerifyResponse{
		Payment: dto.PaymentToResponse(payment),
	}
	// همراهی با subscription
	if payment.ActivatedSubscriptionID != nil {
		sub, err := h.subscriptions.GetByTenant(r.Context(), payment.TenantID)
		if err == nil {
			var plan *domain.Plan
			if sub.PlanID != nil {
				plan, _ = h.plans.Get(r.Context(), *sub.PlanID)
			}
			resp.Subscription = dto.SubscriptionToResponse(sub, plan)
		}
	}
	response.OK(w, resp)
}

// ZibalCallback verifies on the server, independently of browser cookies.
// The payment ID and track ID must match our stored transaction; the gateway
// response is then checked for amount, order and reference before fulfillment.
func (h *Handler) ZibalCallback(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid callback", http.StatusBadRequest)
		return
	}
	pid, err := uuid.Parse(chi.URLParam(r, "id"))
	track := r.Form.Get("trackId")
	if err != nil || track == "" {
		http.Error(w, "invalid callback", http.StatusBadRequest)
		return
	}
	payment, err := h.payments.Get(r.Context(), pid)
	if err != nil || payment.Gateway != "zibal" || payment.GatewayAuthority != track {
		http.Error(w, "payment not found", http.StatusNotFound)
		return
	}
	var verifyErr error
	kind := chi.URLParam(r, "kind")
	if kind != "plan" && kind != "modules" {
		http.Error(w, "invalid callback", http.StatusBadRequest)
		return
	}
	if kind == "modules" {
		verifyErr = h.payments.VerifyModulePurchase(r.Context(), payment.TenantID, pid, track)
	} else {
		_, verifyErr = h.payments.Verify(r.Context(), pid, track, r.Form.Get("success"))
	}
	result := "verified"
	reason := ""
	if verifyErr != nil {
		result = "pending"
		reason = "VERIFY_FAILED"
		if appErr, ok := apperror.IsAppError(verifyErr); ok {
			reason = appErr.Code
		}
		slog.WarnContext(r.Context(), "zibal subscription callback pending", "payment_id", pid, "kind", kind, "reason", reason, "error", verifyErr)
	}
	query := url.Values{"payment_id": {pid.String()}, "trackId": {track}, "kind": {kind}, "state": {result}}
	if reason != "" {
		query.Set("reason", reason)
	}
	http.Redirect(w, r, h.payments.FrontendURL()+"/payment/result?"+query.Encode(), http.StatusSeeOther)
}

func (h *Handler) GetPayment(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.payments.Get(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.PaymentToResponse(p))
}

func (h *Handler) ListMyPayments(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if perPage < 1 {
		perPage = 50
	}

	list, total, err := h.payments.ListByTenant(r.Context(), tenantID, page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.PaymentResponse, 0, len(list))
	for _, p := range list {
		out = append(out, dto.PaymentToResponse(p))
	}
	response.OK(w, map[string]any{
		"data": out, "total": total, "page": page, "per_page": perPage,
	})
}

// ── Admin endpoints ───────────────────────────────────

func (h *Handler) ListAllPayments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var status *domain.PaymentStatus
	if v := q.Get("status"); v != "" {
		s := domain.PaymentStatus(v)
		status = &s
	}
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if perPage < 1 {
		perPage = 50
	}

	list, total, err := h.payments.ListAll(r.Context(), status, page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.PaymentResponse, 0, len(list))
	for _, p := range list {
		out = append(out, dto.PaymentToResponse(p))
	}
	response.OK(w, map[string]any{
		"data": out, "total": total, "page": page, "per_page": perPage,
	})
}

func (h *Handler) GetZarinpalConfig(w http.ResponseWriter, r *http.Request) {
	c, err := h.config.Get(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ZarinpalConfigToResponse(c))
}

func (h *Handler) SaveZarinpalConfig(w http.ResponseWriter, r *http.Request) {
	var req dto.SaveZarinpalConfigRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	req.MerchantID = strings.TrimSpace(req.MerchantID)
	req.Provider = strings.TrimSpace(req.Provider)
	if req.Provider == "" {
		req.Provider = "zarinpal"
	}
	if req.Provider != "zarinpal" && req.Provider != "parsian" && req.Provider != "zibal" {
		response.Error(w, apperror.New("INVALID_PROVIDER", "درگاه انتخاب‌شده پشتیبانی نمی‌شود", 400))
		return
	}
	if req.Provider == "zarinpal" && req.MerchantID != "" && len(req.MerchantID) != 36 {
		response.Error(w, apperror.New("INVALID_MERCHANT", "شناسه‌ی پذیرنده‌ی زرین‌پال ۳۶ نویسه است (مثل xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx)", 400))
		return
	}
	if req.Provider == "parsian" && req.ParsianPIN == "" {
		current, err := h.config.Get(r.Context())
		if err != nil || !current.HasParsianPIN {
			response.Error(w, apperror.New("PARSIAN_PIN_REQUIRED", "PIN پذیرنده پارسیان را وارد کنید", 400))
			return
		}
	}
	if req.Provider == "zibal" && strings.TrimSpace(req.ZibalMerchant) == "" && !req.IsSandbox {
		current, err := h.config.Get(r.Context())
		if err != nil || !current.HasZibalMerchant {
			response.Error(w, apperror.New("ZIBAL_MERCHANT_REQUIRED", "مرچنت زیبال را وارد کنید", 400))
			return
		}
	}
	c := &domain.ZarinpalConfig{
		Provider:      req.Provider,
		MerchantID:    req.MerchantID,
		ParsianPIN:    strings.TrimSpace(req.ParsianPIN),
		ZibalMerchant: strings.TrimSpace(req.ZibalMerchant),
		IsSandbox:     req.IsSandbox && req.Provider != "parsian",
		CallbackURL:   req.CallbackURL,
	}
	if err := h.config.Save(r.Context(), c); err != nil {
		response.Error(w, err)
		return
	}
	updated, err := h.config.Get(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ZarinpalConfigToResponse(updated))
}

// GetMyEntitlements — وضعیت نهایی ماژول‌ها/زیرمجموعه‌های همین شرکت (برای فرانت‌اند).
// فرانت‌اند با این اطلاعات فقط ماژول‌های روشن را نمایش می‌دهد.
func (h *Handler) GetMyEntitlements(w http.ResponseWriter, r *http.Request) {
	if h.entitlementsFn == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس در دسترس نیست", 503))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	eff, err := h.entitlementsFn(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, eff)
}

// ── خرید ماژولی توسط مشتری ────────────────────────────────────────

// ModuleQuote — POST /subscription/modules/quote
// پیش‌نمایش قیمت سبد. مشتری با هر تغییر انتخاب، این را صدا می‌زند تا
// قیمت زنده ببیند — همان موتوری که پنل ادمین استفاده می‌کند.
func (h *Handler) ModuleQuote(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	var req struct {
		ModuleCodes []string `json:"module_codes"`
		PeriodCode  string   `json:"period_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if h.modulePurchase == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "خرید ماژول در دسترس نیست", 503))
		return
	}
	q, err := h.modulePurchase.Quote(r.Context(), tenantID, req.ModuleCodes, req.PeriodCode)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, quoteJSON(q))
}

// quoteLineJSON / quoteJSON — قالب JSON پیش‌فاکتور خرید ماژول (ساختار دامنه برچسب JSON ندارد)
type quoteLineJSON struct {
	ModuleCode     string  `json:"module_code"`
	ModuleName     string  `json:"module_name"`
	UnitPrice      string  `json:"unit_price"`
	LineTotal      string  `json:"line_total"`
	ModuleDiscount string  `json:"module_discount"`
	IsCore         bool    `json:"is_core"`
	AutoAdded      bool    `json:"auto_added"`
	Covered        bool    `json:"covered"`
	ExistingUntil  *string `json:"existing_until,omitempty"`
	GrantUntil     *string `json:"grant_until,omitempty"`
}

type quoteRespJSON struct {
	Lines             []quoteLineJSON `json:"lines"`
	PeriodCode        string          `json:"period_code"`
	PeriodName        string          `json:"period_name"`
	Months            int             `json:"months"`
	Subtotal          string          `json:"subtotal"`
	Total             string          `json:"total"`
	MonthlyEquivalent string          `json:"monthly_equivalent"`
	DiscountPercent   string          `json:"discount_percent"`
	VATEnabled        bool            `json:"vat_enabled"`
	VATRatePercent    string          `json:"vat_rate_percent"`
	VATAmount         string          `json:"vat_amount"`
}

func quoteJSON(q *padomain.Quote) quoteRespJSON {
	out := quoteRespJSON{Lines: []quoteLineJSON{}, PeriodCode: q.PeriodCode, PeriodName: q.PeriodName, Months: q.Months,
		Subtotal: q.Subtotal.String(), Total: q.Total.String(), MonthlyEquivalent: q.MonthlyEquivalent.String(), DiscountPercent: q.DiscountPercent.String(),
		VATEnabled: q.VATEnabled, VATRatePercent: q.VATRatePercent.String(), VATAmount: q.VATAmount.String()}
	for _, l := range q.Lines {
		line := quoteLineJSON{ModuleCode: l.ModuleCode, ModuleName: l.ModuleName, UnitPrice: l.UnitPrice.String(),
			LineTotal: l.LineTotal.String(), ModuleDiscount: l.ModuleDiscount.String(), IsCore: l.IsCore, AutoAdded: l.AutoAdded, Covered: l.Covered}
		if l.ExistingUntil != nil {
			value := l.ExistingUntil.Format(time.RFC3339)
			line.ExistingUntil = &value
		}
		if l.GrantUntil != nil {
			value := l.GrantUntil.Format(time.RFC3339)
			line.GrantUntil = &value
		}
		out.Lines = append(out.Lines, line)
	}
	return out
}

// PurchaseModules — POST /subscription/modules/purchase
// ساخت پرداخت و بازگرداندن آدرس درگاه
func (h *Handler) PurchaseModules(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	if tenantID == uuid.Nil || userID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	var req struct {
		ModuleCodes []string `json:"module_codes"`
		PeriodCode  string   `json:"period_code"`
		Mobile      string   `json:"mobile"`
		Email       string   `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	res, err := h.payments.InitiateModulePurchase(
		r.Context(), tenantID, userID,
		req.ModuleCodes, req.PeriodCode,
		req.Mobile, req.Email)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{
		"payment_id":   res.Payment.ID.String(),
		"amount_irr":   res.Payment.AmountIRR,
		"redirect_url": res.RedirectURL,
	})
}

// VerifyModulePurchase — POST /subscription/modules/verify
// پس از بازگشت از درگاه: تأیید و فعال‌سازی ماژول‌ها
func (h *Handler) VerifyModulePurchase(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	var req struct {
		PaymentID string `json:"payment_id"`
		Authority string `json:"authority"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	pid, err := uuid.Parse(req.PaymentID)
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := h.payments.VerifyModulePurchase(r.Context(), tenantID, pid, req.Authority); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"activated": true})
}

// ModuleCatalog — GET /subscription/modules/catalog
// فهرست ماژول‌های قابل خرید با قیمت و پیش‌نیاز. مشتری این را برای
// ساختن صفحه‌ی خرید می‌گیرد؛ همان داده‌ای که پنل ادمین می‌بیند.
func (h *Handler) ModuleCatalog(w http.ResponseWriter, r *http.Request) {
	if h.moduleCatalog == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "کاتالوگ در دسترس نیست", 503))
		return
	}
	mods, periods, err := h.moduleCatalog.Catalog(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	type modResp struct {
		Code            string   `json:"code"`
		Name            string   `json:"name"`
		Description     string   `json:"description"`
		MonthlyPrice    string   `json:"monthly_price"`
		DiscountPercent string   `json:"discount_percent"`
		IsCore          bool     `json:"is_core"`
		IsPurchasable   bool     `json:"is_purchasable"`
		Requires        []string `json:"requires"`
	}
	out := make([]modResp, 0, len(mods))
	for _, m := range mods {
		if !m.IsPurchasable {
			continue // ماژول در حال توسعه به مشتری نشان داده نمی‌شود
		}
		e := modResp{
			Code: m.ModuleCode, Name: m.ModuleName, Description: m.Description,
			MonthlyPrice: m.MonthlyPrice.String(), DiscountPercent: m.DiscountPercent.String(), IsCore: m.IsCore,
			IsPurchasable: true, Requires: m.Requires,
		}
		if e.Requires == nil {
			e.Requires = []string{}
		}
		out = append(out, e)
	}
	type perResp struct {
		Code            string `json:"code"`
		Name            string `json:"name"`
		Months          int    `json:"months"`
		DiscountPercent string `json:"discount_percent"`
	}
	pers := make([]perResp, 0, len(periods))
	for _, p := range periods {
		pers = append(pers, perResp{
			Code: p.Code, Name: p.Name, Months: p.Months,
			DiscountPercent: p.DiscountPercent().String(),
		})
	}
	settings, err := h.moduleCatalog.Settings(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"modules": out, "periods": pers, "vat": map[string]any{"enabled": settings.VATEnabled, "rate_percent": settings.VATRatePercent.String()}})
}

// SetModuleCatalog — تزریق کاتالوگ (nil-safe)
func (h *Handler) SetModuleCatalog(c ModuleCataloger) { h.moduleCatalog = c }

// ModuleCataloger — رابط کاتالوگ ماژول‌ها
type ModuleCataloger interface {
	Catalog(ctx context.Context) ([]*padomain.ModulePrice, []*padomain.BillingPeriod, error)
	Settings(ctx context.Context) (*padomain.BillingSettings, error)
}

// SetModulePurchase — تزریق (nil-safe)
func (h *Handler) SetModulePurchase(m ModuleQuoter) { h.modulePurchase = m }

// ModuleQuoter — رابط لازم برای پیش‌نمایش قیمت
type ModuleQuoter interface {
	Quote(ctx context.Context, tenantID uuid.UUID, codes []string, periodCode string) (*padomain.Quote, error)
}

// ModuleStatus — GET /subscription/modules/status
// وضعیت اشتراک ماژولی: تعداد ماژول فعال، نزدیک‌ترین انقضا، و اینکه
// دوره‌ی آزمایشی است یا نه. برای نوار هشدار تمدید در بالای صفحه.
func (h *Handler) ModuleStatus(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	if h.statusProvider == nil {
		response.Error(w, apperror.New("STATUS_UNAVAILABLE", "وضعیت اشتراک در دسترس نیست", http.StatusServiceUnavailable))
		return
	}
	modules, err := h.statusProvider.ModuleExpiries(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	var nearest, last *time.Time
	unlimited := false
	isTrial := len(modules) > 0
	for _, m := range modules {
		isTrial = isTrial && m.IsTrial
		if m.ExpiresAt == nil {
			unlimited = true
			continue
		}
		if nearest == nil || m.ExpiresAt.Before(*nearest) {
			nearest = m.ExpiresAt
		}
		if last == nil || m.ExpiresAt.After(*last) {
			last = m.ExpiresAt
		}
	}
	if unlimited {
		last = nil
	}
	now := time.Now()
	daysUntil := func(end *time.Time) *int {
		if end == nil {
			return nil
		}
		days := max(0, int(math.Ceil(end.Sub(now).Hours()/24)))
		return &days
	}
	response.OK(w, map[string]any{
		"active_modules": len(modules), "is_trial": isTrial, "modules": modules,
		"expires_at": nearest, "days_left": daysUntil(nearest),
		"subscription_ends_at": last, "subscription_days_left": daysUntil(last),
	})
}

// SetStatusProvider — تزریق (nil-safe)
func (h *Handler) SetStatusProvider(p SubStatusProvider) { h.statusProvider = p }

// SubStatusProvider — وضعیت اشتراک ماژولی
type SubStatusProvider interface {
	ModuleExpiries(ctx context.Context, tenantID uuid.UUID) ([]ModuleExpiry, error)
}

// ModuleExpiry — ماژول فعال شرکت و پایان طرح فعلی آن (تمدید از همین تاریخ شروع می‌شود)
type ModuleExpiry struct {
	Code      string     `json:"code"`
	ExpiresAt *time.Time `json:"expires_at"`
	IsTrial   bool       `json:"is_trial"`
}
