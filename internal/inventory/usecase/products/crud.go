package products

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

var decimalZero = decimal.Zero

type CRUDUseCase struct {
	products   domain.ProductRepository
	units      domain.ProductUnitRepository
	options    domain.ProductOptionRepository
	categories domain.CategoryRepository
}

// SetCategoryRepo — برای کدگذاری خودکار بر اساس کد گروه کالا
func (uc *CRUDUseCase) SetCategoryRepo(c domain.CategoryRepository) { uc.categories = c }

// NextCode — کد پیشنهادی کالای جدید. اگر گروه کالا کد داشته باشد، کد کالا
// با آن شروع می‌شود (گروه ۱۲۰۱ → ۱۲۰۱۰۰۰۱)؛ وگرنه ادامه‌ی شماره‌ی کدهای عددی.
func (uc *CRUDUseCase) NextCode(ctx context.Context, tenantID uuid.UUID, categoryID *uuid.UUID) (string, error) {
	prefix := ""
	if categoryID != nil && uc.categories != nil {
		if c, err := uc.categories.GetByID(ctx, tenantID, *categoryID); err == nil {
			prefix = c.Code
		}
	}
	return uc.products.NextCode(ctx, tenantID, prefix)
}

func NewCRUDUseCase(products domain.ProductRepository) *CRUDUseCase {
	return &CRUDUseCase{products: products}
}

// SetUnitRepo — تزریق repository واحدهای فرعی (اختیاری، در container).
func (uc *CRUDUseCase) SetUnitRepo(units domain.ProductUnitRepository) {
	uc.units = units
}

// SetOptionRepo — تزریق repository گزینه‌های محصول پارامتری
func (uc *CRUDUseCase) SetOptionRepo(o domain.ProductOptionRepository) { uc.options = o }

// loadUnits — واحدهای فرعی را روی محصول پر می‌کند (اگر repo تزریق شده باشد).
func (uc *CRUDUseCase) loadUnits(ctx context.Context, p *domain.Product) {
	if uc.units == nil || p == nil {
		return
	}
	units, err := uc.units.ListByProduct(ctx, p.TenantID, p.ID)
	if err == nil {
		p.Units = units
	}
	if uc.options != nil {
		if opts, err := uc.options.ListByProduct(ctx, p.TenantID, p.ID); err == nil {
			p.Options = opts
		}
	}
	if p.HasVariants {
		if vs, err := uc.products.ListVariants(ctx, p.TenantID, p.ID); err == nil {
			p.Variants = vs
		}
	}
}

func (uc *CRUDUseCase) Create(ctx context.Context, in *domain.CreateProductInput) (*domain.Product, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام کالا الزامی است", 400)
	}
	if in.Code == "" {
		code, err := uc.NextCode(ctx, in.TenantID, in.CategoryID)
		if err != nil {
			return nil, err
		}
		in.Code = code
	}
	if in.BaseUnit == "" {
		in.BaseUnit = "عدد"
	}
	if in.ProductType == "" {
		in.ProductType = domain.ProductTypeGoods
	}
	if !domain.ValidProductType(in.ProductType) {
		return nil, apperror.New("INVALID_PRODUCT_TYPE", "نوع کالا نامعتبر است", 400)
	}
	// خدمات track stock نمی‌شوند
	if in.ProductType == domain.ProductTypeService {
		in.TrackStock = false
		in.TrackingMode = domain.TrackingNone
	}
	return uc.products.Create(ctx, in)
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateProductInput) (*domain.Product, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Code = strings.TrimSpace(in.Code)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام الزامی است", 400)
	}
	if len([]rune(in.Code)) > 50 {
		return nil, apperror.New("INVALID_INPUT", "کد کالا حداکثر ۵۰ کاراکتر است", 400)
	}
	return uc.products.Update(ctx, tenantID, id, in)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	hasMovements, err := uc.products.HasMovements(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if hasMovements {
		return apperror.New("HAS_MOVEMENTS",
			"این محصول دارای گردش انبار است — به‌جای حذف، غیرفعالش کنید", 400)
	}
	return uc.products.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Product, error) {
	p, err := uc.products.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	uc.loadUnits(ctx, p)
	return p, nil
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListProductOptions) ([]*domain.Product, int64, error) {
	return uc.products.List(ctx, tenantID, opts)
}

