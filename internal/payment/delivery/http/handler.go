package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/payment/delivery/dto"
	"github.com/saas-accounting/backend/internal/payment/domain"
	paymentUC "github.com/saas-accounting/backend/internal/payment/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/store/shop"
)

// PaymentHandler — endpoint های پرداخت
//
// مسیرها:
//
//	PUBLIC (بدون auth، با subdomain):
//	  POST /public/shop/{subdomain}/orders/{order_id}/payment/initiate
//	  GET  /public/shop/{subdomain}/payment/callback  (gateway برمی‌گرداند)
//
//	ADMIN (با auth + tenant):
//	  GET    /storefront/payment-gateways
//	  POST   /storefront/payment-gateways
//	  DELETE /storefront/payment-gateways/{id}
//	  POST   /storefront/payment-gateways/{id}/default
type PaymentHandler struct {
	svc         *paymentUC.PaymentService
	gatewayRepo domain.GatewayRepository
	shops       TenantResolver
	// frontendBaseURL — برای ساخت redirect URL پس از verify
	// مثال: https://armita.rekar.shop
	frontendBaseURL       string
	connectorCallbackBase string
}

func NewPaymentHandler(
	svc *paymentUC.PaymentService,
	gatewayRepo domain.GatewayRepository,
	shops TenantResolver,
	frontendBaseURL string,
	connectorCallbackBase string,
) *PaymentHandler {
	return &PaymentHandler{
		svc:                   svc,
		gatewayRepo:           gatewayRepo,
		shops:                 shops,
		frontendBaseURL:       frontendBaseURL,
		connectorCallbackBase: strings.TrimRight(connectorCallbackBase, "/"),
	}
}

// ConnectorRoutes exposes payment initiation to authenticated server-side
// storefronts. Gateway callbacks stay public, but tenant and return URL are
// bound to the transaction created by the authenticated initiate request.
func (h *PaymentHandler) ConnectorRoutes(r chi.Router) {
	r.Route("/storefront-connector/v1", func(r chi.Router) {
		r.With(middleware.RateLimit("shop-connector-payment", 20, 10*time.Minute), h.connectorAuth(shop.ConnectorScopePaymentsWrite)).Post("/orders/{order_id}/payment/initiate", h.connectorInitiate)
		r.Get("/payment/{tenant_id}/callback", h.connectorCallback)
		r.Post("/payment/{tenant_id}/callback", h.connectorCallback)
	})
}

