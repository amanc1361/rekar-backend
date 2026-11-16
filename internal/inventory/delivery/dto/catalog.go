package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ═══════════════════════════════════════════════════════════════════════
// DTOهای کاتالوگ کالا. واحدها در API همیشه «واحد از فهرست شرکت» (unit_id)
// هستند، نه شناسه‌ی داخلی واحدِ کالا — ساختار دیتابیس به UI نشت نمی‌کند.
// مبالغ و مقادیر رشته‌ی دهدهی‌اند؛ تاریخ‌ها YYYY-MM-DD.
// ═══════════════════════════════════════════════════════════════════════

type ProductUnitReq struct {
	UnitID           uuid.UUID `json:"unit_id"`
	ConversionFactor string    `json:"conversion_factor"`
	IsActive         bool      `json:"is_active"`
}

type BarcodeReq struct {
	Barcode   string     `json:"barcode"`
	UnitID    *uuid.UUID `json:"unit_id"` // null = واحد اصلی
	IsPrimary bool       `json:"is_primary"`
}

type PriceReq struct {
	PriceListID uuid.UUID  `json:"price_list_id"`
	UnitID      *uuid.UUID `json:"unit_id"` // null = واحد اصلی
	Price       string     `json:"price"`
	StartDate   *string    `json:"start_date"`
	EndDate     *string    `json:"end_date"`
	IsActive    bool       `json:"is_active"`
}

type VariantValueReq struct {
	AttributeID uuid.UUID `json:"attribute_id"`
	ValueID     uuid.UUID `json:"value_id"`
}

type VariantReq struct {
	ID                  *uuid.UUID        `json:"id"`
	SKU                 *string           `json:"sku"`
	IsActive            bool              `json:"is_active"`
	Values              []VariantValueReq `json:"values"`
	Barcodes            []BarcodeReq      `json:"barcodes"`
	Prices              []PriceReq        `json:"prices"`
	SpecificationValues json.RawMessage   `json:"specification_values"`
}

type ParametricReq struct {
	Mode      string `json:"mode"`
	UnitLabel string `json:"unit_label"`
}

// SaveProductRequest — یک ساختار برای تعریف و ویرایش کالا
type SaveProductRequest struct {
	Code                     string           `json:"code"`
	Name                     string           `json:"name"`
	Description              string           `json:"description"`
	CategoryID               *uuid.UUID       `json:"category_id"`
	ProductType              string           `json:"product_type"`
	BaseUnitID               uuid.UUID        `json:"base_unit_id"`
	StructureType            string           `json:"structure_type"`
	TrackingType             string           `json:"tracking_type"`
	ReorderPoint             string           `json:"reorder_point"`
	TaxProfileID             *uuid.UUID       `json:"tax_profile_id"`
	IsActive                 bool             `json:"is_active"`
	SpecificationDefinitions json.RawMessage  `json:"specification_definitions"`
	SpecificationValues      json.RawMessage  `json:"specification_values"`
	Units                    []ProductUnitReq `json:"units"`
	Parametric               *ParametricReq   `json:"parametric"`
	// کالای ساده
	SKU      *string      `json:"sku"`
	Barcodes []BarcodeReq `json:"barcodes"`
	Prices   []PriceReq   `json:"prices"`
	// کالای متغیر
	AttributeIDs []uuid.UUID  `json:"attribute_ids"`
	Variants     []VariantReq `json:"variants"`
}

func dec(field, v string) (decimal.Decimal, error) {
	if v == "" {
		return decimal.Zero, nil
	}
	d, err := decimal.NewFromString(v)
	if err != nil {
		return decimal.Zero, apperror.New("INVALID_NUMBER", "عدد نامعتبر در «"+field+"»: "+v, 400)
	}
	return d, nil
}

func date(v *string) (*time.Time, error) {
	if v == nil || *v == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", *v)
	if err != nil {
		return nil, apperror.New("INVALID_DATE", "تاریخ نامعتبر: "+*v, 400)
	}
	return &t, nil
}

func barcodes(in []BarcodeReq) []domain.BarcodeInput {
	out := make([]domain.BarcodeInput, 0, len(in))
	for _, b := range in {
		out = append(out, domain.BarcodeInput{Barcode: b.Barcode, UnitID: b.UnitID, IsPrimary: b.IsPrimary})
	}
	return out
}

