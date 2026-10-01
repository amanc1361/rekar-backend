package http

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/inventory/usecase/documents"
	"github.com/saas-accounting/backend/internal/inventory/usecase/reports"
	"github.com/saas-accounting/backend/internal/inventory/usecase/stock"
	"github.com/saas-accounting/backend/internal/inventory/usecase/valuation"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/shopspring/decimal"
)

// کاربر بدون مجوز حسابداری ارزش ریالی کالا را در گزارش‌های انبار نمی‌بیند:
// نه در پاسخ API، نه در خروجی اکسل. مالک و حسابدار می‌بینند.
func TestMoneyVisibility(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip()
	}
	ctx := context.Background()
	db, _ := pgxpool.New(ctx, dsn)
	defer db.Close()
	var tn, user, fy uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user)
	_ = db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('ارزش', $1, $2) RETURNING id`, "mv-"+uuid.NewString()[:8], user).Scan(&tn)
	_ = db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, tn).Scan(&fy)
	whRepo, st, mv := repository.NewWarehouseRepo(db), repository.NewStockRepo(db), repository.NewMovementRepo(db)
	catRepo, lookup := repository.NewCatalogRepo(db), repository.NewVariantLookup(db)
	wh, _ := whRepo.Create(ctx, &domain.CreateWarehouseInput{TenantID: tn, Code: "01", Name: "مرکزی", IsDefault: true})
	rp := decimal.NewFromInt(100)
	unit, _ := catRepo.UnitByName(ctx, tn, "عدد")
	pid, err := catalog.NewService(catRepo).CreateProduct(ctx, tn, &domain.SaveProductInput{Code: "100", Name: "کالا", ProductType: domain.ProductTypeGoods,
		BaseUnitID: unit.ID, StructureType: domain.StructureSimple, TrackingType: domain.TrackingNone, ReorderPoint: rp, IsActive: true})
	if err != nil {
		t.Fatal(err)
	}
	vid, _ := catRepo.DefaultVariantID(ctx, tn, pid)
	docs := documents.NewCRUDUseCase(repository.NewDocumentRepo(db), repository.NewDocumentLineRepo(db), mv, st, lookup, whRepo,
		repository.NewSettingsRepo(db), valuation.NewEngine(st, lookup), nil)
	doc, err := docs.Create(ctx, &domain.CreateDocumentInput{TenantID: tn, FiscalYearID: fy, DocumentType: domain.DocTypeReceipt,
		DocumentDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), DestinationWarehouseID: &wh.ID, CreatedBy: user,
		Lines: []domain.DocumentLineInput{{VariantID: vid, Quantity: decimal.NewFromInt(10), UnitCost: decimal.NewFromInt(7000)}}}, user)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := docs.Confirm(ctx, tn, doc.ID, user); err != nil {
		t.Fatal(err)
	}
	h := &Handler{reports: reports.NewUseCase(st, mv), catalog: catalog.NewService(catRepo), variants: lookup, stock: stock.NewUseCase(st, mv)}
	router := chi.NewRouter()
	router.Get("/stock", h.ListStock)
	router.Get("/kardex/{productId}", h.Kardex)
	router.Get("/goods-movement", h.GoodsMovement)
	router.Get("/low-stock", h.LowStock)

	users := map[string]context.Context{
		"مالک":     contextkey.WithIsOwner(context.Background(), true),
		"حسابدار":  contextkey.WithPermissions(context.Background(), []string{"inv:report:read", "acc:report:read"}),
		"انباردار": contextkey.WithPermissions(context.Background(), []string{"inv:report:read", "inv:stock:read"}),
	}
	get := func(uctx context.Context, path string) []byte {
		req := httptest.NewRequest("GET", path, nil)
		req = req.WithContext(contextkey.WithTenantID(uctx, tn))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	xlsxText := func(b []byte) string {
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		var sb strings.Builder
		for _, f := range zr.File {
			// فقط داده‌ی سلول‌ها — فایل تم هم عدد «170000» دارد
			if strings.HasPrefix(f.Name, "xl/worksheets/") || f.Name == "xl/sharedStrings.xml" {
				rc, _ := f.Open()
				x, _ := io.ReadAll(rc)
				rc.Close()
				sb.Write(x)
			}
		}
		return sb.String()
	}
	moneyJSON := []string{`"avg_cost"`, `"total_value"`, `"unit_cost"`, `"total_cost"`, `"balance_after_value"`, `"opening_value"`, `"in_value"`, `"closing_value"`}
	for name, uctx := range users {
		seeMoney := name != "انباردار"
		for _, path := range []string{"/stock", "/kardex/" + vid.String() + "?from_date=2026-01-01", "/goods-movement?from_date=2026-01-01", "/low-stock"} {
			body := string(get(uctx, path))
			found := false
			for _, k := range moneyJSON {
				if strings.Contains(body, k) {
					found = true
				}
			}
			if found != seeMoney {
				t.Errorf("%s %s: ارزش در JSON دیده شد=%v، انتظار=%v", name, path, found, seeMoney)
			}
			if strings.Contains(body, "70000") != (seeMoney && path != "/low-stock") && path != "/low-stock" {
				t.Errorf("%s %s: مبلغ ۷۰٬۰۰۰ دیده شد=%v", name, path, strings.Contains(body, "70000"))
			}
		}
		for _, path := range []string{"/kardex/" + vid.String() + "?format=xlsx", "/goods-movement?format=xlsx"} {
			x := xlsxText(get(uctx, path))
			if has := strings.Contains(x, ">70000<"); has != seeMoney {
				t.Errorf("%s اکسل %s: مبلغ دیده شد=%v، انتظار=%v", name, path, has, seeMoney)
			}
			if hdr := strings.Contains(x, "ارزش") || strings.Contains(x, "بهای واحد"); hdr != seeMoney {
				t.Errorf("%s اکسل %s: عنوان ستون مبلغی دیده شد=%v", name, path, hdr)
			}
		}
	}
	var sample map[string]any
	_ = json.Unmarshal(get(users["انباردار"], "/stock"), &sample)
	if items, _ := sample["data"].([]any); len(items) != 1 || items[0].(map[string]any)["quantity"] != "10" {
		t.Errorf("انباردار باید مقدار را ببیند: %v", sample)
	}
}
