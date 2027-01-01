package http

import (
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"net/http"
)

func (h *Handler) StartSupport(w http.ResponseWriter, r *http.Request) {
	user, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var body struct {
		Reason      string `json:"reason"`
		Mode        string `json:"mode"`         // خالی/ read_only = فقط‌خواندنی؛ write = نوشتنی
		WriteReason string `json:"write_reason"` // فقط برای mode=write، جدا از reason
	}
	if err = decode(r, &body); err != nil {
		response.Error(w, err)
		return
	}
	token, s, err := h.uc.StartSupport(r.Context(), contextkey.UserID(r.Context()), user, body.Reason, body.Mode, body.WriteReason)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"token": token, "session": s})
}
func (h *Handler) EndSupport(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err = h.uc.EndSupport(r.Context(), contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ended": true})
}
