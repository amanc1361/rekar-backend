package http

import (
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/storefront/delivery/dto"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/saas-accounting/backend/internal/storefront/usecase/order"
	"github.com/saas-accounting/backend/pkg/validator"
	"github.com/shopspring/decimal"
)

// OnlineHandler — endpoint های فروشگاه آنلاین
//
// متمایز از Handler (که POS است) چون مسیرهای متفاوت دارند:
//   /public/shop/...      — بدون auth (مهمان)
//   /storefront/orders/... — با auth admin
type OnlineHandler struct {
	settings   domain.StorefrontSettingsRepository
	products   domain.PublicProductRepository
	optionRepo invdomain.ProductOptionRepository // SetOptionRepo — محصول پارامتری در سایت
	orders     domain.CustomerOrderRepository
	createOrder *order.CreateUseCase
	shipping    domain.ShippingMethodRepository
	notifier    OrderNotifier
	// invoiceHook — اختیاری. اگر تزریق شده باشد، هنگام تغییر status به
	// 'preparing' (تأیید سفارش) یا 'shipped'، اتومات فاکتور رسمی ساخته
	// می‌شود (برای COD سفارش‌ها که قبلاً sales_document ندارند).
	invoiceHook OrderInvoiceHook
}

// SetShipping — تزریق مخزن روش‌های ارسال
func (h *OnlineHandler) SetShipping(s domain.ShippingMethodRepository) {
	h.shipping = s
}

// OrderNotifier — ارسال اطلاع‌رسانی به مشتری هنگام تغییر وضعیت سفارش.
// non-fatal: شکست اطلاع‌رسانی نباید تغییر وضعیت را خراب کند.
type OrderNotifier interface {
	NotifyOrderStatus(ctx context.Context, phone, orderNumber, status, trackingCode string)
}

// SetNotifier — تزریق اختیاری اطلاع‌رسان سفارش
func (h *OnlineHandler) SetNotifier(n OrderNotifier) {
	h.notifier = n
}

// OrderInvoiceHook — interface ساخت خودکار فاکتور.
// Implementation در storefront/usecase/invoice/invoicer.go موجود است.
type OrderInvoiceHook interface {
	EnsureInvoice(ctx context.Context, tenantID, orderID uuid.UUID) (uuid.UUID, error)
}

func NewOnlineHandler(
	settings domain.StorefrontSettingsRepository,
	products domain.PublicProductRepository,
	orders domain.CustomerOrderRepository,
	createOrder *order.CreateUseCase,
) *OnlineHandler {
	return &OnlineHandler{
		settings:    settings,
		products:    products,
		orders:      orders,
		createOrder: createOrder,
	}
}

// SetInvoiceHook — تزریق سرویس ساخت خودکار فاکتور.
func (h *OnlineHandler) SetInvoiceHook(hook OrderInvoiceHook) {
	h.invoiceHook = hook
}

// ════════════════════════════════════════════════════════════════════
// PUBLIC ROUTES (بدون auth)
// ════════════════════════════════════════════════════════════════════

// PublicRoutes — مسیرهای بدون auth
//
// همه با /public/shop/{subdomain}/... شروع می‌شوند.
// در router با مسیر `/public/shop` ماند می‌شود.
func (h *OnlineHandler) PublicRoutes(r chi.Router) {
	r.Route("/{subdomain}", func(r chi.Router) {
		r.Get("/", h.publicShopInfo)
		r.Get("/products", h.publicListProducts)
		r.Get("/products/{id}", h.publicGetProduct)
		r.Post("/products/{id}/quote", h.publicPriceQuote)
		r.Post("/orders", h.publicCreateOrder)
		r.Get("/orders/{order_number}", h.publicGetOrder)
		r.Get("/shipping-methods", h.publicListShipping)
	})
}

