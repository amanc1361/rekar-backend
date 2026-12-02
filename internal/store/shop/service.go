// Package shop — فروشگاه آنلاین روی ساختار جدید فروشگاه (docs/pos-rebuild.md فاز ۲).
// کاتالوگ بر پایه‌ی گونه‌ی کالا؛ سفارش پرداخت‌شده = فاکتور فروش استاندارد + قبض دریافت خزانه‌داری (مثل صندوق).
package shop

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	storereturns "github.com/saas-accounting/backend/internal/store/returns"
	"github.com/saas-accounting/backend/pkg/storage"
)

type Service struct {
	db       *pgxpool.Pool
	resolver txtResolver
	secrets  *webhookSecretBox
	files    storage.Storage
	// انجام سفارش (orders.go): فاکتور فروش، قبض دریافت، طرف حساب
	sales     SaleCreator
	receipt   ReceiptFunc
	party     PartyFunc
	returns   *storereturns.Manager
	refund    RefundFunc
	messenger CustomerMessenger
	otp       OTPSender // کد تأیید موبایل برای پرداخت در محل (otp.go)
}

func (s *Service) SetStorage(files storage.Storage) { s.files = files }

func NewService(db *pgxpool.Pool, masterSecrets ...string) *Service {
	svc := &Service{db: db, resolver: net.DefaultResolver}
	if len(masterSecrets) > 0 && masterSecrets[0] != "" {
		svc.secrets = newWebhookSecretBox(masterSecrets[0])
	}
	return svc
}

func rule(code, msg string) error { return apperror.New(code, msg, 422) }

var errShopNotFound = apperror.New("SHOP_NOT_FOUND", "فروشگاه یافت نشد یا فعال نیست", 404)

// ── تنظیمات تجاری فروشگاه ───────────────────────────────────────────

type Settings struct {
	Enabled             bool             `json:"enabled"`
	DisplayName         string           `json:"display_name"`
	WarehouseID         *uuid.UUID       `json:"warehouse_id"`
	PriceListID         *uuid.UUID       `json:"price_list_id"`        // خالی = فهرست قیمت پیش‌فرض
	BankAccountID       *uuid.UUID       `json:"bank_account_id"`      // دریافت پرداخت آنلاین
	CODCashAccountID    *uuid.UUID       `json:"cod_cash_account_id"`  // دریافت پرداخت در محل
	OrderExpiryMinutes  int              `json:"order_expiry_minutes"` // مهلت پرداخت سفارش آنلاین
	CashOnDelivery      bool             `json:"cash_on_delivery"`
	OnlinePayment       bool             `json:"online_payment"`
	AutoListProducts    bool             `json:"auto_list_products"`
	TemplateKey         string           `json:"template_key"`
	ThemeColor          string           `json:"theme_color"`
	LogoURL             string           `json:"logo_url"`
	CoverURL            string           `json:"cover_url"`
	Tagline             string           `json:"tagline"`
	Description         string           `json:"description"`
	ContactPhone        string           `json:"contact_phone"`
	ContactEmail        string           `json:"contact_email"`
	Address             string           `json:"address"`
	InstagramHandle     string           `json:"instagram_handle"`
	TelegramHandle      string           `json:"telegram_handle"`
	MetaTitle           string           `json:"meta_title"`
	MetaDescription     string           `json:"meta_description"`
	NavigationItems     []NavigationItem `json:"navigation_items"`
	FooterText          string           `json:"footer_text"`
	ShowContactInFooter bool             `json:"show_contact_in_footer"`
	SEOIndexable        bool             `json:"seo_indexable"`
}

type NavigationItem struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

