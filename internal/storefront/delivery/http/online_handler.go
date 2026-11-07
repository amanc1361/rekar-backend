package http

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/storefront/delivery/dto"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/saas-accounting/backend/pkg/validator"
	"github.com/shopspring/decimal"
)

// OnlineHandler — endpoint های فروشگاه آنلاین
//
// متمایز از Handler (که POS است) چون مسیرهای متفاوت دارند:
//
//	/public/shop/...      — بدون auth (مهمان)
//	/storefront/orders/... — با auth admin
type OnlineHandler struct {
	settings domain.StorefrontSettingsRepository
	shipping domain.ShippingMethodRepository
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

func NewOnlineHandler(settings domain.StorefrontSettingsRepository) *OnlineHandler {
	return &OnlineHandler{settings: settings}
}

// AdminRoutes — endpoint های مدیر فروشگاه برای settings و orders
//
// در router با AuthMW mount می‌شود.
func (h *OnlineHandler) AdminRoutes(r chi.Router) {
	r.Route("/storefront/settings", func(r chi.Router) {
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/", h.adminGetSettings)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/", h.adminUpdateSettings)
	})
	r.Route("/storefront/shipping-methods", func(r chi.Router) {
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/", h.adminListShipping)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/", h.adminCreateShipping)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/{id}", h.adminUpdateShipping)
		r.With(middleware.RequirePermission("store:storefront:manage")).Delete("/{id}", h.adminDeleteShipping)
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
	current, err := h.settings.GetByTenant(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	navigation := current.NavigationItems
	if req.NavigationItems != nil {
		var ok bool
		navigation, ok = domain.NormalizeStorefrontNavigation(*req.NavigationItems)
		if !ok {
			response.Error(w, apperror.New("INVALID_STOREFRONT_NAVIGATION", "منوی فروشگاه معتبر نیست؛ حداکثر ۸ پیوند داخلی یا HTTPS مجاز است", 400))
			return
		}
	}
	footerText := current.FooterText
	if req.FooterText != nil {
		footerText = *req.FooterText
	}
	if len([]rune(footerText)) > 500 {
		response.Error(w, apperror.New("INVALID_STOREFRONT_FOOTER", "متن فوتر حداکثر ۵۰۰ نویسه است", 400))
		return
	}
	showContactInFooter := current.ShowContactInFooter
	if req.ShowContactInFooter != nil {
		showContactInFooter = *req.ShowContactInFooter
	}
	seoIndexable := current.SEOIndexable
	if req.SEOIndexable != nil {
		seoIndexable = *req.SEOIndexable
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
	templateKey := domain.DefaultStorefrontTemplateKey
	if req.TemplateKey == nil {
		if current.TemplateKey != "" {
			templateKey = current.TemplateKey
		}
	} else {
		var ok bool
		templateKey, ok = domain.NormalizeStorefrontTemplateKey(*req.TemplateKey)
		if !ok {
			response.Error(w, apperror.New("INVALID_STOREFRONT_TEMPLATE",
				"قالب انتخاب‌شده معتبر نیست", 400))
			return
		}
	}

	s := &domain.StorefrontSettings{
		TenantID:            tenantID,
		IsEnabled:           req.IsEnabled,
		DisplayName:         req.DisplayName,
		Tagline:             req.Tagline,
		Description:         req.Description,
		LogoURL:             req.LogoURL,
		CoverURL:            req.CoverURL,
		ThemeColor:          req.ThemeColor,
		TemplateKey:         templateKey,
		ContactPhone:        req.ContactPhone,
		ContactEmail:        req.ContactEmail,
		Address:             req.Address,
		InstagramHandle:     req.InstagramHandle,
		TelegramHandle:      req.TelegramHandle,
		CurrencyLabel:       req.CurrencyLabel,
		MinOrderAmount:      minAmt,
		AllowGuestCheckout:  req.AllowGuestCheckout,
		DeliveryNote:        req.DeliveryNote,
		CashOnDelivery:      req.CashOnDelivery,
		OnlinePayment:       req.OnlinePayment,
		MetaTitle:           req.MetaTitle,
		MetaDescription:     req.MetaDescription,
		NavigationItems:     navigation,
		FooterText:          footerText,
		ShowContactInFooter: showContactInFooter,
		SEOIndexable:        seoIndexable,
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