func (uc *CRUDUseCase) Search(ctx context.Context, tenantID uuid.UUID, query string) ([]*domain.Product, error) {
	if strings.TrimSpace(query) == "" {
		return []*domain.Product{}, nil
	}
	list, err := uc.products.Search(ctx, tenantID, query, 20)
	if err != nil {
		return nil, err
	}
	// گزینه‌های کالای پارامتری را هم بارگذاری کن.
	// بدون این، انتخابگر کالا در فاکتور فروش نمی‌داند کالا ابعادی است و
	// فرم عرض/ارتفاع زیر ردیف ظاهر نمی‌شود. فقط برای کالاهای پارامتری
	// کوئری می‌زنیم تا جستجوی معمولی کند نشود.
	if uc.options != nil {
		for _, p := range list {
			if p.PricingMode == "" || p.PricingMode == domain.PricingFixed {
				continue
			}
			if opts, oerr := uc.options.ListByProduct(ctx, tenantID, p.ID); oerr == nil {
				p.Options = opts
			}
		}
	}
	return list, nil
}

// GetByID — alias for handler convenience
func (uc *CRUDUseCase) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Product, error) {
	p, err := uc.products.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	uc.loadUnits(ctx, p)
	return p, nil
}

// ListUnits — واحدهای فرعی یک کالا
func (uc *CRUDUseCase) ListUnits(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.ProductUnit, error) {
	if uc.units == nil {
		return []*domain.ProductUnit{}, nil
	}
	return uc.units.ListByProduct(ctx, tenantID, productID)
}

// ReplaceUnits — جایگزینی کامل واحدهای فرعی یک کالا
func (uc *CRUDUseCase) ReplaceUnits(ctx context.Context, tenantID, productID uuid.UUID, units []domain.ProductUnitInput) error {
	if uc.units == nil {
		return apperror.New("NOT_SUPPORTED", "مدیریت واحد فرعی در دسترس نیست", 500)
	}
	// اعتبارسنجی: نام‌ها یکتا و ضریب مثبت
	seen := map[string]bool{}
	for i := range units {
		units[i].UnitName = strings.TrimSpace(units[i].UnitName)
		if units[i].UnitName == "" {
			continue
		}
		if units[i].ConversionToBase.LessThanOrEqual(decimalZero) {
			return apperror.New("INVALID_INPUT", "ضریب تبدیل باید بزرگ‌تر از صفر باشد", 400)
		}
		if seen[units[i].UnitName] {
			return apperror.New("INVALID_INPUT", "نام واحد تکراری است: "+units[i].UnitName, 400)
		}
		seen[units[i].UnitName] = true
	}
	return uc.units.ReplaceForProduct(ctx, tenantID, productID, units)
}

// UpdateImageURL — به‌روزرسانی فقط فیلد image_url (Phase 4.2)
// خالی‌گذاشتن imageURL یعنی حذف عکس
func (uc *CRUDUseCase) UpdateImageURL(
	ctx context.Context, tenantID, id uuid.UUID, imageURL string,
) error {
	return uc.products.UpdateImageURL(ctx, tenantID, id, imageURL)
}


// ── محصول پارامتری ───────────────────────────────────────────────

func (uc *CRUDUseCase) ListOptions(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.ProductOption, error) {
	if uc.options == nil {
		return []*domain.ProductOption{}, nil
	}
	return uc.options.ListByProduct(ctx, tenantID, productID)
}

