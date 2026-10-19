// Package catalog — سرویس کاتالوگ کالا: اعتبارسنجی، تولید گونه‌ها، حل قیمت،
// و قلاب‌های ردیابی بچ و سریال.
package catalog

import (
	"context"
	"github.com/jackc/pgx/v5"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

type Service struct {
	repo    domain.CatalogRepository
	options domain.ProductOptionRepository // nil-safe: گزینه‌های پارامتری
}

func NewService(repo domain.CatalogRepository) *Service { return &Service{repo: repo} }

// WithOptions — گزینه‌های محصول پارامتری (قابلیت مستقل از گونه‌ها)
func (s *Service) WithOptions(o domain.ProductOptionRepository) *Service { s.options = o; return s }

// ── اعتبارسنجی ورودی کالا ───────────────────────────────────────────────

func validate(in *domain.SaveProductInput) error {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	bad := func(code, msg string) error { return apperror.New(code, msg, 400) }
	switch {
	case in.Code == "":
		return bad("CODE_REQUIRED", "کد کالا الزامی است")
	case in.Name == "":
		return bad("NAME_REQUIRED", "نام کالا الزامی است")
	case in.BaseUnitID == uuid.Nil:
		return bad("BASE_UNIT_REQUIRED", "واحد اصلی الزامی است")
	case !domain.ValidProductType(in.ProductType):
		return bad("INVALID_PRODUCT_TYPE", "نوع کالا نامعتبر است")
	case !in.StructureType.Valid():
		return bad("INVALID_STRUCTURE", "ساختار کالا باید ساده یا متغیر باشد")
	case !in.TrackingType.Valid():
		return bad("INVALID_TRACKING", "نوع ردیابی نامعتبر است")
	case in.ReorderPoint.IsNegative():
		return bad("INVALID_REORDER_POINT", "نقطه سفارش نمی‌تواند منفی باشد")
	}
	for _, u := range in.Units {
		if !u.ConversionFactor.IsPositive() {
			return bad("INVALID_CONVERSION", "ضریب تبدیل واحد فرعی باید بزرگ‌تر از صفر باشد")
		}
	}
	checkPrices := func(ps []domain.PriceInput) error {
		for _, p := range ps {
			if p.Price.IsNegative() {
				return bad("NEGATIVE_PRICE", "قیمت نمی‌تواند منفی باشد")
			}
			if p.StartDate != nil && p.EndDate != nil && p.EndDate.Before(*p.StartDate) {
				return bad("INVALID_PRICE_DATES", "تاریخ پایان قیمت پیش از تاریخ شروع است")
			}
		}
		return nil
	}
	if in.Parametric != nil && in.Parametric.Mode != "" && in.Parametric.Mode != domain.PricingFixed {
		switch in.Parametric.Mode {
		case domain.PricingPerUnit, domain.PricingPerArea, domain.PricingPerLength:
		default:
			return bad("INVALID_PRICING_MODE", "الگوی قیمت‌گذاری پارامتری نامعتبر است")
		}
	}
	if in.StructureType == domain.StructureSimple {
		if len(in.AttributeIDs) > 0 || len(in.Variants) > 0 {
			return bad("SIMPLE_HAS_VARIANTS", "کالای ساده ویژگی و گونه ندارد")
		}
		return checkPrices(in.Prices)
	}
	if len(in.AttributeIDs) == 0 {
		return bad("NO_ATTRIBUTES", "کالای متغیر دست‌کم یک ویژگی لازم دارد")
	}
	if len(in.Variants) == 0 {
		return bad("NO_VARIANTS", "کالای متغیر دست‌کم یک گونه لازم دارد")
	}
	if in.SKU != nil || len(in.Barcodes) > 0 || len(in.Prices) > 0 {
		return bad("VARIABLE_TOP_LEVEL_FIELDS", "در کالای متغیر SKU، بارکد و قیمت روی هر گونه تعریف می‌شوند")
	}
	attrs := map[uuid.UUID]bool{}
	for _, a := range in.AttributeIDs {
		if attrs[a] {
			return bad("DUPLICATE_ATTRIBUTE", "ویژگی تکراری است")
		}
		attrs[a] = true
	}
	for _, v := range in.Variants {
		seen := map[uuid.UUID]bool{}
		for _, vv := range v.Values {
			if !attrs[vv.AttributeID] {
				return bad("ATTRIBUTE_NOT_ASSIGNED", "مقدار گونه برای ویژگی‌ای است که به کالا تخصیص داده نشده")
			}
			if seen[vv.AttributeID] {
				return bad("DUPLICATE_ATTRIBUTE_ON_VARIANT", "یک گونه برای هر ویژگی فقط یک مقدار دارد")
			}
			seen[vv.AttributeID] = true
		}
		if err := checkPrices(v.Prices); err != nil {
			return err
		}
	}
	return nil
}

// CreateProductTx — همان CreateProduct (همان اعتبارسنجی) در تراکنش فراخوان
func (s *Service) CreateProductTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *domain.SaveProductInput) (uuid.UUID, error) {
	if err := validate(in); err != nil {
		return uuid.Nil, err
	}
	return s.repo.CreateProductTx(ctx, tx, tenantID, in)
}

