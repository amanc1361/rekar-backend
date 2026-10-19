package books

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Handler — API «سامانه مالیاتی ← گزارش دفاتر تجاری»
type Handler struct{ s *Service }

func NewHandler(s *Service) *Handler { return &Handler{s: s} }

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("MOADIAN"), middleware.RequireFeature("tax.commercial_books"),
			middleware.RequirePermission("tax:books:read"))
		r.Get("/tax/commercial-books", h.report)
	})
}

// report — ?from=YYYY-MM-DD&to=YYYY-MM-DD[&include_temp=true][&page=&page_size=][&format=xlsx]
func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, err1 := time.Parse("2006-01-02", q.Get("from"))
	to, err2 := time.Parse("2006-01-02", q.Get("to"))
	if err1 != nil || err2 != nil {
		response.Error(w, apperror.New("INVALID_RANGE", "بازه‌ی تاریخ گزارش (از تاریخ و تا تاریخ) را مشخص کنید", 400))
		return
	}
	if to.Before(from) {
		response.Error(w, apperror.New("INVALID_RANGE", "«تا تاریخ» پیش از «از تاریخ» است", 400))
		return
	}
	f := Filter{From: from, To: to, IncludeTemp: q.Get("include_temp") == "true"}
	tenantID := contextkey.TenantID(r.Context())
	if strings.EqualFold(q.Get("format"), "xlsx") {
		buf, _, err := h.s.Excel(r.Context(), tenantID, f)
		if err != nil {
			response.Error(w, err)
			return
		}
		name := "commercial-books-" + strings.ReplaceAll(jalali.Format(from), "/", "") + "-" + strings.ReplaceAll(jalali.Format(to), "/", "") + ".xlsx"
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf)
		return
	}
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("page_size"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 500 {
		size = 100
	}
	out, err := h.s.List(r.Context(), tenantID, f, size, (page-1)*size)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}
