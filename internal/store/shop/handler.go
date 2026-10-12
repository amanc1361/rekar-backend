package shop

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes — تنظیمات فروشگاه (پنل) و کاتالوگ عمومی (بدون ورود، با زیردامنه)
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SHOP"))
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/settings", h.settings)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/shop/settings", h.saveSettings)
		r.With(middleware.RequirePermission("store:order:read", "store:order:manage")).Get("/shop/orders", h.orders)
		r.With(middleware.RequirePermission("store:order:read", "store:order:manage")).Get("/shop/orders/{id}", h.orderDetail)
		r.With(middleware.RequirePermission("store:order:manage")).Post("/shop/orders/{id}/status", h.setStatus)
		r.With(middleware.RequirePermission("store:order:manage")).Post("/shop/orders/{id}/mark-paid", h.markPaid)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/products", h.adminProducts)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/shop/products/{id}", h.saveListing)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/products/bulk", h.bulkList)
	})
	// مسیرهای عمومی با محدودیت تعداد درخواست هر IP (جلوگیری از سفارش جعلی، حدس شماره‌ی سفارش و بار بیش از حد)
	browse := middleware.RateLimit("shop-browse", 300, time.Minute)
	r.Route("/public/shop/{subdomain}", func(r chi.Router) {
		r.With(browse).Get("/", h.info)
		r.With(browse).Get("/products", h.catalog)
		r.With(browse).Get("/products/{id}", h.product)
		r.With(browse).Get("/shipping-methods", h.shipping)
		r.With(middleware.RateLimit("shop-otp", 3, 10*time.Minute)).Post("/otp", h.requestOTP)
		r.With(middleware.RateLimit("shop-order", 5, 10*time.Minute)).Post("/orders", h.placeOrder)
		r.With(middleware.RateLimit("shop-track", 30, 10*time.Minute)).Get("/orders/{number}", h.track)
	})
}

func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Settings(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) saveSettings(w http.ResponseWriter, r *http.Request) {
	var in SettingsInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	out, err := h.svc.SaveSettings(r.Context(), contextkey.TenantID(r.Context()), in)
	reply(w, out, err)
}

func (h *Handler) info(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Info(r.Context(), chi.URLParam(r, "subdomain"))
	reply(w, out, err)
}

func (h *Handler) catalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cq := CatalogQuery{Q: q.Get("q")}
	cq.Page, _ = strconv.Atoi(q.Get("page"))
	cq.Limit, _ = strconv.Atoi(q.Get("limit"))
	if v := q.Get("category_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			cq.CategoryID = &id
		}
	}
	items, total, err := h.svc.Catalog(r.Context(), chi.URLParam(r, "subdomain"), cq)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"items": items, "total": total})
}

func (h *Handler) product(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.Product(r.Context(), chi.URLParam(r, "subdomain"), id)
	reply(w, out, err)
}

func reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) placeOrder(w http.ResponseWriter, r *http.Request) {
	var in OrderInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	out, err := h.svc.PlaceOrder(r.Context(), chi.URLParam(r, "subdomain"), in)
	reply(w, out, err)
}

// track — ?mobile=
func (h *Handler) track(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.ParseInt(chi.URLParam(r, "number"), 10, 64)
	if err != nil {
		response.Error(w, apperror.New("NOT_FOUND", "سفارش یافت نشد", 404))
		return
	}
	out, err := h.svc.Track(r.Context(), chi.URLParam(r, "subdomain"), n, r.URL.Query().Get("mobile"))
	reply(w, out, err)
}

func (h *Handler) orders(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	out, err := h.svc.Orders(r.Context(), contextkey.TenantID(r.Context()), r.URL.Query().Get("status"), limit)
	reply(w, out, err)
}

func (h *Handler) orderDetail(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.Order(r.Context(), contextkey.TenantID(r.Context()), id)
	reply(w, out, err)
}

func (h *Handler) setStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	out, err := h.svc.SetStatus(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, in.Status)
	reply(w, out, err)
}

// SetFulfillment — اتصال فاکتور، قبض و طرف حساب (container)
func (h *Handler) SetFulfillment(sales SaleCreator, receipt ReceiptFunc, party PartyFunc) {
	h.svc.SetFulfillment(sales, receipt, party)
}

// markPaid — ثبت دستی پرداخت سفارش آنلاین (مثلاً کارت‌به‌کارت تأییدشده) با شماره‌ی پیگیری: فاکتور + قبض بانکی
func (h *Handler) markPaid(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Reference string `json:"reference"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	out, err := h.svc.MarkPaid(r.Context(), contextkey.TenantID(r.Context()), id, in.Reference)
	reply(w, out, err)
}

func (h *Handler) shipping(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ShippingOptions(r.Context(), chi.URLParam(r, "subdomain"))
	reply(w, out, err)
}

func (h *Handler) adminProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, total, err := h.svc.AdminProducts(r.Context(), contextkey.TenantID(r.Context()), q.Get("q"), q.Get("listed"), page, limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"items": items, "total": total})
}

func (h *Handler) saveListing(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in ListingInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	if err := h.svc.SaveListing(r.Context(), contextkey.TenantID(r.Context()), id, in); err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) bulkList(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProductIDs []uuid.UUID `json:"product_ids"`
		IsListed   bool        `json:"is_listed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	n, err := h.svc.BulkList(r.Context(), contextkey.TenantID(r.Context()), in.ProductIDs, in.IsListed)
	reply(w, map[string]int{"updated": n}, err)
}

// requestOTP — ارسال کد تأیید به موبایل (برای سفارش پرداخت در محل)
func (h *Handler) requestOTP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mobile string `json:"mobile"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	ttl, err := h.svc.RequestOTP(r.Context(), chi.URLParam(r, "subdomain"), in.Mobile)
	reply(w, map[string]any{"sent": err == nil, "expires_in": ttl}, err)
}

// SetOTPSender — ارسال پیامک کد تأیید (container)
func (h *Handler) SetOTPSender(o OTPSender) { h.svc.SetOTPSender(o) }