func (s *Service) CreateProduct(ctx context.Context, tenantID uuid.UUID, in *domain.SaveProductInput) (uuid.UUID, error) {
	if err := validate(in); err != nil {
		return uuid.Nil, err
	}
	return s.repo.CreateProduct(ctx, tenantID, in)
}

func (s *Service) UpdateProduct(ctx context.Context, tenantID, id uuid.UUID, in *domain.SaveProductInput) error {
	if err := validate(in); err != nil {
		return err
	}
	return s.repo.UpdateProduct(ctx, tenantID, id, in)
}

func (s *Service) GetProduct(ctx context.Context, tenantID, id uuid.UUID) (*domain.ProductDetail, error) {
	return s.repo.GetProductDetail(ctx, tenantID, id)
}

func (s *Service) ListProducts(ctx context.Context, tenantID uuid.UUID, q *listquery.Query) ([]*domain.ProductListRow, int64, error) {
	return s.repo.ListProducts(ctx, tenantID, q)
}

func (s *Service) DeleteProduct(ctx context.Context, tenantID, id uuid.UUID) error {
	return s.repo.DeleteProduct(ctx, tenantID, id)
}

func (s *Service) Repo() domain.CatalogRepository { return s.repo }

// ── تولید گونه‌ها ───────────────────────────────────────────────────────

// AttributeSelection — مقادیر انتخاب‌شده‌ی یک ویژگی (به ترتیب نمایش)
type AttributeSelection struct {
	AttributeID uuid.UUID
	ValueIDs    []uuid.UUID
}

// GenerateCombinations — همه‌ی ترکیب‌ها به ترتیب قطعی (ترتیب ویژگی‌ها، سپس
// ترتیب مقادیر). گونه‌های موجود با همان ترکیب حفظ می‌شوند (شناسه، SKU،
// بارکد، قیمت و وضعیتشان)؛ فقط ترکیب‌های تازه اضافه می‌شوند. گونه‌های
// موجودی که دیگر در ترکیب‌ها نیستند حذف نمی‌شوند — در ذخیره، اگر حرکت
// داشته باشند غیرفعال و وگرنه حذف می‌شوند.
func GenerateCombinations(sel []AttributeSelection, existing []domain.VariantInput) []domain.VariantInput {
	combos := [][]domain.VariantValue{{}}
	for _, a := range sel {
		next := make([][]domain.VariantValue, 0, len(combos)*len(a.ValueIDs))
		for _, c := range combos {
			for _, v := range a.ValueIDs {
				cc := append(append([]domain.VariantValue{}, c...), domain.VariantValue{AttributeID: a.AttributeID, ValueID: v})
				next = append(next, cc)
			}
		}
		combos = next
	}
	byKey := map[string]domain.VariantInput{}
	for _, e := range existing {
		byKey[domain.CombinationKey(e.Values)] = e
	}
	out := make([]domain.VariantInput, 0, len(combos))
	for _, c := range combos {
		if len(c) == 0 {
			continue
		}
		if e, ok := byKey[domain.CombinationKey(c)]; ok {
			out = append(out, e)
			continue
		}
		out = append(out, domain.VariantInput{IsActive: true, Values: c})
	}
	return out
}

