package shop

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type connectorPrincipalContextKey struct{}

func connectorPrincipal(ctx context.Context) *ConnectorPrincipal {
	p, _ := ctx.Value(connectorPrincipalContextKey{}).(*ConnectorPrincipal)
	return p
}

func (h *Handler) connectorAuth(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := strings.TrimSpace(r.Header.Get("Authorization"))
			parts := strings.SplitN(auth, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				response.Error(w, apperror.New("CONNECTOR_UNAUTHORIZED", "کلید اتصال ارسال نشده است", http.StatusUnauthorized))
				return
			}
			principal, err := h.svc.AuthenticateConnectorKey(r.Context(), parts[1])
			if err != nil {
				response.Error(w, err)
				return
			}
			if !principal.Scopes[scope] {
				response.Error(w, apperror.New("CONNECTOR_FORBIDDEN", "این کلید سطح دسترسی لازم را ندارد", http.StatusForbidden))
				return
			}
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && len(principal.AllowedOrigins) > 0 {
				normalized, normalizeErr := normalizeHTTPSOrigin(origin)
				if normalizeErr != nil || !principal.AllowedOrigins[normalized] {
					response.Error(w, apperror.New("CONNECTOR_ORIGIN_FORBIDDEN", "مبدأ درخواست برای این کلید مجاز نیست", http.StatusForbidden))
					return
				}
			}
			ctx := context.WithValue(r.Context(), connectorPrincipalContextKey{}, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (h *Handler) connectorKeys(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListConnectorKeys(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) createConnectorKey(w http.ResponseWriter, r *http.Request) {
	var in CreateConnectorKeyInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.CreateConnectorKey(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in)
	reply(w, out, err)
}

func (h *Handler) revokeConnectorKey(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	reply(w, map[string]bool{"revoked": true}, h.svc.RevokeConnectorKey(r.Context(), contextkey.TenantID(r.Context()), id))
}

func connectorSubdomain(r *http.Request) string { return connectorPrincipal(r.Context()).Subdomain }

func (h *Handler) connectorInfo(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Info(r.Context(), connectorSubdomain(r))
	reply(w, out, err)
}

func (h *Handler) connectorCatalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cq := CatalogQuery{Q: q.Get("q")}
	cq.Page, _ = strconv.Atoi(q.Get("page"))
	cq.Limit, _ = strconv.Atoi(q.Get("limit"))
	if value := q.Get("category_id"); value != "" {
		if id, err := uuid.Parse(value); err == nil {
			cq.CategoryID = &id
		}
	}
	items, total, err := h.svc.Catalog(r.Context(), connectorSubdomain(r), cq)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"items": items, "total": total})
}

func (h *Handler) connectorProduct(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.Product(r.Context(), connectorSubdomain(r), id)
	reply(w, out, err)
}

func (h *Handler) connectorCategories(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Categories(r.Context(), connectorSubdomain(r))
	reply(w, out, err)
}

func (h *Handler) connectorSitemap(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Sitemap(r.Context(), connectorSubdomain(r))
	reply(w, out, err)
}

func (h *Handler) connectorPage(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PublicPage(r.Context(), connectorSubdomain(r), chi.URLParam(r, "slug"))
	reply(w, out, err)
}

func (h *Handler) connectorPages(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PublicPages(r.Context(), connectorSubdomain(r))
	reply(w, out, err)
}

func (h *Handler) connectorShipping(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ShippingOptions(r.Context(), connectorSubdomain(r))
	reply(w, out, err)
}

func (h *Handler) connectorRequestOTP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mobile string `json:"mobile"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	ttl, err := h.svc.RequestOTP(r.Context(), connectorSubdomain(r), in.Mobile)
	reply(w, map[string]any{"sent": err == nil, "expires_in": ttl}, err)
}

func (h *Handler) connectorCreateCustomerSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mobile string `json:"mobile"`
		Code   string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	secret, expires, err := h.svc.CreateCustomerSession(r.Context(), connectorSubdomain(r), in.Mobile, in.Code)
	reply(w, map[string]any{"session_token": secret, "expires_at": expires}, err)
}

func (h *Handler) connectorCustomerOrders(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CustomerOrders(r.Context(), connectorSubdomain(r), r.Header.Get("X-Rekar-Customer-Session"))
	reply(w, out, err)
}

func (h *Handler) connectorCustomerProfile(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CustomerProfile(r.Context(), connectorSubdomain(r), r.Header.Get("X-Rekar-Customer-Session"))
	reply(w, out, err)
}

func (h *Handler) connectorCustomerReturnRequests(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CustomerReturnRequests(r.Context(), connectorSubdomain(r), r.Header.Get("X-Rekar-Customer-Session"))
	reply(w, out, err)
}

func (h *Handler) connectorCreateCustomerReturnRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OrderID uuid.UUID `json:"order_id"`
		Reason  string    `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.CreateCustomerReturnRequest(r.Context(), connectorSubdomain(r), r.Header.Get("X-Rekar-Customer-Session"), in.OrderID, in.Reason)
	reply(w, out, err)
}

func (h *Handler) connectorRevokeCustomerSession(w http.ResponseWriter, r *http.Request) {
	reply(w, map[string]bool{"revoked": true}, h.svc.RevokeCustomerSession(r.Context(), connectorSubdomain(r), r.Header.Get("X-Rekar-Customer-Session")))
}

func (h *Handler) connectorPlaceOrder(w http.ResponseWriter, r *http.Request) {
	var in OrderInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if secret := r.Header.Get("X-Rekar-Customer-Session"); secret != "" {
		mobile, err := h.svc.customerSession(r.Context(), connectorSubdomain(r), secret)
		if err != nil {
			response.Error(w, err)
			return
		}
		in.VerifiedMobile = mobile
	}
	out, err := h.svc.PlaceOrder(r.Context(), connectorSubdomain(r), in)
	reply(w, out, err)
}

func (h *Handler) connectorTrack(w http.ResponseWriter, r *http.Request) {
	number, err := strconv.ParseInt(chi.URLParam(r, "number"), 10, 64)
	if err != nil {
		response.Error(w, apperror.New("NOT_FOUND", "سفارش یافت نشد", http.StatusNotFound))
		return
	}
	out, err := h.svc.Track(r.Context(), connectorSubdomain(r), number, r.URL.Query().Get("mobile"))
	reply(w, out, err)
}

func (h *Handler) connectorTrackPrivate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Number int64  `json:"number"`
		Mobile string `json:"mobile"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.Track(r.Context(), connectorSubdomain(r), in.Number, in.Mobile)
	reply(w, out, err)
}

func (h *Handler) connectorChangeCursor(w http.ResponseWriter, r *http.Request) {
	cursor, err := h.svc.ChangeCursor(r.Context(), connectorPrincipal(r.Context()).TenantID)
	reply(w, map[string]int64{"cursor": cursor}, err)
}

func (h *Handler) connectorChanges(w http.ResponseWriter, r *http.Request) {
	after, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if err != nil || after < 0 {
		response.Error(w, apperror.New("SHOP_CHANGE_CURSOR", "نشانگر تغییرات نامعتبر است", http.StatusUnprocessableEntity))
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, next, err := h.svc.Changes(r.Context(), connectorPrincipal(r.Context()).TenantID, after, limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"items": items, "next_cursor": next})
}
