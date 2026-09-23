// Package http — لایه‌ی تحویل ماژول تیکتینگ.
package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/ticketing/delivery/dto"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
	"github.com/saas-accounting/backend/internal/ticketing/usecase"
	"github.com/saas-accounting/backend/pkg/storage"
	"github.com/saas-accounting/backend/pkg/validator"
)

// Handler تمام مسیرهای ماژول را سرویس می‌دهد.
type Handler struct {
	tickets  *usecase.TicketUseCase
	settings *usecase.SettingsUseCase
	storage  storage.Storage // اختیاری — با SetStorage تزریق می‌شود
}

func NewHandler(tickets *usecase.TicketUseCase, settings *usecase.SettingsUseCase) *Handler {
	return &Handler{tickets: tickets, settings: settings}
}

// ── کمکی‌ها ──────────────────────────────────────────────────────

func tenantFromCtx(r *http.Request) (uuid.UUID, error) {
	t := contextkey.TenantID(r.Context())
	if t == uuid.Nil {
		return uuid.Nil, apperror.New("NO_TENANT", "تنانت در درخواست یافت نشد", 400)
	}
	return t, nil
}

func uuidParam(r *http.Request, key string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, key))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

func decode(r *http.Request, target any) error {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

// actorFromCtx — کاربر جاری به‌همراه اینکه مجوز «مدیریت همه‌ی تیکت‌ها» را
// دارد یا نه. این تنها جایی است که تصمیم دسترسی سطح-داده گرفته می‌شود؛
// بقیه‌ی کنترل‌ها روی مسیر (RequirePermission) انجام می‌شود.
func actorFromCtx(r *http.Request) usecase.Actor {
	ctx := r.Context()
	return usecase.Actor{
		UserID:    contextkey.UserID(ctx),
		Kind:      domain.ActorUser,
		ManageAll: contextkey.IsOwner(ctx) || contextkey.HasPermission(ctx, "ticketing:ticket:manage"),
		CanClose: contextkey.IsOwner(ctx) ||
			contextkey.HasPermission(ctx, "ticketing:ticket:close") ||
			contextkey.HasPermission(ctx, "ticketing:ticket:manage"),
	}
}

func parseTimeQuery(r *http.Request, key string) *time.Time {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		// «تا تاریخ» باید کل همان روز را شامل شود، نه فقط نیمه‌شبِ ابتدای آن
		if key == "to" {
			t = t.Add(24*time.Hour - time.Nanosecond)
		}
		return &t
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return &t
	}
	return nil
}

func parseUUIDQuery(r *http.Request, key string) *uuid.UUID {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if v == "" {
		return nil
	}
	id, err := uuid.Parse(v)
	if err != nil {
		return nil
	}
	return &id
}

func listFilterFromQuery(r *http.Request) domain.ListFilter {
	q := r.URL.Query()
	f := domain.ListFilter{
		Scope:        domain.Scope(q.Get("scope")),
		TicketType:   domain.Type(q.Get("ticket_type")),
		CategoryID:   parseUUIDQuery(r, "category_id"),
		DepartmentID: parseUUIDQuery(r, "department_id"),
		AssigneeID:   parseUUIDQuery(r, "assignee_id"),
		RequesterID:  parseUUIDQuery(r, "requester_id"),
		Search:       strings.TrimSpace(q.Get("search")),
		OverdueOnly:  q.Get("overdue") == "true",
		Unassigned:   q.Get("unassigned") == "true",
		From:         parseTimeQuery(r, "from"),
		To:           parseTimeQuery(r, "to"),
	}
	for _, s := range strings.Split(q.Get("status"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			f.Status = append(f.Status, domain.Status(s))
		}
	}
	for _, p := range strings.Split(q.Get("priority"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			f.Priority = append(f.Priority, domain.Priority(p))
		}
	}
	f.Page, _ = strconv.Atoi(q.Get("page"))
	f.PerPage, _ = strconv.Atoi(q.Get("per_page"))
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 20
	}
	return f
}

// ── تیکت‌ها ──────────────────────────────────────────────────────