func (s *Service) Settings(ctx context.Context, tenantID uuid.UUID) (*Settings, error) {
	x := &Settings{OrderExpiryMinutes: 60}
	var navigationJSON []byte
	err := s.db.QueryRow(ctx, `SELECT is_enabled, COALESCE(display_name, ''), warehouse_id, price_list_id, bank_account_id, cod_cash_account_id,
	        order_expiry_minutes, COALESCE(cash_on_delivery, false), COALESCE(online_payment, false), auto_list_products,
	        COALESCE(template_key, 'classic'), COALESCE(theme_color, '#15803d'), COALESCE(logo_url, ''), COALESCE(cover_url, ''), COALESCE(tagline, ''),
	        COALESCE(description, ''), COALESCE(contact_phone, ''), COALESCE(contact_email, ''), COALESCE(address, ''),
	        COALESCE(instagram_handle, ''), COALESCE(telegram_handle, ''), COALESCE(meta_title, ''), COALESCE(meta_description, ''),
	        COALESCE(navigation_items, '[]'::jsonb), COALESCE(footer_text, ''), show_contact_in_footer, seo_indexable
	      FROM storefront_settings WHERE tenant_id = $1`, tenantID).
		Scan(&x.Enabled, &x.DisplayName, &x.WarehouseID, &x.PriceListID, &x.BankAccountID, &x.CODCashAccountID, &x.OrderExpiryMinutes, &x.CashOnDelivery, &x.OnlinePayment, &x.AutoListProducts,
			&x.TemplateKey, &x.ThemeColor, &x.LogoURL, &x.CoverURL, &x.Tagline, &x.Description, &x.ContactPhone, &x.ContactEmail, &x.Address,
			&x.InstagramHandle, &x.TelegramHandle, &x.MetaTitle, &x.MetaDescription, &navigationJSON, &x.FooterText, &x.ShowContactInFooter, &x.SEOIndexable)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if len(navigationJSON) > 0 {
		if err := json.Unmarshal(navigationJSON, &x.NavigationItems); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	return x, nil
}

type SettingsInput struct {
	WarehouseID        *uuid.UUID `json:"warehouse_id"`
	PriceListID        *uuid.UUID `json:"price_list_id"`
	BankAccountID      *uuid.UUID `json:"bank_account_id"`
	CODCashAccountID   *uuid.UUID `json:"cod_cash_account_id"`
	OrderExpiryMinutes int        `json:"order_expiry_minutes"`
	AutoListProducts   *bool      `json:"auto_list_products"`
}

func (s *Service) exists(ctx context.Context, sql string, args ...any) bool {
	var ok bool
	_ = s.db.QueryRow(ctx, sql, args...).Scan(&ok)
	return ok
}

// SaveSettings — تنظیمات تجاری (انبار، فهرست قیمت، حساب‌ها، مهلت پرداخت)؛ همه از همین شرکت و نوع درست
func (s *Service) SaveSettings(ctx context.Context, tenantID uuid.UUID, in SettingsInput) (*Settings, error) {
	if in.WarehouseID != nil && !s.exists(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2)`, *in.WarehouseID, tenantID) {
		return nil, rule("SHOP_WAREHOUSE", "انبار فروشگاه نامعتبر است")
	}
	if in.PriceListID != nil && !s.exists(ctx, `SELECT EXISTS (SELECT 1 FROM price_lists WHERE id = $1 AND tenant_id = $2 AND is_active)`, *in.PriceListID, tenantID) {
		return nil, rule("SHOP_PRICE_LIST", "فهرست قیمت فروشگاه نامعتبر است")
	}
	if in.BankAccountID != nil && !s.exists(ctx, `SELECT EXISTS (SELECT 1 FROM cash_accounts WHERE id = $1 AND tenant_id = $2 AND kind = 'bank' AND is_active)`, *in.BankAccountID, tenantID) {
		return nil, rule("SHOP_BANK_ACCOUNT", "حساب دریافت پرداخت آنلاین باید یک حساب بانکی فعال خزانه‌داری باشد")
	}
	if in.CODCashAccountID != nil && !s.exists(ctx, `SELECT EXISTS (SELECT 1 FROM cash_accounts WHERE id = $1 AND tenant_id = $2 AND is_active)`, *in.CODCashAccountID, tenantID) {
		return nil, rule("SHOP_COD_ACCOUNT", "حساب دریافت پرداخت در محل نامعتبر است")
	}
	if in.OrderExpiryMinutes <= 0 {
		in.OrderExpiryMinutes = 60
	}
	if in.OrderExpiryMinutes > 7*24*60 {
		return nil, rule("SHOP_EXPIRY", "مهلت پرداخت سفارش حداکثر ۷ روز است")
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO storefront_settings (tenant_id, warehouse_id, price_list_id, bank_account_id, cod_cash_account_id, order_expiry_minutes, auto_list_products)
	      VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7, FALSE))
	      ON CONFLICT (tenant_id) DO UPDATE SET warehouse_id = $2, price_list_id = $3, bank_account_id = $4, cod_cash_account_id = $5,
	        order_expiry_minutes = $6, auto_list_products = COALESCE($7, storefront_settings.auto_list_products), updated_at = NOW()`,
		tenantID, in.WarehouseID, in.PriceListID, in.BankAccountID, in.CODCashAccountID, in.OrderExpiryMinutes, in.AutoListProducts); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.Settings(ctx, tenantID)
}

