package search

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Handler — جستجوی سراسری
type Handler struct {
	repo *Repository
}

func NewHandler(repo *Repository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) RegisterRoutes(
	r chi.Router,
	authMW func(http.Handler) http.Handler,
	tenantMW func(http.Handler) http.Handler,
) {
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(tenantMW)
		// جستجوی سراسری: هر نوع موجودیت فقط با مجوز خواندن همان موجودیت
		// برمی‌گردد (allowedTypes)؛ عضو بدون مجوز نتیجه‌ی خالی می‌گیرد.
		r.Get("/search", h.Search)
	})
}

// entityPermissions — مجوز خواندن هر نوع نتیجه، همان کدهای مسیرهای خود
// موجودیت (نوشتنی‌ها هم دیدن موجودیت را پیش‌فرض می‌گیرند، مثل الگوی
// read|manage فروشگاه). مالک شرکت همه را دارد (middleware.Allowed).
var entityPermissions = map[string][]string{
	"party":            {"store:party:read", "store:party:create", "store:party:update"},
	"product":          {"inv:product:read", "inv:product:create", "inv:product:update"},
	"account":          {"acc:account:read"},
	"sales_invoice":    {"store:sale:read", "store:sale:create", "store:sale:update"},
	"purchase_invoice": {"store:purchase:read", "store:purchase:create", "store:purchase:update"},
	"journal":          {"acc:journal:read"},
	"cheque_received":  {"treasury:read", "treasury:cheque:operate"},
	"cheque_issued":    {"treasury:read", "treasury:cheque:operate"},
}

// entityModules — ماژول اشتراک هر نوع نتیجه، برای مشاهده‌ی فقط‌لاگ فاز ۲:
// جستجو گیت ماژول ندارد و فقط با مجوز فیلتر می‌شود، پس شرکت بدون ماژول یک
// بخش می‌تواند از جستجو به موجودیت‌های آن بخش برسد.
var entityModules = map[string]string{
	"party":            "SAL",
	"product":          "INV",
	"account":          "ACC",
	"sales_invoice":    "SAL",
	"purchase_invoice": "SAL",
	"journal":          "ACC",
	"cheque_received":  "TREASURY",
	"cheque_issued":    "TREASURY",
}

// allowedTypes — نوع‌هایی که کاربر مجوز دیدنشان را دارد.
func allowedTypes(ctx context.Context) map[string]bool {
	allowed := make(map[string]bool, len(entityPermissions))
	for typ, codes := range entityPermissions {
		if middleware.Allowed(ctx, codes...) {
			allowed[typ] = true
		}
	}
	return allowed
}

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query().Get("q")

	allowed := allowedTypes(r.Context())
	// فاز ۲ فقط‌لاگ: برای هر نوع مجاز که ماژولش را شرکت ندارد مشاهده ثبت
	// می‌شود (با محدودسازی نرخ)؛ نتیجه‌ی جستجو هیچ تغییری نمی‌کند.
	for typ := range allowed {
		middleware.LogMissingModule(r, entityModules[typ])
	}
	if len(allowed) == 0 {
		response.OK(w, GlobalSearchResult{Hits: []SearchHit{}})
		return
	}
	hits, err := h.repo.Search(r.Context(), tenantID, q, allowed)
	if err != nil {
		response.Error(w, err)
		return
	}
	if hits == nil {
		hits = []SearchHit{}
	}
	response.OK(w, GlobalSearchResult{Hits: hits})
}