func (h *Handler) ListTickets(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	f := listFilterFromQuery(r)
	// «تیکت‌های من» — میان‌بری که فرانت زیاد لازم دارد
	if r.URL.Query().Get("mine") == "true" {
		uid := contextkey.UserID(r.Context())
		f.AssigneeID = &uid
	}
	items, total, err := h.tickets.List(r.Context(), tenantID, f, actorFromCtx(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, dto.ToTicketList(items), response.NewMeta(f.Page, f.PerPage, int64(total)))
}

func (h *Handler) CreateTicket(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateTicketRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if verrs := validator.Validate(&req); verrs != nil {
		response.ValidationError(w, verrs)
		return
	}

	t, err := h.tickets.Create(r.Context(), domain.CreateTicketInput{
		TenantID:     tenantID,
		Scope:        domain.Scope(req.Scope),
		TicketType:   domain.Type(req.TicketType),
		Subject:      req.Subject,
		Body:         req.Body,
		Priority:     domain.Priority(req.Priority),
		CategoryID:   req.CategoryID,
		DepartmentID: req.DepartmentID,
		RecipientID:  req.RecipientID,
		RelatedType:  req.RelatedType,
		RelatedID:    req.RelatedID,
		RelatedLabel: req.RelatedLabel,
		IsPrivate:    req.IsPrivate,
		RequesterID:  contextkey.UserID(r.Context()),
		WatcherIDs:   req.WatcherIDs,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToTicketResponse(t))
}

func (h *Handler) GetTicket(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	t, err := h.tickets.Get(r.Context(), tenantID, id, actorFromCtx(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTicketResponse(t))
}

// GetThread تیکت + پیام‌ها + تاریخچه + شرکت‌کنندگان را یک‌جا می‌دهد تا
// صفحه‌ی جزئیات با یک درخواست بالا بیاید.
func (h *Handler) GetThread(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	actor := actorFromCtx(r)

	t, err := h.tickets.Get(r.Context(), tenantID, id, actor)
	if err != nil {
		response.Error(w, err)
		return
	}
	msgs, evts, parts, err := h.tickets.Thread(r.Context(), tenantID, id, actor)
	if err != nil {
		response.Error(w, err)
		return
	}

	out := dto.ThreadResponse{Ticket: dto.ToTicketResponse(t)}
	for i := range msgs {
		out.Messages = append(out.Messages, dto.ToMessageResponse(&msgs[i]))
	}
	for i := range evts {
		e := evts[i]
		out.Events = append(out.Events, dto.EventResponse{
			ID: e.ID, ActorName: e.ActorName, ActorKind: string(e.ActorKind),
			EventType: e.EventType, FromValue: e.FromValue, ToValue: e.ToValue,
			Note: e.Note, CreatedAt: e.CreatedAt,
		})
	}
	for i := range parts {
		p := parts[i]
		out.Participants = append(out.Participants, dto.ParticipantResponse{
			UserID: p.UserID, UserName: p.UserName, Role: string(p.Role),
		})
	}
	if atts, err := h.tickets.Attachments(r.Context(), tenantID, id); err == nil {
		for i := range atts {
			a := atts[i]
			out.Attachments = append(out.Attachments, dto.AttachmentResponse{
				ID: a.ID, TicketID: a.TicketID, FileURL: a.FileURL, FileName: a.FileName,
				ContentType: a.ContentType, SizeBytes: a.SizeBytes, CreatedAt: a.CreatedAt,
			})
		}
	}
	response.OK(w, out)
}

func (h *Handler) UpdateTicket(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateTicketRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	in := domain.UpdateTicketInput{
		Subject: req.Subject, CategoryID: req.CategoryID, DepartmentID: req.DepartmentID,
		RelatedType: req.RelatedType, RelatedID: req.RelatedID, RelatedLabel: req.RelatedLabel,
	}
	if req.Priority != nil {
		p := domain.Priority(*req.Priority)
		in.Priority = &p
	}

	t, err := h.tickets.Update(r.Context(), tenantID, id, in, actorFromCtx(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTicketResponse(t))
}

func (h *Handler) DeleteTicket(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.tickets.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) Reply(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.ReplyRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if verrs := validator.Validate(&req); verrs != nil {
		response.ValidationError(w, verrs)
		return
	}
	m, err := h.tickets.Reply(r.Context(), tenantID, id, req.Body, req.IsInternal, actorFromCtx(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToMessageResponse(m))
}

func (h *Handler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.ChangeStatusRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if verrs := validator.Validate(&req); verrs != nil {
		response.ValidationError(w, verrs)
		return
	}
	t, err := h.tickets.ChangeStatus(r.Context(), tenantID, id, domain.Status(req.Status), req.Note, actorFromCtx(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTicketResponse(t))
}

func (h *Handler) Assign(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.AssignRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	t, err := h.tickets.Assign(r.Context(), tenantID, id, req.AssigneeID, req.DepartmentID, req.Note, actorFromCtx(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTicketResponse(t))
}

func (h *Handler) AddParticipant(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.ParticipantRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if verrs := validator.Validate(&req); verrs != nil {
		response.ValidationError(w, verrs)
		return
	}
	if err := h.tickets.AddParticipant(r.Context(), tenantID, id, req.UserID, actorFromCtx(r)); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"added": true})
}

func (h *Handler) RemoveParticipant(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	userID, err := uuidParam(r, "userId")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.tickets.RemoveParticipant(r.Context(), tenantID, id, userID, actorFromCtx(r)); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) Rate(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.RateRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if verrs := validator.Validate(&req); verrs != nil {
		response.ValidationError(w, verrs)
		return
	}
	t, err := h.tickets.Rate(r.Context(), tenantID, id, req.Rating, req.Comment, actorFromCtx(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTicketResponse(t))
}

// ── گزارش ────────────────────────────────────────────────────────

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	s, err := h.tickets.Stats(r.Context(), tenantID, parseTimeQuery(r, "from"), parseTimeQuery(r, "to"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, s)
}

func (h *Handler) AgentStats(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.tickets.AgentStats(r.Context(), tenantID, parseTimeQuery(r, "from"), parseTimeQuery(r, "to"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, rows)
}

// MyOpenCount — برای نشان‌دادن تعداد تیکت باز کاربر در منو.
func (h *Handler) MyOpenCount(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	n, err := h.tickets.CountOpenForUser(r.Context(), tenantID, contextkey.UserID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]int{"count": n})
}