func (uc *CRUDUseCase) ReplaceOptions(ctx context.Context, tenantID, productID uuid.UUID, in []domain.ProductOptionInput) error {
	if uc.options == nil {
		return apperror.New("NOT_SUPPORTED", "گزینه‌های محصول در دسترس نیست", 500)
	}
	seen := map[string]bool{}
	for i := range in {
		in[i].Key = strings.TrimSpace(in[i].Key)
		in[i].Label = strings.TrimSpace(in[i].Label)
		if in[i].Key == "" {
			continue
		}
		if seen[in[i].Key] {
			return apperror.New("INVALID_INPUT", "کلید گزینه تکراری است: "+in[i].Key, 400)
		}
		seen[in[i].Key] = true
		switch in[i].Kind {
		case domain.OptionSelect, domain.OptionNumber, domain.OptionAddon:
		default:
			return apperror.New("INVALID_INPUT", "نوع گزینه نامعتبر است: "+string(in[i].Kind), 400)
		}
	}
	return uc.options.ReplaceForProduct(ctx, tenantID, productID, in)
}

func (uc *CRUDUseCase) UpdatePricing(ctx context.Context, tenantID, productID uuid.UUID, mode domain.PricingMode, basePrice decimal.Decimal, unitLabel string) error {
	switch mode {
	case domain.PricingFixed, domain.PricingPerUnit, domain.PricingPerArea, domain.PricingPerLength:
	default:
		return apperror.New("INVALID_INPUT", "روش قیمت‌گذاری نامعتبر است", 400)
	}
	if basePrice.IsNegative() {
		return apperror.New("INVALID_INPUT", "قیمت پایه نمی‌تواند منفی باشد", 400)
	}
	return uc.products.UpdatePricing(ctx, tenantID, productID, mode, basePrice, strings.TrimSpace(unitLabel))
}

// Quote — محاسبه‌ی قیمت یک واحد با گزینه‌های انتخابی (برای فرم فاکتور و فروشگاه آنلاین)
func (uc *CRUDUseCase) Quote(ctx context.Context, tenantID, productID uuid.UUID, sel []domain.OptionSelection) (*domain.PriceBreakdown, error) {
	p, err := uc.GetByID(ctx, tenantID, productID)
	if err != nil {
		return nil, err
	}
	bd, err := domain.ComputePrice(p, p.Options, sel)
	if err != nil {
		return nil, apperror.New("INVALID_OPTIONS", err.Error(), 400)
	}
	return bd, nil
}


// ── واریانت (رنگ/سایز با موجودی جدا) ─────────────────────────────

func (uc *CRUDUseCase) ListVariants(ctx context.Context, tenantID, parentID uuid.UUID) ([]*domain.Product, error) {
	return uc.products.ListVariants(ctx, tenantID, parentID)
}

