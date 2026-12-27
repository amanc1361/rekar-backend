package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/delivery/dto"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

func (h *Handler) ListWarehouses(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	wh, err := h.warehouses.List(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.WarehouseResponse, 0, len(wh))
	for _, w := range wh {
		out = append(out, dto.ToWarehouseResponse(w))
	}
	response.OK(w, out)
}

func (h *Handler) GetWarehouse(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	wh, err := h.warehouses.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToWarehouseResponse(wh))
}

func (h *Handler) CreateWarehouse(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req dto.CreateWarehouseRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	wh, err := h.warehouses.Create(r.Context(), &domain.CreateWarehouseInput{
		TenantID: tenantID, Code: req.Code, Name: req.Name,
		Description: req.Description, Address: req.Address, KeeperName: req.KeeperName, Phone: req.Phone, IsDefault: req.IsDefault, SaleBlocked: req.SaleBlocked,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToWarehouseResponse(wh))
}

func (h *Handler) UpdateWarehouse(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.UpdateWarehouseRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	wh, err := h.warehouses.Update(r.Context(), tenantID, id, &domain.UpdateWarehouseInput{
		Code: req.Code, Name: req.Name, Description: req.Description, Address: req.Address,
		KeeperName: req.KeeperName, Phone: req.Phone, IsActive: req.IsActive, SaleBlocked: req.SaleBlocked,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToWarehouseResponse(wh))
}

func (h *Handler) DeleteWarehouse(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.warehouses.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) SetDefaultWarehouse(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.warehouses.SetDefault(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// NextWarehouseCode GET /inventory/warehouses/next-code — کد پیشنهادی فرم انبار تازه
func (h *Handler) NextWarehouseCode(w http.ResponseWriter, r *http.Request) {
	code, err := h.warehouses.NextCode(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"code": code})
}
