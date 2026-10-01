package catalog_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/invtest"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

// آزمون‌های کاتالوگ کالا (بند ۶۳) روی PostgreSQL:
//
//	REKAR_TEST_DB='postgres:///m108b?host=/tmp&port=5433&user=postgres' go test ./internal/inventory/usecase/catalog/

type env struct {
	t    *testing.T
	ctx  context.Context
	db   *pgxpool.Pool
	svc  *catalog.Service
	user uuid.UUID
}

func code(err error) string {
	if ae, ok := err.(*apperror.AppError); ok {
		if ae.Code == "INTERNAL_ERROR" || ae.Code == "INTERNAL" {
			return ae.Code + ":" + fmt.Sprint(errors.Unwrap(ae))
		}
		return ae.Code
	}
	if err != nil {
		return "OTHER:" + err.Error()
	}
	return ""
}

func setup(t *testing.T) *env {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(db.Close)
	e := &env{t: t, ctx: ctx, db: db, svc: catalog.NewService(repository.NewCatalogRepo(db))}
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user)
	return e
}

// tenant — شرکت تازه؛ تریگر ثبت شرکت واحدها، مالیات و فهرست قیمت پیش‌فرض را می‌سازد
func (e *env) tenant() uuid.UUID {
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('کاتالوگ', $1, $2) RETURNING id`,
		"cat"+uuid.NewString()[:8], e.user).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) unit(tn uuid.UUID, name string) uuid.UUID {
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM units WHERE tenant_id = $1 AND name = $2`, tn, name).Scan(&id); err != nil {
		e.t.Fatalf("واحد %s: %v", name, err)
	}
	return id
}

func (e *env) defaultList(tn uuid.UUID) uuid.UUID {
	l, err := e.svc.Repo().DefaultPriceList(e.ctx, tn)
	if err != nil {
		e.t.Fatal(err)
	}
	return l.ID
}

func d(n int64) decimal.Decimal { return decimal.NewFromInt(n) }
func ptr[T any](v T) *T         { return &v }

func (e *env) simple(tn uuid.UUID, code string, mut func(*domain.SaveProductInput)) (uuid.UUID, error) {
	in := &domain.SaveProductInput{Code: code, Name: "کالای " + code, ProductType: domain.ProductTypeGoods,
		BaseUnitID: e.unit(tn, "عدد"), StructureType: domain.StructureSimple, TrackingType: domain.TrackingNone, IsActive: true}
	if mut != nil {
		mut(in)
	}
	return e.svc.CreateProduct(e.ctx, tn, in)
}

