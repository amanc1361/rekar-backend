package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/platformadmin/delivery/dto"
	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/jwt"
	"github.com/saas-accounting/backend/pkg/validator"
)

type Handler struct {
	uc          *usecase.AdminUseCase
	catalog     *usecase.CatalogUseCase
	jwtSvc      *jwt.Service
	billing     BillingUC           // SetBilling — قیمت‌گذاری ماژولی (nil-safe)
	renewal     RenewalUC           // SetRenewal (nil-safe)
	moduleStats ModuleStatsProvider // SetModuleStats (nil-safe)
	// protectedRoutes — مسیرهای ماژول‌های دیگر پشت همان AdminMW
	protectedRoutes []func(chi.Router)
}

func NewHandler(uc *usecase.AdminUseCase, catalog *usecase.CatalogUseCase, jwtSvc *jwt.Service) *Handler {
	return &Handler{uc: uc, catalog: catalog, jwtSvc: jwtSvc}
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	return r.RemoteAddr
}

// ── AdminMW — middleware احراز هویت ادمین پلتفرم ──
func (h *Handler) AdminMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		parts := strings.SplitN(auth, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
			response.Error(w, apperror.New("UNAUTHORIZED", "دسترسی غیرمجاز", 401))
			return
		}
		claims, err := h.jwtSvc.ValidateAccess(strings.TrimSpace(parts[1]))
		if err != nil {
			response.Error(w, apperror.New("INVALID_TOKEN", "توکن نامعتبر", 401))
			return
		}
		// تأیید اینکه این ID واقعاً یک ادمین است
		admin, err := h.uc.GetByID(r.Context(), claims.UserID)
		if err != nil || !admin.IsActive {
			response.Error(w, apperror.New("FORBIDDEN", "دسترسی غیرمجاز", 403))
			return
		}
		ctx := contextkey.WithUserID(r.Context(), admin.ID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ── Public: Contact form ──
// POST /api/v1/public/contact
func (h *Handler) SubmitContact(w http.ResponseWriter, r *http.Request) {
	var req dto.SubmitContactRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	err := h.uc.SubmitContact(r.Context(), usecase.SubmitContactInput{
		Name: req.Name, Email: req.Email, Phone: req.Phone,
		Subject: req.Subject, Message: req.Message,
		IPAddress: clientIP(r), UserAgent: r.UserAgent(),
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"message": "پیام شما با موفقیت ارسال شد"})
}

// ── Admin: Login ──
// POST /api/v1/platform-admin/login
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	result, err := h.uc.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.LoginResponse{
		Token: result.Token,
		Admin: dto.ToAdminResponse(result.Admin),
	})
}

// GET /api/v1/platform-admin/me
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	adminID := contextkey.UserID(r.Context())
	admin, err := h.uc.GetByID(r.Context(), adminID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAdminResponse(admin))
}

// PUT /api/v1/platform-admin/password
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	adminID := contextkey.UserID(r.Context())
	var req dto.ChangePasswordRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if err := h.uc.ChangePassword(r.Context(), adminID, req.OldPassword, req.NewPassword); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Admin: Dashboard ──
// GET /api/v1/platform-admin/dashboard
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	stats, err := h.uc.Dashboard(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, stats)
}

// GET /api/v1/platform-admin/users
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	users, total, err := h.uc.ListUsers(r.Context(), q.Get("q"), page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"data": users, "total": total})
}

// GET /api/v1/platform-admin/subscriptions
func (h *Handler) ListSubscriptions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	subs, total, err := h.uc.ListSubscriptions(r.Context(), q.Get("status"), page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"data": subs, "total": total})
}

