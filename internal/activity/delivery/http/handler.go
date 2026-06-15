package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/activity/domain"
	"github.com/saas-accounting/backend/internal/activity/usecase"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct {
	uc *usecase.ActivityUseCase
}

func NewHandler(uc *usecase.ActivityUseCase) *Handler {
	return &Handler{uc: uc}
}

// RegisterRoutes — مسیرهای لاگ فعالیت (فقط مالک شرکت)
func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(tenantMW)
		r.With(middleware.RequireOwner()).Route("/activity-logs", func(r chi.Router) {
			r.Get("/", h.List)
			r.Get("/users", h.ListUsers)
		})
	})
}

// List — GET /activity-logs?user_id=&entity_type=&action=&from=&to=&page=
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	f := domain.ListFilter{TenantID: tenantID}
	f.Page, _ = strconv.Atoi(q.Get("page"))
	f.PerPage, _ = strconv.Atoi(q.Get("per_page"))
	f.EntityType = q.Get("entity_type")
	f.Action = q.Get("action")

	if uidStr := q.Get("user_id"); uidStr != "" {
		if uid, err := uuid.Parse(uidStr); err == nil {
			f.UserID = &uid
		}
	}
	if fromStr := q.Get("from"); fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			f.From = &t
		}
	}
	if toStr := q.Get("to"); toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			// تا انتهای روز
			end := t.Add(24*time.Hour - time.Second)
			f.To = &end
		}
	}

	logs, total, err := h.uc.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"data": logs, "total": total})
}

// ListUsers — GET /activity-logs/users (کاربران دارای فعالیت برای فیلتر)
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	users, err := h.uc.ListActiveUsers(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, users)
}
