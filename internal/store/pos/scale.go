package pos

// بارکد ترازو: برچسب ۱۲/۱۳ رقمی ترازوی فروشگاهی = پیشوند + کد کالا (PLU) + وزن (گرم) یا مبلغ + رقم کنترل.
// کالا از کد ترازو (= کد کالا در ریکار) پیدا می‌شود؛ وزن به کیلوگرم مقدار ردیف است، مبلغ ÷ قیمت = مقدار.

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
)

type ScaleSettings struct {
	Enabled     bool   `json:"enabled"`
	Prefixes    string `json:"prefixes"`
	CodeLength  int    `json:"code_length"`
	ValueKind   string `json:"value_kind"` // weight | price
	ValueLength int    `json:"value_length"`
}

func defaultScale() *ScaleSettings {
	return &ScaleSettings{Prefixes: "21,22,23,24,25,26,27,28,29", CodeLength: 5, ValueKind: "weight", ValueLength: 5}
}

func (s *Service) Scale(ctx context.Context, tenantID uuid.UUID) (*ScaleSettings, error) {
	c := defaultScale()
	err := s.db.QueryRow(ctx, `SELECT enabled, prefixes, code_length, value_kind, value_length FROM pos_scale_settings WHERE tenant_id = $1`, tenantID).
		Scan(&c.Enabled, &c.Prefixes, &c.CodeLength, &c.ValueKind, &c.ValueLength)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (s *Service) SaveScale(ctx context.Context, tenantID uuid.UUID, in ScaleSettings) (*ScaleSettings, error) {
	var ps []string
	for _, p := range strings.Split(in.Prefixes, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len(p) > 3 || strings.Trim(p, "0123456789") != "" {
			return nil, rule("SCALE_PREFIX", "پیشوند بارکد ترازو باید ۱ تا ۳ رقم باشد (چند پیشوند را با ویرگول جدا کنید)")
		}
		ps = append(ps, p)
	}
	if in.Enabled && len(ps) == 0 {
		return nil, rule("SCALE_PREFIX", "دست‌کم یک پیشوند بارکد ترازو وارد کنید")
	}
	if in.CodeLength < 3 || in.CodeLength > 7 || in.ValueLength < 4 || in.ValueLength > 6 || (in.ValueKind != "weight" && in.ValueKind != "price") {
		return nil, rule("SCALE_FORMAT", "قالب بارکد ترازو نامعتبر است")
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO pos_scale_settings (tenant_id, enabled, prefixes, code_length, value_kind, value_length) VALUES ($1, $2, $3, $4, $5, $6)
	      ON CONFLICT (tenant_id) DO UPDATE SET enabled = $2, prefixes = $3, code_length = $4, value_kind = $5, value_length = $6, updated_at = NOW()`,
		tenantID, in.Enabled, strings.Join(ps, ","), in.CodeLength, in.ValueKind, in.ValueLength); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.Scale(ctx, tenantID)
}

// parseScale — (کد کالا، مقدار خام) اگر بارکد با قالب ترازوی شرکت می‌خواند
func parseScale(code string, c *ScaleSettings) (string, decimal.Decimal, bool) {
	if !c.Enabled || strings.Trim(code, "0123456789") != "" {
		return "", decimal.Zero, false
	}
	for _, p := range strings.Split(c.Prefixes, ",") {
		p = strings.TrimSpace(p)
		if p == "" || !strings.HasPrefix(code, p) {
			continue
		}
		need := len(p) + c.CodeLength + c.ValueLength
		// طول کل: ۱۳ (EAN-13) یا ۱۲ (UPC)، یا دقیقاً اجزا + رقم کنترل
		if len(code) != 13 && len(code) != 12 && len(code) != need+1 {
			continue
		}
		if len(code) < need {
			continue
		}
		plu := code[len(p) : len(p)+c.CodeLength]
		v, err := decimal.NewFromString(code[len(p)+c.CodeLength : need])
		if err != nil {
			continue
		}
		return plu, v, true
	}
	return "", decimal.Zero, false
}

// ScanResult — کالای بارکد؛ برای بارکد ترازو مقدار (کیلوگرم یا بر پایه‌ی مبلغ) هم
type ScanResult struct {
	Item     *invoicing.GoodsItem `json:"item"`
	Quantity *decimal.Decimal     `json:"quantity"` // فقط بارکد ترازو
	Scale    bool                 `json:"scale"`
}

// scaleLookup — کالای بارکد ترازو با کد ترازو (همان کد کالا؛ با و بدون صفرهای ابتدایی)
func (s *Service) scaleLookup(ctx context.Context, tenantID uuid.UUID, reg *Register, code string) (*ScanResult, error) {
	cfg, err := s.Scale(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	plu, raw, ok := parseScale(code, cfg)
	if !ok {
		return nil, nil
	}
	wh := reg.WarehouseID
	price := invoicing.PriceList(reg.PriceListID)
	var item *invoicing.GoodsItem
	for _, c := range []string{plu, strings.TrimLeft(plu, "0")} {
		if c == "" {
			continue
		}
		if item, err = invoicing.FindByBarcode(ctx, s.db, tenantID, c, price, &wh); err != nil {
			return nil, err
		}
		if item != nil {
			break
		}
	}
	if item == nil {
		return nil, nil
	}
	var qty decimal.Decimal
	if cfg.ValueKind == "weight" {
		qty = raw.Div(decimal.NewFromInt(1000)) // گرم ← کیلوگرم
	} else {
		if !item.DefaultPrice.IsPositive() {
			return nil, rule("SCALE_NO_PRICE", "برای محاسبه‌ی مقدار از بارکد مبلغی، کالای «"+item.Name+"» قیمت ندارد")
		}
		qty = raw.Div(item.DefaultPrice).Round(3)
	}
	if !qty.IsPositive() {
		return nil, rule("SCALE_ZERO", "وزن یا مبلغ بارکد ترازو صفر است")
	}
	return &ScanResult{Item: item, Quantity: &qty, Scale: true}, nil
}
