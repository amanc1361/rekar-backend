package http

import (
	"context"
	pauc "github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// SetBilling — تزریق usecase قیمت‌گذاری (setter تا امضای NewHandler نشکند)
func (h *Handler) SetBilling(uc BillingUC) { h.billing = uc }

// BillingUC — رابط لازم از usecase قیمت‌گذاری
type BillingUC interface {
	Catalog(ctx context.Context) ([]*domain.ModulePrice, []*domain.BillingPeriod, error)
	Quote(ctx context.Context, req domain.QuoteRequest) (*domain.Quote, error)
	UpdateModulePrice(ctx context.Context, p *domain.ModulePrice) error
	UpsertPeriod(ctx context.Context, p *domain.BillingPeriod) error
	GrantFromQuote(ctx context.Context, tenantID uuid.UUID, req domain.QuoteRequest) (*domain.Quote, error)
	RevokeModule(ctx context.Context, tenantID uuid.UUID, code string) error
}

// ── پاسخ‌ها ───────────────────────────────────────────────────────

type moduleePriceResp struct {
	Code             string   `json:"code"`
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	MonthlyPrice     string   `json:"monthly_price"`
	LifetimePrice    *string  `json:"lifetime_price"`
	AnnualSupportFee *string  `json:"annual_support_fee"`
	IsCore           bool     `json:"is_core"`
	IsPurchasable    bool     `json:"is_purchasable"`
	Requires         []string `json:"requires"`
	SortOrder        int      `json:"sort_order"`
}

func toModulePriceResp(p *domain.ModulePrice) moduleePriceResp {
	out := moduleePriceResp{
		Code: p.ModuleCode, Name: p.ModuleName, Description: p.Description,
		MonthlyPrice: p.MonthlyPrice.String(),
		IsCore:       p.IsCore, IsPurchasable: p.IsPurchasable,
		Requires: p.Requires, SortOrder: p.SortOrder,
	}
	if out.Requires == nil {
		out.Requires = []string{}
	}
	if p.LifetimePrice != nil {
		s := p.LifetimePrice.String()
		out.LifetimePrice = &s
	}
	if p.AnnualSupportFee != nil {
		s := p.AnnualSupportFee.String()
		out.AnnualSupportFee = &s
	}
	return out
}

type periodResp struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	Months          int    `json:"months"`
	PriceFactor     string `json:"price_factor"`
	DiscountPercent string `json:"discount_percent"`
}

type quoteResp struct {
	Lines []struct {
		ModuleCode string `json:"module_code"`
		ModuleName string `json:"module_name"`
		UnitPrice  string `json:"unit_price"`
		LineTotal  string `json:"line_total"`
		SupportFee string `json:"support_fee"`
		IsCore     bool   `json:"is_core"`
		AutoAdded  bool   `json:"auto_added"`
	} `json:"lines"`
	PeriodCode        string `json:"period_code"`
	PeriodName        string `json:"period_name"`
	Months            int    `json:"months"`
	Lifetime          bool   `json:"lifetime"`
	Subtotal          string `json:"subtotal"`
	SupportTotal      string `json:"support_total"`
	Total             string `json:"total"`
	MonthlyEquivalent string `json:"monthly_equivalent"`
	DiscountPercent   string `json:"discount_percent"`
}

func toQuoteResp(q *domain.Quote) quoteResp {
	out := quoteResp{
		PeriodCode: q.PeriodCode, PeriodName: q.PeriodName, Months: q.Months,
		Lifetime: q.Lifetime, Subtotal: q.Subtotal.String(),
		SupportTotal: q.SupportTotal.String(), Total: q.Total.String(),
		MonthlyEquivalent: q.MonthlyEquivalent.String(),
		DiscountPercent:   q.DiscountPercent.String(),
	}
	for _, l := range q.Lines {
		out.Lines = append(out.Lines, struct {
			ModuleCode string `json:"module_code"`
			ModuleName string `json:"module_name"`
			UnitPrice  string `json:"unit_price"`
			LineTotal  string `json:"line_total"`
			SupportFee string `json:"support_fee"`
			IsCore     bool   `json:"is_core"`
			AutoAdded  bool   `json:"auto_added"`
		}{
			ModuleCode: l.ModuleCode, ModuleName: l.ModuleName,
			UnitPrice: l.UnitPrice.String(), LineTotal: l.LineTotal.String(),
			SupportFee: l.SupportFee.String(), IsCore: l.IsCore, AutoAdded: l.AutoAdded,
		})
	}
	return out
}

