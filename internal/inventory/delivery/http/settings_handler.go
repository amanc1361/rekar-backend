package http

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/delivery/dto"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.settings.Get(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSettingsResponse(s))
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req dto.UpdateSettingsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := &domain.UpdateInventorySettingsInput{
		AutoPostJournal:     req.AutoPostJournal,
		RequireCounterparty: req.RequireCounterparty,
		AllowNegativeStock:  req.AllowNegativeStock,
	}
	in.DefaultInventoryAccountID = parseUUID(req.DefaultInventoryAccountID)
	in.DefaultCOGSAccountID = parseUUID(req.DefaultCOGSAccountID)
	in.DefaultRevenueAccountID = parseUUID(req.DefaultRevenueAccountID)
	in.DefaultPurchasePayableAccountID = parseUUID(req.DefaultPurchasePayableAccountID)
	in.DefaultSalesReceivableAccountID = parseUUID(req.DefaultSalesReceivableAccountID)
	in.DefaultCashAccountID = parseUUID(req.DefaultCashAccountID)
	in.DefaultInventoryGainAccountID = parseUUID(req.DefaultInventoryGainAccountID)
	in.DefaultInventoryLossAccountID = parseUUID(req.DefaultInventoryLossAccountID)

	s, err := h.settings.Update(r.Context(), tenantID, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSettingsResponse(s))
}

func parseUUID(s string) *uuid.UUID {
	if s == "" {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &id
}
