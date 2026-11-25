package invoicing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// Balances — قرارداد فقط‌خواندنی مانده‌ی تفصیلی‌ها (Accounting مرجع مانده است)
type Balances interface {
	Balances(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID) (map[uuid.UUID]decimal.Decimal, error)
}

// PartyInfo — اطلاعات کاربردی طرف حساب در فرم فاکتور؛ مانده از Accounting
type PartyInfo struct {
	ID      uuid.UUID       `json:"id"`
	Code    string          `json:"code"`
	Name    string          `json:"name"`
	Mobile  string          `json:"mobile"`
	Balance decimal.Decimal `json:"balance"` // بدهکار − بستانکار
}

func LoadPartyInfo(ctx context.Context, db *pgxpool.Pool, balances Balances, tenantID, partyID uuid.UUID) (*PartyInfo, error) {
	p := &PartyInfo{ID: partyID}
	var detail uuid.UUID
	err := db.QueryRow(ctx, `SELECT code, name, COALESCE(mobile, ''), accounting_detail_id FROM parties WHERE id = $1 AND tenant_id = $2`, partyID, tenantID).
		Scan(&p.Code, &p.Name, &p.Mobile, &detail)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("PARTY_NOT_FOUND", "طرف حساب یافت نشد", 404)
	}
	if err != nil {
		return nil, err
	}
	b, err := balances.Balances(ctx, tenantID, []uuid.UUID{detail})
	if err != nil {
		return nil, err
	}
	p.Balance = b[detail]
	return p, nil
}

// GoodsItem — نتیجه‌ی جست‌وجوی کالا برای ردیف فاکتور
type GoodsItem struct {
	VariantID                       uuid.UUID       `json:"variant_id"`
	Code                            string          `json:"code"`
	Name                            string          `json:"name"`
	TrackingType                    string          `json:"tracking_type"`
	BaseUnitID                      uuid.UUID       `json:"base_unit_id"`
	Units                           []GoodsUnit     `json:"units"`
	VATRate                         decimal.Decimal `json:"vat_rate"`
	DefaultPrice                    decimal.Decimal `json:"default_price"` // قیمت پیش‌فرض ردیف (قابل تغییر)
	Stock                           decimal.Decimal `json:"stock"`         // موجودی در انبار ردیف (به واحد اصلی)
	TotalStock                      decimal.Decimal `json:"total_stock"`   // موجودی همه‌ی انبارها
	ReceiptSpecificationDefinitions json.RawMessage `json:"receipt_specification_definitions"`
}

type GoodsUnit struct {
	ID     uuid.UUID       `json:"id"`
	Name   string          `json:"name"`
	Factor decimal.Decimal `json:"factor"`
	Group  string          `json:"group"` // گروه واحد (area = سطحی؛ ورود ابعاد در فاکتور فروش)
}

// PriceRule — قیمت پیش‌فرض ردیف (عبارت SQL روی c.variant_id و $1 = شرکت)
type PriceRule string

const (
	// PriceLastPurchase — فی آخرین خرید همین کالا
	PriceLastPurchase PriceRule = `(SELECT l.unit_price FROM purchase_invoice_lines l JOIN purchase_invoices i ON i.id = l.invoice_id
	                                 WHERE i.tenant_id = $1 AND l.variant_id = c.variant_id ORDER BY i.invoice_date DESC, i.invoice_number DESC LIMIT 1)`
	// PriceSaleList — قیمت فعال کالا در فهرست قیمت پیش‌فرض (واحد اصلی)
	PriceSaleList PriceRule = `(SELECT p.price FROM product_variant_prices p JOIN price_lists pl ON pl.id = p.price_list_id AND pl.is_default AND pl.is_active
	                              LEFT JOIN product_units pu ON pu.id = p.product_unit_id
	                             WHERE p.variant_id = c.variant_id AND p.is_active AND (pu.id IS NULL OR pu.is_base)
	                               AND (p.start_date IS NULL OR p.start_date <= CURRENT_DATE) AND (p.end_date IS NULL OR p.end_date >= CURRENT_DATE)
	                             ORDER BY p.start_date DESC NULLS LAST LIMIT 1)`
)

