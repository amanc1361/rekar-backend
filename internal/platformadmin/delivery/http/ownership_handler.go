package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) TransferTenantOwnership(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var body struct {
		UserID          uuid.UUID `json:"user_id"`
		ExpectedOwnerID uuid.UUID `json:"expected_owner_id"`
	}
	if err := decode(r, &body); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.uc.TransferTenantOwnership(r.Context(), tenantID, body.ExpectedOwnerID, body.UserID, contextkey.UserID(r.Context())); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"message": "مالکیت شرکت منتقل شد"})
}