// ── Admin: Contacts ──
// GET /api/v1/platform-admin/contacts
func (h *Handler) ListContacts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	contacts, total, err := h.uc.ListContacts(r.Context(), q.Get("status"), page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.ContactResponse, 0, len(contacts))
	for _, c := range contacts {
		out = append(out, dto.ToContactResponse(c))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

// PUT /api/v1/platform-admin/contacts/{id}/status
func (h *Handler) UpdateContactStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var req dto.UpdateContactStatusRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if err := h.uc.UpdateContactStatus(r.Context(), id, domain.ContactStatus(req.Status), req.Note); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// DELETE /api/v1/platform-admin/contacts/{id}
func (h *Handler) DeleteContact(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := h.uc.DeleteContact(r.Context(), id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Modules ──────────────────────────────────────────────────────

// ListModules GET /platform-admin/modules
func (h *Handler) ListModules(w http.ResponseWriter, r *http.Request) {
	mods, err := h.catalog.ListModules(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, mods)
}

// ── Plans ────────────────────────────────────────────────────────

// ListPlans GET /platform-admin/plans
func (h *Handler) ListPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.catalog.ListPlans(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, plans)
}

// GetPlan GET /platform-admin/plans/{id}
func (h *Handler) GetPlan(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر", 400))
		return
	}
	plan, err := h.catalog.GetPlan(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, plan)
}

// CreatePlan POST /platform-admin/plans
func (h *Handler) CreatePlan(w http.ResponseWriter, r *http.Request) {
	var req dto.PlanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	plan, err := h.catalog.CreatePlan(r.Context(), usecase.PlanInput{
		Code: req.Code, Name: req.Name, Description: req.Description,
		DurationDays: req.DurationDays, PriceIRR: req.PriceIRR,
		DiscountPercent: req.DiscountPercent, IsActive: req.IsActive,
		Modules: req.Modules, Features: req.Features, MaxUsers: req.MaxUsers, DisplayOrder: req.DisplayOrder,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, plan)
}

// UpdatePlan PUT /platform-admin/plans/{id}
func (h *Handler) UpdatePlan(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر", 400))
		return
	}

	var req dto.PlanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	plan, err := h.catalog.UpdatePlan(r.Context(), id, usecase.PlanInput{
		Name: req.Name, Description: req.Description,
		DurationDays: req.DurationDays, PriceIRR: req.PriceIRR,
		DiscountPercent: req.DiscountPercent, IsActive: req.IsActive,
		Modules: req.Modules, Features: req.Features, MaxUsers: req.MaxUsers, DisplayOrder: req.DisplayOrder,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, plan)
}

// DeletePlan DELETE /platform-admin/plans/{id}
func (h *Handler) DeletePlan(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر", 400))
		return
	}
	if err := h.catalog.DeletePlan(r.Context(), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// ── User activation ──────────────────────────────────────────────

// SetUserActive PUT /platform-admin/users/{id}/active
func (h *Handler) SetUserActive(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر", 400))
		return
	}

	var req dto.SetUserActiveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if err := h.catalog.SetUserActive(r.Context(), id, req.IsActive); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"is_active": req.IsActive})
}

// ── Module Features & Tenant Overrides (000059) ──────────────────

// ListFeatures — کاتالوگ زیرمجموعه‌های ماژول‌ها
func (h *Handler) ListFeatures(w http.ResponseWriter, r *http.Request) {
	feats, err := h.catalog.ListFeatures(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, feats)
}

// GetTenantEntitlements — وضعیت نهایی ماژول‌ها/زیرمجموعه‌ها برای یک شرکت (نمای ادمین)
func (h *Handler) GetTenantEntitlements(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه شرکت نامعتبر", 400))
		return
	}
	eff, err := h.catalog.EffectiveModules(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, eff)
}

// ListTenantOverrides — override های خام یک شرکت
func (h *Handler) ListTenantOverrides(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه شرکت نامعتبر", 400))
		return
	}
	ovs, err := h.catalog.ListTenantOverrides(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, ovs)
}

type setOverrideReq struct {
	ModuleCode  string `json:"module_code"`
	FeatureCode string `json:"feature_code"`
	IsEnabled   bool   `json:"is_enabled"`
	Note        string `json:"note"`
}

// SetTenantOverride — روشن/خاموش کردن ماژول یا زیرمجموعه برای یک شرکت
func (h *Handler) SetTenantOverride(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه شرکت نامعتبر", 400))
		return
	}
	var req setOverrideReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "داده نامعتبر", 400))
		return
	}
	if err := h.catalog.SetOverride(r.Context(), &domain.TenantModuleOverride{
		TenantID:    tenantID,
		ModuleCode:  req.ModuleCode,
		FeatureCode: req.FeatureCode,
		IsEnabled:   req.IsEnabled,
		Note:        req.Note,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ok": true})
}

// DeleteTenantOverride — حذف override (بازگشت به رفتار پلن)
func (h *Handler) DeleteTenantOverride(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه شرکت نامعتبر", 400))
		return
	}
	moduleCode := r.URL.Query().Get("module_code")
	featureCode := r.URL.Query().Get("feature_code")
	if moduleCode == "" {
		response.Error(w, apperror.New("INVALID_MODULE", "کد ماژول الزامی است", 400))
		return
	}
	if err := h.catalog.ClearOverride(r.Context(), tenantID, moduleCode, featureCode); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ok": true})
}

// ListTenants — GET /platform-admin/tenants
func (h *Handler) ListTenants(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	tenants, total, err := h.uc.ListTenants(r.Context(), q.Get("search"), page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"data": tenants, "total": total})
}

