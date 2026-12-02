package shop

// مدیریت کالاهای فروشگاه آنلاین (پنل): فهرست‌شدن، ویژه، عنوان و توضیح فروشگاهی، ترتیب نمایش.
// قیمت از فهرست قیمت فروشگاه، تصویر از تصویرهای کالا و موجودی از انبار فروشگاه می‌آید (ستون‌های قدیمی online_price،
// gallery_urls و display_stock استفاده نمی‌شوند).

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type AdminProduct struct {
	ID          uuid.UUID        `json:"id"`
	Code        string           `json:"code"`
	Name        string           `json:"name"`
	Category    string           `json:"category"`
	Image       string           `json:"image"`
	Variants    int              `json:"variants"`
	MinPrice    *decimal.Decimal `json:"min_price"`
	Available   decimal.Decimal  `json:"available"`
	IsListed    bool             `json:"is_listed"`
	IsFeatured  bool             `json:"is_featured"`
	OnlineTitle string           `json:"online_title"`
	ShortDesc   string           `json:"online_short_desc"`
	Description string           `json:"online_description"`
	SortOrder   int              `json:"sort_order"`
	Brand       string           `json:"online_brand"`
}

// AdminProducts — کالاهای فعال شرکت با وضعیت فروشگاه؛ listed: all | listed | unlisted
func (s *Service) AdminProducts(ctx context.Context, tenantID uuid.UUID, q, listed string, page, limit int) ([]*AdminProduct, int, error) {
	st, err := s.Settings(ctx, tenantID)
	if err != nil {
		return nil, 0, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if page <= 0 {
		page = 1
	}
	effectiveListed := `COALESCE(ps.is_listed, $4::boolean)`
	where := ` FROM products p LEFT JOIN product_storefront ps ON ps.product_id = p.id AND ps.tenant_id = p.tenant_id LEFT JOIN product_categories c ON c.id = p.category_id
	  WHERE p.tenant_id = $1 AND p.is_active
	    AND ($2 = '' OR p.name ILIKE '%' || $2 || '%' OR p.code ILIKE $2 || '%' OR COALESCE(ps.online_title, '') ILIKE '%' || $2 || '%')
	    AND ($3 = 'all' OR ($3 = 'listed' AND ` + effectiveListed + `) OR ($3 = 'unlisted' AND NOT ` + effectiveListed + `))`
	if listed != "listed" && listed != "unlisted" {
		listed = "all"
	}
	q = strings.TrimSpace(q)
	var total int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*)`+where, tenantID, q, listed, st.AutoListProducts).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	// انبار و فهرست قیمت فروشگاه ($4، $5)؛ بدون انبار، موجودی صفر
	avail := strings.ReplaceAll(availableSQL, "%s", "$5")
	price := strings.ReplaceAll(priceSQL, "%s", "$6")
	rows, err := s.db.Query(ctx, `SELECT p.id, p.code, p.name, COALESCE(c.name, ''),
	        COALESCE((SELECT COALESCE(NULLIF(i.card_url, ''), i.large_url) FROM product_images i WHERE i.product_id = p.id ORDER BY i.is_primary DESC, i.sort_order LIMIT 1), ''),
	        (SELECT COUNT(*) FROM product_variants v WHERE v.product_id = p.id AND v.is_active),
	        (SELECT MIN(`+price+`) FROM product_variants v WHERE v.product_id = p.id AND v.is_active),
	        COALESCE((SELECT SUM(`+avail+`) FROM product_variants v WHERE v.product_id = p.id AND v.is_active), 0),
	        `+effectiveListed+`, COALESCE(ps.is_featured, false), COALESCE(ps.online_title, ''), COALESCE(ps.online_short_desc, ''),
	        COALESCE(ps.online_description, ''), COALESCE(ps.sort_order, 0),COALESCE(ps.online_brand,'')`+where+`
	  ORDER BY `+effectiveListed+` DESC, COALESCE(ps.sort_order, 0), p.name LIMIT $7 OFFSET $8`,
		tenantID, q, listed, st.AutoListProducts, st.WarehouseID, st.PriceListID, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*AdminProduct{}
	for rows.Next() {
		p := &AdminProduct{}
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Category, &p.Image, &p.Variants, &p.MinPrice, &p.Available,
			&p.IsListed, &p.IsFeatured, &p.OnlineTitle, &p.ShortDesc, &p.Description, &p.SortOrder, &p.Brand); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

type ListingInput struct {
	IsListed    bool    `json:"is_listed"`
	IsFeatured  bool    `json:"is_featured"`
	OnlineTitle string  `json:"online_title"`
	ShortDesc   string  `json:"online_short_desc"`
	Description string  `json:"online_description"`
	SortOrder   int     `json:"sort_order"`
	Brand       *string `json:"online_brand,omitempty"`
}

func (s *Service) ownProduct(ctx context.Context, tenantID, id uuid.UUID) error {
	var ok bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1 AND tenant_id = $2)`, id, tenantID).Scan(&ok); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if !ok {
		return apperror.New("NOT_FOUND", "کالا یافت نشد", 404)
	}
	return nil
}

// SaveListing — وضعیت و محتوای فروشگاهی یک کالا
func (s *Service) SaveListing(ctx context.Context, tenantID, productID uuid.UUID, in ListingInput) error {
	if err := s.ownProduct(ctx, tenantID, productID); err != nil {
		return err
	}
	if in.Brand != nil {
		value := strings.TrimSpace(*in.Brand)
		in.Brand = &value
		if len([]rune(value)) > 100 {
			return rule("LISTING_BRAND", "نام برند بیش از حد طولانی است")
		}
	}
	in.OnlineTitle, in.ShortDesc = strings.TrimSpace(in.OnlineTitle), strings.TrimSpace(in.ShortDesc)
	if len([]rune(in.OnlineTitle)) > 250 || len([]rune(in.ShortDesc)) > 500 {
		return rule("LISTING_TOO_LONG", "عنوان یا توضیح کوتاه بیش از حد طولانی است")
	}
	_, err := s.db.Exec(ctx, `INSERT INTO product_storefront (product_id, tenant_id, is_listed, is_featured, online_title, online_short_desc, online_description, sort_order,online_brand)
	      VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), $8,COALESCE($9,''))
	      ON CONFLICT (product_id) DO UPDATE SET is_listed = $3, is_featured = $4, online_title = NULLIF($5, ''), online_short_desc = NULLIF($6, ''),
	        online_description = NULLIF($7, ''), sort_order = $8,online_brand=COALESCE($9,product_storefront.online_brand), updated_at = NOW()`,
		productID, tenantID, in.IsListed, in.IsFeatured, in.OnlineTitle, in.ShortDesc, strings.TrimSpace(in.Description), in.SortOrder, in.Brand)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// BulkList — افزودن/حذف گروهی کالاها در فروشگاه (فقط کالاهای همین شرکت؛ محتوای فروشگاهی دست نمی‌خورد)
func (s *Service) BulkList(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID, listed bool) (int, error) {
	if len(ids) == 0 || len(ids) > 500 {
		return 0, rule("BULK_SIZE", "۱ تا ۵۰۰ کالا انتخاب کنید")
	}
	tag, err := s.db.Exec(ctx, `INSERT INTO product_storefront (product_id, tenant_id, is_listed)
	      SELECT p.id, p.tenant_id, $3 FROM products p WHERE p.tenant_id = $1 AND p.id = ANY($2)
	      ON CONFLICT (product_id) DO UPDATE SET is_listed = $3, updated_at = NOW()`, tenantID, ids, listed)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return int(tag.RowsAffected()), nil
}
