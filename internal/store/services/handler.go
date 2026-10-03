package services

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Handler — API خدمات (ماژول فروشگاه)
type Handler struct{ m *Manager }

func NewHandler(m *Manager) *Handler { return &Handler{m: m} }

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		// دسترسی شرکت (پنل مدیریت): ماژول فروشگاه و زیرمجموعه‌ی sal.services
		r.Use(middleware.RequireModule("SAL"), middleware.RequireFeature("sal.services"))
		r.With(middleware.RequirePermission("store:service:read")).Get("/store/services", h.list)
		r.With(middleware.RequirePermission("store:service:read")).Get("/store/services/units", h.units)
		r.With(middleware.RequirePermission("store:service:create")).Get("/store/services/next-code", h.nextCode)
		r.With(middleware.RequirePermission("store:service:read")).Get("/store/services/{id}", h.get)
		r.With(middleware.RequirePermission("store:service:create")).Post("/store/services", h.create)
		r.With(middleware.RequirePermission("store:service:update")).Put("/store/services/{id}", h.update)
		r.With(middleware.RequirePermission("store:service:delete")).Delete("/store/services/{id}", h.delete)
	})
}

func id(r *http.Request) (uuid.UUID, error) {
	v, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return v, nil
}

func decode(r *http.Request) (*Input, error) {
	in := &Input{}
	if err := json.NewDecoder(r.Body).Decode(in); err != nil {
		return nil, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return in, nil
}

// list GET /store/services — پروتکل مشترک فهرست (page، sort، f.<ستون>، export) + status، q
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q, err := listquery.Parse(r.URL.Query(), ListSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	list, total, err := h.m.List(r.Context(), contextkey.TenantID(r.Context()), q,
		ListFilter{Status: r.URL.Query().Get("status"), Search: r.URL.Query().Get("q")})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, list, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: total, TotalPages: q.TotalPages(total)})
}

func (h *Handler) units(w http.ResponseWriter, r *http.Request) {
	list, err := h.m.Units(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	sid, err := id(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	s, err := h.m.Get(r.Context(), contextkey.TenantID(r.Context()), sid)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, s)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, err := decode(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	s, err := h.m.Create(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, s)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	sid, err := id(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	in, err := decode(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	s, err := h.m.Update(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), sid, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, s)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	sid, err := id(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.m.Delete(r.Context(), contextkey.TenantID(r.Context()), sid); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// nextCode GET /store/services/next-code — پیشنهاد کد (بیشترین کد عددی + ۱)
func (h *Handler) nextCode(w http.ResponseWriter, r *http.Request) {
	code, err := h.m.NextCode(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"code": code})
}
