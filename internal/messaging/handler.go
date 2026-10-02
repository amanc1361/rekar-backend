package messaging

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes — تنظیمات پیامک و ایمیل شرکت (همان دسترسی‌های تنظیمات شرکت)
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		r.With(middleware.RequirePermission("tenant:settings:read")).Get("/messaging/settings", h.get)
		r.With(middleware.RequirePermission("tenant:settings:update")).Put("/messaging/settings", h.save)
		r.With(middleware.RequirePermission("tenant:settings:update")).Post("/messaging/test-sms", h.testSMS)
		r.With(middleware.RequirePermission("tenant:settings:update")).Post("/messaging/test-email", h.testEmail)
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	s, err := h.svc.Get(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, s)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	s, err := h.svc.Save(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), &in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, s)
}

func (h *Handler) testSMS(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Mobile string `json:"mobile"`
	}
	_ = json.NewDecoder(r.Body).Decode(&q)
	if err := h.svc.TestSMS(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), q.Mobile); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"sent": true})
}

func (h *Handler) testEmail(w http.ResponseWriter, r *http.Request) {
	var q struct {
		To string `json:"to"`
	}
	_ = json.NewDecoder(r.Body).Decode(&q)
	if err := h.svc.TestEmail(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), q.To); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"sent": true})
}
