package search

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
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
		// جستجوی سراسری — نیاز به هیچ مجوز خاصی ندارد (فقط احراز هویت)
		r.Get("/search", h.Search)
	})
}

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query().Get("q")

	hits, err := h.repo.Search(r.Context(), tenantID, q)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, GlobalSearchResult{Hits: hits})
}