// ── endpointها ────────────────────────────────────────────────────

// BillingCatalog — GET /platform-admin/billing/catalog
// فهرست ماژول‌ها با قیمت و پیش‌نیاز، به‌علاوه‌ی دوره‌ها. صفحه‌ی خرید
// با همین یک درخواست ساخته می‌شود.
func (h *Handler) BillingCatalog(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "قیمت‌گذاری در دسترس نیست", 503))
		return
	}
	mods, periods, err := h.billing.Catalog(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	mr := make([]moduleePriceResp, 0, len(mods))
	for _, m := range mods {
		mr = append(mr, toModulePriceResp(m))
	}
	pr := make([]periodResp, 0, len(periods))
	for _, p := range periods {
		pr = append(pr, periodResp{
			Code: p.Code, Name: p.Name, Months: p.Months,
			PriceFactor:     p.PriceFactor.String(),
			DiscountPercent: p.DiscountPercent().String(),
		})
	}
	response.OK(w, map[string]any{"modules": mr, "periods": pr})
}

type quoteReq struct {
	ModuleCodes []string `json:"module_codes"`
	PeriodCode  string   `json:"period_code"`
	Lifetime    bool     `json:"lifetime"`
	WithSupport bool     `json:"with_support"`
}

// BillingQuote — POST /platform-admin/billing/quote
// محاسبه‌ی قیمت سبد. پیش‌نیازها خودکار اضافه و با auto_added علامت
// می‌خورند تا UI بتواند شفاف نشان دهد چرا آنجا هستند.
func (h *Handler) BillingQuote(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "قیمت‌گذاری در دسترس نیست", 503))
		return
	}
	var req quoteReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	q, err := h.billing.Quote(r.Context(), domain.QuoteRequest{
		ModuleCodes: req.ModuleCodes, PeriodCode: req.PeriodCode,
		Lifetime: req.Lifetime, WithSupport: req.WithSupport,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toQuoteResp(q))
}

// UpdateModulePrice — PUT /platform-admin/billing/modules/{code}
func (h *Handler) UpdateModulePrice(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "قیمت‌گذاری در دسترس نیست", 503))
		return
	}
	code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
	var req struct {
		MonthlyPrice     string  `json:"monthly_price"`
		LifetimePrice    *string `json:"lifetime_price"`
		AnnualSupportFee *string `json:"annual_support_fee"`
		IsCore           bool    `json:"is_core"`
		IsPurchasable    bool    `json:"is_purchasable"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	p := &domain.ModulePrice{ModuleCode: code, IsCore: req.IsCore, IsPurchasable: req.IsPurchasable}
	if v, err := decimal.NewFromString(strings.TrimSpace(req.MonthlyPrice)); err == nil {
		p.MonthlyPrice = v
	}
	if req.LifetimePrice != nil {
		if v, err := decimal.NewFromString(strings.TrimSpace(*req.LifetimePrice)); err == nil {
			p.LifetimePrice = &v
		}
	}
	if req.AnnualSupportFee != nil {
		if v, err := decimal.NewFromString(strings.TrimSpace(*req.AnnualSupportFee)); err == nil {
			p.AnnualSupportFee = &v
		}
	}
	if err := h.billing.UpdateModulePrice(r.Context(), p); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"updated": true})
}

// UpdateBillingPeriod — PUT /platform-admin/billing/periods/{code}
// تغییر ضریب دوره — کمپین تخفیف بدون deploy
func (h *Handler) UpdateBillingPeriod(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "قیمت‌گذاری در دسترس نیست", 503))
		return
	}
	var req struct {
		Name        string `json:"name"`
		Months      int    `json:"months"`
		PriceFactor string `json:"price_factor"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	f, err := decimal.NewFromString(strings.TrimSpace(req.PriceFactor))
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "ضریب قیمت نامعتبر است", 400))
		return
	}
	p := &domain.BillingPeriod{
		Code: strings.TrimSpace(chi.URLParam(r, "code")), Name: req.Name,
		Months: req.Months, PriceFactor: f, SortOrder: req.SortOrder,
	}
	if err := h.billing.UpsertPeriod(r.Context(), p); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"updated": true})
}