// shopTenant — شرکت فروشگاه از زیردامنه؛ فقط فروشگاه فعال با انبار تعریف‌شده
func (s *Service) shopTenant(ctx context.Context, subdomain string) (uuid.UUID, *Settings, error) {
	var id uuid.UUID
	err := s.db.QueryRow(ctx, `SELECT t.id FROM tenants t JOIN storefront_settings ss ON ss.tenant_id = t.id
	      WHERE lower(t.subdomain) = lower($1) AND ss.is_enabled AND t.is_active`, strings.TrimSpace(subdomain)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil, errShopNotFound
	}
	if err != nil {
		return uuid.Nil, nil, apperror.ErrInternal.Wrap(err)
	}
	st, err := s.Settings(ctx, id)
	if err != nil {
		return uuid.Nil, nil, err
	}
	if st.WarehouseID == nil {
		return uuid.Nil, nil, apperror.New("SHOP_NOT_READY", "فروشگاه هنوز آماده‌ی فروش نیست", 503)
	}
	return id, st, nil
}

// ── کاتالوگ عمومی ──────────────────────────────────────────────────

// availableSQL — موجودی قابل فروش یک گونه = موجودی انبار فروشگاه − رزرو سفارش‌های باز فاکتورنشده ($w = انبار)
const availableSQL = `GREATEST(COALESCE((SELECT SUM(si.quantity) FROM stock_items si WHERE si.variant_id = v.id AND si.warehouse_id = %s), 0)
	- COALESCE((SELECT SUM(ol.quantity) FROM shop_order_lines ol JOIN shop_orders o ON o.id = ol.order_id
	     WHERE ol.variant_id = v.id AND o.invoice_id IS NULL AND o.status IN ('pending_payment', 'paid', 'processing')
	       AND (o.status <> 'pending_payment' OR o.expires_at IS NULL OR o.expires_at > NOW())), 0), 0)`

// priceSQL — قیمت گونه در فهرست قیمت فروشگاه (یا پیش‌فرض) در واحد اصلی ($pl = فهرست قیمت یا NULL)
const priceSQL = `(SELECT vp.price FROM product_variant_prices vp JOIN price_lists pl ON pl.id = vp.price_list_id AND pl.is_active
	   AND ((%s::uuid IS NULL AND pl.is_default) OR pl.id = %s::uuid)
	   LEFT JOIN product_units pu ON pu.id = vp.product_unit_id
	 WHERE vp.variant_id = v.id AND vp.is_active AND (pu.id IS NULL OR pu.is_base)
	   AND (vp.start_date IS NULL OR vp.start_date <= CURRENT_DATE) AND (vp.end_date IS NULL OR vp.end_date >= CURRENT_DATE)
	 ORDER BY vp.start_date DESC NULLS LAST LIMIT 1)`

type ShopInfo struct {
	Name                string           `json:"name"`
	CashOnDelivery      bool             `json:"cash_on_delivery"`
	OnlinePayment       bool             `json:"online_payment"`
	TemplateKey         string           `json:"template_key"`
	ThemeColor          string           `json:"theme_color"`
	LogoURL             string           `json:"logo_url"`
	CoverURL            string           `json:"cover_url"`
	Tagline             string           `json:"tagline"`
	Description         string           `json:"description"`
	ContactPhone        string           `json:"contact_phone"`
	ContactEmail        string           `json:"contact_email"`
	Address             string           `json:"address"`
	InstagramHandle     string           `json:"instagram_handle"`
	TelegramHandle      string           `json:"telegram_handle"`
	MetaTitle           string           `json:"meta_title"`
	MetaDescription     string           `json:"meta_description"`
	NavigationItems     []NavigationItem `json:"navigation_items"`
	FooterText          string           `json:"footer_text"`
	ShowContactInFooter bool             `json:"show_contact_in_footer"`
	SEOIndexable        bool             `json:"seo_indexable"`
	Template            *TemplatePackage `json:"template,omitempty"`
	Modules             []ModulePackage  `json:"modules"`
}

