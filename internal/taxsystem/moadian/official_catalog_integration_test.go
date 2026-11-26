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
	search, err := catalog.Search(ctx, "۲۹۰۲۴۳۷۸۰۰۰۶۳", 14050820, 5, 0)
	if err != nil || len(search.Items) != 1 || !search.Items[0].VATRate.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("search result=%+v err=%v", search, err)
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

func TestOfficialCatalogSearchRanksWholeWordsAndPaginates(t *testing.T) {
	ctx, db := isolatedCatalogDB(t)
	catalog := moadian.NewOfficialCatalog(db)
	result, err := catalog.ImportZIP(ctx, smallCatalogZIP(t), "search-ranking.zip")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		code, description, searchText string
	}{
		{"2900000000001", "شیر پرچرب یک لیتری", "شیر پرچرب یک لیتری"},
		{"2900000000002", "شیر کم چرب یک لیتری", "شیر کم چرب یک لیتری"},
		{"2900000000003", "دستگاه آب شیرین کن", "دستگاه آب شیرین کن"},
		{"2900000000004", "شیرینی خشک", "شیرینی خشک"},
	} {
		if _, err := db.Exec(ctx, `INSERT INTO tax_official_items
			(code,run_date,description,search_text,vat_rate,taxable,taxable_label,last_seen_import_id)
			VALUES($1,14030101,$2,$3,10,TRUE,'مشمول',$4)`, row.code, row.description, row.searchText, result.ID); err != nil {
			t.Fatal(err)
		}
	}

	first, err := catalog.Search(ctx, "شیر", 14050820, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 2 || !first.HasMore || first.NextOffset != 2 {
		t.Fatalf("first page=%+v", first)
	}
	for _, item := range first.Items {
		if !strings.HasPrefix(item.Description, "شیر ") {
			t.Fatalf("substring result outranked whole word: %+v", first.Items)
		}
	}
	second, err := catalog.Search(ctx, "شیر", 14050820, 2, first.NextOffset)
	if err != nil || len(second.Items) != 2 || second.HasMore || second.NextOffset != 4 {
		t.Fatalf("second page=%+v err=%v", second, err)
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
	search, err := catalog.Search(ctx, "2900790403150", 14050820, 5, 0)
	if err != nil || len(search.Items) != 1 || !search.Items[0].VATRate.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("search result=%+v err=%v", search, err)
	}
	again, err := catalog.ImportZIP(ctx, zipPath, "same-file.zip")
	if err != nil || again.ID != result.ID {
		t.Fatalf("idempotent import=%+v err=%v", again, err)
	}
}

func TestCatalogNameAndVolume(t *testing.T) {
	ctx, db := isolatedCatalogDB(t)
	catalog := moadian.NewOfficialCatalog(db)
	batch, err := catalog.ImportZIP(ctx, smallCatalogZIP(t), "volume.zip")
	if err != nil {
		t.Fatal(err)
	}
	rows := [][]string{
		{"2900000000001", "شیر، کم چرب، حجم ۱۰۰۰ cc", "شیر کم چرب حجم ۱۰۰۰ cc"},
		{"2900000000002", "شیر، پر چرب، حجم 1 lit", "شیر پر چرب حجم 1 lit"},
		{"2900000000003", "شیر تانک هوا 35 لیتری مدل 1", "شیر تانک هوا 35 لیتری مدل 1"},
		{"2900000000004", "بطری شیر یک لیتری", "بطری شیر یک لیتری"},
		{"2900000000005", "شیر، حجم 0.1 lit", "شیر حجم 0 1 lit"},
		{"2900000000006", "تصفیه و تولید روغن مایع", "تصفیه و تولید روغن مایع"},
		{"2900000000007", "روغن نباتی، مایع، آفتابگردان", "روغن نباتی مایع آفتابگردان"},
		{"2900000000008", "شیر جوش، 1 lit", "شیر جوش 1 lit"},
	}
	for _, row := range rows {
		if _, err := db.Exec(ctx, `INSERT INTO tax_official_items
			(code,run_date,description,search_text,vat_rate,taxable,taxable_label,last_seen_import_id)
			VALUES($1,14030101,$2,$3,10,TRUE,'مشمول',$4)`, row[0], row[1], row[2], batch.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{"شیر ا لیتری", "شیر ۱ لیتری", "شیر یک لیتری", "شیر 1000 ml", "شیر ۱۰۰۰ سی‌سی"} {
		for i, want := range []string{rows[1][0], rows[0][0], rows[7][0], rows[3][0]} {
			page, err := catalog.Search(ctx, q, 14050829, 1, i)
			if err != nil || len(page.Items) != 1 || page.Items[0].Code != want || page.HasMore != (i < 3) {
				t.Fatalf("%s page %d: %+v err=%v want=%s", q, i, page, err, want)
			}
		}
	}
	oil, err := catalog.Search(ctx, "روغن مایع", 14050829, 10, 0)
	if err != nil || len(oil.Items) != 2 || oil.Items[0].Code != rows[6][0] {
		t.Fatalf("oil: %+v %v", oil, err)
	}
}

func TestSupplementPreservesCatalog(t *testing.T) {
	ctx, db := isolatedCatalogDB(t)
	catalog := moadian.NewOfficialCatalog(db)
	if _, err := catalog.ImportZIP(ctx, smallCatalogZIP(t), "full.zip"); err != nil {
		t.Fatal(err)
	}
	const supplement = "testdata/beverage-catalog.zip"
	for i := 0; i < 2; i++ {
		result, err := catalog.ImportSupplementZIP(ctx, supplement, "supplement.zip")
		if err != nil || result.FullSnapshot || result.RowCount != 3 {
			t.Fatalf("supplement=%+v err=%v", result, err)
		}
	}
	for _, code := range []string{"2720000002221", "2902437800063"} {
		page, err := catalog.Search(ctx, code, 14050820, 10, 0)
		if err != nil || len(page.Items) != 1 || page.Items[0].Code != code {
			t.Fatalf("search %s: %+v err=%v", code, page, err)
		}
	}
	result, err := catalog.ImportZIP(ctx, supplement, "full.zip")
	if err != nil || !result.FullSnapshot {
		t.Fatalf("snapshot=%+v err=%v", result, err)
	}
	status, err := catalog.Status(ctx)
	if err != nil || status.Codes != 1 || status.CurrentRows != 3 {
		t.Fatalf("status=%+v err=%v", status, err)
	}
}
