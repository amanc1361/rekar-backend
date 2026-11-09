package moadian

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Handler — API «سامانه مالیاتی ← سامانه مودیان مالیاتی» (صف، ارسال گروهی، استعلام، تنظیمات)
type Handler struct {
	q *Queue
	s *Settings
}

func NewHandler(q *Queue, s *Settings) *Handler { return &Handler{q: q, s: s} }

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("MOADIAN"))
		queue, config := middleware.RequireFeature("tax.moadian"), middleware.RequireFeature("tax.settings")
		read, send := middleware.RequirePermission("moadian:submit:read"), middleware.RequirePermission("moadian:submit:create")
		cfgRead, cfgWrite := middleware.RequirePermission("moadian:config:read"), middleware.RequirePermission("moadian:config:update")
		const b = "/tax/moadian"
		r.With(read, queue).Get(b+"/submissions", h.list)
		r.With(read, queue).Get(b+"/submissions/{id}", h.get)
		r.With(send, queue).Post(b+"/submissions/send", h.send)
		r.With(read, queue).Post(b+"/submissions/inquire", h.inquire)
		r.With(read, queue).Get(b+"/item-codes", h.itemCodes)
		r.With(cfgWrite, queue).Put(b+"/item-codes", h.setItemCode)
		r.With(read, queue).Get(b+"/unit-codes", h.unitCodes)
		r.With(cfgWrite, queue).Put(b+"/unit-codes", h.setUnitCode)
		r.With(cfgRead, config).Get(b+"/settings", h.getSettings)
		r.With(cfgRead, config).Get(b+"/settings/audit", h.settingsAudit)
		r.With(cfgWrite, config).Put(b+"/settings", h.saveSettings)
		r.With(cfgRead, config).Post(b+"/settings/test", h.test)
	})
}

func (h *Handler) settingsAudit(w http.ResponseWriter, r *http.Request) {
	v, err := h.s.Audit(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	lq, err := listquery.Parse(r.URL.Query(), ListSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	list, total, err := h.q.List(r.Context(), contextkey.TenantID(r.Context()), lq, r.URL.Query().Get("include_withdrawn") == "true")
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, list, &response.Meta{Page: lq.Page, PerPage: lq.PageSize, Total: total, TotalPages: lq.TotalPages(total)})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	s, err := h.q.Get(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, s)
}

type idsReq struct {
	IDs []uuid.UUID `json:"ids"`
}

func (h *Handler) send(w http.ResponseWriter, r *http.Request) {
	var in idsReq
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	res, err := h.q.SendSelected(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in.IDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) inquire(w http.ResponseWriter, r *http.Request) {
	var in idsReq
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	res, err := h.q.Inquire(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in.IDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) itemCodes(w http.ResponseWriter, r *http.Request) {
	m, err := h.q.ItemCodes(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, m)
}

func (h *Handler) setItemCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemType string    `json:"item_type"`
		ItemID   uuid.UUID `json:"item_id"`
		Code     string    `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.q.SetItemCode(r.Context(), contextkey.TenantID(r.Context()), in.ItemType, in.ItemID, in.Code); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"saved": true})
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	v, err := h.s.Get(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) saveSettings(w http.ResponseWriter, r *http.Request) {
	var in SettingsInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.s.Save(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), &in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) test(w http.ResponseWriter, r *http.Request) {
	response.OK(w, h.s.Test(r.Context(), contextkey.TenantID(r.Context())))
}

func (h *Handler) unitCodes(w http.ResponseWriter, r *http.Request) {
	m, err := h.q.UnitCodes(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, m)
}

func (h *Handler) setUnitCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UnitName string `json:"unit_name"`
		Code     string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.q.SetUnitCode(r.Context(), contextkey.TenantID(r.Context()), in.UnitName, in.Code); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"saved": true})
}
