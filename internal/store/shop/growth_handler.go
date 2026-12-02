package shop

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
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func growthJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return false
	}
	return true
}
func (h *Handler) growthSub(r *http.Request) string {
	if p := connectorPrincipal(r.Context()); p != nil {
		return p.Subdomain
	}
	return chi.URLParam(r, "subdomain")
}
func (h *Handler) registerGrowthPublic(r chi.Router, connector bool) {
	for _, route := range []struct{ method, path, scope string }{
		{"GET", "/growth/filters", ConnectorScopeCatalogRead}, {"GET", "/growth/feedback", ConnectorScopeCatalogRead},
		{"POST", "/growth/feedback", ConnectorScopeOrdersRead}, {"POST", "/growth/stock", ConnectorScopeOrdersRead},
		{"GET", "/growth/state", ConnectorScopeOrdersRead}, {"PUT", "/growth/state", ConnectorScopeOrdersRead},
		{"POST", "/growth/quote", ConnectorScopeOrdersWrite}, {"POST", "/growth/analytics", ConnectorScopeCatalogRead},
		{"GET", "/growth/returnable", ConnectorScopeOrdersRead},
	} {
		chain := r.With(middleware.RateLimit("shop-growth-"+route.method, 120, time.Minute))
		if connector {
			chain = chain.With(h.connectorAuth(route.scope))
		}
		chain.MethodFunc(route.method, route.path, h.growthPublic)
	}
}
func (h *Handler) growthPublic(w http.ResponseWriter, r *http.Request) {
	sub := h.growthSub(r)
	secret := r.Header.Get("X-Rekar-Customer-Session")
	resource := chi.RouteContext(r.Context()).RoutePattern()
	// The route suffix is fixed by the router; no customer-provided upstream path is accepted.
	switch {
	case strings.HasSuffix(resource, "/returnable"):
		id, err := uuid.Parse(r.URL.Query().Get("order_id"))
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		out, err := h.svc.CustomerReturnable(r.Context(), sub, secret, id)
		reply(w, out, err)

	case strings.HasSuffix(resource, "/filters"):
		out, err := h.svc.CatalogFilters(r.Context(), sub)
		reply(w, out, err)
	case strings.HasSuffix(resource, "/feedback"):
		if r.Method == "GET" {
			id, err := uuid.Parse(r.URL.Query().Get("product_id"))
			if err != nil {
				response.Error(w, apperror.ErrInvalidID)
				return
			}
			out, err := h.svc.Feedback(r.Context(), sub, id)
			reply(w, out, err)
			return
		}
		var in FeedbackInput
		if !growthJSON(w, r, &in) {
			return
		}
		out, err := h.svc.CreateFeedback(r.Context(), sub, secret, in)
		reply(w, out, err)
	case strings.HasSuffix(resource, "/stock"):
		var in struct {
			ProductID uuid.UUID `json:"product_id"`
			Consent   bool      `json:"consent"`
		}
		if !growthJSON(w, r, &in) {
			return
		}
		err := h.svc.SubscribeStock(r.Context(), sub, secret, in.ProductID, in.Consent)
		reply(w, map[string]bool{"saved": true}, err)
	case strings.HasSuffix(resource, "/state"):
		if r.Method == "GET" {
			out, err := h.svc.CustomerState(r.Context(), sub, secret)
			reply(w, out, err)
			return
		}
		var in CustomerStateInput
		if !growthJSON(w, r, &in) {
			return
		}
		out, err := h.svc.SaveCustomerState(r.Context(), sub, secret, in)
		reply(w, out, err)
	case strings.HasSuffix(resource, "/quote"):
		var in OrderInput
		if !growthJSON(w, r, &in) {
			return
		}
		out, err := h.svc.QuoteOrder(r.Context(), sub, secret, in)
		reply(w, out, err)
	case strings.HasSuffix(resource, "/analytics"):
		var in AnalyticsInput
		if !growthJSON(w, r, &in) {
			return
		}
		err := h.svc.TrackAnalytics(r.Context(), sub, in)
		reply(w, map[string]bool{"accepted": true}, err)
	default:
		response.Error(w, apperror.New("NOT_FOUND", "مسیر یافت نشد", 404))
	}
}
func (h *Handler) growthSettings(w http.ResponseWriter, r *http.Request) {
	tenant := contextkey.TenantID(r.Context())
	if r.Method == "GET" {
		out, err := h.svc.GrowthSettings(r.Context(), tenant)
		reply(w, out, err)
		return
	}
	var in GrowthSettings
	if !growthJSON(w, r, &in) {
		return
	}
	out, err := h.svc.SaveGrowthSettings(r.Context(), tenant, in)
	reply(w, out, err)
}
func (h *Handler) growthCoupons(w http.ResponseWriter, r *http.Request) {
	tenant := contextkey.TenantID(r.Context())
	if r.Method == "GET" {
		out, err := h.svc.Coupons(r.Context(), tenant)
		reply(w, out, err)
		return
	}
	var in Coupon
	if !growthJSON(w, r, &in) {
		return
	}
	out, err := h.svc.SaveCoupon(r.Context(), tenant, in)
	reply(w, out, err)
}
func (h *Handler) growthFeedback(w http.ResponseWriter, r *http.Request) {
	tenant := contextkey.TenantID(r.Context())
	if r.Method == "GET" {
		out, err := h.svc.feedbackList(r.Context(), tenant, uuid.Nil, r.URL.Query().Get("status"))
		reply(w, out, err)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Status string `json:"status"`
		Reply  string `json:"reply"`
	}
	if !growthJSON(w, r, &in) {
		return
	}
	out, err := h.svc.ModerateFeedback(r.Context(), tenant, contextkey.UserID(r.Context()), id, in.Status, in.Reply)
	reply(w, out, err)
}
func (h *Handler) growthStats(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	out, err := h.svc.GrowthStats(r.Context(), contextkey.TenantID(r.Context()), days)
	reply(w, out, err)
}
func (h *Handler) shipment(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in ShipmentInput
	if !growthJSON(w, r, &in) {
		return
	}
	out, err := h.svc.SaveShipment(r.Context(), contextkey.TenantID(r.Context()), id, in)
	reply(w, out, err)
}
func (h *Handler) growthMessages(w http.ResponseWriter, r *http.Request) {
	tenant := contextkey.TenantID(r.Context())
	if r.Method == "POST" {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		cmd, err := h.svc.db.Exec(r.Context(), `UPDATE storefront_message_jobs SET status='pending',attempts=0,next_attempt_at=NOW() WHERE tenant_id=$1 AND id=$2 AND status='failed'`, tenant, id)
		if err == nil && cmd.RowsAffected() == 0 {
			err = rule("MESSAGE_RETRY", "پیام ناموفق یافت نشد")
		}
		reply(w, map[string]bool{"queued": true}, err)
		return
	}
	rows, err := h.svc.db.Query(r.Context(), `SELECT id,kind,status,attempts,last_error,created_at FROM storefront_message_jobs WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 100`, tenant)
	if err != nil {
		reply(w, nil, err)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id uuid.UUID
		var kind, status, message string
		var attempts int
		var at time.Time
		if err := rows.Scan(&id, &kind, &status, &attempts, &message, &at); err != nil {
			reply(w, nil, err)
			return
		}
		out = append(out, map[string]any{"id": id, "kind": kind, "status": status, "attempts": attempts, "last_error": message, "created_at": at})
	}
	reply(w, out, rows.Err())
}

func (h *Handler) requestRefund(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Reference string `json:"reference"`
	}
	if !growthJSON(w, r, &in) {
		return
	}
	out, err := h.svc.ConfirmRequestRefund(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, in.Reference)
	reply(w, out, err)
}
