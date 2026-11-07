package domain

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// Storefront Settings — تنظیمات فروشگاه آنلاین per tenant
// ════════════════════════════════════════════════════════════════════

type StorefrontSettings struct {
	TenantID    uuid.UUID
	IsEnabled   bool
	DisplayName string
	Tagline     string
	Description string

	LogoURL     string
	CoverURL    string
	ThemeColor  string
	TemplateKey string

	ContactPhone    string
	ContactEmail    string
	Address         string
	InstagramHandle string
	TelegramHandle  string

	CurrencyLabel      string
	MinOrderAmount     decimal.Decimal
	AllowGuestCheckout bool

	DeliveryNote string

	CashOnDelivery bool
	OnlinePayment  bool

	MetaTitle           string
	MetaDescription     string
	NavigationItems     []StorefrontNavigationItem
	FooterText          string
	ShowContactInFooter bool
	SEOIndexable        bool

	UpdatedAt time.Time
	UpdatedBy *uuid.UUID
}

type StorefrontNavigationItem struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

func NormalizeStorefrontNavigation(items []StorefrontNavigationItem) ([]StorefrontNavigationItem, bool) {
	if len(items) > 8 {
		return nil, false
	}
	out := make([]StorefrontNavigationItem, 0, len(items))
	for _, item := range items {
		item.Label = strings.TrimSpace(item.Label)
		item.URL = strings.TrimSpace(item.URL)
		if item.Label == "" || len([]rune(item.Label)) > 40 || !safeStorefrontNavigationURL(item.URL) {
			return nil, false
		}
		out = append(out, item)
	}
	return out, true
}

func safeStorefrontNavigationURL(value string) bool {
	if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") {
		return true
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil
}

const DefaultStorefrontTemplateKey = "classic"

var supportedStorefrontTemplateKeys = map[string]struct{}{
	"classic":  {},
	"minimal":  {},
	"showcase": {},
}

// NormalizeStorefrontTemplateKey keeps template selection data-only and limited
// to templates shipped with this version of Rekar.
func NormalizeStorefrontTemplateKey(key string) (string, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return DefaultStorefrontTemplateKey, true
	}
	_, ok := supportedStorefrontTemplateKeys[key]
	return key, ok
}

// ════════════════════════════════════════════════════════════════════
// Product Storefront — تنظیمات هر محصول برای فروشگاه آنلاین
// ════════════════════════════════════════════════════════════════════

type ProductStorefront struct {
	ProductID         uuid.UUID
	TenantID          uuid.UUID
	IsListed          bool
	OnlinePrice       *decimal.Decimal
	OnlineTitle       string
	OnlineDescription string
	OnlineShortDesc   string
	GalleryURLs       []string
	IsFeatured        bool
	SortOrder         int
	DisplayStock      *decimal.Decimal
	UpdatedAt         time.Time
}

// ════════════════════════════════════════════════════════════════════
// Public Product — view ترکیبی product + storefront برای صفحه‌ی public
// ════════════════════════════════════════════════════════════════════

// PublicProduct — اطلاعات لازم برای کارت محصول در فروشگاه آنلاین
type PublicProduct struct {
	ProductID     uuid.UUID
	TenantID      uuid.UUID
	Code          string
	Name          string // = online_title or product.name
	ShortDesc     string
	Description   string
	Price         decimal.Decimal
	OriginalPrice *decimal.Decimal // اگر تخفیف دارد، sale_price; nil اگر تخفیف ندارد
	ImageURL      string
	GalleryURLs   []string
	Stock         decimal.Decimal
	InStock       bool
	IsFeatured    bool
	BaseUnit      string
	TaxRate       decimal.Decimal
	CategoryID    *uuid.UUID
	CategoryName  string
	// واریانت: مادر HasVariants=true و Variants پر می‌شود (فقط در Get)؛ فرزند VariantLabel/Attrs دارد
	HasVariants  bool
	VariantLabel string
	VariantAttrs map[string]string
	Variants     []*PublicProduct
	// محصول پارامتری (بنر با ابعاد، خدمات ساعتی)
	PricingMode      string
	BasePrice        decimal.Decimal
	PricingUnitLabel string
	Options          any // []*inventorydomain.ProductOption — از طریق handler پر می‌شود (بدون وابستگی مستقیم domain)
}