func TestProductAndSimpleVariant(t *testing.T) {
	e := setup(t)
	tn := e.tenant()
	id, err := e.simple(tn, "100", func(in *domain.SaveProductInput) { in.SKU = ptr("SKU-100"); in.ReorderPoint = d(5) })
	if err != nil {
		t.Fatal(err)
	}
	det, err := e.svc.GetProduct(e.ctx, tn, id)
	if err != nil || len(det.Variants) != 1 || !det.Variants[0].IsDefault || *det.Variants[0].SKU != "SKU-100" || det.BaseUnitName != "عدد" ||
		len(det.Units) != 1 || !det.Units[0].IsBase {
		t.Fatalf("کالای ساده باید خودکار یک گونه‌ی پیش‌فرض و واحد اصلی داشته باشد: %v %+v", err, det)
	}
	if _, err := e.simple(tn, "100", nil); code(err) != "DUPLICATE_PRODUCT_CODE" {
		t.Errorf("کد تکراری: %v", err)
	}
	if _, err := e.simple(tn, "101", func(in *domain.SaveProductInput) { in.BaseUnitID = uuid.New() }); code(err) != "INVALID_UNIT" {
		t.Errorf("واحد نامعتبر: %v", err)
	}
	if _, err := e.simple(tn, "102", func(in *domain.SaveProductInput) { in.ReorderPoint = d(-1) }); code(err) != "INVALID_REORDER_POINT" {
		t.Errorf("نقطه سفارش منفی: %v", err)
	}
	if _, err := e.simple(tn, "103", func(in *domain.SaveProductInput) { in.Code = "  " }); code(err) != "CODE_REQUIRED" {
		t.Errorf("کد الزامی: %v", err)
	}
	// گونه‌ی پیش‌فرض دوم در خود دیتابیس رد می‌شود
	_, err = e.db.Exec(e.ctx, `INSERT INTO product_variants (tenant_id, product_id, combination_key, is_default) VALUES ($1, $2, 'x', TRUE)`, tn, id)
	if err == nil {
		t.Error("گونه‌ی پیش‌فرض دوم باید در دیتابیس رد شود")
	}
	// واحد اصلی کالای دارای گردش قفل است؛ بدون گردش قابل تغییر
	in := &domain.SaveProductInput{Code: "100", Name: "ویرایش‌شده", ProductType: domain.ProductTypeGoods, BaseUnitID: e.unit(tn, "کیلوگرم"),
		StructureType: domain.StructureSimple, TrackingType: domain.TrackingNone, IsActive: true}
	if err := e.svc.UpdateProduct(e.ctx, tn, id, in); err != nil {
		t.Fatalf("ویرایش بدون گردش: %v", code(err))
	}
	e.movement(tn, det.Variants[0].ID)
	in.BaseUnitID = e.unit(tn, "عدد")
	if err := e.svc.UpdateProduct(e.ctx, tn, id, in); code(err) != "BASE_UNIT_LOCKED" {
		t.Errorf("تغییر واحد کالای دارای گردش: %v", err)
	}
	if err := e.svc.DeleteProduct(e.ctx, tn, id); code(err) != "PRODUCT_HAS_TRANSACTIONS" {
		t.Errorf("حذف کالای دارای گردش: %v", err)
	}
}

// movement — یک رسید قطعی برای گونه (برای آزمون «دارای گردش»)
func (e *env) movement(tn, variantID uuid.UUID) {
	var wh uuid.UUID
	_, _ = e.db.Exec(e.ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) SELECT $1, 'آزمون', '2026-03-21', '2027-03-20'
	                         WHERE NOT EXISTS (SELECT 1 FROM fiscal_years WHERE tenant_id = $1)`, tn)
	_ = e.db.QueryRow(e.ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, $2, 'مرکزی') RETURNING id`, tn, uuid.NewString()[:6]).Scan(&wh)
	invtest.Post(e.t, e.db, tn, e.user, wh, variantID, true, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 1, 1)
}

// attribute — ویژگی با مقادیر؛ شناسه‌ی ویژگی و مقادیر به ترتیب
func (e *env) attribute(tn uuid.UUID, codeName string, values ...string) (uuid.UUID, []uuid.UUID) {
	a := &domain.ProductAttribute{Code: codeName, Name: codeName, IsActive: true}
	for _, v := range values {
		a.Values = append(a.Values, &domain.ProductAttributeValue{Code: v, Value: v, IsActive: true})
	}
	saved, err := e.svc.Repo().SaveAttribute(e.ctx, tn, a)
	if err != nil {
		e.t.Fatal(err)
	}
	ids := make([]uuid.UUID, len(saved.Values))
	for i, v := range saved.Values {
		ids[i] = v.ID
	}
	return saved.ID, ids
}

