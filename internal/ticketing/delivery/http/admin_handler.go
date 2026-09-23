package http

import (
	"net/http"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/ticketing/delivery/dto"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
	"github.com/saas-accounting/backend/internal/ticketing/usecase"
	"github.com/saas-accounting/backend/pkg/validator"
)

// adminActor — ادمین سامانه. AdminMW شناسه‌ی ادمین را در UserID می‌گذارد.
func adminActor(r *http.Request) usecase.Actor {
	id := contextkey.UserID(r.Context())
	return usecase.Actor{
		UserID:    id,
		AdminID:   &id,
		Kind:      domain.ActorPlatformAdmin,
		ManageAll: true,
	}
}

// AdminListTickets — صف تیکت‌های ارسالی شرکت‌ها به پشتیبانی سامانه.
func (h *Handler) AdminListTickets(w http.ResponseWriter, r *http.Request) {
	f := listFilterFromQuery(r)
	f.Scope = domain.ScopePlatform
	items, total, err := h.tickets.ListPlatform(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, dto.ToTicketList(items), response.NewMeta(f.Page, f.PerPage, int64(total)))
}

// AdminGetThread — جزئیات یک تیکت پلتفرمی همراه گفتگو و تاریخچه.
func (h *Handler) AdminGetThread(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	t, err := h.tickets.GetPlatform(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	actor := adminActor(r)
	msgs, evts, parts, err := h.tickets.Thread(r.Context(), t.TenantID, id, actor)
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
	response.OK(w, out)
}

// AdminReply — پاسخ پشتیبانی سامانه به شرکت.
func (h *Handler) AdminReply(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	t, err := h.tickets.GetPlatform(r.Context(), id)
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
	m, err := h.tickets.Reply(r.Context(), t.TenantID, id, req.Body, req.IsInternal, adminActor(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToMessageResponse(m))
}

// AdminChangeStatus — تغییر وضعیت از سمت پشتیبانی سامانه.
func (h *Handler) AdminChangeStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	t, err := h.tickets.GetPlatform(r.Context(), id)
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
	updated, err := h.tickets.ChangeStatus(r.Context(), t.TenantID, id, domain.Status(req.Status), req.Note, adminActor(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTicketResponse(updated))
}