func prices(in []PriceReq) ([]domain.PriceInput, error) {
	out := make([]domain.PriceInput, 0, len(in))
	for _, p := range in {
		price, err := dec("قیمت", p.Price)
		if err != nil {
			return nil, err
		}
		start, err := date(p.StartDate)
		if err != nil {
			return nil, err
		}
		end, err := date(p.EndDate)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.PriceInput{PriceListID: p.PriceListID, UnitID: p.UnitID, Price: price, StartDate: start, EndDate: end, IsActive: p.IsActive})
	}
	return out, nil
}

// ToInput — درخواست ← ورودی دامنه
func (r *SaveProductRequest) ToInput() (*domain.SaveProductInput, error) {
	rp, err := dec("نقطه سفارش", r.ReorderPoint)
	if err != nil {
		return nil, err
	}
	in := &domain.SaveProductInput{Code: r.Code, Name: r.Name, Description: r.Description, CategoryID: r.CategoryID,
		ProductType: domain.ProductType(r.ProductType), BaseUnitID: r.BaseUnitID, StructureType: domain.StructureType(r.StructureType),
		TrackingType: domain.TrackingType(r.TrackingType), ReorderPoint: rp, TaxProfileID: r.TaxProfileID, IsActive: r.IsActive,
		SKU: r.SKU, Barcodes: barcodes(r.Barcodes), AttributeIDs: r.AttributeIDs,
		SpecificationDefinitions: r.SpecificationDefinitions, SpecificationValues: r.SpecificationValues}
	for _, u := range r.Units {
		f, err := dec("ضریب تبدیل", u.ConversionFactor)
		if err != nil {
			return nil, err
		}
		in.Units = append(in.Units, domain.ProductUnitInput{UnitID: u.UnitID, ConversionFactor: f, IsActive: u.IsActive})
	}
	if r.Parametric != nil && r.Parametric.Mode != "" {
		in.Parametric = &domain.ParametricPricing{Mode: domain.PricingMode(r.Parametric.Mode), UnitLabel: r.Parametric.UnitLabel}
	}
	if in.Prices, err = prices(r.Prices); err != nil {
		return nil, err
	}
	for _, v := range r.Variants {
		vi := domain.VariantInput{ID: v.ID, SKU: v.SKU, IsActive: v.IsActive, Barcodes: barcodes(v.Barcodes), SpecificationValues: v.SpecificationValues}
		for _, vv := range v.Values {
			vi.Values = append(vi.Values, domain.VariantValue{AttributeID: vv.AttributeID, ValueID: vv.ValueID})
		}
		if vi.Prices, err = prices(v.Prices); err != nil {
			return nil, err
		}
		in.Variants = append(in.Variants, vi)
	}
	return in, nil
}

// ── پاسخ جزئیات ─────────────────────────────────────────────────────────

type ProductUnitResp struct {
	ID               uuid.UUID `json:"id"`
	UnitID           uuid.UUID `json:"unit_id"`
	UnitName         string    `json:"unit_name"`
	ConversionFactor string    `json:"conversion_factor"`
	IsBase           bool      `json:"is_base"`
	IsActive         bool      `json:"is_active"`
}

type AttributeValueResp struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Value     string    `json:"value"`
	SortOrder int       `json:"sort_order"`
	IsActive  bool      `json:"is_active"`
}

type AttributeResp struct {
	ID       uuid.UUID            `json:"id"`
	Code     string               `json:"code"`
	Name     string               `json:"name"`
	IsActive bool                 `json:"is_active"`
	Values   []AttributeValueResp `json:"values"`
}

type BarcodeResp struct {
	ID        uuid.UUID  `json:"id"`
	Barcode   string     `json:"barcode"`
	UnitID    *uuid.UUID `json:"unit_id"`
	IsPrimary bool       `json:"is_primary"`
	IsActive  bool       `json:"is_active"`
}

type PriceResp struct {
	ID          uuid.UUID  `json:"id"`
	PriceListID uuid.UUID  `json:"price_list_id"`
	UnitID      *uuid.UUID `json:"unit_id"`
	Price       string     `json:"price"`
	StartDate   *string    `json:"start_date"`
	EndDate     *string    `json:"end_date"`
	IsActive    bool       `json:"is_active"`
}

