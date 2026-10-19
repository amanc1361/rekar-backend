package inventory_test

import (
	"context"
	"github.com/saas-accounting/backend/internal/inventory/costreport"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/invtest"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/inventory/usecase/reports"
	"github.com/saas-accounting/backend/internal/inventory/usecase/warehouses"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/dataerase"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

// آزمون یکپارچه‌ی بازبینی انبار (مرحله‌ی اول) روی PostgreSQL:
//
//	REKAR_TEST_DB='postgres:///fresh?host=/tmp&port=5433&user=postgres' go test ./internal/inventory/
func code(err error) string {
	if ae, ok := err.(*apperror.AppError); ok {
		return ae.Code
	}
	return ""
}

func TestInventoryRevision(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	var tn, other, user, fy uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user)
	mk := func() uuid.UUID {
		var id uuid.UUID
		_ = db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('انبار', $1, $2) RETURNING id`, "inv-"+uuid.NewString()[:8], user).Scan(&id)
		return id
	}
	tn, other = mk(), mk()
	_ = db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, tn).Scan(&fy)

	whRepo := repository.NewWarehouseRepo(db)
	catRepo := repository.NewCatalogRepo(db)
	cat := catalog.NewService(catRepo)
	unit := func(name string) uuid.UUID {
		u, err := catRepo.UnitByName(ctx, tn, name)
		if err != nil || u == nil {
			t.Fatalf("واحد %s: %v", name, err)
		}
		return u.ID
	}
	stockRepo, moveRepo := repository.NewStockRepo(db), repository.NewMovementRepo(db)

	// ── انبار: کد خودکار قابل تغییر، انباردار و تلفن ──
	whUC := warehouses.NewCRUDUseCase(whRepo)
	w1, err := whUC.Create(ctx, &domain.CreateWarehouseInput{TenantID: tn, Name: "مرکزی", KeeperName: "رضایی", Phone: "021-1"})
	if err != nil || w1.Code != "01" || w1.KeeperName != "رضایی" || !w1.IsDefault {
		t.Fatalf("انبار اول: کد خودکار ۰۱ و پیش‌فرض انتظار می‌رفت: %v %+v", err, w1)
	}
	w2, _ := whUC.Create(ctx, &domain.CreateWarehouseInput{TenantID: tn, Name: "شعبه"})
	w3, _ := whUC.Create(ctx, &domain.CreateWarehouseInput{TenantID: tn, Code: "A1", Name: "انبار سوم"})
	if w2.Code != "02" || w3.Code != "A1" {
		t.Errorf("کد خودکار دوم ۰۲ و کد دستی A1: %s %s", w2.Code, w3.Code)
	}
	if _, err := whUC.Create(ctx, &domain.CreateWarehouseInput{TenantID: tn, Code: "01", Name: "تکراری"}); code(err) != "DUPLICATE_WAREHOUSE_CODE" {
		t.Errorf("کد تکراری باید پیام خوانا بدهد: %v", err)
	}
	w3, err = whUC.Update(ctx, tn, w3.ID, &domain.UpdateWarehouseInput{Code: "03", Name: "انبار سوم", KeeperName: "کریمی", Phone: "0912", IsActive: true})
	if err != nil || w3.Code != "03" || w3.Phone != "0912" {
		t.Errorf("ویرایش کد و تلفن انبار: %v %+v", err, w3)
	}

	// ── کالا: انواع تازه، خدمات، دسته‌ی دوسطحی ──
	var catParent, catChild, catEmpty uuid.UUID
	_ = db.QueryRow(ctx, `INSERT INTO product_categories (tenant_id, name, code) VALUES ($1, 'لبنیات', 'C1') RETURNING id`, tn).Scan(&catParent)
	_ = db.QueryRow(ctx, `INSERT INTO product_categories (tenant_id, parent_id, name, code) VALUES ($1, $2, 'پنیر', 'C2') RETURNING id`, tn, catParent).Scan(&catChild)
	_ = db.QueryRow(ctx, `INSERT INTO product_categories (tenant_id, name, code) VALUES ($1, 'خالی', 'C3') RETURNING id`, tn).Scan(&catEmpty)
	ten := decimal.NewFromInt(10)
	retail, err := catRepo.DefaultPriceList(ctx, tn)
	if err != nil {
		t.Fatal(err)
	}
	simple := func(code, name string, typ domain.ProductType, unitName string, mut func(*domain.SaveProductInput)) (uuid.UUID, error) {
		in := &domain.SaveProductInput{Code: code, Name: name, ProductType: typ, BaseUnitID: unit(unitName),
			StructureType: domain.StructureSimple, TrackingType: domain.TrackingNone, IsActive: true}
		if mut != nil {
			mut(in)
		}
		return cat.CreateProduct(ctx, tn, in)
	}
	p1ID, err := simple("100", "پنیر سفید", domain.ProductTypeGoods, "بسته", func(in *domain.SaveProductInput) {
		in.CategoryID, in.ReorderPoint = &catChild, ten
		in.Barcodes = []domain.BarcodeInput{{Barcode: "B1", IsPrimary: true}}
		in.Prices = []domain.PriceInput{{PriceListID: retail.ID, Price: decimal.NewFromInt(50000), IsActive: true}}
	})
	if err != nil {
		t.Fatal(err)
	}
	v1, _ := catRepo.DefaultVariantID(ctx, tn, p1ID)
	_, _ = simple("200", "شیر خام", domain.ProductTypeRawMaterial, "لیتر", nil)
	if _, err := simple("300", "لوازم یدکی", domain.ProductTypeSpareParts, "عدد", nil); err != nil {
		t.Errorf("نوع تازه‌ی «قطعات یدکی» باید ذخیره شود: %v", err)
	}
	if _, err := simple("900", "نصب", "service", "عدد", nil); code(err) != "INVALID_PRODUCT_TYPE" {
		t.Errorf("خدمات در انبار تعریف نمی‌شوند: %v", err)
	}
	if _, err := simple("999", "نامعتبر", "unknown", "عدد", nil); code(err) != "INVALID_PRODUCT_TYPE" {
		t.Errorf("نوع نامعتبر باید رد شود: %v", err)
	}
	// کالای متغیر با یک گونه
	color, err := catRepo.SaveAttribute(ctx, tn, &domain.ProductAttribute{Code: "COLOR", Name: "رنگ", IsActive: true,
		Values: []*domain.ProductAttributeValue{{Code: "R", Value: "قرمز", IsActive: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cat.CreateProduct(ctx, tn, &domain.SaveProductInput{Code: "400", Name: "تیشرت", ProductType: domain.ProductTypeGoods,
		BaseUnitID: unit("عدد"), StructureType: domain.StructureVariable, TrackingType: domain.TrackingNone, IsActive: true,
		AttributeIDs: []uuid.UUID{color.ID},
		Variants:     []domain.VariantInput{{IsActive: true, Values: []domain.VariantValue{{AttributeID: color.ID, ValueID: color.Values[0].ID}}}}}); err != nil {
		t.Errorf("کالای متغیر: %v", err)
	}

	// ── رسید و حواله‌ی واقعی (موتور ارزش‌گذاری: میانگین موزون متحرک) ──
	d := func(day int) time.Time { return time.Date(2026, 6, day, 0, 0, 0, 0, time.UTC) }
	post := func(receipt bool, date time.Time, wh uuid.UUID, qty, cost int64) {
		invtest.Post(t, db, tn, user, wh, v1, receipt, date, qty, cost)
	}
	post(true, d(1), w1.ID, 20, 1000)
	post(true, d(2), w1.ID, 20, 1600) // میانگین ← ۱۳۰۰
	post(true, d(2), w2.ID, 5, 1300)
	post(false, d(3), w1.ID, 28, 0) // بها = ۱۳۰۰ × ۲۸ = ۳۶۴۰۰

	// ── لیست کالا ──
	listRepo := repository.NewProductListRepo(db)
	list := func(raw string, whs ...uuid.UUID) ([]*domain.ProductStockRow, int64) {
		v, _ := url.ParseQuery(raw)
		q, err := listquery.Parse(v, repository.ProductStockListSpec)
		if err != nil {
			t.Fatal(err)
		}
		rows, total, err := listRepo.StockList(ctx, tn, whs, q)
		if err != nil {
			t.Fatal(err)
		}
		return rows, total
	}
	rows, total := list("")
	// P1@مرکزی ۱۲، P1@شعبه ۵، P2 بدون موجودی، ۳۰۰ بدون موجودی، گونه‌ی ۴۰۰-R بدون موجودی؛ خدمت و کالای مادر نه
	if total != 5 || rows[0].Code != "100" || rows[len(rows)-1].Code != "400" || rows[len(rows)-1].Name != "تیشرت (قرمز)" {
		codes := []string{}
		for _, r := range rows {
			codes = append(codes, r.Code+"@"+r.Warehouse)
		}
		t.Fatalf("همه‌ی انبارها: ۵ ردیف به ترتیب کد انتظار می‌رفت: %d %v", total, codes)
	}
	var p1w1 *domain.ProductStockRow
	for _, r := range rows {
		if r.Code == "100" && r.Warehouse == "مرکزی" {
			p1w1 = r
		}
		if r.Code == "200" && r.WarehouseID != nil {
			t.Error("کالای بدون موجودی در حالت «همه» باید بدون انبار بیاید")
		}
	}
	if p1w1 == nil || !p1w1.Stock.Equal(decimal.NewFromInt(12)) || p1w1.Category != "لبنیات / پنیر" || !p1w1.SalePrice.Equal(decimal.NewFromInt(50000)) {
		t.Errorf("ردیف پنیر در مرکزی: %+v", p1w1)
	}
	if _, total := list("", w1.ID, w3.ID); total != 8 { // ۴ کالا × ۲ انبار انتخابی
		t.Errorf("انبارهای انتخابی: هر کالا × هر انبار (۸ ردیف) انتظار می‌رفت: %d", total)
	}
	if rows, total := list("f.stock.min=6"); total != 1 || rows[0].Warehouse != "مرکزی" {
		t.Errorf("فیلتر موجودی ≥ ۶: %d", total)
	}
	if _, total := list("f.category=پنیر"); total != 2 {
		t.Errorf("فیلتر دسته‌بندی: %d", total)
	}
	if rows, total := list("sort=code&dir=desc&page=2&page_size=2"); total != 5 || len(rows) != 2 || rows[0].Code != "200" {
		t.Errorf("صفحه‌بندی و مرتب‌سازی نزولی: %d %d", total, len(rows))
	}

	// ── پیشنهاد واحد: واحدهای کالاهای همین شرکت ──
	if units, err := listRepo.DistinctUnits(ctx, tn); err != nil || len(units) != 27 || !strings.Contains(strings.Join(units, ","), "لیتر") {
		t.Errorf("واحدهای شرکت: %v %v", err, units)
	}

	// ── موقعیت ──
	locRepo := repository.NewProductLocationRepo(db)
	if err := locRepo.Set(ctx, tn, w1.ID, v1, "قفسه A، ردیف ۳", user); err != nil {
		t.Fatal(err)
	}
	if rows, _ := list("f.location=قفسه"); len(rows) != 1 || rows[0].Location != "قفسه A، ردیف ۳" {
		t.Error("موقعیت باید در لیست بیاید و فیلترپذیر باشد")
	}
	var otherWh uuid.UUID
	_ = db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, '01', 'دیگر') RETURNING id`, other).Scan(&otherWh)
	if err := locRepo.Set(ctx, tn, otherWh, v1, "نفوذ", user); code(err) != "NOT_FOUND" {
		t.Errorf("انبار شرکت دیگر باید رد شود: %v", err)
	}
	_ = locRepo.Set(ctx, tn, w1.ID, v1, "  ", user)
	if loc, _ := locRepo.Get(ctx, tn, w1.ID, v1); loc != "" {
		t.Error("موقعیت خالی باید حذف کند")
	}

	// ── کالاهای رسیده به نقطه سفارش (فقط نقطه سفارش = ۱۰) ──
	repUC := reports.NewUseCase(stockRepo, moveRepo)
	// هشدار موجودی در سطح کالا: پنیر ۱۲ (مرکزی) + ۵ (شعبه) = ۱۷ > نقطه سفارش ۱۰ ← بدون هشدار؛
	// کالای متغیر: هر گونه زیر نقطه سفارش، ولی مجموع بالاتر ← بدون هشدار؛ مجموع پایین‌تر ← هشدار
	size, err := catRepo.SaveAttribute(ctx, tn, &domain.ProductAttribute{Code: "SIZE", Name: "سایز", IsActive: true,
		Values: []*domain.ProductAttributeValue{{Code: "M", Value: "M", IsActive: true}, {Code: "L", Value: "L", IsActive: true}}})
	if err != nil {
		t.Fatal(err)
	}
	shirtID, err := cat.CreateProduct(ctx, tn, &domain.SaveProductInput{Code: "500", Name: "پیراهن", ProductType: domain.ProductTypeGoods,
		BaseUnitID: unit("عدد"), StructureType: domain.StructureVariable, TrackingType: domain.TrackingNone, ReorderPoint: ten, IsActive: true,
		AttributeIDs: []uuid.UUID{size.ID}, Variants: []domain.VariantInput{
			{IsActive: true, Values: []domain.VariantValue{{AttributeID: size.ID, ValueID: size.Values[0].ID}}},
			{IsActive: true, Values: []domain.VariantValue{{AttributeID: size.ID, ValueID: size.Values[1].ID}}}}})
	if err != nil {
		t.Fatal(err)
	}
	det, _ := cat.GetProduct(ctx, tn, shirtID)
	invtest.Post(t, db, tn, user, w1.ID, det.Variants[0].ID, true, d(4), 6, 100)
	invtest.Post(t, db, tn, user, w2.ID, det.Variants[1].ID, true, d(4), 6, 100)
	lowCodes := func() map[string]string {
		low, err := repUC.LowStock(ctx, tn)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, r := range low {
			m[r.ProductCode] = r.Quantity.String()
		}
		return m
	}
	if m := lowCodes(); len(m) != 0 {
		t.Errorf("پنیر ۱۷ و پیراهن ۶+۶=۱۲ هر دو بالای ۱۰‌اند ← بدون هشدار: %v", m)
	}
	invtest.Post(t, db, tn, user, w1.ID, det.Variants[0].ID, false, d(5), 4, 0)
	if m := lowCodes(); len(m) != 1 || m["500"] != "8" {
		t.Errorf("پیراهن ۲+۶=۸ ≤ ۱۰ ← فقط پیراهن با مجموع ۸: %v", m)
	}

	// ── دسته‌بندی درختی و کارت حسابداری ──
	if ids, _ := catRepo.IDsInCategoryTree(ctx, tn, catParent); len(ids) != 1 || ids[0] != p1ID {
		t.Errorf("کالاهای زیرشاخه‌ی لبنیات: %v", ids)
	}
	if ids, _ := catRepo.IDsInCategoryTree(ctx, tn, catEmpty); len(ids) != 0 {
		t.Error("دسته‌ی خالی نباید کالایی برگرداند")
	}
	// کارت و کاردکس حسابداری (هسته‌ی مشترک گزارش‌های حسابداری انبار، میانگین موزون) — همان ارقام گزارش پیشین
	core := costreport.New(db)
	end := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	var krows []*costreport.KardexRow
	if _, _, err := core.Kardex(ctx, tn, costreport.WeightedAverage, &costreport.Filter{From: d(2), To: end, VariantID: &v1, WarehouseIDs: []uuid.UUID{w1.ID}},
		func(r *costreport.KardexRow) error { krows = append(krows, r); return nil }); err != nil || len(krows) != 2 {
		t.Fatalf("کاردکس حسابداری: %v %d", err, len(krows))
	}
	cards, _, _ := core.StockCard(ctx, tn, costreport.WeightedAverage, &costreport.Filter{From: d(2), To: end, VariantID: &v1, WarehouseIDs: []uuid.UUID{w1.ID}})
	last := krows[1]
	if len(cards) != 1 || !cards[0].OpeningQty.Equal(decimal.NewFromInt(20)) || !cards[0].OpeningAmount.Equal(decimal.NewFromInt(20000)) ||
		!last.OutAmount.Equal(decimal.NewFromInt(36400)) || !last.BalanceQty.Equal(decimal.NewFromInt(12)) || !last.BalanceAmount.Equal(decimal.NewFromInt(15600)) {
		t.Errorf("کاردکس ریالی: اول دوره ۲۰/۲۰۰۰۰، خروج ۳۶۴۰۰، مانده ۱۲/۱۵۶۰۰ انتظار می‌رفت: %+v %+v", cards, last)
	}
	multi, _, _ := core.StockCard(ctx, tn, costreport.WeightedAverage, &costreport.Filter{From: d(1), To: end, VariantID: &v1, WarehouseIDs: []uuid.UUID{w1.ID, w2.ID}})
	if len(multi) != 1 || !multi[0].EndingQty.Equal(decimal.NewFromInt(17)) {
		t.Errorf("چند انبار: مانده‌ی پنیر ۱۲ + ۵ = ۱۷ انتظار می‌رفت: %+v", multi)
	}

	// ── حذف کامل سال مالی با همه‌ی داده‌هایش ──
	var fy2 uuid.UUID
	_ = db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۶', '2027-03-21', '2028-03-19') RETURNING id`, tn).Scan(&fy2)
	invtest.Post(t, db, tn, user, w1.ID, v1, true, time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC), 7, 2000)
	if err := accrepo.NewFiscalYearRepo(db).Delete(ctx, tn, fy); err != nil {
		t.Fatalf("حذف سال مالی: %v", err)
	}
	if left, _ := dataerase.Remaining(ctx, db, "fiscal_year_id", fy); len(left) > 0 {
		t.Errorf("داده‌ی سال حذف‌شده باقی ماند: %v", left)
	}
	var docsFY2, fyLeft int
	_ = db.QueryRow(ctx, `SELECT count(*) FROM inventory_transactions WHERE fiscal_year_id = $1`, fy2).Scan(&docsFY2)
	_ = db.QueryRow(ctx, `SELECT count(*) FROM fiscal_years WHERE id = $1`, fy).Scan(&fyLeft)
	if docsFY2 != 1 || fyLeft != 0 {
		t.Errorf("سال دوم باید سالم بماند و سال اول نباشد: اسناد سال دوم=%d، سال اول=%d", docsFY2, fyLeft)
	}
	stockOf := func(wh uuid.UUID) (q, v, a decimal.Decimal) {
		_ = db.QueryRow(ctx, `SELECT quantity, total_value, avg_cost FROM stock_items WHERE variant_id = $1 AND warehouse_id = $2`, v1, wh).Scan(&q, &v, &a)
		return
	}
	if q, v, a := stockOf(w1.ID); !q.Equal(decimal.NewFromInt(7)) || !v.Equal(decimal.NewFromInt(14000)) || !a.Equal(decimal.NewFromInt(2000)) {
		t.Errorf("موجودی مرکزی باید فقط از سال دوم باشد (۷، ۱۴۰۰۰، ۲۰۰۰): %s %s %s", q, v, a)
	}
	if q, _, _ := stockOf(w2.ID); !q.IsZero() {
		t.Errorf("موجودی شعبه (فقط سال اول) باید صفر شود: %s", q)
	}
	if err := accrepo.NewFiscalYearRepo(db).Delete(ctx, other, fy2); code(err) != "FISCAL_YEAR_NOT_FOUND" {
		t.Errorf("سال مالی شرکت دیگر نباید حذف شود: %v", err)
	}
}