type ProductCard struct {
	ID          uuid.UUID        `json:"id"`
	Code        string           `json:"code"`
	Title       string           `json:"title"`
	ShortDesc   string           `json:"short_desc"`
	Category    string           `json:"category"`
	Image       string           `json:"image"`
	MinPrice    *decimal.Decimal `json:"min_price"`
	Available   decimal.Decimal  `json:"available"`
	IsFeatured  bool             `json:"is_featured"`
	VariantsNum int              `json:"variants"`
}

type CatalogQuery struct {
	Q               string
	CategoryID      *uuid.UUID
	Page            int
	Limit           int
	Featured        bool
	MinPrice        *decimal.Decimal
	MaxPrice        *decimal.Decimal
	InStock         bool
	Brand           string
	Sort            string
	AttributeValues []uuid.UUID
}

type PublicCategory struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Products int       `json:"products"`
}

type SitemapEntry struct {
	Kind      string    `json:"kind"`
	ID        string    `json:"id,omitempty"`
	Slug      string    `json:"slug,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Sitemap returns only public identifiers and timestamps, avoiding the costly
// stock and pricing calculations required by the full catalog endpoint.
func (s *Service) Sitemap(ctx context.Context, subdomain string) ([]SitemapEntry, error) {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `
		SELECT 'product', p.id::text, '', COALESCE(GREATEST(p.updated_at, ps.updated_at), p.updated_at)
		FROM products p
		LEFT JOIN product_storefront ps ON ps.product_id=p.id AND ps.tenant_id=p.tenant_id
		WHERE p.tenant_id=$1 AND p.is_active
		  AND COALESCE(ps.is_listed, (SELECT auto_list_products FROM storefront_settings WHERE tenant_id=$1), FALSE)
		UNION ALL
		SELECT 'page', '', sp.slug, sp.updated_at
		FROM storefront_pages sp
		WHERE sp.tenant_id=$1 AND sp.is_published
		ORDER BY 1, 2, 3`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	entries := make([]SitemapEntry, 0)
	for rows.Next() {
		var entry SitemapEntry
		if err := rows.Scan(&entry.Kind, &entry.ID, &entry.Slug, &entry.UpdatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Service) Categories(ctx context.Context, subdomain string) ([]PublicCategory, error) {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	return s.categoriesForTenant(ctx, tenantID)
}

func (s *Service) categoriesForTenant(ctx context.Context, tenantID uuid.UUID) ([]PublicCategory, error) {
	rows, err := s.db.Query(ctx, `SELECT c.id, c.name, COUNT(p.id)
		FROM product_categories c
		JOIN products p ON p.category_id=c.id AND p.tenant_id=c.tenant_id AND p.is_active
		LEFT JOIN product_storefront ps ON ps.product_id=p.id AND ps.tenant_id=p.tenant_id
		WHERE c.tenant_id=$1 AND c.is_active
		  AND COALESCE(ps.is_listed, (SELECT auto_list_products FROM storefront_settings WHERE tenant_id=$1), FALSE)
		GROUP BY c.id, c.name
		ORDER BY c.name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]PublicCategory, 0)
	for rows.Next() {
		var category PublicCategory
		if err := rows.Scan(&category.ID, &category.Name, &category.Products); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, category)
	}
	return out, rows.Err()
}

func (s *Service) Info(ctx context.Context, subdomain string) (*ShopInfo, error) {
	tenantID, st, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	info := &ShopInfo{
		Name: st.DisplayName, CashOnDelivery: st.CashOnDelivery, OnlinePayment: st.OnlinePayment,
		TemplateKey: st.TemplateKey, ThemeColor: st.ThemeColor, LogoURL: st.LogoURL, CoverURL: st.CoverURL, Tagline: st.Tagline,
		Description: st.Description, ContactPhone: st.ContactPhone, ContactEmail: st.ContactEmail, Address: st.Address,
		InstagramHandle: st.InstagramHandle, TelegramHandle: st.TelegramHandle, MetaTitle: st.MetaTitle, MetaDescription: st.MetaDescription,
		NavigationItems: st.NavigationItems, FooterText: st.FooterText, ShowContactInFooter: st.ShowContactInFooter, SEOIndexable: st.SEOIndexable,
	}
	template, templateErr := s.templateByKey(ctx, tenantID, st.TemplateKey)
	if templateErr != nil && st.TemplateKey != "classic" {
		template, templateErr = s.templateByKey(ctx, tenantID, "classic")
	}
	if templateErr == nil {
		info.Template = &template.Package
	}
	if modules, moduleErr := s.publicModules(ctx, tenantID); moduleErr == nil {
		info.Modules = modules
	} else {
		info.Modules = []ModulePackage{}
	}
	return info, nil
}