// ─── GET /public/shop/{subdomain} ──────────────────────────────────
func (h *OnlineHandler) publicShopInfo(w http.ResponseWriter, r *http.Request) {
	subdomain := chi.URLParam(r, "subdomain")
	settings, tenantID, err := h.settings.GetBySubdomain(r.Context(), subdomain)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConvertStorefrontInfo(settings, tenantID))
}

// ─── GET /public/shop/{subdomain}/products ─────────────────────────
func (h *OnlineHandler) publicListProducts(w http.ResponseWriter, r *http.Request) {
	subdomain := chi.URLParam(r, "subdomain")
	_, tenantID, err := h.settings.GetBySubdomain(r.Context(), subdomain)
	if err != nil {
		response.Error(w, err)
		return
	}

	q := r.URL.Query()
	f := domain.PublicProductFilter{
		TenantID:     tenantID,
		Search:       strings.TrimSpace(q.Get("q")),
		FeaturedOnly: q.Get("featured") == "1",
		InStockOnly:  q.Get("in_stock") == "1",
	}
	if v := q.Get("category_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		f.CategoryID = &id
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			f.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			f.Offset = n
		}
	}

	products, err := h.products.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}

	out := make([]dto.PublicProductResponse, 0, len(products))
	for _, p := range products {
		out = append(out, dto.ConvertPublicProduct(p))
	}
	response.OK(w, out)
}