// GetTenantDetail — GET /platform-admin/tenants/{tenantId}/detail
func (h *Handler) GetTenantDetail(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر", 400))
		return
	}
	detail, err := h.uc.GetTenantDetail(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, detail)
}

// SetTenantActive — PUT /platform-admin/tenants/{tenantId}/active
func (h *Handler) SetTenantActive(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر", 400))
		return
	}
	var req struct {
		IsActive bool `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if err := h.uc.SetTenantActive(r.Context(), id, req.IsActive); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"is_active": req.IsActive})
}

// ManualSubscription — POST /platform-admin/tenants/{tenantId}/subscription
// فعال‌سازی/تمدید/تغییر پلن دستی (مثلاً وقتی مشتری تلفنی پرداخت کرده)
func (h *Handler) ManualSubscription(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر", 400))
		return
	}
	var req struct {
		PlanID       string `json:"plan_id"`
		DurationDays int    `json:"duration_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	planID, err := uuid.Parse(req.PlanID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_PLAN", "شناسه پلن نامعتبر", 400))
		return
	}
	if err := h.uc.ManualSubscription(r.Context(), tenantID, planID, req.DurationDays); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ok": true})
}

// CancelSubscription — POST /platform-admin/tenants/{tenantId}/subscription/cancel
func (h *Handler) CancelSubscription(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر", 400))
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := h.uc.CancelSubscription(r.Context(), tenantID, req.Reason); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ok": true})
}

// ─── کنترل سراسری ماژول‌ها (برای همه‌ی شرکت‌ها) ────────────────────

type setActiveReq struct {
	IsActive bool `json:"is_active"`
}

// SetModuleActive — PUT /platform-admin/modules/{code}/active
// ماژول را برای همه‌ی شرکت‌های ثبت‌شده فعال یا غیرفعال می‌کند.
func (h *Handler) SetModuleActive(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if code == "" {
		response.Error(w, apperror.New("INVALID_CODE", "کد ماژول نامعتبر", 400))
		return
	}
	var req setActiveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "داده نامعتبر", 400))
		return
	}
	if err := h.catalog.SetModuleActive(r.Context(), code, req.IsActive); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ok": true, "is_active": req.IsActive})
}

// SetFeatureActive — PUT /platform-admin/features/{id}/active
// زیرمجموعه را برای همه‌ی شرکت‌های ثبت‌شده فعال یا غیرفعال می‌کند.
func (h *Handler) SetFeatureActive(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه زیرمجموعه نامعتبر", 400))
		return
	}
	var req setActiveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "داده نامعتبر", 400))
		return
	}
	if err := h.catalog.SetFeatureActive(r.Context(), id, req.IsActive); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ok": true, "is_active": req.IsActive})
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// PublicCatalog GET /public/catalog — بدون auth، برای صفحه‌ی لندینگ.
// ماژول‌های قابل‌فروشِ فعال (با قیمت و زیرماژول‌ها) و پلن‌های فعال را برمی‌گرداند.
func (h *Handler) PublicCatalog(w http.ResponseWriter, r *http.Request) {
	cat, err := h.catalog.PublicCatalog(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, cat)
}

// SetFeaturePrice — PUT /platform-admin/features/{id}/price
// قیمت افزودنی و تخفیف یک زیرماژول را تعیین می‌کند.
func (h *Handler) SetFeaturePrice(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه زیرماژول نامعتبر", 400))
		return
	}
	var req setPriceReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "داده نامعتبر", 400))
		return
	}
	if err := h.catalog.SetFeaturePrice(r.Context(), id, req.PriceIRR, req.DiscountPercent); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"ok": true, "price_irr": req.PriceIRR, "discount_percent": req.DiscountPercent})
}

// SetModulePrice — PUT /platform-admin/modules/{code}/price
// قیمت پایه و تخفیف یک ماژول را تعیین می‌کند (مدل سپیدار).
func (h *Handler) SetModulePrice(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if code == "" {
		response.Error(w, apperror.New("INVALID_CODE", "کد ماژول نامعتبر", 400))
		return
	}
	var req setPriceReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "داده نامعتبر", 400))
		return
	}
	if err := h.catalog.SetModulePrice(r.Context(), code, req.PriceIRR, req.DiscountPercent); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"ok": true, "price_irr": req.PriceIRR, "discount_percent": req.DiscountPercent})
}

type setPriceReq struct {
	PriceIRR        int64   `json:"price_irr"`
	DiscountPercent float64 `json:"discount_percent"`
}

// AddProtectedRoutes — ثبت مسیرهای یک ماژول دیگر پشت محافظ مدیر پلتفرم
func (h *Handler) AddProtectedRoutes(register func(chi.Router)) {
	h.protectedRoutes = append(h.protectedRoutes, register)
}
