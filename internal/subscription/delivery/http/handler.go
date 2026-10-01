package http

import (
	"context"
	"encoding/json"
	padomain "github.com/saas-accounting/backend/internal/platformadmin/domain"
	"net/http"
	"strconv"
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
	entitlementsFn  func(ctx context.Context, tenantID uuid.UUID) (any, error)
	modulePurchase  ModuleQuoter      // SetModulePurchase — خرید ماژولی (nil-safe)
	moduleCatalog   ModuleCataloger   // SetModuleCatalog (nil-safe)
	statusProvider  SubStatusProvider // SetStatusProvider (nil-safe)
	autoRenewSetter AutoRenewSetter   // SetAutoRenewSetter (nil-safe)
	autoRenewReader AutoRenewReader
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
	status := q.Get("Status")
	if status == "" {
		status = q.Get("status")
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
	c := &domain.ZarinpalConfig{
		MerchantID:  req.MerchantID,
		IsSandbox:   req.IsSandbox,
		CallbackURL: req.CallbackURL,
	}
	if err := h.config.Save(r.Context(), c); err != nil {
		response.Error(w, err)
		return
	}
	updated, _ := h.config.Get(r.Context())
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
		Lifetime    bool     `json:"lifetime"`
		WithSupport bool     `json:"with_support"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if h.modulePurchase == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "خرید ماژول در دسترس نیست", 503))
		return
	}
	q, err := h.modulePurchase.Quote(r.Context(), req.ModuleCodes, req.PeriodCode, req.Lifetime, req.WithSupport)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, q)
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
		Lifetime    bool     `json:"lifetime"`
		WithSupport bool     `json:"with_support"`
		Mobile      string   `json:"mobile"`
		Email       string   `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	res, err := h.payments.InitiateModulePurchase(
		r.Context(), tenantID, userID,
		req.ModuleCodes, req.PeriodCode, req.Lifetime, req.WithSupport,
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
		Code             string   `json:"code"`
		Name             string   `json:"name"`
		Description      string   `json:"description"`
		MonthlyPrice     string   `json:"monthly_price"`
		LifetimePrice    *string  `json:"lifetime_price"`
		AnnualSupportFee *string  `json:"annual_support_fee"`
		IsCore           bool     `json:"is_core"`
		IsPurchasable    bool     `json:"is_purchasable"`
		Requires         []string `json:"requires"`
	}
	out := make([]modResp, 0, len(mods))
	for _, m := range mods {
		if !m.IsPurchasable {
			continue // ماژول در حال توسعه به مشتری نشان داده نمی‌شود
		}
		e := modResp{
			Code: m.ModuleCode, Name: m.ModuleName, Description: m.Description,
			MonthlyPrice: m.MonthlyPrice.String(), IsCore: m.IsCore,
			IsPurchasable: true, Requires: m.Requires,
		}
		if e.Requires == nil {
			e.Requires = []string{}
		}
		if m.LifetimePrice != nil {
			v := m.LifetimePrice.String()
			e.LifetimePrice = &v
		}
		if m.AnnualSupportFee != nil {
			v := m.AnnualSupportFee.String()
			e.AnnualSupportFee = &v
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
	response.OK(w, map[string]any{"modules": out, "periods": pers})
}

// SetModuleCatalog — تزریق کاتالوگ (nil-safe)
func (h *Handler) SetModuleCatalog(c ModuleCataloger) { h.moduleCatalog = c }

// ModuleCataloger — رابط کاتالوگ ماژول‌ها
type ModuleCataloger interface {
	Catalog(ctx context.Context) ([]*padomain.ModulePrice, []*padomain.BillingPeriod, error)
}

// SetModulePurchase — تزریق (nil-safe)
func (h *Handler) SetModulePurchase(m ModuleQuoter) { h.modulePurchase = m }

// ModuleQuoter — رابط لازم برای پیش‌نمایش قیمت
type ModuleQuoter interface {
	Quote(ctx context.Context, codes []string, periodCode string, lifetime, withSupport bool) (*padomain.Quote, error)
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
		response.OK(w, map[string]any{"active_modules": 0, "expires_at": nil, "is_trial": false})
		return
	}
	count, expiry, isTrial, err := h.statusProvider.TenantSubscriptionStatus(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	var daysLeft *int
	var expStr *string
	if expiry != nil {
		d := int(time.Until(*expiry).Hours() / 24)
		daysLeft = &d
		s := expiry.Format(time.RFC3339)
		expStr = &s
	}
	autoRenew := false
	if h.autoRenewReader != nil {
		autoRenew, _ = h.autoRenewReader.AutoRenewEnabled(r.Context(), tenantID)
	}
	response.OK(w, map[string]any{
		"active_modules": count,
		"expires_at":     expStr,
		"days_left":      daysLeft,
		"is_trial":       isTrial,
		"auto_renew":     autoRenew,
	})
}

// SetStatusProvider — تزریق (nil-safe)
func (h *Handler) SetStatusProvider(p SubStatusProvider) { h.statusProvider = p }

// SubStatusProvider — وضعیت اشتراک ماژولی
type SubStatusProvider interface {
	TenantSubscriptionStatus(ctx context.Context, tenantID uuid.UUID) (int, *time.Time, bool, error)
}

// SetAutoRenew — POST /subscription/modules/auto-renew
// کاربر خودش تمدید خودکار را روشن یا خاموش می‌کند.
func (h *Handler) SetAutoRenew(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	if h.autoRenewSetter == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "در دسترس نیست", 503))
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.autoRenewSetter.SetAutoRenew(r.Context(), tenantID, req.Enabled); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"auto_renew": req.Enabled})
}

// SetAutoRenewSetter — تزریق (nil-safe)
func (h *Handler) SetAutoRenewSetter(s AutoRenewSetter) { h.autoRenewSetter = s }

// SetAutoRenewReader — تزریق (nil-safe)
func (h *Handler) SetAutoRenewReader(rd AutoRenewReader) { h.autoRenewReader = rd }

type AutoRenewReader interface {
	AutoRenewEnabled(ctx context.Context, tenantID uuid.UUID) (bool, error)
}

type AutoRenewSetter interface {
	SetAutoRenew(ctx context.Context, tenantID uuid.UUID, enabled bool) error
}