type VariantResp struct {
	ID                  uuid.UUID         `json:"id"`
	SKU                 *string           `json:"sku"`
	IsDefault           bool              `json:"is_default"`
	IsActive            bool              `json:"is_active"`
	Label               string            `json:"label"`
	HasTransactions     bool              `json:"has_transactions"`
	Values              []VariantValueReq `json:"values"`
	Barcodes            []BarcodeResp     `json:"barcodes"`
	Prices              []PriceResp       `json:"prices"`
	SpecificationValues json.RawMessage   `json:"specification_values"`
}

type ImageResp struct {
	ID        uuid.UUID  `json:"id"`
	VariantID *uuid.UUID `json:"variant_id"`
	ThumbURL  string     `json:"thumb_url"`
	CardURL   string     `json:"card_url"`
	LargeURL  string     `json:"large_url"`
	AltText   string     `json:"alt_text"`
	SortOrder int        `json:"sort_order"`
	IsPrimary bool       `json:"is_primary"`
}

type ProductDetailResp struct {
	ID                       uuid.UUID         `json:"id"`
	Code                     string            `json:"code"`
	Name                     string            `json:"name"`
	Description              string            `json:"description"`
	CategoryID               *uuid.UUID        `json:"category_id"`
	ProductType              string            `json:"product_type"`
	BaseUnitID               uuid.UUID         `json:"base_unit_id"`
	BaseUnitName             string            `json:"base_unit_name"`
	StructureType            string            `json:"structure_type"`
	TrackingType             string            `json:"tracking_type"`
	ReorderPoint             string            `json:"reorder_point"`
	TaxProfileID             *uuid.UUID        `json:"tax_profile_id"`
	IsActive                 bool              `json:"is_active"`
	HasTransactions          bool              `json:"has_transactions"`
	SpecificationDefinitions json.RawMessage   `json:"specification_definitions"`
	SpecificationValues      json.RawMessage   `json:"specification_values"`
	Units                    []ProductUnitResp `json:"units"`
	Attributes               []AttributeResp   `json:"attributes"`
	Variants                 []VariantResp     `json:"variants"`
	Images                   []ImageResp       `json:"images"`
	Parametric               *ParametricReq    `json:"parametric"`
	CreatedAt                time.Time         `json:"created_at"`
	UpdatedAt                time.Time         `json:"updated_at"`
}

