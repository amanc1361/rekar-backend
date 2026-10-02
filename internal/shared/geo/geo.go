// Package geo — داده‌ی مرجع جغرافیا (کشور ← استان ← شهر)، فقط‌خواندنی و مشترک
// میان شرکت‌ها. استان بر اساس کشور و شهر بر اساس استان بارگذاری می‌شوند (نه یکجا).
package geo

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Item struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Handler struct{ db *pgxpool.Pool }

func NewHandler(db *pgxpool.Pool) *Handler { return &Handler{db: db} }

// RegisterRoutes — فقط احراز هویت؛ داده‌ی مرجع عمومی است
func (h *Handler) RegisterRoutes(r chi.Router, auth func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth)
		r.Get("/geo/countries", h.countries)
		r.Get("/geo/countries/{id}/provinces", h.provinces)
		r.Get("/geo/provinces/{id}/cities", h.cities)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, q string, args ...any) {
	if s := strings.TrimSpace(r.URL.Query().Get("q")); s != "" {
		q = strings.Replace(q, "ORDER BY", "AND name ILIKE $"+strconv.Itoa(len(args)+1)+" ORDER BY", 1)
		args = append(args, "%"+strings.NewReplacer("ي", "ی", "ك", "ک").Replace(s)+"%")
	}
	rows, err := h.db.Query(r.Context(), q, args...)
	if err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.Name); err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		out = append(out, it)
	}
	response.OK(w, out)
}

func idParam(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperror.ErrInvalidID
	}
	return id, nil
}

func (h *Handler) countries(w http.ResponseWriter, r *http.Request) {
	h.list(w, r, `SELECT id, name FROM geo_countries WHERE TRUE ORDER BY name`)
}

func (h *Handler) provinces(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	h.list(w, r, `SELECT id, name FROM geo_provinces WHERE country_id = $1 ORDER BY sort_order, name`, id)
}

func (h *Handler) cities(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	h.list(w, r, `SELECT id, name FROM geo_cities WHERE province_id = $1 ORDER BY name`, id)
}
