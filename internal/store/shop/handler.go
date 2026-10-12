package shop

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

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes — تنظیمات فروشگاه (پنل) و کاتالوگ عمومی (بدون ورود، با زیردامنه)
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SHOP"))
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/settings", h.settings)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/shop/settings", h.saveSettings)
	})
	r.Route("/public/shop/{subdomain}", func(r chi.Router) {
		r.Get("/", h.info)
		r.Get("/products", h.catalog)
		r.Get("/products/{id}", h.product)
	})
}

func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Settings(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) saveSettings(w http.ResponseWriter, r *http.Request) {
	var in SettingsInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	out, err := h.svc.SaveSettings(r.Context(), contextkey.TenantID(r.Context()), in)
	reply(w, out, err)
}

func (h *Handler) info(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Info(r.Context(), chi.URLParam(r, "subdomain"))
	reply(w, out, err)
}

func (h *Handler) catalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cq := CatalogQuery{Q: q.Get("q")}
	cq.Page, _ = strconv.Atoi(q.Get("page"))
	cq.Limit, _ = strconv.Atoi(q.Get("limit"))
	if v := q.Get("category_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			cq.CategoryID = &id
		}
	}
	items, total, err := h.svc.Catalog(r.Context(), chi.URLParam(r, "subdomain"), cq)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"items": items, "total": total})
}

func (h *Handler) product(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.Product(r.Context(), chi.URLParam(r, "subdomain"), id)
	reply(w, out, err)
}

func reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}