// ─── GET /public/shop/{subdomain}/products/{id} ────────────────────
func (h *OnlineHandler) publicGetProduct(w http.ResponseWriter, r *http.Request) {
	subdomain := chi.URLParam(r, "subdomain")
	_, tenantID, err := h.settings.GetBySubdomain(r.Context(), subdomain)
	if err != nil {
		response.Error(w, err)
		return
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}

	p, err := h.products.GetByID(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	// مادرِ واریانت‌دار: فرزندها برای انتخابگر رنگ/سایز
	if p.HasVariants {
		if vs, err := h.products.ListVariants(r.Context(), tenantID, p.ProductID); err == nil {
			p.Variants = vs
		}
	}
	// محصول پارامتری: گزینه‌ها برای فرم ابعاد/انتخاب در سایت
	if h.optionRepo != nil && (p.PricingMode != "" && p.PricingMode != "fixed" || true) {
		if opts, err := h.optionRepo.ListByProduct(r.Context(), tenantID, p.ProductID); err == nil && len(opts) > 0 {
			p.Options = opts
		}
	}
	response.OK(w, dto.ConvertPublicProduct(p))
}

// SetOptionRepo — تزریق repository گزینه‌های محصول (محصول پارامتری)
func (h *OnlineHandler) SetOptionRepo(r invdomain.ProductOptionRepository) { h.optionRepo = r }

// POST /public/shop/{subdomain}/products/{id}/quote — قیمت زنده برای مشتری سایت
// بدنه: {selections:[{key,value,num}]}
func (h *OnlineHandler) publicPriceQuote(w http.ResponseWriter, r *http.Request) {
	subdomain := chi.URLParam(r, "subdomain")
	_, tenantID, err := h.settings.GetBySubdomain(r.Context(), subdomain)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	p, err := h.products.GetByID(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	var body struct {
		Selections []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
			Num   string `json:"num"`
		} `json:"selections"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var opts []*invdomain.ProductOption
	if h.optionRepo != nil {
		opts, _ = h.optionRepo.ListByProduct(r.Context(), tenantID, id)
	}
	sel := make([]invdomain.OptionSelection, 0, len(body.Selections))
	for _, s := range body.Selections {
		n, _ := decimal.NewFromString(s.Num)
		sel = append(sel, invdomain.OptionSelection{Key: s.Key, Value: s.Value, Num: n})
	}
	// قیمت پایه‌ی سایت = قیمت آنلاین (اگر تنظیم شده) وگرنه base_price محصول
	base := p.BasePrice
	if p.PricingMode == "" || p.PricingMode == "fixed" {
		base = p.Price
	}
	prod := &invdomain.Product{PricingMode: invdomain.PricingMode(p.PricingMode), BasePrice: base, PricingUnitLabel: p.PricingUnitLabel}
	bd, err := invdomain.ComputePrice(prod, opts, sel)
	if err != nil {
		response.Error(w, apperror.New("INVALID_OPTIONS", err.Error(), 400))
		return
	}
	adj := make([]map[string]string, 0, len(bd.Adjustments))
	for _, a := range bd.Adjustments {
		adj = append(adj, map[string]string{"label": a.Label, "amount": a.Amount.StringFixed(0)})
	}
	response.OK(w, map[string]any{
		"mode": string(bd.Mode), "base_units": bd.BaseUnits.String(), "base_price": bd.BasePrice.StringFixed(0),
		"base_amount": bd.BaseAmount.StringFixed(0), "adjustments": adj,
		"unit_price": bd.UnitPrice.StringFixed(0), "summary": bd.Summary,
	})
}

// ─── POST /public/shop/{subdomain}/orders ──────────────────────────
func (h *OnlineHandler) publicCreateOrder(w http.ResponseWriter, r *http.Request) {
	subdomain := chi.URLParam(r, "subdomain")
	_, tenantID, err := h.settings.GetBySubdomain(r.Context(), subdomain)
	if err != nil {
		response.Error(w, err)
		return
	}

	var req dto.CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	// تبدیل به domain
	in := &domain.CreateOrderInput{
		TenantID:           tenantID,
		CustomerName:       req.CustomerName,
		CustomerPhone:      req.CustomerPhone,
		CustomerEmail:      req.CustomerEmail,
		ShippingAddress:    req.ShippingAddress,
		ShippingCity:       req.ShippingCity,
		ShippingProvince:   req.ShippingProvince,
		ShippingPostalCode: req.ShippingPostalCode,
		CustomerNote:       req.CustomerNote,
		PaymentMethod:      domain.OrderPaymentMethod(req.PaymentMethod),
		Items:              make([]domain.OrderItemInput, 0, len(req.Items)),
	}
	if req.ShippingMethodID != "" {
		if smID, smErr := uuid.Parse(req.ShippingMethodID); smErr == nil {
			in.ShippingMethodID = &smID
		}
	}
	in.CouponCode = req.CouponCode
	for i, item := range req.Items {
		qty, err := decimal.NewFromString(item.Quantity)
		if err != nil {
			response.Error(w, apperror.New("INVALID_QUANTITY",
				"تعداد ردیف "+strconv.Itoa(i+1)+" نامعتبر است", 400))
			return
		}
		sels := make([]domain.OrderItemSelection, 0, len(item.Selections))
		for _, s := range item.Selections {
			n, _ := decimal.NewFromString(s.Num)
			sels = append(sels, domain.OrderItemSelection{Key: s.Key, Value: s.Value, Num: n})
		}
		in.Items = append(in.Items, domain.OrderItemInput{
			ProductID:  item.ProductID,
			Quantity:   qty,
			Selections: sels,
		})
	}

	created, err := h.createOrder.Execute(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ConvertOrderDetail(created))
}

// ─── GET /public/shop/{subdomain}/orders/{order_number} ───────────
// برای مشتری مهمان تا وضعیت سفارشش را پیگیری کند با شماره سفارش
func (h *OnlineHandler) publicGetOrder(w http.ResponseWriter, r *http.Request) {
	subdomain := chi.URLParam(r, "subdomain")
	_, tenantID, err := h.settings.GetBySubdomain(r.Context(), subdomain)
	if err != nil {
		response.Error(w, err)
		return
	}
	orderNumber := chi.URLParam(r, "order_number")
	if orderNumber == "" {
		response.Error(w, apperror.New("MISSING_ORDER_NUMBER",
			"شماره سفارش لازم است", 400))
		return
	}

	o, err := h.orders.GetByOrderNumber(r.Context(), tenantID, orderNumber)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConvertOrderDetail(o))
}

// ════════════════════════════════════════════════════════════════════
// ADMIN ROUTES (با Bearer token)
// ════════════════════════════════════════════════════════════════════

// AdminRoutes — endpoint های مدیر فروشگاه برای settings و orders
//
// در router با AuthMW mount می‌شود.
func (h *OnlineHandler) AdminRoutes(r chi.Router) {
	r.Route("/storefront/settings", func(r chi.Router) {
		r.Get("/", h.adminGetSettings)
		r.Put("/", h.adminUpdateSettings)
	})
	r.Route("/storefront/orders", func(r chi.Router) {
		r.Get("/", h.adminListOrders)
		r.Get("/{id}", h.adminGetOrder)
		r.Post("/{id}/status", h.adminUpdateOrderStatus)
	})
	r.Route("/storefront/shipping-methods", func(r chi.Router) {
		r.Get("/", h.adminListShipping)
		r.Post("/", h.adminCreateShipping)
		r.Put("/{id}", h.adminUpdateShipping)
		r.Delete("/{id}", h.adminDeleteShipping)
	})
}

// ─── GET /storefront/settings ──────────────────────────────────────
func (h *OnlineHandler) adminGetSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	s, err := h.settings.GetByTenant(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConvertStorefrontSettings(s))
}

// ─── PUT /storefront/settings ─────────────────────────────────────
func (h *OnlineHandler) adminUpdateSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}

	var req dto.UpdateStorefrontSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	minAmt := decimal.Zero
	if req.MinOrderAmount != "" {
		amt, err := decimal.NewFromString(req.MinOrderAmount)
		if err != nil {
			response.Error(w, apperror.New("INVALID_AMOUNT",
				"حداقل سفارش نامعتبر است", 400))
			return
		}
		minAmt = amt
	}

	s := &domain.StorefrontSettings{
		TenantID:           tenantID,
		IsEnabled:          req.IsEnabled,
		DisplayName:        req.DisplayName,
		Tagline:            req.Tagline,
		Description:        req.Description,
		LogoURL:            req.LogoURL,
		CoverURL:           req.CoverURL,
		ThemeColor:         req.ThemeColor,
		ContactPhone:       req.ContactPhone,
		ContactEmail:       req.ContactEmail,
		Address:            req.Address,
		InstagramHandle:    req.InstagramHandle,
		TelegramHandle:     req.TelegramHandle,
		CurrencyLabel:      req.CurrencyLabel,
		MinOrderAmount:     minAmt,
		AllowGuestCheckout: req.AllowGuestCheckout,
		DeliveryNote:       req.DeliveryNote,
		CashOnDelivery:     req.CashOnDelivery,
		OnlinePayment:      req.OnlinePayment,
		MetaTitle:          req.MetaTitle,
		MetaDescription:    req.MetaDescription,
	}
	if userID != uuid.Nil {
		s.UpdatedBy = &userID
	}
	if s.ThemeColor == "" {
		s.ThemeColor = "#15803d"
	}
	if s.CurrencyLabel == "" {
		s.CurrencyLabel = "تومان"
	}

	if err := h.settings.Upsert(r.Context(), s); err != nil {
		response.Error(w, err)
		return
	}

	// خواندن دوباره برای برگرداندن داده‌ی به‌روز
	updated, err := h.settings.GetByTenant(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConvertStorefrontSettings(updated))
}

// ─── GET /storefront/orders ────────────────────────────────────────
func (h *OnlineHandler) adminListOrders(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}

	f := domain.OrderListFilter{TenantID: tenantID}
	q := r.URL.Query()
	if s := q.Get("status"); s != "" {
		st := domain.OrderStatus(s)
		if !st.IsValid() {
			response.Error(w, apperror.New("INVALID_STATUS", "وضعیت نامعتبر", 400))
			return
		}
		f.Status = &st
	}
	if v := q.Get("phone"); v != "" {
		f.Phone = v
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			f.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			f.Offset = n
		}
	}

	orders, err := h.orders.List(r.Context(), f)
	if err != nil {
		response.Error(w, err)
		return
	}

	out := make([]dto.OrderListItemResponse, 0, len(orders))
	for _, o := range orders {
		out = append(out, dto.ConvertOrderListItem(o))
	}
	response.OK(w, out)
}

// ─── GET /storefront/orders/{id} ───────────────────────────────────
func (h *OnlineHandler) adminGetOrder(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	o, err := h.orders.GetByID(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConvertOrderDetail(o))
}

// ─── POST /storefront/orders/{id}/status ──────────────────────────
func (h *OnlineHandler) adminUpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	if tenantID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "احراز هویت لازم است", 401))
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}

	var req dto.UpdateOrderStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if err := h.orders.UpdateStatus(
		r.Context(), tenantID, id,
		domain.OrderStatus(req.Status), req.Reason,
	); err != nil {
		response.Error(w, err)
		return
	}

	// ─── کد رهگیری (هنگام ارسال) ──────────────────────────────────
	if req.TrackingCode != "" || req.TrackingCarrier != "" {
		if tErr := h.orders.SetTracking(r.Context(), tenantID, id, req.TrackingCode, req.TrackingCarrier); tErr != nil {
			log.Printf("[storefront] set tracking failed for order %s: %v", id, tErr)
		}
	}

	// ─── trigger invoice creation ─────────────────────────────────
	// وقتی admin سفارش را تأیید می‌کند (preparing/shipped/delivered)،
	// اگر هنوز فاکتور رسمی نداشت، اتومات می‌سازیم.
	// (این برای COD orders ضروری است — online paid orders از طریق
	// PaymentService.VerifyPayment فاکتور می‌گیرند)
	if h.invoiceHook != nil && shouldCreateInvoiceOnStatus(req.Status) {
		if _, ihErr := h.invoiceHook.EnsureInvoice(r.Context(), tenantID, id); ihErr != nil {
			// خطا را log می‌کنیم ولی status update موفق بوده — fail نمی‌کنیم.
			// EnsureInvoice idempotent است؛ admin می‌تواند status را دوباره ست کند.
			log.Printf("[storefront] auto-invoice failed for order %s: %v (cause: %v)",
				id, ihErr, errors.Unwrap(ihErr))
		}
	}

	// ─── اطلاع‌رسانی به مشتری ─────────────────────────────────────
	// هنگام تأیید (preparing)، ارسال (shipped) یا تحویل (delivered)
	// پیامک به مشتری ارسال می‌شود (در صورت پیکربندی notifier).
	if h.notifier != nil && shouldNotifyCustomer(req.Status) {
		if ord, gErr := h.orders.GetByID(r.Context(), tenantID, id); gErr == nil && ord.CustomerPhone != "" {
			h.notifier.NotifyOrderStatus(r.Context(), ord.CustomerPhone, ord.OrderNumber, req.Status, req.TrackingCode)
		}
	}

	response.OK(w, map[string]string{"status": req.Status})
}

// shouldNotifyCustomer — برای کدام وضعیت‌ها به مشتری اطلاع داده شود
func shouldNotifyCustomer(status string) bool {
	switch status {
	case "preparing", "shipped", "delivered", "cancelled":
		return true
	}
	return false
}

// shouldCreateInvoiceOnStatus — آیا تغییر وضعیت باعث ایجاد فاکتور می‌شود؟
func shouldCreateInvoiceOnStatus(status string) bool {
	switch domain.OrderStatus(status) {
	case domain.OrderPaid,
		domain.OrderPreparing,
		domain.OrderShipped,
		domain.OrderDelivered:
		return true
	}
	return false
}