func TestVariableProductAndAttributes(t *testing.T) {
	e := setup(t)
	tn := e.tenant()
	color, cv := e.attribute(tn, "COLOR", "مشکی", "سفید")
	size, sv := e.attribute(tn, "SIZE", "M", "L")
	variants := catalog.GenerateCombinations([]catalog.AttributeSelection{{AttributeID: color, ValueIDs: cv}, {AttributeID: size, ValueIDs: sv}}, nil)
	if len(variants) != 4 {
		t.Fatalf("۲ رنگ × ۲ سایز = ۴ گونه: %d", len(variants))
	}
	list := e.defaultList(tn)
	for i := range variants {
		variants[i].SKU = ptr("TS-" + string(rune('A'+i)))
		variants[i].Prices = []domain.PriceInput{{PriceListID: list, Price: d(int64(1_000_000 + i*100_000)), IsActive: true}}
	}
	in := &domain.SaveProductInput{Code: "TS", Name: "تی‌شرت", ProductType: domain.ProductTypeGoods, BaseUnitID: e.unit(tn, "عدد"),
		StructureType: domain.StructureVariable, TrackingType: domain.TrackingNone, IsActive: true,
		AttributeIDs: []uuid.UUID{color, size}, Variants: variants}
	id, err := e.svc.CreateProduct(e.ctx, tn, in)
	if err != nil {
		t.Fatal(err)
	}
	det, _ := e.svc.GetProduct(e.ctx, tn, id)
	if len(det.Variants) != 4 || det.Variants[0].Label != "مشکی / M" || det.Variants[3].Label != "سفید / L" || len(det.Attributes) != 2 {
		t.Fatalf("گونه‌ها به ترتیب قطعی با برچسب: %+v", det.Variants)
	}
	// قیمت مستقل هر گونه
	p, err := e.svc.ResolvePrice(e.ctx, tn, catalog.PriceRequest{VariantID: det.Variants[3].ID})
	if err != nil || !p.Price.Equal(d(1_300_000)) {
		t.Errorf("قیمت گونه‌ی چهارم: %v %v", err, p)
	}

	// ترکیب تکراری
	dup := append([]domain.VariantInput{}, variants[0], variants[0])
	in2 := *in
	in2.Code, in2.Variants = "TS2", dup
	for i := range in2.Variants {
		in2.Variants[i].SKU = nil
	}
	if _, err := e.svc.CreateProduct(e.ctx, tn, &in2); code(err) != "DUPLICATE_VARIANT" {
		t.Errorf("ترکیب تکراری: %v", err)
	}
	// مقدار ویژگی‌ای که به کالا تخصیص نیافته
	other, ov := e.attribute(tn, "MAT", "پنبه")
	bad := []domain.VariantInput{{IsActive: true, Values: []domain.VariantValue{{AttributeID: other, ValueID: ov[0]}, {AttributeID: size, ValueID: sv[0]}}}}
	in3 := *in
	in3.Code, in3.Variants = "TS3", bad
	if _, err := e.svc.CreateProduct(e.ctx, tn, &in3); code(err) != "ATTRIBUTE_NOT_ASSIGNED" {
		t.Errorf("ویژگی تخصیص‌نیافته: %v", err)
	}
	// مقدار سایز برای ویژگی رنگ — قید ترکیبی دیتابیس
	bad2 := []domain.VariantInput{{IsActive: true, Values: []domain.VariantValue{{AttributeID: color, ValueID: sv[1]}, {AttributeID: size, ValueID: sv[0]}}}}
	in4 := *in
	in4.Code, in4.Variants = "TS4", bad2
	if _, err := e.svc.CreateProduct(e.ctx, tn, &in4); code(err) != "INVALID_ATTRIBUTE_VALUE" {
		t.Errorf("مقدار نامرتبط با ویژگی: %v", err)
	}

	// تولید دوباره: گونه‌های موجود حفظ، تازه‌ها اضافه
	existing := make([]domain.VariantInput, len(det.Variants))
	for i, v := range det.Variants {
		existing[i] = domain.VariantInput{ID: ptr(v.ID), SKU: v.SKU, IsActive: true, Values: v.Values}
	}
	_, cv3 := e.attribute(tn, "COLOR2", "x")
	_ = cv3
	regen := catalog.GenerateCombinations([]catalog.AttributeSelection{{AttributeID: color, ValueIDs: cv[:1]}, {AttributeID: size, ValueIDs: sv}}, existing)
	if len(regen) != 2 || regen[0].ID == nil || *regen[0].ID != det.Variants[0].ID {
		t.Errorf("تولید دوباره باید گونه‌های موجود را با شناسه حفظ کند: %+v", regen)
	}
	// گونه‌ی دارای گردش که از ترکیب‌ها بیرون رفت: غیرفعال، نه حذف
	e.movement(tn, det.Variants[3].ID)
	in.Variants = regen
	for i := range in.Variants {
		in.Variants[i].Prices = nil
	}
	if err := e.svc.UpdateProduct(e.ctx, tn, id, in); err != nil {
		t.Fatal(code(err))
	}
	det2, _ := e.svc.GetProduct(e.ctx, tn, id)
	active, kept := 0, false
	for _, v := range det2.Variants {
		if v.IsActive {
			active++
		}
		if v.ID == det.Variants[3].ID {
			kept = !v.IsActive
		}
	}
	if len(det2.Variants) != 3 || active != 2 || !kept {
		t.Errorf("بدون گردش حذف، با گردش غیرفعال: کل=%d فعال=%d گونه‌ی دارای گردش غیرفعال=%v", len(det2.Variants), active, kept)
	}
	if err := e.svc.UpdateProduct(e.ctx, tn, id, &domain.SaveProductInput{Code: "TS", Name: "x", ProductType: domain.ProductTypeGoods,
		BaseUnitID: e.unit(tn, "عدد"), StructureType: domain.StructureSimple, TrackingType: domain.TrackingNone}); code(err) != "STRUCTURE_LOCKED" {
		t.Errorf("تغییر ساختار کالای دارای گردش: %v", err)
	}
}

