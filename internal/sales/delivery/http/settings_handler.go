package http

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/delivery/dto"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
	"github.com/shopspring/decimal"
)

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.settings.Get(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSalesSettingsResponse(s))
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req dto.UpdateSalesSettingsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in := &domain.UpdateSalesSettingsInput{
		AutoPostJournal:        req.AutoPostJournal,
		AutoCreateInventoryDoc: req.AutoCreateInventoryDoc,
		DefaultTaxRate:         decimal.NewFromInt(9), // default if not provided
	}
	if req.DefaultTaxRate != "" {
		r, _ := decimal.NewFromString(req.DefaultTaxRate)
		in.DefaultTaxRate = r
	}
	in.DefaultWarehouseID = parseUUID(req.DefaultWarehouseID)
	in.DefaultReceivableAccountID = parseUUID(req.DefaultReceivableAccountID)
	in.DefaultRevenueAccountID = parseUUID(req.DefaultRevenueAccountID)
	in.DefaultTaxPayableAccountID = parseUUID(req.DefaultTaxPayableAccountID)
	in.DefaultDiscountAccountID = parseUUID(req.DefaultDiscountAccountID)
	in.DefaultCashAccountID = parseUUID(req.DefaultCashAccountID)
	// Phase 3.1
	in.CommissionExpenseAccountID = parseUUID(req.CommissionExpenseAccountID)
	in.CommissionPayableAccountID = parseUUID(req.CommissionPayableAccountID)

	s, err := h.settings.Update(r.Context(), tenantID, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSalesSettingsResponse(s))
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
