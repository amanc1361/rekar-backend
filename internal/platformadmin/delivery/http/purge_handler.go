package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// GET /platform-admin/purge/domains — فهرست بخش‌های قابل حذف (برای UI)
func (h *Handler) ListPurgeDomains(w http.ResponseWriter, r *http.Request) {
	response.OK(w, map[string]any{"domains": domain.PurgeableDomains()})
}

// GET /platform-admin/tenants/{tenantId}/fiscal-years — سال‌های مالی یک شرکت
func (h *Handler) ListTenantFiscalYears(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_TENANT", "شناسه‌ی شرکت نامعتبر است", 400))
		return
	}
	years, err := h.uc.ListTenantFiscalYears(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"fiscal_years": years})
}

type purgeRequest struct {
	FiscalYearID string   `json:"fiscal_year_id"` // اختیاری — اگر خالی: حذف همه‌ی سال‌ها
	Domains      []string `json:"domains"`        // بخش‌های انتخابی
	FullReset    bool     `json:"full_reset"`     // reset کامل شرکت
	Confirm      string   `json:"confirm"`        // باید برابر نام شرکت باشد
}

// POST /platform-admin/tenants/{tenantId}/purge — حذف قطعی داده‌های یک شرکت
func (h *Handler) PurgeTenantData(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_TENANT", "شناسه‌ی شرکت نامعتبر است", 400))
		return
	}

	var req purgeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	// تأیید امنیتی: نام شرکت باید دقیقاً تایپ شده باشد
	tenant, err := h.uc.GetTenantDetail(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if req.Confirm != tenant.Name {
		response.Error(w, apperror.New("CONFIRM_MISMATCH",
			"برای تأیید حذف، نام شرکت را دقیقاً وارد کنید", 400))
		return
	}

	var fyPtr *uuid.UUID
	if req.FiscalYearID != "" {
		fyID, perr := uuid.Parse(req.FiscalYearID)
		if perr != nil {
			response.Error(w, apperror.New("INVALID_FY", "سال مالی نامعتبر است", 400))
			return
		}
		fyPtr = &fyID
	}

	result, err := h.uc.PurgeTenantData(r.Context(), tenantID, fyPtr, req.Domains, req.FullReset)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}