// ── حل قیمت (مرکزی؛ فروش، صندوق و فروشگاه در آینده فقط از این استفاده کنند) ──

// PriceRequest — قیمت فروش یک گونه
type PriceRequest struct {
	VariantID   uuid.UUID
	PriceListID *uuid.UUID // nil = فهرست پیش‌فرض شرکت
	UnitID      *uuid.UUID // واحد از فهرست شرکت؛ nil = واحد اصلی
	At          time.Time  // صفر = امروز
}

type ResolvedPrice struct {
	Price       decimal.Decimal
	PriceListID uuid.UUID // فهرستی که قیمت از آن آمد (در فهرست مشتق: فهرست پایه)
	Derived     bool      // با ضریب/افزوده‌ی فهرست مشتق محاسبه شد
	FromBase    bool      // قیمت واحد اصلی × ضریب تبدیل
}

// ResolvePrice — قیمت مؤثر:
//  1. در فهرست درخواستی: قیمت فعالِ معتبر در تاریخ برای همان واحد؛ نبود ←
//     قیمت واحد اصلی × ضریب تبدیل واحد. بین چند قیمت معتبر، تازه‌ترین شروع.
//  2. نبود در فهرست مشتق ← همین جست‌وجو در فهرست پایه، سپس × ضریب + افزوده
//     (زنجیره تا ۵ سطح). همه‌ی قیمت‌های زنجیره با یک کوئری خوانده می‌شوند.
func (s *Service) ResolvePrice(ctx context.Context, tenantID uuid.UUID, req PriceRequest) (*ResolvedPrice, error) {
	at := req.At
	if at.IsZero() {
		at = time.Now()
	}
	var list *domain.PriceList
	var err error
	if req.PriceListID != nil {
		list, err = s.repo.GetPriceList(ctx, tenantID, *req.PriceListID)
	} else {
		list, err = s.repo.DefaultPriceList(ctx, tenantID)
	}
	if err != nil {
		return nil, err
	}
	chain := []*domain.PriceList{list}
	for i := 0; i < 5 && chain[len(chain)-1].BasePriceListID != nil; i++ {
		base, err := s.repo.GetPriceList(ctx, tenantID, *chain[len(chain)-1].BasePriceListID)
		if err != nil {
			return nil, err
		}
		chain = append(chain, base)
	}
	var pu *domain.ProductUnit
	var puID *uuid.UUID
	factor := decimal.NewFromInt(1)
	if req.UnitID != nil {
		pu, err = s.repo.GetProductUnitForVariant(ctx, tenantID, req.VariantID, *req.UnitID)
		if err != nil {
			return nil, err
		}
		if !pu.IsBase {
			puID, factor = &pu.ID, pu.ConversionFactor
		}
	}
	ids := make([]uuid.UUID, len(chain))
	for i, l := range chain {
		ids[i] = l.ID
	}
	cands, err := s.repo.PriceCandidates(ctx, tenantID, req.VariantID, ids, puID, at)
	if err != nil {
		return nil, err
	}
	latest := func(list uuid.UUID, wantUnit *uuid.UUID) *domain.VariantPrice {
		var best *domain.VariantPrice
		for _, c := range cands {
			if c.PriceListID != list {
				continue
			}
			if (wantUnit == nil) != (c.ProductUnitID == nil) || (wantUnit != nil && *c.ProductUnitID != *wantUnit) {
				continue
			}
			if best == nil || startOf(c).After(startOf(best)) {
				best = c
			}
		}
		return best
	}
	for depth, l := range chain {
		var price decimal.Decimal
		fromBase := false
		if puID != nil {
			if p := latest(l.ID, puID); p != nil {
				price = p.Price
			} else if p := latest(l.ID, nil); p != nil {
				price, fromBase = p.Price.Mul(factor), true
			} else {
				continue
			}
		} else if p := latest(l.ID, nil); p != nil {
			price = p.Price
		} else {
			continue
		}
		// از فهرست پایه برگشت به فهرست درخواستی: ضریب و افزوده‌ی هر سطح
		for i := depth - 1; i >= 0; i-- {
			if m := chain[i].Multiplier; m != nil {
				price = price.Mul(*m)
			}
			if o := chain[i].Offset; o != nil {
				price = price.Add(*o)
			}
		}
		return &ResolvedPrice{Price: price.Round(4), PriceListID: l.ID, Derived: depth > 0, FromBase: fromBase}, nil
	}
	return nil, apperror.New("PRICE_NOT_FOUND", "برای این گونه در فهرست قیمت، قیمت معتبری نیست", 404)
}

