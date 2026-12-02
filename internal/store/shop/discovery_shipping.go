package shop

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CatalogFilters struct {
	Brands     []string           `json:"brands"`
	Attributes []CatalogAttribute `json:"attributes"`
}
type CatalogAttribute struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Value string    `json:"value"`
}

func (s *Service) CatalogFilters(ctx context.Context, sub string) (*CatalogFilters, error) {
	tenant, st, err := s.shopTenant(ctx, sub)
	if err != nil {
		return nil, err
	}
	out := &CatalogFilters{Brands: []string{}, Attributes: []CatalogAttribute{}}
	rows, err := s.db.Query(ctx, `SELECT DISTINCT ps.online_brand FROM products p JOIN product_storefront ps ON ps.product_id=p.id AND ps.tenant_id=p.tenant_id
 WHERE p.tenant_id=$1 AND p.is_active AND COALESCE(ps.is_listed,$2) AND ps.online_brand<>'' ORDER BY ps.online_brand LIMIT 200`, tenant, st.AutoListProducts)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	for rows.Next() {
		var brand string
		if err := rows.Scan(&brand); err != nil {
			rows.Close()
			return nil, err
		}
		out.Brands = append(out.Brands, brand)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = s.db.Query(ctx, `SELECT DISTINCT av.id,a.name,av.value FROM products p
 LEFT JOIN product_storefront ps ON ps.product_id=p.id AND ps.tenant_id=p.tenant_id
 JOIN product_variants v ON v.product_id=p.id AND v.is_active
 JOIN product_variant_attribute_values pv ON pv.variant_id=v.id
 JOIN product_attribute_values av ON av.id=pv.value_id AND av.is_active
 JOIN product_attributes a ON a.id=av.attribute_id AND a.is_active AND a.tenant_id=p.tenant_id
 WHERE p.tenant_id=$1 AND p.is_active AND COALESCE(ps.is_listed,$2) ORDER BY a.name,av.value LIMIT 500`, tenant, st.AutoListProducts)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var item CatalogAttribute
		if err := rows.Scan(&item.ID, &item.Name, &item.Value); err != nil {
			return nil, err
		}
		out.Attributes = append(out.Attributes, item)
	}
	return out, rows.Err()
}

type ShipmentInput struct {
	Carrier      string `json:"carrier"`
	TrackingCode string `json:"tracking_code"`
}

func (s *Service) SaveShipment(ctx context.Context, tenant, id uuid.UUID, in ShipmentInput) (*Order, error) {
	in.Carrier = strings.ToLower(strings.TrimSpace(in.Carrier))
	in.TrackingCode = strings.TrimSpace(in.TrackingCode)
	if _, ok := map[string]bool{"post": true, "tipax": true, "chapar": true, "other": true, "": true}[in.Carrier]; !ok {
		return nil, rule("SHIPMENT_CARRIER", "شرکت حمل معتبر نیست")
	}
	if len([]rune(in.TrackingCode)) > 100 || strings.ContainsAny(in.TrackingCode, "\r\n\t") || (in.TrackingCode != "" && in.Carrier == "") {
		return nil, rule("SHIPMENT_TRACKING", "کد رهگیری معتبر نیست")
	}
	if _, err := s.order(ctx, tenant, id); err != nil {
		return nil, err
	}
	_, err := s.db.Exec(ctx, `UPDATE shop_orders SET shipping_carrier=$3,shipping_tracking_code=$4::varchar,shipped_at=CASE WHEN $4::varchar<>'' THEN COALESCE(shipped_at,NOW()) ELSE shipped_at END,updated_at=NOW() WHERE tenant_id=$1 AND id=$2`, tenant, id, in.Carrier, in.TrackingCode)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.order(ctx, tenant, id)
}
func trackingURL(carrier, code string) string {
	if code == "" {
		return ""
	}
	switch carrier {
	case "post":
		return "https://tracking.post.ir/?id=" + url.QueryEscape(code)
	case "tipax":
		return "https://tipaxco.com/tracking"
	case "chapar":
		return "https://chaparnet.com/"
	}
	return ""
}

type GrowthSettings struct {
	OrderNotifications bool      `json:"order_notifications"`
	StockNotifications bool      `json:"stock_notifications"`
	CartReminders      bool      `json:"cart_reminders"`
	AnalyticsEnabled   bool      `json:"analytics_enabled"`
	ReminderHours      int       `json:"reminder_hours"`
	EnabledSince       time.Time `json:"enabled_since"`
}

func (s *Service) GrowthSettings(ctx context.Context, tenant uuid.UUID) (*GrowthSettings, error) {
	_, err := s.db.Exec(ctx, `INSERT INTO storefront_growth_settings(tenant_id) VALUES($1) ON CONFLICT DO NOTHING`, tenant)
	if err != nil {
		return nil, err
	}
	var out GrowthSettings
	err = s.db.QueryRow(ctx, `SELECT order_notifications,stock_notifications,cart_reminders,analytics_enabled,reminder_hours,enabled_since FROM storefront_growth_settings WHERE tenant_id=$1`, tenant).Scan(&out.OrderNotifications, &out.StockNotifications, &out.CartReminders, &out.AnalyticsEnabled, &out.ReminderHours, &out.EnabledSince)
	return &out, err
}
func (s *Service) SaveGrowthSettings(ctx context.Context, tenant uuid.UUID, in GrowthSettings) (*GrowthSettings, error) {
	if in.ReminderHours < 1 || in.ReminderHours > 168 {
		return nil, rule("GROWTH_SETTINGS", "زمان یادآوری باید بین ۱ تا ۱۶۸ ساعت باشد")
	}
	_, err := s.db.Exec(ctx, `INSERT INTO storefront_growth_settings(tenant_id,order_notifications,stock_notifications,cart_reminders,analytics_enabled,reminder_hours)
 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(tenant_id) DO UPDATE SET order_notifications=$2,stock_notifications=$3,cart_reminders=$4,analytics_enabled=$5,reminder_hours=$6,
 enabled_since=CASE WHEN NOT storefront_growth_settings.order_notifications AND $2 THEN NOW() ELSE storefront_growth_settings.enabled_since END`, tenant, in.OrderNotifications, in.StockNotifications, in.CartReminders, in.AnalyticsEnabled, in.ReminderHours)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.GrowthSettings(ctx, tenant)
}
