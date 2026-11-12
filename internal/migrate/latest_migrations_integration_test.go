package migrate

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestLatestMigrationsOnFreshDatabase runs the real embedded migration directory
// against an isolated PostgreSQL database. It is skipped unless an admin DSN is
// explicitly supplied, so it never mutates the developer's application database.
func TestLatestMigrationsOnFreshDatabase(t *testing.T) {
	admin := os.Getenv("MIGRATE_TEST_ADMIN")
	if admin == "" {
		t.Skip("MIGRATE_TEST_ADMIN تنظیم نشده")
	}
	ctx := context.Background()
	adm, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	defer adm.Close()

	name := "latest_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if _, err := adm.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatal(err)
	}
	dsn := strings.Replace(admin, "/postgres?", "/"+name+"?", 1)
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		db.Close()
		_, _ = adm.Exec(ctx, `DROP DATABASE `+name+` WITH (FORCE)`)
	}()

	if err := New(db, os.DirFS("../../migrations/sql")).Up(ctx); err != nil {
		t.Fatal(err)
	}
	var draftColumn, versionsTable, navigationColumn, pagesTable, mediaTable, moduleDraftColumn, moduleVersionsTable, catalogStatusColumn, templateCatalogVersions, moduleCatalogVersions bool
	if err := db.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='storefront_templates' AND column_name='draft_manifest'),
		EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='storefront_template_versions'),
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='storefront_settings' AND column_name='navigation_items'),
		EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='storefront_pages'),
		EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='storefront_media'),
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='storefront_module_packages' AND column_name='draft_manifest'),
		EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='storefront_module_versions'),
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='storefront_templates' AND column_name='catalog_status'),
		EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='storefront_template_catalog_versions'),
		EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='storefront_module_catalog_versions')`).Scan(&draftColumn, &versionsTable, &navigationColumn, &pagesTable, &mediaTable, &moduleDraftColumn, &moduleVersionsTable, &catalogStatusColumn, &templateCatalogVersions, &moduleCatalogVersions); err != nil {
		t.Fatal(err)
	}
	if !draftColumn || !versionsTable || !navigationColumn || !pagesTable || !mediaTable || !moduleDraftColumn || !moduleVersionsTable || !catalogStatusColumn || !templateCatalogVersions || !moduleCatalogVersions {
		t.Fatalf("latest storefront schema missing: draft=%v versions=%v navigation=%v pages=%v media=%v module_draft=%v module_versions=%v catalog_status=%v template_catalog_versions=%v module_catalog_versions=%v", draftColumn, versionsTable, navigationColumn, pagesTable, mediaTable, moduleDraftColumn, moduleVersionsTable, catalogStatusColumn, templateCatalogVersions, moduleCatalogVersions)
	}
	var templateCompatibility, moduleCompatibility, templateVersionMetadata, moduleVersionMetadata bool
	if err := db.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='storefront_templates' AND column_name='required_module_keys'),
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='storefront_module_packages' AND column_name='required_module_keys'),
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='storefront_template_catalog_versions' AND column_name='catalog_metadata'),
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='storefront_module_catalog_versions' AND column_name='catalog_metadata')`).Scan(&templateCompatibility, &moduleCompatibility, &templateVersionMetadata, &moduleVersionMetadata); err != nil {
		t.Fatal(err)
	}
	if !templateCompatibility || !moduleCompatibility || !templateVersionMetadata || !moduleVersionMetadata {
		t.Fatalf("storefront compatibility schema missing: template=%v module=%v template_versions=%v module_versions=%v", templateCompatibility, moduleCompatibility, templateVersionMetadata, moduleVersionMetadata)
	}
	var catalogAudit bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='storefront_catalog_admin_events')`).Scan(&catalogAudit); err != nil {
		t.Fatal(err)
	}
	if !catalogAudit {
		t.Fatal("storefront catalog admin audit schema missing")
	}
	var moadianAudit bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='tax_moadian_settings_audit')`).Scan(&moadianAudit); err != nil {
		t.Fatal(err)
	}
	if !moadianAudit {
		t.Fatal("moadian settings audit schema missing")
	}
	var moadianV2, moadianPayments, moadianAdapters bool
	if err := db.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='tax_submissions' AND column_name='official_errors'),
		EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='tax_moadian_payments'),
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='tax_submissions' AND column_name='invoice_adapter')`).
		Scan(&moadianV2, &moadianPayments, &moadianAdapters); err != nil {
		t.Fatal(err)
	}
	if !moadianV2 || !moadianPayments || !moadianAdapters {
		t.Fatalf("moadian v2 schema missing: tracking=%v payments=%v adapters=%v", moadianV2, moadianPayments, moadianAdapters)
	}
	var settingsVersion, submissionVersion bool
	if err := db.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='tax_moadian_settings' AND column_name='api_version'),
		EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='tax_submissions' AND column_name='api_version')`).
		Scan(&settingsVersion, &submissionVersion); err != nil {
		t.Fatal(err)
	}
	if !settingsVersion || !submissionVersion {
		t.Fatalf("moadian api version schema missing: settings=%v submissions=%v", settingsVersion, submissionVersion)
	}
	var unitCodeLength int
	if err := db.QueryRow(ctx, `SELECT character_maximum_length FROM information_schema.columns WHERE table_name='tax_unit_codes' AND column_name='unit_code'`).Scan(&unitCodeLength); err != nil {
		t.Fatal(err)
	}
	if unitCodeLength != 8 {
		t.Fatalf("moadian unit code length=%d want 8", unitCodeLength)
	}
	var vatCalled bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name='tax_moadian_settings' AND column_name='vat_called')`).Scan(&vatCalled); err != nil {
		t.Fatal(err)
	}
	if !vatCalled {
		t.Fatal("moadian VAT call status schema missing")
	}
	var officialCatalog, officialUnits int
	if err := db.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM information_schema.tables WHERE table_name='tax_official_items'),
		(SELECT count(*) FROM tax_official_units)`).Scan(&officialCatalog, &officialUnits); err != nil {
		t.Fatal(err)
	}
	if officialCatalog != 1 || officialUnits != 100 {
		t.Fatalf("official tax references missing: catalog=%d units=%d", officialCatalog, officialUnits)
	}
	var catalogCodePatternIndex bool
	if err := db.QueryRow(ctx, `SELECT to_regclass('tax_official_items_code_pattern_idx') IS NOT NULL`).Scan(&catalogCodePatternIndex); err != nil {
		t.Fatal(err)
	}
	if !catalogCodePatternIndex {
		t.Fatal("official tax catalog code search index missing")
	}
}
