package reports

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct{ s *Service }

func NewHandler(s *Service) *Handler { return &Handler{s: s} }

// perm — گزارش فروش با دسترسی خواندن فاکتور فروش؛ خرید با دسترسی فاکتور خرید
var perm = map[Kind]string{Sale: "store:sale:read", Purchase: "store:purchase:read"}

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SAL"))
		r.With(middleware.RequireFeature("sal.dashboard")).Get("/store/dashboard", h.dashboard)
		r.With(middleware.RequireFeature("sal.reports")).Get("/store/reports/{report}", h.report)
	})
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	k := Kind(r.URL.Query().Get("kind"))
	if p, ok := perm[k]; ok && !middleware.Allowed(r.Context(), p) {
		response.Error(w, apperror.New("PERMISSION_DENIED", "دسترسی به این گزارش ندارید", 403))
		return
	}
	rows, err := h.s.Report(r.Context(), contextkey.TenantID(r.Context()), k, chi.URLParam(r, "report"), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, rows)
}

func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	var kinds []Kind
	for _, k := range []Kind{Sale, Purchase} {
		if middleware.Allowed(r.Context(), perm[k]) {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) == 0 {
		response.Error(w, apperror.New("PERMISSION_DENIED", "دسترسی به پیشخوان فروشگاه ندارید", 403))
		return
	}
	d, err := h.s.Dashboard(r.Context(), contextkey.TenantID(r.Context()), r.URL.Query().Get("today"), r.URL.Query().Get("month_start"), kinds)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, d)
}