func ymd(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

func ToAttributeResp(a *domain.ProductAttribute) AttributeResp {
	r := AttributeResp{ID: a.ID, Code: a.Code, Name: a.Name, IsActive: a.IsActive, Values: []AttributeValueResp{}}
	for _, v := range a.Values {
		r.Values = append(r.Values, AttributeValueResp{ID: v.ID, Code: v.Code, Value: v.Value, SortOrder: v.SortOrder, IsActive: v.IsActive})
	}
	return r
}

// ToProductDetailResp — شناسه‌ی داخلی واحدِ کالا ← واحد فهرست شرکت
func ToProductDetailResp(d *domain.ProductDetail) *ProductDetailResp {
	p := d.Product
	r := &ProductDetailResp{ID: p.ID, Code: p.Code, Name: p.Name, Description: p.Description, CategoryID: p.CategoryID,
		ProductType: string(p.ProductType), BaseUnitID: p.BaseUnitID, BaseUnitName: d.BaseUnitName, StructureType: string(p.StructureType),
		TrackingType: string(p.TrackingType), ReorderPoint: p.ReorderPoint.String(), TaxProfileID: p.TaxProfileID, IsActive: p.IsActive,
		HasTransactions: d.HasTransactions, SpecificationDefinitions: p.SpecificationDefinitions, SpecificationValues: p.SpecificationValues, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		Units: []ProductUnitResp{}, Attributes: []AttributeResp{}, Variants: []VariantResp{}, Images: []ImageResp{}}
	unitOf := map[uuid.UUID]uuid.UUID{}
	for _, u := range d.Units {
		unitOf[u.ID] = u.UnitID
		r.Units = append(r.Units, ProductUnitResp{ID: u.ID, UnitID: u.UnitID, UnitName: u.UnitName,
			ConversionFactor: u.ConversionFactor.String(), IsBase: u.IsBase, IsActive: u.IsActive})
	}
	mapUnit := func(pu *uuid.UUID) *uuid.UUID {
		if pu == nil {
			return nil
		}
		u := unitOf[*pu]
		return &u
	}
	for _, a := range d.Attributes {
		r.Attributes = append(r.Attributes, ToAttributeResp(a))
	}
	byVariant := map[uuid.UUID]*VariantResp{}
	for _, v := range d.Variants {
		vr := VariantResp{ID: v.ID, SKU: v.SKU, IsDefault: v.IsDefault, IsActive: v.IsActive, Label: v.Label, SpecificationValues: v.SpecificationValues,
			HasTransactions: v.HasTransactions, Values: []VariantValueReq{}, Barcodes: []BarcodeResp{}, Prices: []PriceResp{}}
		for _, vv := range v.Values {
			vr.Values = append(vr.Values, VariantValueReq{AttributeID: vv.AttributeID, ValueID: vv.ValueID})
		}
		r.Variants = append(r.Variants, vr)
	}
	for i := range r.Variants {
		byVariant[r.Variants[i].ID] = &r.Variants[i]
	}
	for _, b := range d.Barcodes {
		if v := byVariant[b.VariantID]; v != nil {
			v.Barcodes = append(v.Barcodes, BarcodeResp{ID: b.ID, Barcode: b.Barcode, UnitID: mapUnit(b.ProductUnitID), IsPrimary: b.IsPrimary, IsActive: b.IsActive})
		}
	}
	for _, p := range d.Prices {
		if v := byVariant[p.VariantID]; v != nil {
			v.Prices = append(v.Prices, PriceResp{ID: p.ID, PriceListID: p.PriceListID, UnitID: mapUnit(p.ProductUnitID),
				Price: p.Price.String(), StartDate: ymd(p.StartDate), EndDate: ymd(p.EndDate), IsActive: p.IsActive})
		}
	}
	for _, im := range d.Images {
		r.Images = append(r.Images, ImageResp{ID: im.ID, VariantID: im.VariantID, ThumbURL: im.ThumbURL, CardURL: im.CardURL,
			LargeURL: im.LargeURL, AltText: im.AltText, SortOrder: im.SortOrder, IsPrimary: im.IsPrimary})
	}
	if d.Parametric != nil {
		r.Parametric = &ParametricReq{Mode: string(d.Parametric.Mode), UnitLabel: d.Parametric.UnitLabel}
	}
	return r
}

// ── لیست، فهرست‌های پایه، گونه ───────────────────────────────────────────

type ProductListResp struct {
	ID            uuid.UUID `json:"id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	Category      string    `json:"category"`
	ProductType   string    `json:"product_type"`
	StructureType string    `json:"structure_type"`
	BaseUnit      string    `json:"base_unit"`
	TrackingType  string    `json:"tracking_type"`
	ReorderPoint  string    `json:"reorder_point"`
	VariantCount  int       `json:"variant_count"`
	PrimaryImage  string    `json:"primary_image"`
	IsActive      bool      `json:"is_active"`
}

func ToProductListResp(x *domain.ProductListRow) ProductListResp {
	return ProductListResp{ID: x.ID, Code: x.Code, Name: x.Name, Category: x.Category, ProductType: string(x.ProductType),
		StructureType: string(x.StructureType), BaseUnit: x.BaseUnit, TrackingType: string(x.TrackingType),
		ReorderPoint: x.ReorderPoint.String(), VariantCount: x.VariantCount, PrimaryImage: x.PrimaryImage, IsActive: x.IsActive}
}

type VariantInfoResp struct {
	VariantID    uuid.UUID `json:"variant_id"`
	ProductID    uuid.UUID `json:"product_id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	Label        string    `json:"label"`
	DisplayName  string    `json:"display_name"`
	BaseUnit     string    `json:"base_unit"`
	ProductType  string    `json:"product_type"`
	TrackingType string    `json:"tracking_type"`
	IsActive     bool      `json:"is_active"`
}

func ToVariantInfoResp(v *domain.VariantInfo) VariantInfoResp {
	return VariantInfoResp{VariantID: v.VariantID, ProductID: v.ProductID, Code: v.Code, Name: v.Name, Label: v.Label,
		DisplayName: v.DisplayName, BaseUnit: v.BaseUnit, ProductType: string(v.ProductType), TrackingType: string(v.TrackingType), IsActive: v.IsActive}
}

type TaxProfileReq struct {
	Title     string `json:"title"`
	Rate      string `json:"rate"`
	IsDefault bool   `json:"is_default"`
	IsActive  bool   `json:"is_active"`
}

type TaxProfileResp struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Rate      string    `json:"rate"`
	IsDefault bool      `json:"is_default"`
	IsActive  bool      `json:"is_active"`
}

