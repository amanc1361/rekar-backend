package http

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/saas-accounting/backend/internal/manufacturing/delivery/dto"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) transitionOrder(w http.ResponseWriter, r *http.Request, target domain.ProductionOrderStatus, expected ...domain.ProductionOrderStatus) {
	if h.flow == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس یکپارچه تولید در دسترس نیست", 503))
		return
	}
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
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err != io.EOF {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.flow.TransitionOrderFrom(r.Context(), tenantID, contextkey.UserID(r.Context()), id, target, body.Reason, expected...); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]string{"status": string(target)})
}
func (h *Handler) ApproveOrder(w http.ResponseWriter, r *http.Request) {
	h.transitionOrder(w, r, domain.OrderStatusApproved, domain.OrderStatusDraft)
}
func (h *Handler) ReleaseOrder(w http.ResponseWriter, r *http.Request) {
	h.transitionOrder(w, r, domain.OrderStatusReleased, domain.OrderStatusApproved)
}
func (h *Handler) HoldOrder(w http.ResponseWriter, r *http.Request) {
	h.transitionOrder(w, r, domain.OrderStatusOnHold, domain.OrderStatusInProgress)
}
func (h *Handler) ResumeOrder(w http.ResponseWriter, r *http.Request) {
	h.transitionOrder(w, r, domain.OrderStatusInProgress, domain.OrderStatusOnHold)
}
func (h *Handler) CloseOrder(w http.ResponseWriter, r *http.Request) {
	h.transitionOrder(w, r, domain.OrderStatusClosed, domain.OrderStatusCompleted)
}
func (h *Handler) OrderHistory(w http.ResponseWriter, r *http.Request) {
	if h.flow == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس تولید در دسترس نیست", 503))
		return
	}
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
	out, err := h.flow.OrderHistory(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, out)
}
func (h *Handler) OrderBOM(w http.ResponseWriter, r *http.Request) {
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
	o, err := h.order.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	b := o.BOMSnapshot
	if b == nil {
		b, err = h.bom.Get(r.Context(), tenantID, o.BOMID)
		if err != nil {
			response.Error(w, err)
			return
		}
	}
	operationalOK(w, r, map[string]any{"bom": dto.ToBOMResponse(b), "frozen": o.BOMSnapshot != nil, "snapshot_origin": o.SnapshotOrigin})
}

func (h *Handler) PublishBOM(w http.ResponseWriter, r *http.Request) {
	if h.flow == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس تولید در دسترس نیست", 503))
		return
	}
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
	if err := h.flow.PublishBOM(r.Context(), tenantID, contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	operationalOK(w, r, map[string]bool{"published": true})
}
func (h *Handler) ReviseBOM(w http.ResponseWriter, r *http.Request) {
	if h.flow == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "سرویس تولید در دسترس نیست", 503))
		return
	}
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
	var body struct {
		Code    string `json:"code"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	newID, err := h.flow.ReviseBOM(r.Context(), tenantID, contextkey.UserID(r.Context()), id, body.Code, body.Version)
	if err != nil {
		response.Error(w, err)
		return
	}
	operationalCreated(w, r, map[string]any{"id": newID})
}

func (h *Handler) ReopenOrder(w http.ResponseWriter, r *http.Request) {
	h.transitionOrder(w, r, domain.OrderStatusInProgress, domain.OrderStatusCompleted)
}