type PublicProductFilter struct {
	TenantID     uuid.UUID
	CategoryID   *uuid.UUID
	Search       string
	FeaturedOnly bool
	InStockOnly  bool
	Limit        int
	Offset       int
}

// ════════════════════════════════════════════════════════════════════
// Customer Order
// ════════════════════════════════════════════════════════════════════

type OrderStatus string

const (
	OrderPendingPayment OrderStatus = "pending_payment"
	OrderPaid           OrderStatus = "paid"
	OrderPreparing      OrderStatus = "preparing"
	OrderShipped        OrderStatus = "shipped"
	OrderDelivered      OrderStatus = "delivered"
	OrderCancelled      OrderStatus = "cancelled"
	OrderRefunded       OrderStatus = "refunded"
)

func (s OrderStatus) IsValid() bool {
	switch s {
	case OrderPendingPayment, OrderPaid, OrderPreparing,
		OrderShipped, OrderDelivered, OrderCancelled, OrderRefunded:
		return true
	}
	return false
}

type OrderPaymentMethod string

const (
	OrderPaymentCOD           OrderPaymentMethod = "cod"
	OrderPaymentOnlineGateway OrderPaymentMethod = "online_gateway"
	OrderPaymentCardToCard    OrderPaymentMethod = "card_to_card"
	OrderPaymentManual        OrderPaymentMethod = "manual"
)

type CustomerOrder struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	OrderNumber string
	Status      OrderStatus

	CustomerID    *uuid.UUID
	CustomerName  string
	CustomerPhone string
	CustomerEmail string

	ShippingAddress    string
	ShippingCity       string
	ShippingProvince   string
	ShippingPostalCode string

	CustomerNote string

	Subtotal       decimal.Decimal
	DiscountAmount decimal.Decimal
	TaxAmount      decimal.Decimal
	ShippingAmount decimal.Decimal
	// روش ارسال انتخاب‌شده
	ShippingMethodID   *uuid.UUID `json:"shipping_method_id"`
	ShippingMethodName string     `json:"shipping_method_name"`
	// کد رهگیری پستی (هنگام ارسال توسط مالک ثبت می‌شود)
	TrackingCode    string `json:"tracking_code"`
	TrackingCarrier string `json:"tracking_carrier"`
	TotalAmount     decimal.Decimal

	PaymentMethod    *OrderPaymentMethod
	PaymentReference string
	PaidAt           *time.Time

	SalesDocumentID *uuid.UUID

	PlacedAt        time.Time
	ConfirmedAt     *time.Time
	ShippedAt       *time.Time
	DeliveredAt     *time.Time
	CancelledAt     *time.Time
	CancelledReason string

	UpdatedAt time.Time

	Lines []CustomerOrderLine
}

type CustomerOrderLine struct {
	ID             uuid.UUID
	OrderID        uuid.UUID
	LineNo         int
	ProductID      uuid.UUID
	ProductName    string // snapshot
	ProductCode    string
	UnitLabel      string
	Quantity       decimal.Decimal
	UnitPrice      decimal.Decimal
	DiscountAmount decimal.Decimal
	TaxRate        decimal.Decimal
	LineTotal      decimal.Decimal
	CreatedAt      time.Time
}

// CreateOrderInput درخواست ساخت سفارش جدید
type CreateOrderInput struct {
	TenantID uuid.UUID

	CustomerID    *uuid.UUID
	CustomerName  string
	CustomerPhone string
	CustomerEmail string

	ShippingAddress    string
	ShippingCity       string
	ShippingProvince   string
	ShippingPostalCode string

	CustomerNote string

	Items []OrderItemInput

	PaymentMethod OrderPaymentMethod

	// روش ارسال انتخاب‌شده (اختیاری — اگر خالی باشد هزینه‌ی ارسال صفر است)
	ShippingMethodID *uuid.UUID
	// کد تخفیف (اختیاری)
	CouponCode string
}