func ToTaxProfileResp(t *domain.TaxProfile) TaxProfileResp {
	return TaxProfileResp{ID: t.ID, Title: t.Title, Rate: t.Rate.String(), IsDefault: t.IsDefault, IsActive: t.IsActive}
}

type PriceListReq struct {
	Code            string     `json:"code"`
	Title           string     `json:"title"`
	CurrencyCode    string     `json:"currency_code"`
	BasePriceListID *uuid.UUID `json:"base_price_list_id"`
	Multiplier      *string    `json:"price_multiplier"`
	Offset          *string    `json:"price_offset"`
	IsDefault       bool       `json:"is_default"`
	IsActive        bool       `json:"is_active"`
}

type PriceListResp struct {
	ID              uuid.UUID  `json:"id"`
	Code            string     `json:"code"`
	Title           string     `json:"title"`
	CurrencyCode    string     `json:"currency_code"`
	BasePriceListID *uuid.UUID `json:"base_price_list_id"`
	Multiplier      *string    `json:"price_multiplier"`
	Offset          *string    `json:"price_offset"`
	IsDefault       bool       `json:"is_default"`
	IsActive        bool       `json:"is_active"`
}

func decPtrStr(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	s := d.String()
	return &s
}

func ToPriceListResp(p *domain.PriceList) PriceListResp {
	return PriceListResp{ID: p.ID, Code: p.Code, Title: p.Title, CurrencyCode: p.CurrencyCode, BasePriceListID: p.BasePriceListID,
		Multiplier: decPtrStr(p.Multiplier), Offset: decPtrStr(p.Offset), IsDefault: p.IsDefault, IsActive: p.IsActive}
}

// ToDomain — فهرست قیمت
func (r *PriceListReq) ToDomain(id uuid.UUID) (*domain.PriceList, error) {
	p := &domain.PriceList{ID: id, Code: r.Code, Title: r.Title, CurrencyCode: r.CurrencyCode, BasePriceListID: r.BasePriceListID,
		IsDefault: r.IsDefault, IsActive: r.IsActive}
	if r.Multiplier != nil && *r.Multiplier != "" {
		m, err := dec("ضریب", *r.Multiplier)
		if err != nil {
			return nil, err
		}
		p.Multiplier = &m
	}
	if r.Offset != nil && *r.Offset != "" {
		o, err := dec("افزوده", *r.Offset)
		if err != nil {
			return nil, err
		}
		p.Offset = &o
	}
	return p, nil
}

func (r *TaxProfileReq) ToDomain(id uuid.UUID) (*domain.TaxProfile, error) {
	rate, err := dec("نرخ", r.Rate)
	if err != nil {
		return nil, err
	}
	return &domain.TaxProfile{ID: id, Title: r.Title, Rate: rate, IsDefault: r.IsDefault, IsActive: r.IsActive}, nil
}

type AttributeReq struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
	Values   []struct {
		ID       *uuid.UUID `json:"id"`
		Code     string     `json:"code"`
		Value    string     `json:"value"`
		IsActive bool       `json:"is_active"`
	} `json:"values"`
}

func (r *AttributeReq) ToDomain(id uuid.UUID) *domain.ProductAttribute {
	a := &domain.ProductAttribute{ID: id, Code: r.Code, Name: r.Name, IsActive: r.IsActive}
	for _, v := range r.Values {
		av := &domain.ProductAttributeValue{Code: v.Code, Value: v.Value, IsActive: v.IsActive}
		if v.ID != nil {
			av.ID = *v.ID
		}
		if av.Code == "" {
			av.Code = av.Value
		}
		a.Values = append(a.Values, av)
	}
	return a
}

// GenerateVariantsReq — پیش‌نمایش ترکیب‌ها (بدون ذخیره)
type GenerateVariantsReq struct {
	Attributes []struct {
		AttributeID uuid.UUID   `json:"attribute_id"`
		ValueIDs    []uuid.UUID `json:"value_ids"`
	} `json:"attributes"`
	Existing []VariantReq `json:"existing"`
}
