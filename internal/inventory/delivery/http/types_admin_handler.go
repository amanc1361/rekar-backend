package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type typeResp struct {
	ID                       uuid.UUID  `json:"id"`
	Code                     string     `json:"code"`
	Title                    string     `json:"title"`
	Direction                string     `json:"direction"`
	AccountingDocumentTypeID *uuid.UUID `json:"accounting_document_type_id"`
	AccountingDocumentCode   string     `json:"accounting_document_code"`
	RequiresAccounting       bool       `json:"requires_accounting"`
	RequiresCounterparty     bool       `json:"requires_counterparty"`
	RequiresProject          bool       `json:"requires_project"`
	RequiresDestination      bool       `json:"requires_destination_warehouse"`
	RequiresCostCenter       bool       `json:"requires_cost_center"`
	IsSystem                 bool       `json:"is_system"`
	IsActive                 bool       `json:"is_active"`
	SortOrder                int        `json:"sort_order"`
	InUse                    bool       `json:"in_use"`
}

func toTypeResps(list []*domain.TransactionType) []typeResp {
	out := make([]typeResp, 0, len(list))
	for _, t := range list {
		out = append(out, typeResp{ID: t.ID, Code: t.Code, Title: t.Title, Direction: string(t.Direction), AccountingDocumentTypeID: t.AccountingDocumentTypeID,
			AccountingDocumentCode: t.AccountingDocumentCode, RequiresAccounting: t.RequiresAccounting, RequiresCounterparty: t.RequiresCounterparty,
			RequiresProject: t.RequiresProject, RequiresDestination: t.RequiresDestinationWarehouse, RequiresCostCenter: t.RequiresCostCenter, IsSystem: t.IsSystem,
			IsActive: t.IsActive, SortOrder: t.SortOrder, InUse: t.InUse})
	}
	return out
}

// TypesAdminHandler — انواع عملیات انبار و نگاشت حسابداری (پنل پلتفرم)
type TypesAdminHandler struct{ svc *transactions.Service }

func NewTypesAdminHandler(svc *transactions.Service) *TypesAdminHandler {
	return &TypesAdminHandler{svc: svc}
}

// RegisterPlatformRoutes — زیر گروه مدیر پلتفرم
func (h *TypesAdminHandler) RegisterPlatformRoutes(r chi.Router) {
	r.Get("/platform-admin/inventory-types", h.List)
	r.Post("/platform-admin/inventory-types", h.Save)
	r.Put("/platform-admin/inventory-types/{id}", h.Save)
	r.Get("/platform-admin/inventory-types/{id}/mappings", h.Mappings)
	r.Put("/platform-admin/inventory-types/{id}/mappings", h.SaveMappings)
}

func (h *TypesAdminHandler) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListTypes(r.Context(), nil, false)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toTypeResps(list))
}

func (h *TypesAdminHandler) Save(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Code                     string     `json:"code"`
		Title                    string     `json:"title"`
		Direction                string     `json:"direction"`
		AccountingDocumentTypeID *uuid.UUID `json:"accounting_document_type_id"`
		RequiresAccounting       bool       `json:"requires_accounting"`
		RequiresCounterparty     bool       `json:"requires_counterparty"`
		RequiresProject          bool       `json:"requires_project"`
		RequiresCostCenter       bool       `json:"requires_cost_center"`
		IsActive                 bool       `json:"is_active"`
		SortOrder                int        `json:"sort_order"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	t := &domain.TransactionType{Code: q.Code, Title: q.Title, Direction: domain.Direction(q.Direction), AccountingDocumentTypeID: q.AccountingDocumentTypeID,
		RequiresAccounting: q.RequiresAccounting, RequiresCounterparty: q.RequiresCounterparty, RequiresProject: q.RequiresProject, RequiresCostCenter: q.RequiresCostCenter,
		IsActive: q.IsActive, SortOrder: q.SortOrder}
	if chi.URLParam(r, "id") != "" {
		id, err := idParam(r, "id")
		if err != nil {
			response.Error(w, err)
			return
		}
		t.ID = id
	}
	saved, err := h.svc.SaveType(r.Context(), t)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toTypeResps([]*domain.TransactionType{saved})[0])
}

// Mappings — قرارداد حسابداری نوع با منبع مقدار هر فیلد
func (h *TypesAdminHandler) Mappings(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	view, err := h.svc.MappingView(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"fields": view, "value_sources": []domain.ValueSource{domain.SourceDocumentTotalCost,
		domain.SourceDocumentTotalQuantity, domain.SourceCounterpartyDetail, domain.SourceProjectDetail, domain.SourceWarehouseDetail, domain.SourceCostCenterDetail}})
}

// SaveMappings — {"mappings": [{"field_id": "...", "value_source": "DOCUMENT_TOTAL_COST"}]}
func (h *TypesAdminHandler) SaveMappings(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q struct {
		Mappings []struct {
			FieldID     uuid.UUID          `json:"field_id"`
			ValueSource domain.ValueSource `json:"value_source"`
		} `json:"mappings"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	in := map[uuid.UUID]domain.ValueSource{}
	for _, m := range q.Mappings {
		if m.ValueSource != "" {
			in[m.FieldID] = m.ValueSource
		}
	}
	if err := h.svc.SaveMappings(r.Context(), id, in); err != nil {
		response.Error(w, err)
		return
	}
	h.Mappings(w, r)
}
