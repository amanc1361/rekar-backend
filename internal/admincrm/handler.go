package admincrm

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Handler — زیر احراز هویت ادمین پلتفرم ثبت می‌شود (AddProtectedRoutes)
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(r chi.Router) {
	r.Get("/platform-admin/crm/users", h.listUsers)
	r.Get("/platform-admin/crm/users/summary", h.summary)
	r.Delete("/platform-admin/crm/users/{id}", h.deleteUser)
	r.Delete("/platform-admin/crm/tenants/{id}", h.deleteTenant)
	r.Get("/platform-admin/crm/tenants/{id}/sms", h.tenantSMS)
	r.Put("/platform-admin/crm/tenants/{id}/sms", h.setTenantSMS)
}

func idParam(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

// listUsers GET — پروتکل مشترک فهرست (page، sort، dir، f.<ستون>، export) + segment
func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	q, err := listquery.Parse(r.URL.Query(), UsersSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	list, total, err := h.svc.ListUsers(r.Context(), q, r.URL.Query().Get("segment"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"items": list, "total": total}) // ListPage
}

// summary GET — تعداد کاربران هر بخش بازاریابی
func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Summary(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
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