const goodsCols = `c.variant_id, c.code, c.display_name, c.tracking_type::text, c.base_unit_id,
	(SELECT json_agg(json_build_object('id', u.id, 'name', u.name, 'factor', pu.conversion_factor, 'group', u.unit_group) ORDER BY pu.is_base DESC, pu.conversion_factor)
	   FROM product_units pu JOIN units u ON u.id = pu.unit_id WHERE pu.product_id = c.product_id AND pu.is_active),
	COALESCE((SELECT tp.rate FROM products p JOIN tax_profiles tp ON tp.id = p.tax_profile_id AND tp.is_active WHERE p.id = c.product_id),
	         (SELECT rate FROM tax_profiles WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1), 0),
	COALESCE((SELECT jsonb_agg(definition) FROM products p, jsonb_array_elements(p.specification_definitions) definition
	          WHERE p.id = c.product_id AND definition->>'scope' = 'receipt'), '[]'::jsonb)`

func scanGoods(rows pgx.Rows) ([]GoodsItem, error) {
	defer rows.Close()
	out := []GoodsItem{}
	for rows.Next() {
		var g GoodsItem
		var units []byte
		if err := rows.Scan(&g.VariantID, &g.Code, &g.Name, &g.TrackingType, &g.BaseUnitID, &units, &g.VATRate, &g.ReceiptSpecificationDefinitions, &g.DefaultPrice, &g.Stock, &g.TotalStock); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(units, &g.Units)
		out = append(out, g)
	}
	return out, rows.Err()
}

// normSQL — یکسان‌سازی متن در SQL: ي/ى←ی، ك←ک، ۀ/ة←ه، نیم‌فاصله←فاصله، حروف کوچک
func normSQL(expr string) string {
	return `lower(translate(` + expr + `, 'يىكۀة` + "\u200c" + `', 'ییکهه '))`
}

var searchNorm = strings.NewReplacer("ي", "ی", "ى", "ی", "ك", "ک", "ۀ", "ه", "ة", "ه", "\u200c", " ")

// stockCols — موجودی انبار ردیف ($3) و همه‌ی انبارها؛ به واحد اصلی، از Inventory
const stockCols = `,
	COALESCE((SELECT SUM(s.quantity) FROM stock_items s WHERE s.tenant_id = $1 AND s.variant_id = c.variant_id AND s.warehouse_id = $3::uuid), 0),
	COALESCE((SELECT SUM(s.quantity) FROM stock_items s WHERE s.tenant_id = $1 AND s.variant_id = c.variant_id), 0)`