func TestBarcodes(t *testing.T) {
	e := setup(t)
	tn, tn2 := e.tenant(), e.tenant()
	carton := e.unit(tn, "کارتن")
	id, err := e.simple(tn, "200", func(in *domain.SaveProductInput) {
		in.Units = []domain.ProductUnitInput{{UnitID: carton, ConversionFactor: d(24), IsActive: true}}
		in.Barcodes = []domain.BarcodeInput{{Barcode: "6260000000011", IsPrimary: true}, {Barcode: "6260000000028", UnitID: &carton}}
	})
	if err != nil {
		t.Fatal(err)
	}
	det, _ := e.svc.GetProduct(e.ctx, tn, id)
	vid, pu, err := e.svc.Repo().FindByBarcode(e.ctx, tn, "6260000000011")
	if err != nil || vid != det.Variants[0].ID || pu != nil {
		t.Errorf("بارکد واحد اصلی به گونه: %v %v %v", err, vid, pu)
	}
	_, pu, _ = e.svc.Repo().FindByBarcode(e.ctx, tn, "6260000000028")
	if pu == nil {
		t.Error("بارکد کارتن باید به واحد کارتن متصل باشد")
	}
	if _, err := e.simple(tn, "201", func(in *domain.SaveProductInput) { in.Barcodes = []domain.BarcodeInput{{Barcode: "6260000000011"}} }); code(err) != "DUPLICATE_BARCODE" {
		t.Errorf("بارکد تکراری در شرکت: %v", err)
	}
	// شرکت دیگر: همان کد و همان بارکد مجاز، و بارکد شرکت اول پیدا نمی‌شود
	if _, err := e.simple(tn2, "200", func(in *domain.SaveProductInput) { in.Barcodes = []domain.BarcodeInput{{Barcode: "6260000000011"}} }); err != nil {
		t.Errorf("همان کد و بارکد در شرکت دیگر: %v", err)
	}
	if v2, _, _ := e.svc.Repo().FindByBarcode(e.ctx, tn2, "6260000000011"); v2 == det.Variants[0].ID {
		t.Error("بارکد شرکت دیگر نباید به گونه‌ی شرکت اول برسد")
	}
	if _, err := e.svc.GetProduct(e.ctx, tn2, id); code(err) != "PRODUCT_NOT_FOUND" {
		t.Errorf("کالای شرکت دیگر: %v", err)
	}
	if _, err := e.simple(tn, "202", func(in *domain.SaveProductInput) { in.BaseUnitID = e.unit(tn2, "عدد") }); code(err) != "INVALID_UNIT" {
		t.Errorf("واحد شرکت دیگر: %v", err)
	}
}