type OrderItemInput struct {
	ProductID uuid.UUID
	Quantity  decimal.Decimal
	// محصول پارامتری: گزینه‌های انتخابی مشتری (قیمت سمت سرور بازمحاسبه می‌شود)
	Selections []OrderItemSelection
}

type OrderItemSelection struct {
	Key   string
	Value string
	Num   decimal.Decimal
}

type OrderListFilter struct {
	TenantID uuid.UUID
	Status   *OrderStatus
	From     *time.Time
	To       *time.Time
	Phone    string
	Limit    int
	Offset   int
}

// ════════════════════════════════════════════════════════════════════
// Repository interfaces
// ════════════════════════════════════════════════════════════════════

type StorefrontSettingsRepository interface {
	GetByTenant(ctx context.Context, tenantID uuid.UUID) (*StorefrontSettings, error)
	GetBySubdomain(ctx context.Context, subdomain string) (*StorefrontSettings, uuid.UUID, error)
	Upsert(ctx context.Context, s *StorefrontSettings) error
}

type PublicProductRepository interface {
	List(ctx context.Context, f PublicProductFilter) ([]*PublicProduct, error)
	GetByID(ctx context.Context, tenantID, productID uuid.UUID) (*PublicProduct, error)
	ListVariants(ctx context.Context, tenantID, parentID uuid.UUID) ([]*PublicProduct, error)
}

type CustomerOrderRepository interface {
	Create(ctx context.Context, order *CustomerOrder) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*CustomerOrder, error)
	GetByOrderNumber(ctx context.Context, tenantID uuid.UUID, orderNumber string) (*CustomerOrder, error)
	List(ctx context.Context, f OrderListFilter) ([]*CustomerOrder, error)
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status OrderStatus, reason string) error
	SetSalesDocumentID(ctx context.Context, tenantID, orderID, salesDocID uuid.UUID) error
	SetTracking(ctx context.Context, tenantID, id uuid.UUID, code, carrier string) error
	NextOrderNumber(ctx context.Context, tenantID uuid.UUID) (string, error)
}

// ─── روش‌های ارسال ──────────────────────────────────────────────

// ShippingCostType — نوع محاسبه‌ی هزینه‌ی ارسال
const (
	ShippingFlat      = "flat"      // هزینه‌ی ثابت
	ShippingFree      = "free"      // رایگان
	ShippingThreshold = "threshold" // رایگان بالای آستانه، وگرنه base_cost
)

// ShippingMethod — یک روش ارسال فروشگاه
type ShippingMethod struct {
	ID            uuid.UUID        `json:"id"`
	TenantID      uuid.UUID        `json:"tenant_id"`
	Name          string           `json:"name"`
	Description   string           `json:"description"`
	CostType      string           `json:"cost_type"`
	BaseCost      decimal.Decimal  `json:"base_cost"`
	FreeAbove     *decimal.Decimal `json:"free_above"`
	EstimatedDays string           `json:"estimated_days"`
	IsActive      bool             `json:"is_active"`
	SortOrder     int              `json:"sort_order"`
}

// CalcCost — هزینه‌ی ارسال را بر اساس جمع سبد محاسبه می‌کند
func (m *ShippingMethod) CalcCost(cartSubtotal decimal.Decimal) decimal.Decimal {
	switch m.CostType {
	case ShippingFree:
		return decimal.Zero
	case ShippingThreshold:
		if m.FreeAbove != nil && cartSubtotal.GreaterThanOrEqual(*m.FreeAbove) {
			return decimal.Zero
		}
		return m.BaseCost
	default: // flat
		// حتی برای flat، اگر free_above تعیین شده باشد رعایت می‌شود
		if m.FreeAbove != nil && cartSubtotal.GreaterThanOrEqual(*m.FreeAbove) {
			return decimal.Zero
		}
		return m.BaseCost
	}
}

type ShippingMethodRepository interface {
	List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*ShippingMethod, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*ShippingMethod, error)
	Create(ctx context.Context, m *ShippingMethod) error
	Update(ctx context.Context, m *ShippingMethod) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
}