func startOf(p *domain.VariantPrice) time.Time {
	if p.StartDate == nil {
		return time.Time{}
	}
	return *p.StartDate
}

// ── ردیابی: قلاب اعتبارسنجی برای رسید و حواله‌ی آینده ─────────────────────

// ValidateTracking — قاعده‌ی ردیابی برای یک ردیف تراکنش انبار:
//
//	بدون ردیابی: نه بچ، نه سریال
//	بچ:          بچ الزامی
//	سریال:       تعداد سریال‌ها = مقدار (عدد صحیح)، بدون تکرار
//
// اتصال کامل به رسید و حواله در کار طراحی رسید و حواله انجام می‌شود.
func ValidateTracking(t domain.TrackingType, qty decimal.Decimal, batchID *uuid.UUID, serials []string) error {
	bad := func(code, msg string) error { return apperror.New(code, msg, 400) }
	switch t {
	case domain.TrackingNone:
		if batchID != nil || len(serials) > 0 {
			return bad("TRACKING_NOT_APPLICABLE", "این کالا بچ یا سریال ندارد")
		}
	case domain.TrackingBatch:
		if batchID == nil {
			return bad("BATCH_REQUIRED", "برای این کالا شماره‌ی بچ الزامی است")
		}
	case domain.TrackingSerial:
		if !qty.Equal(qty.Truncate(0)) || int64(len(serials)) != qty.IntPart() {
			return bad("SERIAL_COUNT_MISMATCH", "تعداد شماره سریال‌ها باید با مقدار برابر باشد")
		}
		s := append([]string{}, serials...)
		sort.Strings(s)
		for i := 1; i < len(s); i++ {
			if s[i] == s[i-1] {
				return bad("DUPLICATE_SERIAL", "شماره سریال تکراری است: "+s[i])
			}
		}
	}
	return nil
}

// ── گزینه‌ها و قیمت پارامتری (قابلیت مستقل) ────────────────────────────

func (s *Service) ListOptions(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.ProductOption, error) {
	if s.options == nil {
		return []*domain.ProductOption{}, nil
	}
	return s.options.ListByProduct(ctx, tenantID, productID)
}

func (s *Service) ReplaceOptions(ctx context.Context, tenantID, productID uuid.UUID, in []domain.ProductOptionInput) error {
	if s.options == nil {
		return apperror.New("NOT_CONFIGURED", "گزینه‌های محصول پیکربندی نشده", 503)
	}
	if ok, err := s.repo.ProductExists(ctx, tenantID, productID); err != nil || !ok {
		if err == nil {
			err = apperror.New("PRODUCT_NOT_FOUND", "کالا یافت نشد", 404)
		}
		return err
	}
	return s.options.ReplaceForProduct(ctx, tenantID, productID, in)
}

// Quote — قیمت محصول پارامتری: قیمت پایه از سرویس حل قیمت (گونه‌ی پیش‌فرض،
// فهرست پیش‌فرض)، الگو از قیمت‌گذاری پارامتری کالا، و گزینه‌های انتخابی
func (s *Service) Quote(ctx context.Context, tenantID, productID uuid.UUID, sel []domain.OptionSelection) (*domain.PriceBreakdown, error) {
	det, err := s.repo.GetProductDetail(ctx, tenantID, productID)
	if err != nil {
		return nil, err
	}
	vid, err := s.repo.DefaultVariantID(ctx, tenantID, productID)
	if err != nil {
		return nil, err
	}
	base := decimal.Zero
	if p, err := s.ResolvePrice(ctx, tenantID, PriceRequest{VariantID: vid}); err == nil {
		base = p.Price
	}
	opts, err := s.ListOptions(ctx, tenantID, productID)
	if err != nil {
		return nil, err
	}
	return domain.ComputePrice(base, det.Parametric, opts, sel)
}
