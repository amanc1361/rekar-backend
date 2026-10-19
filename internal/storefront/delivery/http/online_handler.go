package http

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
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
		r.Get("/", h.adminGetSettings)
		r.Put("/", h.adminUpdateSettings)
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
