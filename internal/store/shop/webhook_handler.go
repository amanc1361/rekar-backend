package shop

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) webhookEndpoints(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListWebhookEndpoints(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) createWebhookEndpoint(w http.ResponseWriter, r *http.Request) {
	var in CreateWebhookEndpointInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.CreateWebhookEndpoint(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in)
	reply(w, out, err)
}

func (h *Handler) deleteWebhookEndpoint(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	reply(w, map[string]bool{"deleted": true}, h.svc.DeleteWebhookEndpoint(r.Context(), contextkey.TenantID(r.Context()), id))
}

func (h *Handler) webhookDeliveries(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	out, err := h.svc.ListWebhookDeliveries(r.Context(), contextkey.TenantID(r.Context()), id, limit)
	reply(w, out, err)
}

func (h *Handler) retryWebhookDelivery(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	reply(w, map[string]bool{"queued": true}, h.svc.RetryWebhookDelivery(r.Context(), contextkey.TenantID(r.Context()), id))
}