func (h *PaymentHandler) connectorAuth(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := strings.Fields(r.Header.Get("Authorization"))
			if len(auth) != 2 || !strings.EqualFold(auth[0], "Bearer") {
				response.Error(w, apperror.New("CONNECTOR_UNAUTHORIZED", "کلید اتصال ارسال نشده است", http.StatusUnauthorized))
				return
			}
			principal, err := h.shops.AuthenticateConnectorKey(r.Context(), auth[1])
			if err != nil {
				response.Error(w, err)
				return
			}
			if !principal.Scopes[scope] {
				response.Error(w, apperror.New("CONNECTOR_FORBIDDEN", "این کلید سطح دسترسی لازم را ندارد", http.StatusForbidden))
				return
			}
			ctx := context.WithValue(r.Context(), connectorPaymentPrincipalKey{}, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type connectorPaymentPrincipalKey struct{}

func (h *PaymentHandler) connectorInitiate(w http.ResponseWriter, r *http.Request) {
	principal, _ := r.Context().Value(connectorPaymentPrincipalKey{}).(*shop.ConnectorPrincipal)
	orderID, err := uuid.Parse(chi.URLParam(r, "order_id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var body struct {
		Provider  string `json:"provider"`
		ReturnURL string `json:"return_url"`
		Mobile    string `json:"mobile"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	returnURL, err := validatedConnectorReturnURL(body.ReturnURL, principal.AllowedOrigins)
	if err != nil {
		response.Error(w, err)
		return
	}
	if strings.TrimSpace(body.Mobile) == "" {
		response.Error(w, apperror.New("MOBILE_REQUIRED", "شماره موبایل سفارش الزامی است", http.StatusUnprocessableEntity))
		return
	}
	provider := strings.ToLower(strings.TrimSpace(body.Provider))
	callbackURL, err := connectorPaymentCallbackURL(h.connectorCallbackBase, principal.TenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.InitiatePayment(r.Context(), &paymentUC.InitiateInput{TenantID: principal.TenantID, OrderID: orderID, Provider: provider, ClientIP: extractClientIP(r), UserAgent: r.UserAgent(), CallbackURL: callbackURL, ReturnURL: returnURL, CustomerMobile: body.Mobile})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, &dto.InitiatePaymentResponse{TransactionID: out.TransactionID.String(), RedirectURL: out.RedirectURL, Authority: out.Authority})
}

func connectorPaymentCallbackURL(base string, tenantID uuid.UUID) (string, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", apperror.New("CONNECTOR_PAYMENT_CALLBACK_NOT_CONFIGURED", "آدرس HTTPS callback پرداخت فروشگاه مستقل درست تنظیم نشده است", http.StatusServiceUnavailable)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/" + tenantID.String() + "/callback"
	return u.String(), nil
}

func validatedConnectorReturnURL(raw string, allowed map[string]bool) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Fragment != "" {
		return "", apperror.New("CONNECTOR_RETURN_URL", "آدرس بازگشت پرداخت نامعتبر است", http.StatusUnprocessableEntity)
	}
	origin := u.Scheme + "://" + strings.ToLower(u.Host)
	if !allowed[origin] {
		return "", apperror.New("CONNECTOR_RETURN_URL_FORBIDDEN", "دامنه بازگشت پرداخت برای این کلید مجاز نیست", http.StatusForbidden)
	}
	u.Path = path.Clean("/" + strings.TrimPrefix(u.Path, "/"))
	u.RawPath = ""
	return u.String(), nil
}

func (h *PaymentHandler) connectorCallback(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenant_id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	params, err := paymentCallbackParams(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	provider, authority, err := callbackProviderAndAuthority(r, params)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.VerifyPayment(r.Context(), &paymentUC.VerifyInput{TenantID: tenantID, Provider: provider, Authority: authority, CallbackParams: params})
	if err != nil {
		response.Error(w, err)
		return
	}
	if out.ReturnURL == "" {
		response.Error(w, apperror.New("CONNECTOR_RETURN_URL_MISSING", "آدرس بازگشت تراکنش موجود نیست", http.StatusConflict))
		return
	}
	destination, err := url.Parse(out.ReturnURL)
	if err != nil {
		response.Error(w, apperror.ErrInternal)
		return
	}
	q := destination.Query()
	q.Set("paid", map[bool]string{true: "1", false: "0"}[out.Success])
	q.Set("number", out.OrderNumber)
	q.Set("transaction_id", out.TransactionID.String())
	if out.RefID != "" {
		q.Set("ref_id", out.RefID)
	}
	if out.FailureCode != "" {
		q.Set("error", out.FailureCode)
	}
	destination.RawQuery = q.Encode()
	http.Redirect(w, r, destination.String(), http.StatusFound)
}

// ════════════════════════════════════════════════════════════════════
// PUBLIC routes
// ════════════════════════════════════════════════════════════════════

func (h *PaymentHandler) PublicRoutes(r chi.Router) {
	r.Post("/{subdomain}/orders/{order_id}/payment/initiate", h.publicInitiate)
	r.Get("/{subdomain}/payment/{provider}/callback", h.publicCallback)
	r.Post("/{subdomain}/payment/{provider}/callback", h.publicCallback)
	r.Get("/{subdomain}/payment/callback", h.publicCallback)
	r.Post("/{subdomain}/payment/callback", h.publicCallback)
}

// ─── POST /public/shop/{subdomain}/orders/{order_id}/payment/initiate ─
func (h *PaymentHandler) publicInitiate(w http.ResponseWriter, r *http.Request) {
	subdomain := chi.URLParam(r, "subdomain")
	tenantID, err := h.shops.TenantBySubdomain(r.Context(), subdomain)
	if err != nil {
		response.Error(w, err)
		return
	}

	orderIDStr := chi.URLParam(r, "order_id")
	orderID, err := uuid.Parse(orderIDStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_ORDER_ID",
			"شناسه سفارش نامعتبر است", 400))
		return
	}

	// optional body: { "provider": "zarinpal" }
	var body struct {
		Provider string `json:"provider"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	out, err := h.svc.InitiatePayment(r.Context(), &paymentUC.InitiateInput{
		TenantID:  tenantID,
		OrderID:   orderID,
		Provider:  body.Provider,
		ClientIP:  extractClientIP(r),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, &dto.InitiatePaymentResponse{
		TransactionID: out.TransactionID.String(),
		RedirectURL:   out.RedirectURL,
		Authority:     out.Authority,
	})
}

// ─── GET|POST /public/shop/{subdomain}/payment/callback ────────────
//
// gateway کاربر را با query params یا فرم POST به این URL برمی‌گرداند.
//
// Zarinpal: ?Authority=A0000xxx&Status=OK
// Zibal: ?trackId=xxx&success=1
// PayPing v3: form(status=1, data={paymentCode,paymentRefId,...})
//
// رفتار:
//
//	۱. verify می‌کنیم
//	۲. redirect می‌کنیم به frontend با نتیجه:
//	   - success: /orders/{order_number}?paid=1
//	   - failure: /orders/{order_number}?paid=0&error=...
//	   - یا اگر JSON می‌خواهد، Accept: application/json بدهد
func (h *PaymentHandler) publicCallback(w http.ResponseWriter, r *http.Request) {
	subdomain := chi.URLParam(r, "subdomain")
	tenantID, err := h.shops.TenantBySubdomain(r.Context(), subdomain)
	if err != nil {
		response.Error(w, err)
		return
	}

	params, paramsErr := paymentCallbackParams(r)
	if paramsErr != nil {
		response.Error(w, paramsErr)
		return
	}
	provider, authority, detectErr := callbackProviderAndAuthority(r, params)
	if detectErr != nil {
		response.Error(w, detectErr)
		return
	}

	out, err := h.svc.VerifyPayment(r.Context(), &paymentUC.VerifyInput{
		TenantID:       tenantID,
		Provider:       provider,
		Authority:      authority,
		CallbackParams: params,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	// اگر client با Accept: application/json آمده، JSON برگردان (mostly برای frontend SPA)
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		response.OK(w, &dto.VerifyPaymentResponse{
			Success:       out.Success,
			OrderID:       out.OrderID.String(),
			OrderNumber:   out.OrderNumber,
			TransactionID: out.TransactionID.String(),
			RefID:         out.RefID,
			FailureCode:   out.FailureCode,
			FailureReason: out.FailureReason,
		})
		return
	}

	// در غیر این صورت 302 redirect به frontend
	redirectURL := h.buildRedirectURL(subdomain, out)
	http.Redirect(w, r, redirectURL, http.StatusFound)
}

// callbackProviderAndAuthority از route صریح provider استفاده می کند و برای
// callbackهای قدیمی، provider را از پارامترهای رسمی همان درگاه تشخیص می دهد.
// این مسیر قدیمی را سازگار نگه می دارد و جلوی verify شدن تراکنش زیبال یا
// پی پینگ با provider زرین پال را می گیرد.
func callbackProviderAndAuthority(r *http.Request, params map[string]string) (string, string, error) {
	provider := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider")))
	if provider == "" {
		provider = strings.ToLower(strings.TrimSpace(params["provider"]))
	}

	if provider == "" {
		switch {
		case params["Authority"] != "" || params["authority"] != "":
			provider = "zarinpal"
		case params["trackId"] != "" || params["trackid"] != "":
			provider = "zibal"
		case params["paymentCode"] != "" || params["code"] != "" || params["refid"] != "" || params["refId"] != "":
			provider = "payping"
		case params["Token"] != "" || params["token"] != "":
			provider = "parsian"
		}
	}

	var authority string
	switch provider {
	case "zarinpal":
		authority = params["Authority"]
		if authority == "" {
			authority = params["authority"]
		}
	case "zibal":
		authority = params["trackId"]
		if authority == "" {
			authority = params["trackid"]
		}
	case "payping":
		authority = params["paymentCode"]
		if authority == "" {
			authority = params["code"] // سازگاری با callback نسخه ۲
		}
	case "parsian":
		authority = params["Token"]
		if authority == "" {
			authority = params["token"]
		}
	default:
		return "", "", apperror.New("UNKNOWN_PROVIDER", "درگاه پرداخت callback پشتیبانی نمی شود", 400)
	}
	if strings.TrimSpace(authority) == "" {
		return "", "", apperror.New("MISSING_AUTHORITY", "کد پیگیری در callback موجود نیست", 400)
	}
	return provider, strings.TrimSpace(authority), nil
}

// paymentCallbackParams علاوه بر callbackهای GET، فرم POST پی پینگ v3 را نیز
// می خواند. فیلد data در آن callback یک JSON تو در تو است که برای استفاده
// یکسان providerها به map تخت تبدیل می شود.
func paymentCallbackParams(r *http.Request) (map[string]string, error) {
	params := make(map[string]string)
	for k, values := range r.URL.Query() {
		if len(values) > 0 {
			params[k] = values[0]
		}
	}
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			return nil, apperror.New("INVALID_CALLBACK", "اطلاعات callback نامعتبر است", 400)
		}
		for k, values := range r.PostForm {
			if len(values) > 0 {
				params[k] = values[0]
			}
		}
	}
	if raw := strings.TrimSpace(params["data"]); raw != "" {
		var nested map[string]any
		decoder := json.NewDecoder(strings.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&nested); err != nil {
			return nil, apperror.New("INVALID_CALLBACK", "اطلاعات callback درگاه نامعتبر است", 400)
		}
		for k, value := range nested {
			params[k] = fmt.Sprint(value)
		}
	}
	return params, nil
}

func (h *PaymentHandler) buildRedirectURL(subdomain string, out *paymentUC.VerifyOutput) string {
	base := h.frontendBaseURL
	if base == "" {
		// fallback — اگر env تنظیم نشده، subdomain را از روی request می‌سازیم
		base = "https://" + subdomain + ".rekar.shop"
	}

	path := "/orders/" + out.OrderNumber
	if out.Success {
		return base + path + "?paid=1&ref=" + out.RefID
	}
	return base + path + "?paid=0&error=" + out.FailureCode
}

// ════════════════════════════════════════════════════════════════════
// ADMIN routes
// ════════════════════════════════════════════════════════════════════

func (h *PaymentHandler) AdminRoutes(r chi.Router) {
	r.With(middleware.RequirePermission("store:payment_gateway:read", "store:payment_gateway:manage")).Get("/", h.adminListGateways)
	r.With(middleware.RequirePermission("store:payment_gateway:manage")).Post("/", h.adminUpsertGateway)
	r.With(middleware.RequirePermission("store:payment_gateway:manage")).Delete("/{id}", h.adminDeleteGateway)
	r.With(middleware.RequirePermission("store:payment_gateway:manage")).Post("/{id}/default", h.adminSetDefault)
}

func (h *PaymentHandler) adminListGateways(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	gws, err := h.gatewayRepo.List(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.GatewaysToResponse(gws))
}

func (h *PaymentHandler) adminUpsertGateway(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.UpsertGatewayRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_REQUEST", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}

	// validation ساده
	req.Provider = strings.TrimSpace(req.Provider)
	req.MerchantID = strings.TrimSpace(req.MerchantID)
	if req.Provider == "" {
		response.Error(w, apperror.New("INVALID_PROVIDER", "نام provider لازم است", 400))
		return
	}
	if req.MerchantID == "" {
		if current, err := h.gatewayRepo.GetByProvider(r.Context(), tenantID, req.Provider); err == nil {
			req.MerchantID = current.MerchantID
			if req.APIKey == "" {
				req.APIKey = current.APIKey
			}
		}
		if req.MerchantID == "" && req.Provider == "zibal" && req.IsSandbox {
			req.MerchantID = "zibal"
		}
		if req.MerchantID == "" {
			response.Error(w, apperror.New("INVALID_MERCHANT_ID", "مرچنت درگاه لازم است", 400))
			return
		}
	}

	var createdByPtr *uuid.UUID
	if userID != uuid.Nil {
		createdByPtr = &userID
	}

	gw := &domain.PaymentGateway{
		TenantID:         tenantID,
		Provider:         req.Provider,
		IsEnabled:        req.IsEnabled,
		IsSandbox:        req.IsSandbox,
		IsDefault:        req.IsDefault,
		MerchantID:       req.MerchantID,
		APIKey:           req.APIKey,
		CallbackURL:      req.CallbackURL,
		AdditionalConfig: req.AdditionalConfig,
		CreatedBy:        createdByPtr,
	}

	if err := h.gatewayRepo.Upsert(r.Context(), gw); err != nil {
		response.Error(w, err)
		return
	}

	// re-fetch تا ID و timestamps را به‌روز داشته باشیم
	stored, err := h.gatewayRepo.GetByProvider(r.Context(), tenantID, req.Provider)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.GatewayToResponse(stored))
}

func (h *PaymentHandler) adminDeleteGateway(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر است", 400))
		return
	}

	if err := h.gatewayRepo.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, map[string]bool{"deleted": true})
}

func (h *PaymentHandler) adminSetDefault(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ID", "شناسه نامعتبر است", 400))
		return
	}

	if err := h.gatewayRepo.SetDefault(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}

	gw, _ := h.gatewayRepo.GetByID(r.Context(), tenantID, id)
	response.OK(w, dto.GatewayToResponse(gw))
}

// ════════════════════════════════════════════════════════════════════
// helpers
// ════════════════════════════════════════════════════════════════════

func extractClientIP(r *http.Request) string {
	// X-Forwarded-For (اگر behind proxy)
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		if idx := strings.Index(fwd, ","); idx > 0 {
			return strings.TrimSpace(fwd[:idx])
		}
		return strings.TrimSpace(fwd)
	}
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}

// TenantResolver — شرکت فروشگاه از زیردامنه (فروشگاه آنلاین)
type TenantResolver interface {
	TenantBySubdomain(ctx context.Context, subdomain string) (uuid.UUID, error)
	AuthenticateConnectorKey(ctx context.Context, secret string) (*shop.ConnectorPrincipal, error)
}
