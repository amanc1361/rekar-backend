package moadian_test

import (
	"archive/zip"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/migrate"
	"github.com/saas-accounting/backend/internal/taxsystem/moadian"
	"github.com/shopspring/decimal"
)

const smallOfficialCatalogCSV = "ID,DescriptionOfID,Vat,Taxable,RunDate,ExpirationDate,CreateDate,LastEditDate,Type,PricingDescription\n" +
	"2902437800063,پودر لباسشویی دستی سافتلن 500 g,10,مشمول,1403-01-01,,1403-01-01,1403-01-01,شناسه اختصاصی تولید داخل,\n" +
	"2902437800063,پودر لباسشویی دستی سافتلن 500 g نسخه اصلاحی,10,مشمول,1403-01-01,,1403-01-01,1403-01-02,شناسه اختصاصی تولید داخل,\n" +
	"2902437800063,پودر لباسشویی دستی سافتلن 500 g,9,مشمول,1402-01-01,1402-12-29,1402-01-01,1402-01-01,شناسه اختصاصی تولید داخل,\n"

func isolatedCatalogDB(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	admin := os.Getenv("MIGRATE_TEST_ADMIN")
	if admin == "" {
		t.Skip("MIGRATE_TEST_ADMIN تنظیم نشده است")
	}
	ctx := context.Background()
	adm, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	name := "catalog_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if _, err := adm.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		adm.Close()
		t.Fatal(err)
	}
	dsn := strings.Replace(admin, "/postgres?", "/"+name+"?", 1)
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		adm.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		_, _ = adm.Exec(ctx, `DROP DATABASE `+name+` WITH (FORCE)`)
		adm.Close()
	})
	if err := migrate.New(db, os.DirFS("../../../migrations/sql")).Up(ctx); err != nil {
		t.Fatal(err)
	}
	return ctx, db
}

func smallCatalogZIP(t *testing.T) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "product_all_2026-11-11T12-00-00-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("product_all_2026-11-11T12-00-00.csv")
	if err == nil {
		_, err = w.Write([]byte(smallOfficialCatalogCSV))
	}
	if closeErr := zw.Close(); err == nil {
		err = closeErr
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
	return f.Name()
}

func TestOfficialCatalogImportsSmallSnapshot(t *testing.T) {
	ctx, db := isolatedCatalogDB(t)
	catalog := moadian.NewOfficialCatalog(db)
	zipPath := smallCatalogZIP(t)
	result, err := catalog.ImportZIP(ctx, zipPath, "small-official.zip")
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount != 2 || result.RejectedCount != 1 || result.Status != "completed" {
		t.Fatalf("import result=%+v", result)
	}
	items, err := catalog.Search(ctx, "۲۹۰۲۴۳۷۸۰۰۰۶۳", 14050820, 5)
	if err != nil || len(items) != 1 || !items[0].VATRate.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("search items=%+v err=%v", items, err)
	}
	status, err := catalog.Status(ctx)
	if err != nil || status.CurrentRows != 2 || status.Codes != 1 || status.LastImport == nil || status.LastImport.ID != result.ID {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	again, err := catalog.ImportZIP(ctx, zipPath, "same-file.zip")
	if err != nil || again.ID != result.ID {
		t.Fatalf("idempotent import=%+v err=%v", again, err)
	}
	if _, err := db.Exec(ctx, `UPDATE tax_official_catalog_imports SET status='failed',error_message='interrupted' WHERE id=$1`, result.ID); err != nil {
		t.Fatal(err)
	}
	retried, err := catalog.ImportZIP(ctx, zipPath, "retried-file.zip")
	if err != nil || retried.ID != result.ID || retried.Status != "completed" || retried.RowCount != 2 || retried.RejectedCount != 1 {
		t.Fatalf("retry import=%+v err=%v", retried, err)
	}
}

func TestOfficialCatalogImportsRealSnapshot(t *testing.T) {
	zipPath := os.Getenv("TAX_CATALOG_TEST_ZIP")
	if os.Getenv("MIGRATE_TEST_ADMIN") == "" || zipPath == "" {
		t.Skip("MIGRATE_TEST_ADMIN و TAX_CATALOG_TEST_ZIP تنظیم نشده‌اند")
	}
	ctx, db := isolatedCatalogDB(t)
	catalog := moadian.NewOfficialCatalog(db)
	result, err := catalog.ImportZIP(ctx, zipPath, "official-test.zip")
	if err != nil {
		t.Fatal(err)
	}
	if result.RowCount < 900_000 || result.RowCount+result.RejectedCount != 1_000_000 || result.Status != "completed" {
		t.Fatalf("import result=%+v", result)
	}
	if result.RejectedCount < 1 {
		t.Fatalf("official snapshot rejected rows=%d want at least 1", result.RejectedCount)
	}
	t.Logf("official snapshot rows=%d rejected=%d", result.RowCount, result.RejectedCount)
	var rejectedCode string
	if err := db.QueryRow(ctx, `SELECT raw_code FROM tax_official_catalog_rejections WHERE import_id=$1 AND row_number=921256`, result.ID).Scan(&rejectedCode); err != nil || rejectedCode != "23300032442921" {
		t.Fatalf("quarantined official row code=%q err=%v", rejectedCode, err)
	}
	items, err := catalog.Search(ctx, "2900790403150", 14050820, 5)
	if err != nil || len(items) != 1 || !items[0].VATRate.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("search items=%+v err=%v", items, err)
	}
	again, err := catalog.ImportZIP(ctx, zipPath, "same-file.zip")
	if err != nil || again.ID != result.ID {
		t.Fatalf("idempotent import=%+v err=%v", again, err)
	}
}