// GrantModules — POST /platform-admin/tenants/{tenantId}/billing/grant
// اعطای ماژول‌ها به یک مستأجر (خرید دستی یا فعال‌سازی توسط پشتیبانی)
func (h *Handler) GrantModules(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "قیمت‌گذاری در دسترس نیست", 503))
		return
	}
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var req quoteReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	q, err := h.billing.GrantFromQuote(r.Context(), tenantID, domain.QuoteRequest{
		ModuleCodes: req.ModuleCodes, PeriodCode: req.PeriodCode,
		Lifetime: req.Lifetime, WithSupport: req.WithSupport,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toQuoteResp(q))
}

// RevokeModule — DELETE /platform-admin/tenants/{tenantId}/billing/{code}
func (h *Handler) RevokeModule(w http.ResponseWriter, r *http.Request) {
	if h.billing == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "قیمت‌گذاری در دسترس نیست", 503))
		return
	}
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
	if err := h.billing.RevokeModule(r.Context(), tenantID, code); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"revoked": true})
}

// ── تمدیدهای وصول‌نشده ────────────────────────────────────────────

// SetRenewal — تزریق (nil-safe)
func (h *Handler) SetRenewal(r RenewalUC) { h.renewal = r }

type RenewalUC interface {
	ListUnpaid(ctx context.Context) ([]pauc.UnpaidRenewal, error)
	MarkPaid(ctx context.Context, subscriptionID uuid.UUID) error
	RunOnce(ctx context.Context) (int, int)
}

// UnpaidRenewals — GET /platform-admin/billing/unpaid-renewals
func (h *Handler) UnpaidRenewals(w http.ResponseWriter, r *http.Request) {
	if h.renewal == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "در دسترس نیست", 503))
		return
	}
	list, err := h.renewal.ListUnpaid(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	type item struct {
		SubscriptionID string `json:"subscription_id"`
		TenantID       string `json:"tenant_id"`
		TenantName     string `json:"tenant_name"`
		TenantPhone    string `json:"tenant_phone"`
		ModuleCode     string `json:"module_code"`
		ModuleName     string `json:"module_name"`
		BillingType    string `json:"billing_type"`
		ExpiresAt      string `json:"expires_at"`
		Amount         string `json:"amount"`
	}
	out := make([]item, 0, len(list))
	total := decimal.Zero
	for _, u := range list {
		out = append(out, item{
			SubscriptionID: u.SubscriptionID.String(), TenantID: u.TenantID.String(),
			TenantName: u.TenantName, TenantPhone: u.TenantPhone,
			ModuleCode: u.ModuleCode, ModuleName: u.ModuleName,
			BillingType: u.BillingType, ExpiresAt: u.ExpiresAt.Format("2006-01-02"),
			Amount: u.Amount.String(),
		})
		total = total.Add(u.Amount)
	}
	response.OK(w, map[string]any{"items": out, "total": total.String(), "count": len(out)})
}

// MarkRenewalPaid — POST /platform-admin/billing/unpaid-renewals/{id}/paid
func (h *Handler) MarkRenewalPaid(w http.ResponseWriter, r *http.Request) {
	if h.renewal == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "در دسترس نیست", 503))
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := h.renewal.MarkPaid(r.Context(), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"marked": true})
}

// ModuleStats — GET /platform-admin/billing/stats
// تصویر فروش بر اساس ماژول: MRR، شرکت‌های پولی و آزمایشی، نزدیک
// انقضا، و پرفروش‌ترین ماژول‌ها.
func (h *Handler) ModuleStats(w http.ResponseWriter, r *http.Request) {
	if h.moduleStats == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "در دسترس نیست", 503))
		return
	}
	d, err := h.moduleStats.ModuleStats(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	type mod struct {
		Code        string `json:"code"`
		Name        string `json:"name"`
		TenantCount int    `json:"tenant_count"`
	}
	tops := make([]mod, 0, len(d.TopModules))
	for _, m := range d.TopModules {
		tops = append(tops, mod{Code: m.Code, Name: m.Name, TenantCount: m.TenantCount})
	}
	response.OK(w, map[string]any{
		"mrr":            d.MRR,
		"paying_tenants": d.PayingTenants,
		"trial_tenants":  d.TrialTenants,
		"expiring_soon":  d.ExpiringSoon,
		"top_modules":    tops,
	})
}

// SetModuleStats — تزریق (nil-safe)
func (h *Handler) SetModuleStats(s ModuleStatsProvider) { h.moduleStats = s }

type ModuleStatsProvider interface {
	ModuleStats(ctx context.Context) (*pauc.ModuleStatsData, error)
}
