package party

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Handler — API طرف حساب (ماژول Store)
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		// دسترسی شرکت (پنل مدیریت): ماژول فروشگاه و زیرمجموعه‌ی sal.customers
		r.Use(middleware.RequireModule("SAL"), middleware.RequireFeature("sal.customers"))
		r.With(middleware.RequirePermission("store:party:read")).Get("/store/parties", h.list)
		r.With(middleware.RequirePermission("store:party:create")).Get("/store/parties/next-code", h.nextCode)
		r.With(middleware.RequirePermission("store:party:read")).Get("/store/parties/{id}", h.get)
		r.With(middleware.RequirePermission("store:party:create")).Post("/store/parties", h.create)
		r.With(middleware.RequirePermission("store:party:update")).Put("/store/parties/{id}", h.update)
		r.With(middleware.RequirePermission("store:party:delete")).Delete("/store/parties/{id}", h.delete)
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

// list GET /store/parties?type=&q=&active=&page=&per_page=
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 200 {
		per = 50
	}
	f := Filter{Type: Type(q.Get("type")), Search: q.Get("q"), Limit: per, Offset: (page - 1) * per}
	if a := q.Get("active"); a != "" {
		v := a == "true" || a == "1"
		f.Active = &v
	}
	list, total, err := h.svc.List(r.Context(), contextkey.TenantID(r.Context()), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, list, &response.Meta{Page: page, PerPage: per, Total: total, TotalPages: int((total + int64(per) - 1) / int64(per))})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	pid, err := id(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.svc.Get(r.Context(), contextkey.TenantID(r.Context()), pid)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, p)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, err := decode(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.svc.Create(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, p)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	pid, err := id(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	in, err := decode(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.svc.Update(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), pid, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, p)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	pid, err := id(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.svc.Delete(r.Context(), contextkey.TenantID(r.Context()), pid); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// nextCode GET /store/parties/next-code — پیشنهاد کد (بیشترین کد عددی + ۱)
func (h *Handler) nextCode(w http.ResponseWriter, r *http.Request) {
	code, err := h.svc.NextCode(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"code": code})
}