// SearchGoods — هر واژه‌ی جست‌وجو باید در نام/گونه، کد یا SKU باشد (حروف عربی/فارسی و نیم‌فاصله
// یکسان)، یا تطابق دقیق بارکد/کد؛ واحدها، نرخ مالیات، قیمت پیش‌فرض و موجودی در همان کوئری
func SearchGoods(ctx context.Context, db *pgxpool.Pool, tenantID uuid.UUID, q string, limit int, price PriceRule, warehouseID *uuid.UUID) ([]GoodsItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	q = strings.TrimSpace(q)
	words := strings.Fields(strings.ToLower(searchNorm.Replace(q)))
	args := []any{tenantID, q, warehouseID, limit}
	where := ""
	if len(words) > 0 {
		var conds []string
		for _, w := range words {
			args = append(args, "%"+w+"%")
			n := len(args)
			conds = append(conds, fmt.Sprintf(`(%s LIKE $%d OR %s LIKE $%d OR %s LIKE $%d
			        OR EXISTS (SELECT 1 FROM product_variant_attribute_values x
			                     JOIN product_attribute_values av ON av.id = x.value_id
			                    WHERE x.variant_id = v.id AND %s LIKE $%d))`,
				normSQL("p.name"), n, normSQL("p.code"), n, normSQL("COALESCE(v.sku, '')"), n, normSQL("av.value"), n))
		}
		where = ` AND ((` + strings.Join(conds, " AND ") + `)
		        OR EXISTS (SELECT 1 FROM product_barcodes b WHERE b.tenant_id = $1 AND b.variant_id = v.id AND b.is_active AND b.barcode = $2))`
	}
	// ابتدا فقط شناسه‌ی تعداد کمی نتیجه انتخاب می‌شود. این ترتیب مانع ساخت برچسب گونه،
	// محاسبه‌ی موجودی و قیمت برای کل کاتالوگ در هر بار تایپ کاربر می‌شود.
	rows, err := db.Query(ctx, `WITH candidates AS MATERIALIZED (
		SELECT v.id AS variant_id, (p.code = $2 OR v.sku = $2) AS exact_match,
		       (`+normSQL("p.name")+` LIKE `+normSQL("$2")+` || '%') AS prefix_match,
		       p.name AS product_name, p.code
		  FROM product_variants v
		  JOIN products p ON p.id = v.product_id AND p.tenant_id = $1
		 WHERE v.tenant_id = $1 AND v.is_active AND p.is_active`+where+`
		 ORDER BY exact_match DESC, prefix_match DESC, p.name, p.code, v.sort_order
		 LIMIT $4
	)
	SELECT `+goodsCols+`, COALESCE(`+string(price)+`, 0)`+stockCols+`
	  FROM candidates k
	  JOIN variant_catalog c ON c.variant_id = k.variant_id
	 ORDER BY k.exact_match DESC, k.prefix_match DESC, k.product_name, k.code, c.label`, args...)
	if err != nil {
		return nil, err
	}
	return scanGoods(rows)
}

