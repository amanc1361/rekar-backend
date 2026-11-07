package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/saas-accounting/backend/internal/storefront/usecase/stages"
)

// StagesHandler — مراحل کار قابل‌تعریف
type StagesHandler struct{ uc *stages.UseCase }

func NewStagesHandler(uc *stages.UseCase) *StagesHandler { return &StagesHandler{uc: uc} }

func (h *StagesHandler) Routes(r chi.Router) {
	r.Route("/storefront/stages", func(r chi.Router) {
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/", h.list)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/", h.replace)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/presets", h.presets)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/presets/{key}", h.applyPreset)
		r.With(middleware.RequirePermission("store:order:read", "store:order:manage")).Get("/board", h.board)
	})
	// تغییر مرحله روی سفارش آنلاین یا فاکتور
	r.With(middleware.RequirePermission("store:order:manage")).Post("/storefront/orders/{id}/stage", h.changeOrderStage)
	r.With(middleware.RequirePermission("store:order:read", "store:order:manage")).Get("/storefront/orders/{id}/stage-history", h.orderHistory)
	r.With(middleware.RequirePermission("store:sale:create", "store:sale:update")).Post("/sales/documents/{id}/stage", h.changeDocStage)
	r.With(middleware.RequirePermission("store:sale:read", "store:sale:create", "store:sale:update")).Get("/sales/documents/{id}/stage-history", h.docHistory)
}

type stageResp struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	SortOrder int    `json:"sort_order"`
	IsFinal   bool   `json:"is_final"`
	NotifySMS bool   `json:"notify_sms"`
	SMSText   string `json:"sms_text"`
	IsActive  bool   `json:"is_active"`
	Count     int    `json:"count,omitempty"`
}

func toStageResp(s *domain.OrderStage, count int) stageResp {
	return stageResp{ID: s.ID.String(), Name: s.Name, Color: s.Color, SortOrder: s.SortOrder, IsFinal: s.IsFinal,
		NotifySMS: s.NotifySMS, SMSText: s.SMSText, IsActive: s.IsActive, Count: count}
}

type stageInputDTO struct {
	Name      string `json:"name"`
	Color     string `json:"color"`
	IsFinal   bool   `json:"is_final"`
	NotifySMS bool   `json:"notify_sms"`
	SMSText   string `json:"sms_text"`
}

func toInputs(items []stageInputDTO) []domain.OrderStageInput {
	out := make([]domain.OrderStageInput, 0, len(items))
	for _, i := range items {
		out = append(out, domain.OrderStageInput{Name: i.Name, Color: i.Color, IsFinal: i.IsFinal, NotifySMS: i.NotifySMS, SMSText: i.SMSText, IsActive: true})
	}
	return out
}

func (h *StagesHandler) list(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	all := r.URL.Query().Get("all") == "true"
	list, err := h.uc.List(r.Context(), tenantID, !all)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]stageResp, 0, len(list))
	for _, s := range list {
		out = append(out, toStageResp(s, 0))
	}
	response.OK(w, out)
}

func (h *StagesHandler) replace(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var body struct {
		Stages []stageInputDTO `json:"stages"`
	}
	if err := decode(r, &body); err != nil {
		response.Error(w, err)
		return
	}
	list, err := h.uc.Replace(r.Context(), tenantID, toInputs(body.Stages))
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]stageResp, 0, len(list))
	for _, s := range list {
		out = append(out, toStageResp(s, 0))
	}
	response.OK(w, out)
}

func (h *StagesHandler) presets(w http.ResponseWriter, r *http.Request) {
	p := stages.Presets()
	out := map[string][]stageInputDTO{}
	for k, v := range p {
		items := make([]stageInputDTO, 0, len(v))
		for _, s := range v {
			items = append(items, stageInputDTO{Name: s.Name, Color: s.Color, IsFinal: s.IsFinal, NotifySMS: s.NotifySMS, SMSText: s.SMSText})
		}
		out[k] = items
	}
	response.OK(w, out)
}

func (h *StagesHandler) applyPreset(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	key := chi.URLParam(r, "key")
	p, ok := stages.Presets()[key]
	if !ok {
		response.Error(w, apperror.New("INVALID_PRESET", "قالب یافت نشد", 404))
		return
	}
	list, err := h.uc.Replace(r.Context(), tenantID, p)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]stageResp, 0, len(list))
	for _, s := range list {
		out = append(out, toStageResp(s, 0))
	}
	response.OK(w, out)
}

func (h *StagesHandler) board(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	list, counts, err := h.uc.Board(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]stageResp, 0, len(list))
	for _, s := range list {
		out = append(out, toStageResp(s, counts[s.ID]))
	}
	response.OK(w, out)
}

type changeStageDTO struct {
	StageID *uuid.UUID `json:"stage_id"`
	Note    string     `json:"note"`
	SendSMS *bool      `json:"send_sms"`
}

func (h *StagesHandler) change(w http.ResponseWriter, r *http.Request, ref domain.StageRefType) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var body changeStageDTO
	if err := decode(r, &body); err != nil {
		response.Error(w, err)
		return
	}
	uid := contextkey.UserID(r.Context())
	res, err := h.uc.Change(r.Context(), stages.ChangeInput{
		TenantID: tenantID, RefType: ref, RefID: id, StageID: body.StageID, Note: body.Note, UserID: &uid, SendSMS: body.SendSMS,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	out := map[string]any{"sms_sent": res.SMSSent, "sms_error": res.SMSErr}
	if res.Stage != nil {
		out["stage"] = toStageResp(res.Stage, 0)
	}
	response.OK(w, out)
}

func (h *StagesHandler) changeOrderStage(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, domain.StageRefShopOrder)
}
func (h *StagesHandler) changeDocStage(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, domain.StageRefSalesDocument)
}

type historyResp struct {
	ID        string  `json:"id"`
	StageID   *string `json:"stage_id"`
	StageName string  `json:"stage_name"`
	Note      string  `json:"note"`
	SMSSent   bool    `json:"sms_sent"`
	ChangedAt string  `json:"changed_at"`
}

func (h *StagesHandler) history(w http.ResponseWriter, r *http.Request, ref domain.StageRefType) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	list, err := h.uc.History(r.Context(), tenantID, ref, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]historyResp, 0, len(list))
	for _, e := range list {
		var sid *string
		if e.StageID != nil {
			s := e.StageID.String()
			sid = &s
		}
		out = append(out, historyResp{ID: e.ID.String(), StageID: sid, StageName: e.StageName, Note: e.Note, SMSSent: e.SMSSent, ChangedAt: e.ChangedAt.Format("2006-01-02T15:04:05Z")})
	}
	response.OK(w, out)
}

func (h *StagesHandler) orderHistory(w http.ResponseWriter, r *http.Request) {
	h.history(w, r, domain.StageRefShopOrder)
}
func (h *StagesHandler) docHistory(w http.ResponseWriter, r *http.Request) {
	h.history(w, r, domain.StageRefSalesDocument)
}