// Catalog — کالاهای فهرست‌شده: ویژه‌ها اول؛ کمترین قیمت گونه‌ها؛ موجودی قابل فروش جمع گونه‌ها
func (s *Service) Catalog(ctx context.Context, subdomain string, q CatalogQuery) ([]*ProductCard, int, error) {
	tenantID, st, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, 0, err
	}
	return s.catalogForTenant(ctx, tenantID, st, q)
}

func (s *Service) catalogForTenant(ctx context.Context, tenantID uuid.UUID, st *Settings, q CatalogQuery) ([]*ProductCard, int, error) {
	if q.Limit <= 0 || q.Limit > 60 {
		q.Limit = 24
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.Page > 10000 {
		return nil, 0, rule("CATALOG_PAGE", "شماره صفحه معتبر نیست")
	}
	avail := strings.ReplaceAll(availableSQL, "%s", "$2")
	price := strings.ReplaceAll(priceSQL, "%s", "$3")
	matchingVariant := ` AND (cardinality($8::uuid[])=0 OR (SELECT COUNT(DISTINCT av.attribute_id) FROM product_variant_attribute_values av WHERE av.variant_id=v.id AND av.value_id=ANY($8::uuid[]))=(SELECT COUNT(DISTINCT attribute_id) FROM product_attribute_values WHERE id=ANY($8::uuid[])))`
	source := `WITH catalog AS (SELECT p.id,p.code,COALESCE(NULLIF(ps.online_title,''),p.name) title,
 COALESCE(ps.online_short_desc,'') short_desc,COALESCE(c.name,'') category,
 COALESCE((SELECT COALESCE(NULLIF(i.card_url,''),i.large_url) FROM product_images i WHERE i.product_id=p.id ORDER BY i.is_primary DESC,i.sort_order LIMIT 1),'') image,
 (SELECT MIN(` + price + `) FROM product_variants v WHERE v.product_id=p.id AND v.is_active` + matchingVariant + `) min_price,
 COALESCE((SELECT SUM(` + avail + `) FROM product_variants v WHERE v.product_id=p.id AND v.is_active` + matchingVariant + `),0) available,
 COALESCE(ps.is_featured,FALSE) featured,(SELECT COUNT(*) FROM product_variants v WHERE v.product_id=p.id AND v.is_active` + matchingVariant + `) variants,
 COALESCE(ps.sort_order,0) sort_order,p.created_at
 FROM products p LEFT JOIN product_storefront ps ON ps.product_id=p.id AND ps.tenant_id=p.tenant_id
 LEFT JOIN product_categories c ON c.id=p.category_id
 WHERE p.tenant_id=$1 AND p.is_active
 AND COALESCE(ps.is_listed,(SELECT auto_list_products FROM storefront_settings WHERE tenant_id=$1),FALSE)
 AND ($4='' OR p.name ILIKE '%'||$4||'%' OR COALESCE(ps.online_title,'') ILIKE '%'||$4||'%' OR p.code ILIKE $4||'%')
 AND ($5::uuid IS NULL OR p.category_id=$5) AND (NOT $6::boolean OR COALESCE(ps.is_featured,FALSE))
 AND ($7='' OR ps.online_brand=$7)
 AND (cardinality($8::uuid[])=0 OR EXISTS(SELECT 1 FROM product_variants v JOIN product_variant_attribute_values av ON av.variant_id=v.id
 WHERE v.product_id=p.id AND v.is_active AND av.value_id=ANY($8::uuid[]) GROUP BY v.id HAVING COUNT(DISTINCT av.attribute_id)=(SELECT COUNT(DISTINCT attribute_id) FROM product_attribute_values WHERE id=ANY($8::uuid[]))))
 ) SELECT `
	filter := ` FROM catalog WHERE ($9::numeric IS NULL OR min_price>=$9) AND ($10::numeric IS NULL OR min_price<=$10) AND (NOT $11::boolean OR available>0)`
	values := q.AttributeValues
	if values == nil {
		values = []uuid.UUID{}
	}
	args := []any{tenantID, st.WarehouseID, st.PriceListID, strings.TrimSpace(q.Q), q.CategoryID, q.Featured, strings.TrimSpace(q.Brand), values, q.MinPrice, q.MaxPrice, q.InStock}
	var total int
	if err := s.db.QueryRow(ctx, source+`COUNT(*)`+filter, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	order := map[string]string{"price_asc": "min_price ASC NULLS LAST,title,id", "price_desc": "min_price DESC NULLS LAST,title,id", "newest": "created_at DESC,id", "default": "featured DESC,sort_order,title,id"}[q.Sort]
	if order == "" {
		order = "featured DESC,sort_order,title,id"
	}
	rows, err := s.db.Query(ctx, source+`id,code,title,short_desc,category,image,min_price,available,featured,variants`+filter+` ORDER BY `+order+` LIMIT $12 OFFSET $13`, append(args, q.Limit, (q.Page-1)*q.Limit)...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*ProductCard{}
	for rows.Next() {
		c := &ProductCard{}
		if err := rows.Scan(&c.ID, &c.Code, &c.Title, &c.ShortDesc, &c.Category, &c.Image, &c.MinPrice, &c.Available, &c.IsFeatured, &c.VariantsNum); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		c.Available = capStock(c.Available)
		out = append(out, c)
	}
	return out, total, rows.Err()
}

type VariantAttr struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Variant struct {
	ID         uuid.UUID        `json:"id"`
	SKU        string           `json:"sku"`
	Attributes []VariantAttr    `json:"attributes"`
	Price      *decimal.Decimal `json:"price"`
	Available  decimal.Decimal  `json:"available"`
	Image      string           `json:"image"`
}

type ProductDetail struct {
	ID          uuid.UUID  `json:"id"`
	CategoryID  *uuid.UUID `json:"category_id,omitempty"`
	Code        string     `json:"code"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Category    string     `json:"category"`
	Unit        string     `json:"unit"`
	Images      []string   `json:"images"`
	Variants    []*Variant `json:"variants"`
}

// Product — صفحه‌ی کالا: تصویرها و گونه‌ها با ویژگی‌ها، قیمت و موجودی قابل فروش (فقط کالای فهرست‌شده)
func (s *Service) Product(ctx context.Context, subdomain string, id uuid.UUID) (*ProductDetail, error) {
	tenantID, st, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	return s.productForTenant(ctx, tenantID, st, id)
}

func (s *Service) productForTenant(ctx context.Context, tenantID uuid.UUID, st *Settings, id uuid.UUID) (*ProductDetail, error) {
	d := &ProductDetail{Images: []string{}, Variants: []*Variant{}}
	err := s.db.QueryRow(ctx, `SELECT p.id, p.category_id, p.code, COALESCE(NULLIF(ps.online_title, ''), p.name),
	        COALESCE(NULLIF(ps.online_description, ''), p.description, ''), COALESCE(c.name, ''), COALESCE(u.name, '')
	      FROM products p LEFT JOIN product_storefront ps ON ps.product_id = p.id AND ps.tenant_id = p.tenant_id
	      LEFT JOIN product_categories c ON c.id = p.category_id LEFT JOIN units u ON u.id = p.base_unit_id
	     WHERE p.tenant_id = $1 AND p.is_active AND p.id = $2
	       AND COALESCE(ps.is_listed, (SELECT auto_list_products FROM storefront_settings WHERE tenant_id = $1), FALSE)`, tenantID, id).Scan(&d.ID, &d.CategoryID, &d.Code, &d.Title, &d.Description, &d.Category, &d.Unit)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_FOUND", "کالا یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	imgs, err := s.db.Query(ctx, `SELECT COALESCE(NULLIF(large_url, ''), card_url) FROM product_images WHERE product_id = $1 ORDER BY is_primary DESC, sort_order`, id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	for imgs.Next() {
		var u string
		if imgs.Scan(&u) == nil && u != "" {
			d.Images = append(d.Images, u)
		}
	}
	imgs.Close()
	avail := strings.ReplaceAll(availableSQL, "%s", "$2")
	price := strings.ReplaceAll(priceSQL, "%s", "$3")
	rows, err := s.db.Query(ctx, `SELECT v.id, COALESCE(v.sku, ''), `+price+`, `+avail+`,
	        COALESCE((SELECT COALESCE(NULLIF(i.card_url, ''), i.large_url) FROM product_images i WHERE i.variant_id = v.id ORDER BY i.is_primary DESC, i.sort_order LIMIT 1), '')
	      FROM product_variants v WHERE v.product_id = $1 AND v.is_active ORDER BY v.is_default DESC, v.sort_order`, id, st.WarehouseID, st.PriceListID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	for rows.Next() {
		v := &Variant{Attributes: []VariantAttr{}}
		if err := rows.Scan(&v.ID, &v.SKU, &v.Price, &v.Available, &v.Image); err != nil {
			rows.Close()
			return nil, apperror.ErrInternal.Wrap(err)
		}
		d.Variants = append(d.Variants, v)
	}
	rows.Close()
	// ویژگی‌های همه‌ی گونه‌ها در یک پرس‌وجو (نه یکی برای هر گونه)
	byID := make(map[uuid.UUID]*Variant, len(d.Variants))
	ids := make([]uuid.UUID, 0, len(d.Variants))
	for _, v := range d.Variants {
		byID[v.ID] = v
		ids = append(ids, v.ID)
	}
	if len(ids) > 0 {
		ar, err := s.db.Query(ctx, `SELECT pv.variant_id, a.name, av.value FROM product_variant_attribute_values pv
		      JOIN product_attributes a ON a.id = pv.attribute_id JOIN product_attribute_values av ON av.id = pv.value_id
		     WHERE pv.variant_id = ANY($1) ORDER BY a.name`, ids)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		for ar.Next() {
			var vid uuid.UUID
			var a VariantAttr
			if ar.Scan(&vid, &a.Name, &a.Value) == nil {
				if v := byID[vid]; v != nil {
					v.Attributes = append(v.Attributes, a)
				}
			}
		}
		ar.Close()
	}
	// موجودی دقیق عمومی نمی‌شود (حداکثر publicStockCap)؛ ثبت سفارش موجودی واقعی را کنترل می‌کند
	for _, v := range d.Variants {
		v.Available = capStock(v.Available)
	}
	return d, nil
}

// publicStockCap — بیش از این مقدار، موجودی به مشتری «۱۰» نشان داده می‌شود (رقیب موجودی و روند فروش را نبیند)
var publicStockCap = decimal.NewFromInt(10)

func capStock(d decimal.Decimal) decimal.Decimal {
	if d.GreaterThan(publicStockCap) {
		return publicStockCap
	}
	return d
}

func catalogRequestQuery(q url.Values) (CatalogQuery, error) {
	out := CatalogQuery{Q: q.Get("q"), Brand: strings.TrimSpace(q.Get("brand")), Sort: q.Get("sort")}
	out.Page, _ = strconv.Atoi(q.Get("page"))
	out.Limit, _ = strconv.Atoi(q.Get("limit"))
	out.Featured, _ = strconv.ParseBool(q.Get("featured"))
	out.InStock, _ = strconv.ParseBool(q.Get("in_stock"))
	if raw := q.Get("category_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return out, rule("CATALOG_FILTER", "دسته‌بندی معتبر نیست")
		}
		out.CategoryID = &id
	}
	for key, target := range map[string]**decimal.Decimal{"min_price": &out.MinPrice, "max_price": &out.MaxPrice} {
		if raw := q.Get(key); raw != "" {
			value, err := decimal.NewFromString(raw)
			if err != nil || value.IsNegative() || value.GreaterThan(decimal.NewFromInt(1000000000000000)) {
				return out, rule("CATALOG_FILTER", "بازه قیمت معتبر نیست")
			}
			*target = &value
		}
	}
	if out.MinPrice != nil && out.MaxPrice != nil && out.MinPrice.GreaterThan(*out.MaxPrice) {
		return out, rule("CATALOG_FILTER", "حداقل قیمت بیشتر از حداکثر است")
	}
	if raw := strings.Join(q["attribute_values"], ","); raw != "" {
		seen := map[uuid.UUID]bool{}
		for _, part := range strings.Split(raw, ",") {
			id, err := uuid.Parse(part)
			if err != nil {
				return out, rule("CATALOG_FILTER", "ویژگی معتبر نیست")
			}
			if !seen[id] {
				out.AttributeValues = append(out.AttributeValues, id)
				seen[id] = true
			}
		}
	}
	if len(out.AttributeValues) > 10 || len([]rune(out.Brand)) > 100 || len([]rune(out.Q)) > 200 {
		return out, rule("CATALOG_FILTER", "تعداد یا طول فیلترها بیش از حد است")
	}
	return out, nil
}