func TestPricing(t *testing.T) {
	e := setup(t)
	tn := e.tenant()
	retail := e.defaultList(tn)
	carton := e.unit(tn, "کارتن")
	today := time.Now().Truncate(24 * time.Hour)
	future := today.AddDate(0, 1, 0)
	id, err := e.simple(tn, "300", func(in *domain.SaveProductInput) {
		in.Units = []domain.ProductUnitInput{{UnitID: carton, ConversionFactor: d(24), IsActive: true}}
		in.Prices = []domain.PriceInput{
			{PriceListID: retail, Price: d(10_000), IsActive: true},                                           // واحد اصلی
			{PriceListID: retail, Price: d(12_000), StartDate: &future, IsActive: true},                       // قیمت آینده
			{PriceListID: retail, Price: d(9_000), StartDate: ptr(today.AddDate(0, 0, -10)), IsActive: false}, // غیرفعال
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	det, _ := e.svc.GetProduct(e.ctx, tn, id)
	v := det.Variants[0].ID
	res := func(req catalog.PriceRequest) decimal.Decimal {
		req.VariantID = v
		p, err := e.svc.ResolvePrice(e.ctx, tn, req)
		if err != nil {
			t.Fatalf("حل قیمت %+v: %v", req, err)
		}
		return p.Price
	}
	if p := res(catalog.PriceRequest{}); !p.Equal(d(10_000)) {
		t.Errorf("فهرست پیش‌فرض، امروز (قیمت آینده و غیرفعال نادیده): %s", p)
	}
	if p := res(catalog.PriceRequest{At: future.AddDate(0, 0, 1)}); !p.Equal(d(12_000)) {
		t.Errorf("تاریخ آینده: تازه‌ترین شروع: %s", p)
	}
	if p := res(catalog.PriceRequest{UnitID: &carton}); !p.Equal(d(240_000)) {
		t.Errorf("کارتن بدون قیمت مستقل = واحد اصلی × ۲۴: %s", p)
	}
	// قیمت مستقل کارتن
	in := &domain.SaveProductInput{Code: "300", Name: "کالای 300", ProductType: domain.ProductTypeGoods, BaseUnitID: e.unit(tn, "عدد"),
		StructureType: domain.StructureSimple, TrackingType: domain.TrackingNone, IsActive: true,
		Units:  []domain.ProductUnitInput{{UnitID: carton, ConversionFactor: d(24), IsActive: true}},
		Prices: []domain.PriceInput{{PriceListID: retail, Price: d(10_000), IsActive: true}, {PriceListID: retail, UnitID: &carton, Price: d(230_000), IsActive: true}}}
	if err := e.svc.UpdateProduct(e.ctx, tn, id, in); err != nil {
		t.Fatal(code(err))
	}
	if p := res(catalog.PriceRequest{UnitID: &carton}); !p.Equal(d(230_000)) {
		t.Errorf("قیمت مستقل کارتن: %s", p)
	}
	// فهرست مشتق: عمده = فروش × ۰٫۹ − ۵۰۰
	m, o := decimal.RequireFromString("0.9"), d(-500)
	ws, err := e.svc.Repo().SavePriceList(e.ctx, tn, &domain.PriceList{Code: "WHOLESALE", Title: "عمده", BasePriceListID: &retail, Multiplier: &m, Offset: &o, IsActive: true})
	if err != nil {
		t.Fatal(err)
	}
	if p := res(catalog.PriceRequest{PriceListID: &ws.ID}); !p.Equal(d(8_500)) {
		t.Errorf("فهرست مشتق: ۱۰۰۰۰ × ۰٫۹ − ۵۰۰ = ۸۵۰۰: %s", p)
	}
	// دور در زنجیره رد می‌شود
	retailList, _ := e.svc.Repo().GetPriceList(e.ctx, tn, retail)
	retailList.BasePriceListID = &ws.ID
	if _, err := e.svc.Repo().SavePriceList(e.ctx, tn, retailList); code(err) != "INVALID_BASE_PRICE_LIST" {
		t.Errorf("زنجیره‌ی دوری: %v", err)
	}
	if _, err := e.simple(tn, "301", func(in *domain.SaveProductInput) {
		in.Prices = []domain.PriceInput{{PriceListID: retail, Price: d(-1), IsActive: true}}
	}); code(err) != "NEGATIVE_PRICE" {
		t.Errorf("قیمت منفی: %v", err)
	}
	// شرکت دیگر به قیمت این گونه نمی‌رسد
	tn2 := e.tenant()
	if _, err := e.svc.ResolvePrice(e.ctx, tn2, catalog.PriceRequest{VariantID: v}); code(err) != "PRICE_NOT_FOUND" {
		t.Errorf("قیمت گونه‌ی شرکت دیگر: %v", err)
	}
}

func TestTracking(t *testing.T) {
	e := setup(t)
	tn := e.tenant()
	one := d(1)
	if err := catalog.ValidateTracking(domain.TrackingNone, one, nil, nil); err != nil {
		t.Error(err)
	}
	if err := catalog.ValidateTracking(domain.TrackingBatch, one, nil, nil); code(err) != "BATCH_REQUIRED" {
		t.Errorf("بچ الزامی: %v", err)
	}
	if err := catalog.ValidateTracking(domain.TrackingSerial, d(2), nil, []string{"A"}); code(err) != "SERIAL_COUNT_MISMATCH" {
		t.Errorf("تعداد سریال: %v", err)
	}
	if err := catalog.ValidateTracking(domain.TrackingSerial, d(2), nil, []string{"A", "A"}); code(err) != "DUPLICATE_SERIAL" {
		t.Errorf("سریال تکراری در ردیف: %v", err)
	}
	batchID, _ := e.simple(tn, "400", func(in *domain.SaveProductInput) { in.TrackingType = domain.TrackingBatch })
	serialID, _ := e.simple(tn, "401", func(in *domain.SaveProductInput) { in.TrackingType = domain.TrackingSerial })
	plainID, _ := e.simple(tn, "402", nil)
	variant := func(p uuid.UUID) uuid.UUID {
		det, _ := e.svc.GetProduct(e.ctx, tn, p)
		return det.Variants[0].ID
	}
	if _, err := e.svc.Repo().CreateBatch(e.ctx, tn, &domain.InventoryBatch{VariantID: variant(batchID), BatchNumber: "B-1",
		ProductionDate: ptr(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)), ExpirationDate: ptr(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))}); err != nil {
		t.Errorf("بچ: %v", err)
	}
	if _, err := e.svc.Repo().CreateBatch(e.ctx, tn, &domain.InventoryBatch{VariantID: variant(batchID), BatchNumber: "B-1"}); code(err) != "DUPLICATE_BATCH" {
		t.Errorf("بچ تکراری برای گونه: %v", err)
	}
	if _, err := e.svc.Repo().CreateBatch(e.ctx, tn, &domain.InventoryBatch{VariantID: variant(plainID), BatchNumber: "B-2"}); code(err) != "NOT_BATCH_TRACKED" {
		t.Errorf("بچ برای کالای بدون ردیابی: %v", err)
	}
	sv := variant(serialID)
	if err := e.svc.Repo().RegisterSerials(e.ctx, tn, sv, []string{"S1", "S2"}); err != nil {
		t.Errorf("سریال‌ها: %v", code(err))
	}
	if err := e.svc.Repo().RegisterSerials(e.ctx, tn, sv, []string{"S2"}); code(err) != "DUPLICATE_SERIAL" {
		t.Errorf("سریال تکراری در شرکت: %v", err)
	}
	if err := e.svc.Repo().RegisterSerials(e.ctx, tn, variant(plainID), []string{"S9"}); code(err) != "NOT_SERIAL_TRACKED" {
		t.Errorf("سریال برای کالای بدون ردیابی: %v", err)
	}
}

func TestProductList(t *testing.T) {
	e := setup(t)
	tn := e.tenant()
	for _, c := range []string{"B2", "A1", "C3"} {
		if _, err := e.simple(tn, c, nil); err != nil {
			t.Fatal(err)
		}
	}
	q, _ := listquery.Parse(map[string][]string{"f.code": {"1"}}, repository.CatalogListSpec)
	rows, total, err := e.svc.ListProducts(e.ctx, tn, q)
	if err != nil || total != 1 || rows[0].Code != "A1" || rows[0].BaseUnit != "عدد" || rows[0].VariantCount != 1 {
		t.Errorf("لیست سبک و فیلتر: %v %d %+v", err, total, rows)
	}
	q, _ = listquery.Parse(map[string][]string{}, repository.CatalogListSpec)
	rows, total, _ = e.svc.ListProducts(e.ctx, tn, q)
	if total != 3 || rows[0].Code != "A1" || rows[2].Code != "C3" {
		t.Errorf("مرتب‌سازی پیش‌فرض بر اساس کد: %d", total)
	}
}

// TestVariantRemoval — حذف تک‌گونه از کالای متغیر: بدون ارجاع ← حذف؛
// استفاده‌شده (حتی فقط در سند پیش‌نویس) ← غیرفعال، بدون خطا
func TestVariantRemoval(t *testing.T) {
	e := setup(t)
	tn := e.tenant()
	color, cv := e.attribute(tn, "COLOR", "مشکی", "سفید", "قرمز")
	variants := catalog.GenerateCombinations([]catalog.AttributeSelection{{AttributeID: color, ValueIDs: cv}}, nil)
	in := &domain.SaveProductInput{Code: "RM", Name: "پیراهن", ProductType: domain.ProductTypeGoods, BaseUnitID: e.unit(tn, "عدد"),
		StructureType: domain.StructureVariable, TrackingType: domain.TrackingNone, IsActive: true,
		AttributeIDs: []uuid.UUID{color}, Variants: variants}
	id, err := e.svc.CreateProduct(e.ctx, tn, in)
	if err != nil {
		t.Fatal(err)
	}
	det, _ := e.svc.GetProduct(e.ctx, tn, id)
	black, white, red := det.Variants[0], det.Variants[1], det.Variants[2]

	// «سفید» فقط در یک حواله‌ی پیش‌نویس (بدون حرکت انبار)
	var wh uuid.UUID
	_, _ = e.db.Exec(e.ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, 'آزمون', '2026-03-21', '2027-03-20')`, tn)
	_ = e.db.QueryRow(e.ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, 'W', 'مرکزی') RETURNING id`, tn).Scan(&wh)
	tx := transactions.NewService(e.db, invtest.NoopPoster{})
	typeID, _ := tx.TypeID(e.ctx, "INV_R_OTHER")
	if _, err := tx.CreateDraft(e.ctx, tn, e.user, &domain.SaveTransactionInput{TypeID: typeID, WarehouseID: wh,
		DocumentDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Lines: []domain.TransactionLineInput{{VariantID: white.ID, Quantity: d(1), UnitCost: d(1)}}}); err != nil {
		t.Fatal(err)
	}
	det, _ = e.svc.GetProduct(e.ctx, tn, id)
	if !det.Variants[1].HasTransactions || det.Variants[0].HasTransactions {
		t.Errorf("فقط «سفید» (در سند پیش‌نویس) باید «استفاده‌شده» باشد: %v %v", det.Variants[0].HasTransactions, det.Variants[1].HasTransactions)
	}

	// فقط «قرمز» می‌ماند: مشکی (بدون ارجاع) حذف، سفید (پیش‌نویس) غیرفعال
	keep := func(v domain.ProductVariant) domain.VariantInput {
		vid := v.ID
		return domain.VariantInput{ID: &vid, IsActive: v.IsActive, Values: v.Values}
	}
	in.Variants = []domain.VariantInput{keep(*red)}
	if err := e.svc.UpdateProduct(e.ctx, tn, id, in); err != nil {
		t.Fatalf("حذف گونه‌ی استفاده‌شده در پیش‌نویس نباید خطای داخلی بدهد: %v", err)
	}
	var blackExists, whiteActive bool
	_ = e.db.QueryRow(e.ctx, `SELECT EXISTS (SELECT 1 FROM product_variants WHERE id = $1)`, black.ID).Scan(&blackExists)
	_ = e.db.QueryRow(e.ctx, `SELECT is_active FROM product_variants WHERE id = $1`, white.ID).Scan(&whiteActive)
	if blackExists || whiteActive {
		t.Errorf("مشکی باید حذف و سفید غیرفعال شود: مشکی موجود=%v سفید فعال=%v", blackExists, whiteActive)
	}
	// آخرین گونه حذف نمی‌شود
	in.Variants = nil
	if err := e.svc.UpdateProduct(e.ctx, tn, id, in); code(err) != "NO_VARIANTS" {
		t.Errorf("کالای متغیر بدون گونه نمی‌ماند: %v", err)
	}
}
