package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/notification/delivery/dto"
	"github.com/saas-accounting/backend/internal/notification/domain"
	"github.com/saas-accounting/backend/internal/notification/usecase/crud"
	"github.com/saas-accounting/backend/internal/notification/usecase/engine"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct {
	crud   *crud.UseCase
	engine *engine.Engine
}

func NewHandler(c *crud.UseCase, e *engine.Engine) *Handler {
	return &Handler{crud: c, engine: e}
}

// ── Helpers ─────────────────────────────────────────────────────

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.New("INVALID_JSON", "JSON نامعتبر: "+err.Error(), 400)
	}
	return nil
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	s := chi.URLParam(r, name)
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_ID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

// ════════════════════════════════════════════════════════════════
// Notifications
// ════════════════════════════════════════════════════════════════

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	q := r.URL.Query()
	filters := domain.NotificationListFilters{
		UserID:     userID,
		OnlyUnread: q.Get("only_unread") == "true",
	}
	if s := q.Get("category"); s != "" {
		cat := domain.Category(s)
		filters.Category = &cat
	}
	if s := q.Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			filters.Limit = n
		}
	}
	if s := q.Get("before"); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			filters.Before = &t
		}
	}

	items, err := h.crud.List(r.Context(), tenantID, filters)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.NotificationResponse, len(items))
	for i, n := range items {
		out[i] = dto.ToNotificationResponse(n)
	}
	response.OK(w, out)
}

func (h *Handler) UnreadCount(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	n, err := h.crud.CountUnread(r.Context(), tenantID, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.UnreadCountResponse{Count: n})
}

func (h *Handler) MarkRead(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	userID := contextkey.UserID(r.Context())
	if err := h.crud.MarkRead(r.Context(), id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"marked": true})
}

func (h *Handler) MarkAllRead(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	if err := h.crud.MarkAllRead(r.Context(), tenantID, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"marked": true})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.crud.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ════════════════════════════════════════════════════════════════
// Alert Rules
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListRules(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	items, err := h.crud.ListRules(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.AlertRuleResponse, len(items))
	for i, rl := range items {
		out[i] = dto.ToAlertRuleResponse(rl)
	}
	response.OK(w, out)
}

func (h *Handler) GetRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	rl, err := h.crud.GetRule(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAlertRuleResponse(rl))
}

func (h *Handler) CreateRule(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateRuleRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	rl, err := h.crud.CreateRule(r.Context(), req.ToDomain(tenantID, userID))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAlertRuleResponse(rl))
}

func (h *Handler) UpdateRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateRuleRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	rl, err := h.crud.UpdateRule(r.Context(), tenantID, id, req.ToDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAlertRuleResponse(rl))
}

func (h *Handler) DeleteRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.crud.DeleteRule(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ════════════════════════════════════════════════════════════════
// Engine — اجرای دستی
// ════════════════════════════════════════════════════════════════

func (h *Handler) RunRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	created, err := h.engine.RunRuleNow(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.EngineRunResponse{
		RulesEvaluated: 1, NotificationsCreated: created,
	})
}

// RunAll — اجرای همه قوانین due (برای admin)
func (h *Handler) RunAll(w http.ResponseWriter, r *http.Request) {
	result, err := h.engine.RunDueRules(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.EngineRunResponse{
		RulesEvaluated:       result.RulesEvaluated,
		NotificationsCreated: result.NotificationsCreated,
		Errors:               result.Errors,
	})
}
