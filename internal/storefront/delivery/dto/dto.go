package dto

import (
	"encoding/json"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

// ── Cashier ────────────────────────────────────────────────────────

type CreateCashierRequest struct {
	FullName    string     `json:"full_name"    validate:"required,min=2,max=150"`
	DisplayCode string     `json:"display_code" validate:"required,min=1,max=20"`
	UserID      *uuid.UUID `json:"user_id,omitempty"`
	PIN         string     `json:"pin"          validate:"required,min=4,max=8"`
}

type UpdateCashierRequest struct {
	FullName    string     `json:"full_name,omitempty"    validate:"omitempty,min=2,max=150"`
	DisplayCode string     `json:"display_code,omitempty" validate:"omitempty,min=1,max=20"`
	UserID      *uuid.UUID `json:"user_id,omitempty"`
	IsActive    *bool      `json:"is_active,omitempty"`
}

type ChangePINRequest struct {
	NewPIN string `json:"new_pin" validate:"required,min=4,max=8"`
}

type CashierResponse struct {
	ID          uuid.UUID  `json:"id"`
	FullName    string     `json:"full_name"`
	DisplayCode string     `json:"display_code"`
	UserID      *uuid.UUID `json:"user_id,omitempty"`
	IsActive    bool       `json:"is_active"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func ToCashierResponse(c *domain.Cashier) *CashierResponse {
	if c == nil {
		return nil
	}
	return &CashierResponse{
		ID:          c.ID,
		FullName:    c.FullName,
		DisplayCode: c.DisplayCode,
		UserID:      c.UserID,
		IsActive:    c.IsActive,
		LastLoginAt: c.LastLoginAt,
		CreatedAt:   c.CreatedAt,
	}
}

// ── Login (POS terminal) ───────────────────────────────────────────

// ListCashiersPublicResponse — فقط نام و کد، بدون اطلاعات حساس
// در POS login screen برای انتخاب اولیه کاربر می‌تواند نمایش داده شود (در آینده)
type ListCashiersPublicResponse struct {
	ID          uuid.UUID `json:"id"`
	FullName    string    `json:"full_name"`
	DisplayCode string    `json:"display_code"`
}

type LoginRequest struct {
	DisplayCode string `json:"display_code" validate:"required"`
	PIN         string `json:"pin"          validate:"required"`
}

type LoginResponse struct {
	Token     string           `json:"token"`
	ExpiresAt time.Time        `json:"expires_at"`
	Cashier   *CashierResponse `json:"cashier"`
}

// ── Session ────────────────────────────────────────────────────────

type OpenSessionRequest struct {
	RegisterID  *uuid.UUID `json:"register_id,omitempty"`
	OpeningCash string     `json:"opening_cash" validate:"required"`
}

type CloseSessionRequest struct {
	ClosingCashCounted string `json:"closing_cash_counted" validate:"required"`
	Notes              string `json:"notes,omitempty"`
}

type SessionResponse struct {
	ID                  uuid.UUID  `json:"id"`
	RegisterID          uuid.UUID  `json:"register_id"`
	RegisterName        string     `json:"register_name"`
	CashierID           uuid.UUID  `json:"cashier_id"`
	CashierName         string     `json:"cashier_name"`
	OpenedAt            time.Time  `json:"opened_at"`
	ClosedAt            *time.Time `json:"closed_at,omitempty"`
	OpeningCash         string     `json:"opening_cash"`
	ClosingCashCounted  *string    `json:"closing_cash_counted,omitempty"`
	ClosingCashExpected *string    `json:"closing_cash_expected,omitempty"`
	CashVariance        *string    `json:"cash_variance,omitempty"`
	TotalSales          string     `json:"total_sales"`
	TotalCash           string     `json:"total_cash"`
	TotalCard           string     `json:"total_card"`
	TotalCheque         string     `json:"total_cheque"`
	TotalOther          string     `json:"total_other"`
	SalesCount          int        `json:"sales_count"`
	Notes               string     `json:"notes,omitempty"`
	IsOpen              bool       `json:"is_open"`
}

func ToSessionResponse(s *domain.Session) *SessionResponse {
	if s == nil {
		return nil
	}
	out := &SessionResponse{
		ID:           s.ID,
		RegisterID:   s.RegisterID,
		RegisterName: s.RegisterName,
		CashierID:    s.CashierID,
		CashierName:  s.CashierName,
		OpenedAt:     s.OpenedAt,
		ClosedAt:     s.ClosedAt,
		OpeningCash:  s.OpeningCash.String(),
		TotalSales:   s.TotalSales.String(),
		TotalCash:    s.TotalCash.String(),
		TotalCard:    s.TotalCard.String(),
		TotalCheque:  s.TotalCheque.String(),
		TotalOther:   s.TotalOther.String(),
		SalesCount:   s.SalesCount,
		Notes:        s.Notes,
		IsOpen:       s.IsOpen,
	}
	if s.ClosingCashCounted != nil {
		v := s.ClosingCashCounted.String()
		out.ClosingCashCounted = &v
	}
	if s.ClosingCashExpected != nil {
		v := s.ClosingCashExpected.String()
		out.ClosingCashExpected = &v
	}
	if s.CashVariance != nil {
		v := s.CashVariance.String()
		out.CashVariance = &v
	}
	return out
}

// ── Register ───────────────────────────────────────────────────────

type RegisterResponse struct {
	ID               uuid.UUID  `json:"id"`
	Name             string     `json:"name"`
	Code             string     `json:"code"`
	CashAccountID    *uuid.UUID `json:"cash_account_id,omitempty"`
	CardAccountID    *uuid.UUID `json:"card_account_id,omitempty"`
	RevenueAccountID *uuid.UUID `json:"revenue_account_id,omitempty"`
	VATAccountID     *uuid.UUID `json:"vat_account_id,omitempty"`
	IsActive         bool       `json:"is_active"`
}

func ToRegisterResponse(r *domain.Register) *RegisterResponse {
	if r == nil {
		return nil
	}
	return &RegisterResponse{
		ID:               r.ID,
		Name:             r.Name,
		Code:             r.Code,
		CashAccountID:    r.CashAccountID,
		CardAccountID:    r.CardAccountID,
		RevenueAccountID: r.RevenueAccountID,
		VATAccountID:     r.VATAccountID,
		IsActive:         r.IsActive,
	}
}

// ════════════════════════════════════════════════════════════════════
// Checkout (POS sale)
// ════════════════════════════════════════════════════════════════════

// CheckoutRequest درخواست checkout
type CheckoutRequest struct {
	SessionID  uuid.UUID  `json:"session_id"  validate:"required"`
	RegisterID uuid.UUID  `json:"register_id" validate:"required"`
	CustomerID *uuid.UUID `json:"customer_id,omitempty"`
	// نام مشتری snapshot (برای مشتری متفرقه یا حفظ تاریخی)
	CustomerName string `json:"customer_name,omitempty"`
	// تخفیف کلی (علاوه بر تخفیف خطی)
	GlobalDiscount string `json:"global_discount,omitempty"`
	Notes          string `json:"notes,omitempty"`
	// سال مالی — اختیاری، اگر nil از active استفاده می‌شود
	FiscalYearID *uuid.UUID        `json:"fiscal_year_id,omitempty"`
	Items        []CheckoutItemDTO `json:"items"        validate:"required,min=1,dive"`
	Payments     []CheckoutPayDTO  `json:"payments"     validate:"required,min=1,dive"`
	// ── فروش آفلاین ──
	// ClientUUID — شناسه‌ی یکتای تولیدشده در صندوق. ارسال مجدد همین شناسه
	// فروش تکراری نمی‌سازد؛ سرور همان فروش قبلی را برمی‌گرداند.
	ClientUUID *uuid.UUID `json:"client_uuid,omitempty"`
	// OfflineCreatedAt — زمان واقعی فروش در صندوق (ISO 8601)
	OfflineCreatedAt *time.Time `json:"offline_created_at,omitempty"`
}

// CheckoutItemDTO یک قلم سبد
type CheckoutItemDTO struct {
	ProductID   uuid.UUID  `json:"product_id"   validate:"required"`
	WarehouseID *uuid.UUID `json:"warehouse_id,omitempty"`
	Quantity    string     `json:"quantity"     validate:"required"`
	UnitPrice   string     `json:"unit_price"   validate:"required"`
	DiscountAmt string     `json:"discount_amt,omitempty"`
	TaxRate     string     `json:"tax_rate,omitempty"`
	Description string     `json:"description,omitempty"`
	// متادیتای POS-specific (IMEI، سایز، رنگ، گارانتی)
	Metadata map[string]string `json:"metadata,omitempty"`
}

// CheckoutPayDTO یک خط پرداخت
type CheckoutPayDTO struct {
	Method  string                 `json:"method"  validate:"required,oneof=cash card cheque coupon loyalty_points store_credit on_account"`
	Amount  string                 `json:"amount"  validate:"required"`
	Details map[string]interface{} `json:"details,omitempty"`
}

// CheckoutResponse پاسخ checkout موفق
type CheckoutResponse struct {
	SaleID          uuid.UUID `json:"sale_id"`
	SalesDocumentID uuid.UUID `json:"sales_document_id"`
	JournalEntryID  uuid.UUID `json:"journal_entry_id,omitempty"`
	SaleNumber      string    `json:"sale_number"`
	TotalAmount     string    `json:"total_amount"`
	PaidAmount      string    `json:"paid_amount"`
	ChangeAmount    string    `json:"change_amount"`
	CreatedAt       time.Time `json:"created_at"`
	// Duplicate — این فروش قبلاً ثبت شده بود (ارسال مجدد صف آفلاین)
	Duplicate bool `json:"duplicate,omitempty"`
}

// ════════════════════════════════════════════════════════════════════
// Sales listing
// ════════════════════════════════════════════════════════════════════

type SaleListItemResponse struct {
	ID           uuid.UUID `json:"id"`
	SaleNumber   string    `json:"sale_number"`
	Status       string    `json:"status"`
	CustomerName string    `json:"customer_name"`
	TotalAmount  string    `json:"total_amount"`
	PaidAmount   string    `json:"paid_amount"`
	ChangeAmount string    `json:"change_amount"`
	CashierID    uuid.UUID `json:"cashier_id"`
	SessionID    uuid.UUID `json:"session_id"`
	CreatedAt    time.Time `json:"created_at"`
}

type PaymentResponse struct {
	ID        uuid.UUID `json:"id"`
	Method    string    `json:"method"`
	Amount    string    `json:"amount"`
	Details   any       `json:"details,omitempty"`
	SortOrder int       `json:"sort_order"`
}

type SaleDetailResponse struct {
	SaleListItemResponse
	Payments []PaymentResponse `json:"payments"`
	Notes    string            `json:"notes,omitempty"`
}

type VoidSaleRequest struct {
	Reason string `json:"reason" validate:"required,min=2,max=500"`
}

// ConvertSaleToDetail تبدیل entity به DTO
func ConvertSaleToDetail(s *domain.Sale) SaleDetailResponse {
	resp := SaleDetailResponse{
		SaleListItemResponse: SaleListItemResponse{
			ID:           s.ID,
			SaleNumber:   s.SaleNumber,
			Status:       string(s.Status),
			CustomerName: s.CustomerName,
			TotalAmount:  s.TotalAmount.StringFixed(0),
			PaidAmount:   s.PaidAmount.StringFixed(0),
			ChangeAmount: s.ChangeAmount.StringFixed(0),
			CashierID:    s.CashierID,
			SessionID:    s.SessionID,
			CreatedAt:    s.CreatedAt,
		},
		Notes:    s.Notes,
		Payments: make([]PaymentResponse, 0, len(s.Payments)),
	}
	for _, p := range s.Payments {
		pp := PaymentResponse{
			ID:        p.ID,
			Method:    string(p.Method),
			Amount:    p.Amount.StringFixed(0),
			SortOrder: p.SortOrder,
		}
		if len(p.Details) > 0 {
			var anyVal any
			_ = json.Unmarshal(p.Details, &anyVal)
			pp.Details = anyVal
		}
		resp.Payments = append(resp.Payments, pp)
	}
	return resp
}

// ════════════════════════════════════════════════════════════════════
// POS Products (catalog برای صفحه فروش)
// ════════════════════════════════════════════════════════════════════

// POSProductResponse — اطلاعات محصول برای صفحه POS
type POSProductResponse struct {
	ID           uuid.UUID  `json:"id"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	Barcode      string     `json:"barcode,omitempty"`
	ImageURL     string     `json:"image_url,omitempty"`
	BaseUnit     string     `json:"base_unit"`
	TaxRate      string     `json:"tax_rate"`
	SalePrice    string     `json:"sale_price"`
	StockOnHand  string     `json:"stock_on_hand"`
	Sellable     bool       `json:"sellable"`
	IsService    bool       `json:"is_service"`
	CategoryID   *uuid.UUID `json:"category_id,omitempty"`
	CategoryName string     `json:"category_name,omitempty"`
}

func ConvertPOSProduct(p *domain.POSProduct) POSProductResponse {
	return POSProductResponse{
		ID:           p.ID,
		Code:         p.Code,
		Name:         p.Name,
		Barcode:      p.Barcode,
		ImageURL:     p.ImageURL,
		BaseUnit:     p.BaseUnit,
		TaxRate:      p.TaxRate.StringFixed(2),
		SalePrice:    p.SalePrice.StringFixed(0),
		StockOnHand:  p.StockOnHand.StringFixed(2),
		Sellable:     p.Sellable,
		IsService:    p.IsService,
		CategoryID:   p.CategoryID,
		CategoryName: p.CategoryName,
	}
}

// ════════════════════════════════════════════════════════════════════
// Receipt — payload چاپ فیش
// ════════════════════════════════════════════════════════════════════

type ReceiptHeaderResponse struct {
	TenantName    string    `json:"tenant_name"`
	TenantTaxID   string    `json:"tenant_tax_id,omitempty"`
	TenantPhone   string    `json:"tenant_phone,omitempty"`
	TenantAddress string    `json:"tenant_address,omitempty"`
	CashierName   string    `json:"cashier_name"`
	RegisterNo    string    `json:"register_no"`
	SessionDate   time.Time `json:"session_date"`
}

type ReceiptLineResponse struct {
	LineNo      int    `json:"line_no"`
	ProductName string `json:"product_name"`
	ProductCode string `json:"product_code,omitempty"`
	Barcode     string `json:"barcode,omitempty"`
	Unit        string `json:"unit"`
	Quantity    string `json:"quantity"`
	UnitPrice   string `json:"unit_price"`
	Discount    string `json:"discount"`
	TaxAmount   string `json:"tax_amount"`
	LineTotal   string `json:"line_total"`
}

type ReceiptPaymentResponse struct {
	Method string `json:"method"`
	Amount string `json:"amount"`
	Detail string `json:"detail,omitempty"`
}

type ReceiptResponse struct {
	Header         ReceiptHeaderResponse    `json:"header"`
	SaleID         uuid.UUID                `json:"sale_id"`
	SaleNumber     string                   `json:"sale_number"`
	DocumentNumber int                      `json:"document_number"`
	JournalEntryID *uuid.UUID               `json:"journal_entry_id,omitempty"`
	CustomerName   string                   `json:"customer_name"`
	IssuedAt       time.Time                `json:"issued_at"`
	Lines          []ReceiptLineResponse    `json:"lines"`
	Subtotal       string                   `json:"subtotal"`
	LineDiscount   string                   `json:"line_discount"`
	GlobalDiscount string                   `json:"global_discount"`
	TaxAmount      string                   `json:"tax_amount"`
	GrandTotal     string                   `json:"grand_total"`
	Payments       []ReceiptPaymentResponse `json:"payments"`
	PaidAmount     string                   `json:"paid_amount"`
	ChangeAmount   string                   `json:"change_amount"`
	Notes          string                   `json:"notes,omitempty"`
}

func ConvertReceipt(r *domain.Receipt) ReceiptResponse {
	resp := ReceiptResponse{
		Header: ReceiptHeaderResponse{
			TenantName:    r.Header.TenantName,
			TenantTaxID:   r.Header.TenantTaxID,
			TenantPhone:   r.Header.TenantPhone,
			TenantAddress: r.Header.TenantAddress,
			CashierName:   r.Header.CashierName,
			RegisterNo:    r.Header.RegisterNo,
			SessionDate:   r.Header.SessionDate,
		},
		SaleID:         r.SaleID,
		SaleNumber:     r.SaleNumber,
		DocumentNumber: r.DocumentNumber,
		JournalEntryID: r.JournalEntryID,
		CustomerName:   r.CustomerName,
		IssuedAt:       r.IssuedAt,
		Subtotal:       r.Subtotal.StringFixed(0),
		LineDiscount:   r.LineDiscount.StringFixed(0),
		GlobalDiscount: r.GlobalDiscount.StringFixed(0),
		TaxAmount:      r.TaxAmount.StringFixed(0),
		GrandTotal:     r.GrandTotal.StringFixed(0),
		PaidAmount:     r.PaidAmount.StringFixed(0),
		ChangeAmount:   r.ChangeAmount.StringFixed(0),
		Notes:          r.Notes,
	}
	resp.Lines = make([]ReceiptLineResponse, 0, len(r.Lines))
	for _, l := range r.Lines {
		resp.Lines = append(resp.Lines, ReceiptLineResponse{
			LineNo:      l.LineNo,
			ProductName: l.ProductName,
			ProductCode: l.ProductCode,
			Barcode:     l.Barcode,
			Unit:        l.Unit,
			Quantity:    l.Quantity.StringFixed(2),
			UnitPrice:   l.UnitPrice.StringFixed(0),
			Discount:    l.Discount.StringFixed(0),
			TaxAmount:   l.TaxAmount.StringFixed(0),
			LineTotal:   l.LineTotal.StringFixed(0),
		})
	}
	resp.Payments = make([]ReceiptPaymentResponse, 0, len(r.Payments))
	for _, p := range r.Payments {
		resp.Payments = append(resp.Payments, ReceiptPaymentResponse{
			Method: string(p.Method),
			Amount: p.Amount.StringFixed(0),
			Detail: p.Detail,
		})
	}
	return resp
}

// ════════════════════════════════════════════════════════════════════
// Online Storefront DTOs (Phase D)
// ════════════════════════════════════════════════════════════════════

// ─── Storefront info (public — صفحه‌ی اصلی فروشگاه) ───────────────
type StorefrontInfoResponse struct {
	TenantID        uuid.UUID `json:"tenant_id"`
	DisplayName     string    `json:"display_name"`
	Tagline         string    `json:"tagline,omitempty"`
	Description     string    `json:"description,omitempty"`
	LogoURL         string    `json:"logo_url,omitempty"`
	CoverURL        string    `json:"cover_url,omitempty"`
	ThemeColor      string    `json:"theme_color"`
	ContactPhone    string    `json:"contact_phone,omitempty"`
	ContactEmail    string    `json:"contact_email,omitempty"`
	Address         string    `json:"address,omitempty"`
	InstagramHandle string    `json:"instagram_handle,omitempty"`
	TelegramHandle  string    `json:"telegram_handle,omitempty"`
	CurrencyLabel   string    `json:"currency_label"`
	MinOrderAmount  string    `json:"min_order_amount"`
	DeliveryNote    string    `json:"delivery_note,omitempty"`
	CashOnDelivery  bool      `json:"cash_on_delivery"`
	OnlinePayment   bool      `json:"online_payment"`
	MetaTitle       string    `json:"meta_title,omitempty"`
	MetaDescription string    `json:"meta_description,omitempty"`
}

func ConvertStorefrontInfo(s *domain.StorefrontSettings, tenantID uuid.UUID) StorefrontInfoResponse {
	name := s.DisplayName
	if name == "" {
		name = "فروشگاه"
	}
	return StorefrontInfoResponse{
		TenantID:        tenantID,
		DisplayName:     name,
		Tagline:         s.Tagline,
		Description:     s.Description,
		LogoURL:         s.LogoURL,
		CoverURL:        s.CoverURL,
		ThemeColor:      s.ThemeColor,
		ContactPhone:    s.ContactPhone,
		ContactEmail:    s.ContactEmail,
		Address:         s.Address,
		InstagramHandle: s.InstagramHandle,
		TelegramHandle:  s.TelegramHandle,
		CurrencyLabel:   s.CurrencyLabel,
		MinOrderAmount:  s.MinOrderAmount.StringFixed(0),
		DeliveryNote:    s.DeliveryNote,
		CashOnDelivery:  s.CashOnDelivery,
		OnlinePayment:   s.OnlinePayment,
		MetaTitle:       s.MetaTitle,
		MetaDescription: s.MetaDescription,
	}
}

// ─── Storefront settings (admin) ──────────────────────────────────
type StorefrontSettingsResponse struct {
	TenantID            uuid.UUID                         `json:"tenant_id"`
	IsEnabled           bool                              `json:"is_enabled"`
	DisplayName         string                            `json:"display_name"`
	Tagline             string                            `json:"tagline"`
	Description         string                            `json:"description"`
	LogoURL             string                            `json:"logo_url"`
	CoverURL            string                            `json:"cover_url"`
	ThemeColor          string                            `json:"theme_color"`
	TemplateKey         string                            `json:"template_key"`
	ContactPhone        string                            `json:"contact_phone"`
	ContactEmail        string                            `json:"contact_email"`
	Address             string                            `json:"address"`
	InstagramHandle     string                            `json:"instagram_handle"`
	TelegramHandle      string                            `json:"telegram_handle"`
	CurrencyLabel       string                            `json:"currency_label"`
	MinOrderAmount      string                            `json:"min_order_amount"`
	AllowGuestCheckout  bool                              `json:"allow_guest_checkout"`
	DeliveryNote        string                            `json:"delivery_note"`
	CashOnDelivery      bool                              `json:"cash_on_delivery"`
	OnlinePayment       bool                              `json:"online_payment"`
	MetaTitle           string                            `json:"meta_title"`
	MetaDescription     string                            `json:"meta_description"`
	NavigationItems     []domain.StorefrontNavigationItem `json:"navigation_items"`
	FooterText          string                            `json:"footer_text"`
	ShowContactInFooter bool                              `json:"show_contact_in_footer"`
	SEOIndexable        bool                              `json:"seo_indexable"`
}

func ConvertStorefrontSettings(s *domain.StorefrontSettings) StorefrontSettingsResponse {
	return StorefrontSettingsResponse{
		TenantID:            s.TenantID,
		IsEnabled:           s.IsEnabled,
		DisplayName:         s.DisplayName,
		Tagline:             s.Tagline,
		Description:         s.Description,
		LogoURL:             s.LogoURL,
		CoverURL:            s.CoverURL,
		ThemeColor:          s.ThemeColor,
		TemplateKey:         s.TemplateKey,
		ContactPhone:        s.ContactPhone,
		ContactEmail:        s.ContactEmail,
		Address:             s.Address,
		InstagramHandle:     s.InstagramHandle,
		TelegramHandle:      s.TelegramHandle,
		CurrencyLabel:       s.CurrencyLabel,
		MinOrderAmount:      s.MinOrderAmount.StringFixed(0),
		AllowGuestCheckout:  s.AllowGuestCheckout,
		DeliveryNote:        s.DeliveryNote,
		CashOnDelivery:      s.CashOnDelivery,
		OnlinePayment:       s.OnlinePayment,
		MetaTitle:           s.MetaTitle,
		MetaDescription:     s.MetaDescription,
		NavigationItems:     s.NavigationItems,
		FooterText:          s.FooterText,
		ShowContactInFooter: s.ShowContactInFooter,
		SEOIndexable:        s.SEOIndexable,
	}
}

type UpdateStorefrontSettingsRequest struct {
	IsEnabled           bool                               `json:"is_enabled"`
	DisplayName         string                             `json:"display_name"`
	Tagline             string                             `json:"tagline"`
	Description         string                             `json:"description"`
	LogoURL             string                             `json:"logo_url"`
	CoverURL            string                             `json:"cover_url"`
	ThemeColor          string                             `json:"theme_color"`
	TemplateKey         *string                            `json:"template_key"`
	ContactPhone        string                             `json:"contact_phone"`
	ContactEmail        string                             `json:"contact_email"`
	Address             string                             `json:"address"`
	InstagramHandle     string                             `json:"instagram_handle"`
	TelegramHandle      string                             `json:"telegram_handle"`
	CurrencyLabel       string                             `json:"currency_label"`
	MinOrderAmount      string                             `json:"min_order_amount"`
	AllowGuestCheckout  bool                               `json:"allow_guest_checkout"`
	DeliveryNote        string                             `json:"delivery_note"`
	CashOnDelivery      bool                               `json:"cash_on_delivery"`
	OnlinePayment       bool                               `json:"online_payment"`
	MetaTitle           string                             `json:"meta_title"`
	MetaDescription     string                             `json:"meta_description"`
	NavigationItems     *[]domain.StorefrontNavigationItem `json:"navigation_items"`
	FooterText          *string                            `json:"footer_text"`
	ShowContactInFooter *bool                              `json:"show_contact_in_footer"`
	SEOIndexable        *bool                              `json:"seo_indexable"`
}

// ─── Public product (catalog) ─────────────────────────────────────
type PublicProductResponse struct {
	ProductID    uuid.UUID  `json:"product_id"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	ShortDesc    string     `json:"short_desc,omitempty"`
	Description  string     `json:"description,omitempty"`
	Price        string     `json:"price"`
	ImageURL     string     `json:"image_url,omitempty"`
	GalleryURLs  []string   `json:"gallery_urls,omitempty"`
	Stock        string     `json:"stock"`
	InStock      bool       `json:"in_stock"`
	IsFeatured   bool       `json:"is_featured"`
	BaseUnit     string     `json:"base_unit"`
	TaxRate      string     `json:"tax_rate"`
	CategoryID   *uuid.UUID `json:"category_id,omitempty"`
	CategoryName string     `json:"category_name,omitempty"`
	// واریانت
	HasVariants  bool                    `json:"has_variants"`
	VariantLabel string                  `json:"variant_label,omitempty"`
	VariantAttrs map[string]string       `json:"variant_attrs,omitempty"`
	Variants     []PublicProductResponse `json:"variants,omitempty"`
	// محصول پارامتری
	PricingMode      string `json:"pricing_mode"`
	BasePrice        string `json:"base_price"`
	PricingUnitLabel string `json:"pricing_unit_label,omitempty"`
	Options          any    `json:"options,omitempty"`
}

func ConvertPublicProduct(p *domain.PublicProduct) PublicProductResponse {
	return PublicProductResponse{
		ProductID:    p.ProductID,
		Code:         p.Code,
		Name:         p.Name,
		ShortDesc:    p.ShortDesc,
		Description:  p.Description,
		Price:        p.Price.StringFixed(0),
		ImageURL:     p.ImageURL,
		GalleryURLs:  p.GalleryURLs,
		Stock:        p.Stock.StringFixed(2),
		InStock:      p.InStock,
		IsFeatured:   p.IsFeatured,
		BaseUnit:     p.BaseUnit,
		TaxRate:      p.TaxRate.StringFixed(2),
		CategoryID:   p.CategoryID,
		CategoryName: p.CategoryName,
		PricingMode:  p.PricingMode, BasePrice: p.BasePrice.StringFixed(0), PricingUnitLabel: p.PricingUnitLabel,
		Options:      convertPublicOptions(p.Options),
		HasVariants:  p.HasVariants,
		VariantLabel: p.VariantLabel,
		VariantAttrs: p.VariantAttrs,
		Variants: func() []PublicProductResponse {
			if len(p.Variants) == 0 {
				return nil
			}
			out := make([]PublicProductResponse, 0, len(p.Variants))
			for _, v := range p.Variants {
				out = append(out, ConvertPublicProduct(v))
			}
			return out
		}(),
	}
}

// ─── Order — create + read ────────────────────────────────────────
type CreateOrderRequest struct {
	CustomerName       string               `json:"customer_name"        validate:"required,min=2,max=200"`
	CustomerPhone      string               `json:"customer_phone"       validate:"required,min=8,max=20"`
	CustomerEmail      string               `json:"customer_email,omitempty"`
	ShippingAddress    string               `json:"shipping_address"     validate:"required,min=5,max=500"`
	ShippingCity       string               `json:"shipping_city,omitempty"`
	ShippingProvince   string               `json:"shipping_province,omitempty"`
	ShippingPostalCode string               `json:"shipping_postal_code,omitempty"`
	CustomerNote       string               `json:"customer_note,omitempty"`
	PaymentMethod      string               `json:"payment_method"       validate:"required,oneof=cod online_gateway card_to_card manual"`
	ShippingMethodID   string               `json:"shipping_method_id,omitempty"`
	CouponCode         string               `json:"coupon_code,omitempty"`
	Items              []CreateOrderItemDTO `json:"items"  validate:"required,min=1,dive"`
}

type CreateOrderItemDTO struct {
	ProductID uuid.UUID `json:"product_id" validate:"required"`
	Quantity  string    `json:"quantity"   validate:"required"`
	// محصول پارامتری (بنر با ابعاد، افزودنی‌ها)
	Selections []OrderSelectionDTO `json:"selections,omitempty"`
}

type OrderSelectionDTO struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Num   string `json:"num"`
}

type OrderListItemResponse struct {
	ID            uuid.UUID `json:"id"`
	OrderNumber   string    `json:"order_number"`
	Status        string    `json:"status"`
	CustomerName  string    `json:"customer_name"`
	CustomerPhone string    `json:"customer_phone"`
	TotalAmount   string    `json:"total_amount"`
	PaymentMethod string    `json:"payment_method,omitempty"`
	PlacedAt      time.Time `json:"placed_at"`
}

type OrderLineResponse struct {
	LineNo      int       `json:"line_no"`
	ProductID   uuid.UUID `json:"product_id"`
	ProductName string    `json:"product_name"`
	ProductCode string    `json:"product_code,omitempty"`
	UnitLabel   string    `json:"unit_label,omitempty"`
	Quantity    string    `json:"quantity"`
	UnitPrice   string    `json:"unit_price"`
	DiscountAmt string    `json:"discount_amount"`
	TaxRate     string    `json:"tax_rate"`
	LineTotal   string    `json:"line_total"`
}

type OrderDetailResponse struct {
	OrderListItemResponse
	CustomerEmail      string              `json:"customer_email,omitempty"`
	ShippingAddress    string              `json:"shipping_address"`
	ShippingCity       string              `json:"shipping_city,omitempty"`
	ShippingProvince   string              `json:"shipping_province,omitempty"`
	ShippingPostalCode string              `json:"shipping_postal_code,omitempty"`
	CustomerNote       string              `json:"customer_note,omitempty"`
	Subtotal           string              `json:"subtotal"`
	DiscountAmount     string              `json:"discount_amount"`
	TaxAmount          string              `json:"tax_amount"`
	ShippingAmount     string              `json:"shipping_amount"`
	PaymentReference   string              `json:"payment_reference,omitempty"`
	PaidAt             *time.Time          `json:"paid_at,omitempty"`
	ConfirmedAt        *time.Time          `json:"confirmed_at,omitempty"`
	ShippedAt          *time.Time          `json:"shipped_at,omitempty"`
	DeliveredAt        *time.Time          `json:"delivered_at,omitempty"`
	CancelledAt        *time.Time          `json:"cancelled_at,omitempty"`
	CancelledReason    string              `json:"cancelled_reason,omitempty"`
	Lines              []OrderLineResponse `json:"lines"`
}

func ConvertOrderListItem(o *domain.CustomerOrder) OrderListItemResponse {
	method := ""
	if o.PaymentMethod != nil {
		method = string(*o.PaymentMethod)
	}
	return OrderListItemResponse{
		ID:            o.ID,
		OrderNumber:   o.OrderNumber,
		Status:        string(o.Status),
		CustomerName:  o.CustomerName,
		CustomerPhone: o.CustomerPhone,
		TotalAmount:   o.TotalAmount.StringFixed(0),
		PaymentMethod: method,
		PlacedAt:      o.PlacedAt,
	}
}

func ConvertOrderDetail(o *domain.CustomerOrder) OrderDetailResponse {
	resp := OrderDetailResponse{
		OrderListItemResponse: ConvertOrderListItem(o),
		CustomerEmail:         o.CustomerEmail,
		ShippingAddress:       o.ShippingAddress,
		ShippingCity:          o.ShippingCity,
		ShippingProvince:      o.ShippingProvince,
		ShippingPostalCode:    o.ShippingPostalCode,
		CustomerNote:          o.CustomerNote,
		Subtotal:              o.Subtotal.StringFixed(0),
		DiscountAmount:        o.DiscountAmount.StringFixed(0),
		TaxAmount:             o.TaxAmount.StringFixed(0),
		ShippingAmount:        o.ShippingAmount.StringFixed(0),
		PaymentReference:      o.PaymentReference,
		PaidAt:                o.PaidAt,
		ConfirmedAt:           o.ConfirmedAt,
		ShippedAt:             o.ShippedAt,
		DeliveredAt:           o.DeliveredAt,
		CancelledAt:           o.CancelledAt,
		CancelledReason:       o.CancelledReason,
		Lines:                 make([]OrderLineResponse, 0, len(o.Lines)),
	}
	for _, l := range o.Lines {
		resp.Lines = append(resp.Lines, OrderLineResponse{
			LineNo:      l.LineNo,
			ProductID:   l.ProductID,
			ProductName: l.ProductName,
			ProductCode: l.ProductCode,
			UnitLabel:   l.UnitLabel,
			Quantity:    l.Quantity.StringFixed(2),
			UnitPrice:   l.UnitPrice.StringFixed(0),
			DiscountAmt: l.DiscountAmount.StringFixed(0),
			TaxRate:     l.TaxRate.StringFixed(2),
			LineTotal:   l.LineTotal.StringFixed(0),
		})
	}
	return resp
}

type UpdateOrderStatusRequest struct {
	Status          string `json:"status" validate:"required,oneof=pending_payment paid preparing shipped delivered cancelled refunded"`
	Reason          string `json:"reason,omitempty"`
	TrackingCode    string `json:"tracking_code,omitempty"`
	TrackingCarrier string `json:"tracking_carrier,omitempty"`
}

// convertPublicOptions — گزینه‌های محصول پارامتری برای سایت (بدون فیلدهای داخلی)
func convertPublicOptions(v any) any {
	opts, ok := v.([]*invdomain.ProductOption)
	if !ok || len(opts) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(opts))
	for _, o := range opts {
		vals := make([]map[string]any, 0, len(o.Values))
		for _, x := range o.Values {
			if !x.IsActive {
				continue
			}
			vals = append(vals, map[string]any{"value": x.Value, "price_delta": x.PriceDelta.StringFixed(0), "delta_mode": string(x.DeltaMode)})
		}
		m := map[string]any{
			"key": o.Key, "label": o.Label, "kind": string(o.Kind), "role": string(o.Role), "is_required": o.IsRequired,
			"unit_label": o.UnitLabel, "addon_price": o.AddonPrice.StringFixed(0), "addon_price_mode": string(o.AddonPriceMode), "values": vals,
		}
		if o.MinValue != nil {
			m["min_value"] = o.MinValue.String()
		}
		if o.MaxValue != nil {
			m["max_value"] = o.MaxValue.String()
		}
		if o.DefaultValue != nil {
			m["default_value"] = o.DefaultValue.String()
		}
		out = append(out, m)
	}
	return out
}
