package shop

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBundleImportIsAtomicAndCreatesDraftsOnly(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	phone := "09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]
	var userID, tenantID uuid.UUID
	if err := db.QueryRow(ctx, `INSERT INTO users(phone,full_name,password_hash) VALUES($1,'bundle integration','x') RETURNING id`, phone).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('bundle test',$1,$2) RETURNING id`, "bundle"+uuid.NewString()[:8], userID).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	}()
	svc := NewService(db)
	existing := validTemplatePackage()
	existing.Version = 3
	existingRaw, _ := json.Marshal(existing)
	if _, err := svc.ImportTemplate(ctx, tenantID, userID, existingRaw); err != nil {
		t.Fatal(err)
	}
	bundle := validStorefrontBundle()
	bundle.Templates[0].Version = 2
	raw, _ := json.Marshal(bundle)
	preview, err := svc.PreviewBundle(ctx, tenantID, raw)
	if err != nil || preview.SafeToImport || preview.Conflicts != 1 {
		t.Fatalf("downgrade preview=%+v err=%v", preview, err)
	}
	if _, err := svc.ImportBundle(ctx, tenantID, userID, raw); err == nil {
		t.Fatal("bundle downgrade must fail")
	}
	pages, err := svc.ListPages(ctx, tenantID)
	if err != nil || len(pages) != 0 {
		t.Fatalf("failed bundle partially imported pages=%+v err=%v", pages, err)
	}
	bundle.Templates[0].Version = 4
	raw, _ = json.Marshal(bundle)
	preview, err = svc.PreviewBundle(ctx, tenantID, raw)
	if err != nil || !preview.SafeToImport || preview.Updates != 1 || preview.Creates != 2 {
		t.Fatalf("safe preview=%+v err=%v", preview, err)
	}
	result, err := svc.ImportBundle(ctx, tenantID, userID, raw)
	if err != nil || result.Templates != 1 || result.Pages != 1 || result.Modules != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	templates, err := svc.ListTemplates(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	var importedTemplate *StorefrontTemplate
	for _, item := range templates {
		if item.Owned && item.Package.Key == bundle.Templates[0].Key {
			importedTemplate = item
		}
	}
	if importedTemplate == nil || !importedTemplate.HasDraft || importedTemplate.Package.Version != 4 {
		t.Fatalf("template draft missing: %+v", importedTemplate)
	}
	pages, err = svc.ListPages(ctx, tenantID)
	if err != nil || len(pages) != 1 || !pages[0].HasDraft || pages[0].IsPublished {
		t.Fatalf("page was not imported as draft: %+v err=%v", pages, err)
	}
	modules, err := svc.ListModules(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	var importedModule *StorefrontModule
	for i := range modules {
		if modules[i].Owned && modules[i].Package.Key == bundle.Modules[0].Key {
			importedModule = &modules[i]
		}
	}
	if importedModule == nil || !importedModule.HasDraft || importedModule.Enabled {
		t.Fatalf("module was not imported as inactive draft: %+v", importedModule)
	}
	preview, err = svc.PreviewBundle(ctx, tenantID, raw)
	if err != nil || !preview.SafeToImport || preview.Unchanged != 3 {
		t.Fatalf("unchanged preview=%+v err=%v", preview, err)
	}
	result, err = svc.ImportBundle(ctx, tenantID, userID, raw)
	if err != nil || result.Templates != 0 || result.Pages != 0 || result.Modules != 0 {
		t.Fatalf("unchanged bundle must be a no-op result=%+v err=%v", result, err)
	}
	bundle.Modules[0].Config = json.RawMessage(`{"text":"محتوای متفاوت","link":"/","background_color":"#111111","text_color":"#ffffff"}`)
	raw, _ = json.Marshal(bundle)
	preview, err = svc.PreviewBundle(ctx, tenantID, raw)
	if err != nil || preview.SafeToImport || preview.Conflicts != 1 {
		t.Fatalf("same-version content conflict preview=%+v err=%v", preview, err)
	}
}
