package fixedassets

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Handler — API دارایی ثابت (همه زیر محافظ ماژول FA؛ هر مسیر مجوز خودش)
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("FA"))
		perm := func(code string) func(http.Handler) http.Handler { return middleware.RequirePermission(code) }

		r.With(perm("fa:category:read")).Get("/fixed-assets/categories", h.listCategories)
		r.With(perm("fa:category:read")).Get("/fixed-assets/categories/{id}", h.getCategory)
		r.With(perm("fa:category:create")).Post("/fixed-assets/categories", h.createCategory)
		r.With(perm("fa:category:update")).Put("/fixed-assets/categories/{id}", h.updateCategory)
		r.With(perm("fa:category:delete")).Delete("/fixed-assets/categories/{id}", h.deleteCategory)

		r.With(perm("fa:asset:read")).Get("/fixed-assets/locations", h.listLocations)
		r.With(perm("fa:location:manage")).Post("/fixed-assets/locations", h.saveLocation)
		r.With(perm("fa:location:manage")).Put("/fixed-assets/locations/{id}", h.saveLocation)
		r.With(perm("fa:location:manage")).Delete("/fixed-assets/locations/{id}", h.deleteLocation)
		r.With(perm("fa:asset:read")).Get("/fixed-assets/custodians", h.listCustodians)
		r.With(perm("fa:location:manage")).Post("/fixed-assets/custodians", h.saveCustodian)
		r.With(perm("fa:location:manage")).Put("/fixed-assets/custodians/{id}", h.saveCustodian)
		r.With(perm("fa:location:manage")).Delete("/fixed-assets/custodians/{id}", h.deleteCustodian)

		r.With(perm("fa:asset:read")).Get("/fixed-assets/assets", h.listAssets)
		r.With(perm("fa:asset:read")).Get("/fixed-assets/assets/{id}", h.getAsset)
		r.With(perm("fa:asset:read")).Get("/fixed-assets/assets/{id}/history", h.history)
		r.With(perm("fa:asset:create")).Post("/fixed-assets/assets", h.createAsset)
		r.With(perm("fa:asset:update")).Put("/fixed-assets/assets/{id}", h.updateAsset)
		r.With(perm("fa:asset:delete")).Delete("/fixed-assets/assets/{id}", h.deleteAsset)
	})
}

func pathID(r *http.Request) (uuid.UUID, error) {
	v, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return v, nil
}

func decodeInto(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return nil
}

func tenant(r *http.Request) uuid.UUID { return contextkey.TenantID(r.Context()) }

// canSeeCosts — بها و ارزش دفتری فقط برای دارنده‌ی fa:cost:read (مالک همیشه)
func canSeeCosts(r *http.Request) bool { return middleware.Allowed(r.Context(), "fa:cost:read") }

func maskCosts(a *Asset) {
	a.Cost, a.AccumulatedDep, a.AccumulatedImpairment, a.RevaluationSurplus, a.NetBookValue = decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
	a.SalvageValue = decimal.Zero
}

// ── گروه ──

func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListCategories(r.Context(), tenant(r))
	respond(w, out, err)
}

func (h *Handler) getCategory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.GetCategory(r.Context(), tenant(r), id)
	respond(w, out, err)
}

func (h *Handler) createCategory(w http.ResponseWriter, r *http.Request) {
	var in CategoryInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.CreateCategory(r.Context(), tenant(r), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in CategoryInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.UpdateCategory(r.Context(), tenant(r), id, in)
	respond(w, out, err)
}

func (h *Handler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.DeleteCategory(r.Context(), tenant(r), id))
}

// ── محل و تحویل‌گیرنده ──

func (h *Handler) listLocations(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListLocations(r.Context(), tenant(r))
	respond(w, out, err)
}

func (h *Handler) saveLocation(w http.ResponseWriter, r *http.Request) {
	var in LocationInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	var idp *uuid.UUID
	if chi.URLParam(r, "id") != "" {
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		idp = &id
	}
	id, err := h.svc.SaveLocation(r.Context(), tenant(r), idp, in)
	respond(w, map[string]any{"id": id}, err)
}

func (h *Handler) deleteLocation(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.DeleteLocation(r.Context(), tenant(r), id))
}

func (h *Handler) listCustodians(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListCustodians(r.Context(), tenant(r))
	respond(w, out, err)
}

func (h *Handler) saveCustodian(w http.ResponseWriter, r *http.Request) {
	var in CustodianInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	var idp *uuid.UUID
	if chi.URLParam(r, "id") != "" {
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		idp = &id
	}
	id, err := h.svc.SaveCustodian(r.Context(), tenant(r), idp, in)
	respond(w, map[string]any{"id": id}, err)
}

func (h *Handler) deleteCustodian(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.DeleteCustodian(r.Context(), tenant(r), id))
}

// ── دارایی ──

func optUUID(v string) *uuid.UUID {
	if id, err := uuid.Parse(v); err == nil {
		return &id
	}
	return nil
}

func (h *Handler) listAssets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 200 {
		per = 50
	}
	f := AssetFilter{Search: q.Get("q"), CategoryID: optUUID(q.Get("category_id")), LocationID: optUUID(q.Get("location_id")),
		CustodianID: optUUID(q.Get("custodian_id")), Status: q.Get("status"), Limit: per, Offset: (page - 1) * per}
	list, total, err := h.svc.ListAssets(r.Context(), tenant(r), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	if !canSeeCosts(r) {
		for _, a := range list {
			maskCosts(a)
		}
	}
	response.OKWithMeta(w, list, &response.Meta{Page: page, PerPage: per, Total: total, TotalPages: int((total + int64(per) - 1) / int64(per))})
}

func (h *Handler) getAsset(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.svc.GetAsset(r.Context(), tenant(r), id)
	if err == nil && !canSeeCosts(r) {
		maskCosts(a)
	}
	respond(w, a, err)
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.History(r.Context(), tenant(r), id)
	if err == nil && !canSeeCosts(r) {
		out.Events = []*Event{}
	}
	respond(w, out, err)
}

func (h *Handler) createAsset(w http.ResponseWriter, r *http.Request) {
	var in AssetInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.svc.CreateAsset(r.Context(), tenant(r), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, a)
}

func (h *Handler) updateAsset(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in AssetInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.svc.UpdateAsset(r.Context(), tenant(r), id, in)
	respond(w, a, err)
}

func (h *Handler) deleteAsset(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.DeleteAsset(r.Context(), tenant(r), id))
}

func respond(w http.ResponseWriter, v any, err error) {
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func noContent(w http.ResponseWriter, err error) {
	if err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