// FindByBarcode — تطابق دقیق بارکد (یا کد/SKU) برای ورود سریع با اسکنر؛ nil = یافت نشد
func FindByBarcode(ctx context.Context, db *pgxpool.Pool, tenantID uuid.UUID, code string, price PriceRule, warehouseID *uuid.UUID) (*GoodsItem, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT `+goodsCols+`, COALESCE(`+string(price)+`, 0)`+stockCols+` FROM variant_catalog c
		 WHERE c.tenant_id = $1 AND c.is_active
		   AND (EXISTS (SELECT 1 FROM product_barcodes b WHERE b.variant_id = c.variant_id AND b.is_active AND b.barcode = $2) OR c.code = $2 OR c.sku = $2)
		 LIMIT 1`, tenantID, code, warehouseID)
	if err != nil {
		return nil, err
	}
	items, err := scanGoods(rows)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

// StockKey — کالا + انبار
type StockKey struct {
	VariantID   uuid.UUID `json:"variant_id"`
	WarehouseID uuid.UUID `json:"warehouse_id"`
}

// StockLevel — موجودی کالا در همان انبار (به واحد اصلی) از Inventory
type StockLevel struct {
	StockKey
	Quantity decimal.Decimal `json:"quantity"`
}

// StockLevels — موجودی چند (کالا، انبار) در یک کوئری
func StockLevels(ctx context.Context, db *pgxpool.Pool, tenantID uuid.UUID, keys []StockKey) ([]StockLevel, error) {
	out := []StockLevel{}
	if len(keys) == 0 {
		return out, nil
	}
	vs, ws := make([]uuid.UUID, len(keys)), make([]uuid.UUID, len(keys))
	for i, k := range keys {
		vs[i], ws[i] = k.VariantID, k.WarehouseID
	}
	rows, err := db.Query(ctx, `
		SELECT k.v, k.w, COALESCE((SELECT SUM(s.quantity) FROM stock_items s WHERE s.tenant_id = $1 AND s.variant_id = k.v AND s.warehouse_id = k.w), 0)
		  FROM unnest($2::uuid[], $3::uuid[]) AS k(v, w)`, tenantID, vs, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l StockLevel
		if err := rows.Scan(&l.VariantID, &l.WarehouseID, &l.Quantity); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// DefaultVATRate — نرخ پروفایل مالیاتی پیش‌فرض (پیش‌نمایش ردیف خدمت در فرم)
func DefaultVATRate(ctx context.Context, db *pgxpool.Pool, tenantID uuid.UUID) (decimal.Decimal, error) {
	var r decimal.Decimal
	err := db.QueryRow(ctx, `SELECT COALESCE((SELECT rate FROM tax_profiles WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1), 0)`, tenantID).Scan(&r)
	return r, err
}

// PreviewNumber — شماره‌ی بعدی برای نمایش (شماره‌ی نهایی هنگام ثبت گرفته می‌شود)
func PreviewNumber(ctx context.Context, db *pgxpool.Pool, tenantID uuid.UUID, table string) (int64, error) {
	var n int64
	err := db.QueryRow(ctx, `SELECT COALESCE(MAX(invoice_number), 0) + 1 FROM `+pgx.Identifier{table}.Sanitize()+` WHERE tenant_id = $1`, tenantID).Scan(&n)
	return n, err
}

// ── پیوست (یک فایل برای هر فاکتور؛ ستون‌های attachment_* هم‌نام) ──

func AttachmentKey(ctx context.Context, db *pgxpool.Pool, table string, tenantID, id uuid.UUID) (key, name, contentType string, err error) {
	var k, n, t *string
	err = db.QueryRow(ctx, `SELECT attachment_key, attachment_name, attachment_type FROM `+pgx.Identifier{table}.Sanitize()+` WHERE id = $1 AND tenant_id = $2`, id, tenantID).Scan(&k, &n, &t)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", apperror.New("INVOICE_NOT_FOUND", "فاکتور یافت نشد", 404)
	}
	if err != nil || k == nil {
		return "", "", "", err
	}
	return *k, *n, *t, nil
}

// SetAttachment — پیوست تازه (یا خالی = برداشتن)؛ کلید پیوست قبلی برای پاک کردن از ذخیره‌سازی برمی‌گردد
func SetAttachment(ctx context.Context, db *pgxpool.Pool, table string, tenantID, id uuid.UUID, key, name, contentType string, size int) (string, error) {
	t := pgx.Identifier{table}.Sanitize()
	var old *string
	null := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	var sz *int
	if size > 0 {
		sz = &size
	}
	err := db.QueryRow(ctx, `
		WITH prev AS (SELECT attachment_key FROM `+t+` WHERE id = $1 AND tenant_id = $2 FOR UPDATE)
		UPDATE `+t+` SET attachment_key = $3, attachment_name = $4, attachment_type = $5, attachment_size = $6, updated_at = NOW()
		 WHERE id = $1 AND tenant_id = $2 RETURNING (SELECT attachment_key FROM prev)`,
		id, tenantID, null(key), null(name), null(contentType), sz).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperror.New("INVOICE_NOT_FOUND", "فاکتور یافت نشد", 404)
	}
	if err != nil || old == nil {
		return "", err
	}
	return *old, nil
}

// PriceList — قیمت فعال کالا در یک فهرست قیمت مشخص (مثل فهرست قیمت صندوق)؛ nil = فهرست پیش‌فرض.
// شناسه uuid معتبر است (نه ورودی آزاد کاربر)، پس درج مستقیم در عبارت SQL بی‌خطر است.
func PriceList(id *uuid.UUID) PriceRule {
	if id == nil {
		return PriceSaleList
	}
	return PriceRule(strings.Replace(string(PriceSaleList), "pl.is_default AND pl.is_active", "pl.id = '"+id.String()+"' AND pl.is_active", 1))
}
