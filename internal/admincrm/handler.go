package admincrm

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Handler — زیر احراز هویت ادمین پلتفرم ثبت می‌شود (AddProtectedRoutes)
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(r chi.Router) {
	r.Get("/platform-admin/crm/users", h.listUsers)
	r.Get("/platform-admin/crm/users/export", h.exportUsers)
	r.Delete("/platform-admin/crm/users/{id}", h.deleteUser)
	r.Delete("/platform-admin/crm/tenants/{id}", h.deleteTenant)
	r.Get("/platform-admin/crm/tenants/{id}/sms", h.tenantSMS)
	r.Put("/platform-admin/crm/tenants/{id}/sms", h.setTenantSMS)
}

func filterFrom(r *http.Request) Filter {
	q := r.URL.Query()
	f := Filter{Search: q.Get("q"), Login: q.Get("login"), Subscription: q.Get("subscription"), HasCompany: q.Get("has_company"),
		Verified: q.Get("verified"), Active: q.Get("active"), Sort: q.Get("sort"), Desc: q.Get("dir") != "asc"}
	for _, p := range []struct {
		key string
		dst **time.Time
	}{{"created_from", &f.CreatedFrom}, {"created_to", &f.CreatedTo}} {
		if v := q.Get(p.key); v != "" {
			if t, err := time.Parse("2006-01-02", v); err == nil {
				*p.dst = &t
			}
		}
	}
	return f
}

func idParam(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

// listUsers GET ?q=&login=&subscription=&has_company=&verified=&active=&created_from=&created_to=&sort=&dir=&page=&per_page=
func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	f := filterFrom(r)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 200 {
		per = 50
	}
	f.Limit, f.Offset = per, (page-1)*per
	list, total, err := h.svc.ListUsers(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, list, &response.Meta{Page: page, PerPage: per, Total: total, TotalPages: int((total + int64(per) - 1) / int64(per))})
}

// exportUsers — همان فیلترها، بدون صفحه‌بندی (تا ۵۰٬۰۰۰)، CSV با BOM برای اکسل
func (h *Handler) exportUsers(w http.ResponseWriter, r *http.Request) {
	f := filterFrom(r)
	f.Limit = 50000
	list, _, err := h.svc.ListUsers(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="rekar-users-%s.csv"`, time.Now().Format("20060102")))
	_, _ = w.Write([]byte("\ufeff"))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"نام", "موبایل", "ایمیل", "تاریخ ثبت‌نام", "آخرین ورود", "روز از آخرین ورود", "شرکت‌ها", "وضعیت اشتراک", "نزدیک‌ترین انقضا", "روز باقی‌مانده", "پرداخت داشته", "فعال"})
	day := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format("2006-01-02")
	}
	num := func(p *int) string {
		if p == nil {
			return ""
		}
		return strconv.Itoa(*p)
	}
	yes := map[bool]string{true: "بله", false: "خیر"}
	status := map[string]string{"none": "بدون اشتراک", "trial": "آزمایشی", "active": "فعال", "expired": "منقضی", "lifetime": "دائمی"}
	for _, u := range list {
		names := ""
		for i, c := range u.Companies {
			if i > 0 {
				names += "، "
			}
			names += c
		}
		_ = cw.Write([]string{u.FullName, u.Phone, u.Email, u.CreatedAt.Format("2006-01-02"), day(u.LastLoginAt), num(u.DaysSinceSeen), names,
			status[u.SubStatus], day(u.NextExpiry), num(u.DaysLeft), yes[u.PaidEver], yes[u.IsActive]})
	}
	cw.Flush()
}

// deleteUser DELETE ?with_companies=true
func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	res, err := h.svc.DeleteUser(r.Context(), id, r.URL.Query().Get("with_companies") == "true")
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

// deleteTenant DELETE — بدنه: {"confirm_name": "<نام دقیق شرکت>"}
func (h *Handler) deleteTenant(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var q struct {
		ConfirmName string `json:"confirm_name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&q)
	if err := h.svc.DeleteTenant(r.Context(), id, q.ConfirmName); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *Handler) tenantSMS(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	i, err := h.svc.TenantSMS(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, i)
}

func (h *Handler) setTenantSMS(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var q struct {
		Source string `json:"sms_source"`
	}
	_ = json.NewDecoder(r.Body).Decode(&q)
	if err := h.svc.SetTenantSMSSource(r.Context(), id, q.Source); err != nil {
		response.Error(w, err)
		return
	}
	h.tenantSMS(w, r)
}
