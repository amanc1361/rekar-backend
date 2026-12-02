package shop

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type SavedCartLine struct {
	VariantID uuid.UUID       `json:"variant_id"`
	Quantity  decimal.Decimal `json:"quantity"`
}
type CloudCartLine struct {
	SavedCartLine
	ProductID uuid.UUID        `json:"product_id"`
	Title     string           `json:"title"`
	Image     string           `json:"image"`
	Price     *decimal.Decimal `json:"price"`
	Available decimal.Decimal  `json:"available"`
}
type CustomerState struct {
	Cart            []CloudCartLine `json:"cart"`
	Favorites       []*ProductCard  `json:"favorites"`
	ReminderConsent bool            `json:"reminder_consent"`
	Revision        int64           `json:"revision"`
	UpdatedAt       time.Time       `json:"updated_at"`
}
type CustomerStateInput struct {
	Cart            *[]SavedCartLine `json:"cart,omitempty"`
	Favorites       *[]uuid.UUID     `json:"favorites,omitempty"`
	ReminderConsent *bool            `json:"reminder_consent,omitempty"`
	Revision        *int64           `json:"revision,omitempty"`
}

func (s *Service) CustomerState(ctx context.Context, sub, secret string) (*CustomerState, error) {
	mobile, err := s.customerSession(ctx, sub, secret)
	if err != nil {
		return nil, err
	}
	tenant, st, err := s.shopTenant(ctx, sub)
	if err != nil {
		return nil, err
	}
	_, err = s.db.Exec(ctx, `INSERT INTO storefront_customer_state(tenant_id,mobile) VALUES($1,$2) ON CONFLICT DO NOTHING`, tenant, mobile)
	if err != nil {
		return nil, err
	}
	out := &CustomerState{Cart: []CloudCartLine{}, Favorites: []*ProductCard{}}
	var raw []byte
	var favorites []uuid.UUID
	err = s.db.QueryRow(ctx, `SELECT cart,favorites,reminder_consent,revision,updated_at FROM storefront_customer_state WHERE tenant_id=$1 AND mobile=$2`, tenant, mobile).Scan(&raw, &favorites, &out.ReminderConsent, &out.Revision, &out.UpdatedAt)
	if err != nil {
		return nil, err
	}
	var lines []SavedCartLine
	if err = json.Unmarshal(raw, &lines); err != nil {
		return nil, err
	}
	quantities := map[uuid.UUID]decimal.Decimal{}
	ids := []uuid.UUID{}
	for _, l := range lines {
		quantities[l.VariantID] = l.Quantity
		ids = append(ids, l.VariantID)
	}
	avail := strings.ReplaceAll(availableSQL, "%s", "$2")
	price := strings.ReplaceAll(priceSQL, "%s", "$3")
	rows, err := s.db.Query(ctx, `SELECT v.id,p.id,COALESCE(NULLIF(ps.online_title,''),p.name),
 COALESCE((SELECT COALESCE(NULLIF(i.card_url,''),i.large_url) FROM product_images i WHERE i.product_id=p.id ORDER BY i.is_primary DESC,i.sort_order LIMIT 1),''),`+price+`,`+avail+`
 FROM product_variants v JOIN products p ON p.id=v.product_id LEFT JOIN product_storefront ps ON ps.product_id=p.id AND ps.tenant_id=p.tenant_id
 WHERE p.tenant_id=$1 AND p.is_active AND v.is_active AND v.id=ANY($4::uuid[]) AND COALESCE(ps.is_listed,$5)`, tenant, st.WarehouseID, st.PriceListID, ids, st.AutoListProducts)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l CloudCartLine
		if err := rows.Scan(&l.VariantID, &l.ProductID, &l.Title, &l.Image, &l.Price, &l.Available); err != nil {
			rows.Close()
			return nil, err
		}
		l.Quantity = quantities[l.VariantID]
		out.Cart = append(out.Cart, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = s.db.Query(ctx, `SELECT p.id,p.code,COALESCE(NULLIF(ps.online_title,''),p.name),COALESCE(ps.online_short_desc,''),COALESCE(c.name,''),
 COALESCE((SELECT COALESCE(NULLIF(i.card_url,''),i.large_url) FROM product_images i WHERE i.product_id=p.id ORDER BY i.is_primary DESC,i.sort_order LIMIT 1),''),
 (SELECT MIN(`+price+`) FROM product_variants v WHERE v.product_id=p.id AND v.is_active),COALESCE((SELECT SUM(`+avail+`) FROM product_variants v WHERE v.product_id=p.id AND v.is_active),0),COALESCE(ps.is_featured,FALSE),(SELECT COUNT(*) FROM product_variants v WHERE v.product_id=p.id AND v.is_active)
 FROM products p LEFT JOIN product_storefront ps ON ps.product_id=p.id AND ps.tenant_id=p.tenant_id LEFT JOIN product_categories c ON c.id=p.category_id
 WHERE p.tenant_id=$1 AND p.id=ANY($4::uuid[]) AND p.is_active AND COALESCE(ps.is_listed,$5) ORDER BY p.name`, tenant, st.WarehouseID, st.PriceListID, favorites, st.AutoListProducts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p ProductCard
		if err := rows.Scan(&p.ID, &p.Code, &p.Title, &p.ShortDesc, &p.Category, &p.Image, &p.MinPrice, &p.Available, &p.IsFeatured, &p.VariantsNum); err != nil {
			return nil, err
		}
		out.Favorites = append(out.Favorites, &p)
	}
	return out, rows.Err()
}
func (s *Service) SaveCustomerState(ctx context.Context, sub, secret string, in CustomerStateInput) (*CustomerState, error) {
	mobile, err := s.customerSession(ctx, sub, secret)
	if err != nil {
		return nil, err
	}
	tenant, _, err := s.shopTenant(ctx, sub)
	if err != nil {
		return nil, err
	}
	if in.Cart != nil && len(*in.Cart) > 100 || in.Favorites != nil && len(*in.Favorites) > 100 {
		return nil, rule("CUSTOMER_STATE_LIMIT", "حداکثر ۱۰۰ کالا قابل ذخیره است")
	}
	if in.Cart != nil {
		seen := map[uuid.UUID]bool{}
		for _, l := range *in.Cart {
			if l.VariantID == uuid.Nil || !l.Quantity.IsPositive() || l.Quantity.GreaterThan(decimal.NewFromInt(100000)) || seen[l.VariantID] {
				return nil, rule("CUSTOMER_CART_LINE", "ردیف سبد معتبر نیست")
			}
			seen[l.VariantID] = true
		}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO storefront_customer_state(tenant_id,mobile) VALUES($1,$2) ON CONFLICT DO NOTHING`, tenant, mobile)
	if err != nil {
		return nil, err
	}
	var current int64
	err = tx.QueryRow(ctx, `SELECT revision FROM storefront_customer_state WHERE tenant_id=$1 AND mobile=$2 FOR UPDATE`, tenant, mobile).Scan(&current)
	if err != nil {
		return nil, err
	}
	if in.Revision != nil && *in.Revision != current {
		return nil, apperror.New("CUSTOMER_STATE_CONFLICT", "سبد در دستگاه دیگری تغییر کرده است؛ دوباره دریافت کنید", 409)
	}
	// Only same-tenant IDs may be persisted. Fresh price/stock are always loaded on read.
	if in.Cart != nil {
		for _, l := range *in.Cart {
			var ok bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_variants v JOIN products p ON p.id=v.product_id WHERE v.id=$1 AND p.tenant_id=$2)`, l.VariantID, tenant).Scan(&ok)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, rule("CUSTOMER_CART_PRODUCT", "کالای سبد متعلق به فروشگاه نیست")
			}
		}
	}
	if in.Favorites != nil {
		var count int
		err = tx.QueryRow(ctx, `SELECT COUNT(DISTINCT id) FROM products WHERE tenant_id=$1 AND id=ANY($2::uuid[])`, tenant, *in.Favorites).Scan(&count)
		if err != nil {
			return nil, err
		}
		if count != len(*in.Favorites) {
			return nil, rule("CUSTOMER_FAVORITES", "کالاهای علاقه‌مندی معتبر نیستند")
		}
	}
	var cartJSON any
	var favorites any
	if in.Cart != nil {
		raw, err := json.Marshal(*in.Cart)
		if err != nil {
			return nil, err
		}
		cartJSON = string(raw)
	}
	if in.Favorites != nil {
		favorites = *in.Favorites
	}
	_, err = tx.Exec(ctx, `UPDATE storefront_customer_state SET cart=COALESCE($3::jsonb,cart),favorites=COALESCE($4::uuid[],favorites),reminder_consent=COALESCE($5::boolean,reminder_consent),revision=revision+1,
 updated_at=CASE WHEN $3::jsonb IS NOT NULL AND cart IS DISTINCT FROM $3::jsonb THEN NOW() ELSE updated_at END WHERE tenant_id=$1 AND mobile=$2`, tenant, mobile, cartJSON, favorites, in.ReminderConsent)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.CustomerState(ctx, sub, secret)
}