// GenerateVariants — از گزینه‌های «انتخابی» کالا، همه‌ی ترکیب‌ها را به‌عنوان فرزند می‌سازد.
// idempotent: ترکیب‌های موجود دوباره ساخته نمی‌شوند (ON CONFLICT روی کد).
// اگر optionKeys خالی باشد، همه‌ی گزینه‌های select استفاده می‌شوند.
func (uc *CRUDUseCase) GenerateVariants(ctx context.Context, tenantID, parentID uuid.UUID, optionKeys []string) ([]*domain.Product, error) {
	parent, err := uc.GetByID(ctx, tenantID, parentID)
	if err != nil {
		return nil, err
	}
	if parent.ParentProductID != nil {
		return nil, apperror.New("INVALID_INPUT", "یک واریانت نمی‌تواند خودش واریانت داشته باشد", 400)
	}
	// گزینه‌های select انتخاب‌شده
	want := map[string]bool{}
	for _, k := range optionKeys {
		want[k] = true
	}
	var axes []*domain.ProductOption
	for _, o := range parent.Options {
		if o.Kind != domain.OptionSelect {
			continue
		}
		if len(want) > 0 && !want[o.Key] {
			continue
		}
		if len(o.Values) > 0 {
			axes = append(axes, o)
		}
	}
	if len(axes) == 0 {
		return nil, apperror.New("NO_AXES", "برای ساخت واریانت، حداقل یک گزینه‌ی انتخابی (مثل رنگ یا سایز) با مقدار لازم است", 400)
	}
	if len(axes) > 3 {
		return nil, apperror.New("TOO_MANY_AXES", "حداکثر ۳ محور واریانت (مثلاً رنگ × سایز × جنس)", 400)
	}

	// ضرب دکارتی
	combos := [][]int{{}}
	for _, ax := range axes {
		var next [][]int
		for _, c := range combos {
			for vi, v := range ax.Values {
				if !v.IsActive {
					continue
				}
				nc := append(append([]int{}, c...), vi)
				next = append(next, nc)
			}
		}
		combos = next
	}
	if len(combos) > 200 {
		return nil, apperror.New("TOO_MANY_VARIANTS", "تعداد ترکیب‌ها بیش از ۲۰۰ است — مقادیر را کم کنید", 400)
	}

	if !parent.HasVariants {
		if err := uc.products.SetHasVariants(ctx, tenantID, parentID, true); err != nil {
			return nil, err
		}
	}
	created := make([]*domain.Product, 0, len(combos))
	for _, c := range combos {
		attrs := map[string]string{}
		var suf []string
		for ai, vi := range c {
			attrs[axes[ai].Label] = axes[ai].Values[vi].Value
			suf = append(suf, codeToken(axes[ai].Values[vi].Value))
		}
		p, err := uc.products.CreateVariant(ctx, parent, domain.VariantSpec{
			Attrs: attrs, CodeSuffix: strings.Join(suf, "-"), IsActive: true,
		})
		if err != nil {
			return nil, err
		}
		created = append(created, p)
	}
	return created, nil
}

func (uc *CRUDUseCase) UpdateVariant(ctx context.Context, tenantID, id uuid.UUID, barcode string, isActive bool) error {
	return uc.products.UpdateVariant(ctx, tenantID, id, strings.TrimSpace(barcode), isActive)
}

// codeToken — پسوند کد از مقدار (فارسی → همان مقدار کوتاه؛ لاتین → حروف بزرگ)
func codeToken(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "X"
	}
	// اگر لاتین است، حروف بزرگ و حداکثر ۴ کاراکتر
	ascii := true
	for _, r := range v {
		if r > 127 {
			ascii = false
			break
		}
	}
	if ascii {
		up := strings.ToUpper(strings.ReplaceAll(v, " ", ""))
		if len(up) > 4 {
			up = up[:4]
		}
		return up
	}
	// فارسی: حداکثر ۴ نویسه (rune)
	rs := []rune(strings.ReplaceAll(v, " ", ""))
	if len(rs) > 4 {
		rs = rs[:4]
	}
	return string(rs)
}


// UpdateProductionMode — «ساخت بر اساس سفارش» برای کالای تولیدی/سفارشی
func (uc *CRUDUseCase) UpdateProductionMode(ctx context.Context, tenantID, productID uuid.UUID, mode domain.ProductionMode, src domain.MTOQuantitySource) error {
	switch mode {
	case domain.ProductionNone, domain.ProductionOnOrder, domain.ProductionManual:
	default:
		return apperror.New("INVALID_INPUT", "حالت تولید نامعتبر است", 400)
	}
	switch src {
	case domain.MTOFromQuantity, domain.MTOFromBaseUnits, "":
		if src == "" {
			src = domain.MTOFromQuantity
		}
	default:
		return apperror.New("INVALID_INPUT", "مبنای مقدار نامعتبر است", 400)
	}
	return uc.products.UpdateProductionMode(ctx, tenantID, productID, mode, src)
}

// IDsInCategoryTree — کالاهای یک دسته و همه‌ی زیرشاخه‌هایش (فیلتر گزارش‌ها)
func (uc *CRUDUseCase) IDsInCategoryTree(ctx context.Context, tenantID, categoryID uuid.UUID) ([]uuid.UUID, error) {
	return uc.products.IDsInCategoryTree(ctx, tenantID, categoryID)
}
