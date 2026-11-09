package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/migrate"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/storage"
)

func TestCatalogLibraryDraftPublishArchiveLifecycle(t *testing.T) {
	adminDSN := os.Getenv("MIGRATE_TEST_ADMIN")
	if adminDSN == "" {
		t.Skip("MIGRATE_TEST_ADMIN تنظیم نشده")
	}
	ctx := context.Background()
	adminDB, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()
	dbName := "catalog_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	if _, err := adminDB.Exec(ctx, `CREATE DATABASE `+dbName); err != nil {
		t.Fatal(err)
	}
	dsn := strings.Replace(adminDSN, "/postgres?", "/"+dbName+"?", 1)
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		db.Close()
		_, _ = adminDB.Exec(ctx, `DROP DATABASE `+dbName+` WITH (FORCE)`)
	}()
	if err := migrate.New(db, os.DirFS("../../../migrations/sql")).Up(ctx); err != nil {
		t.Fatal(err)
	}

	var adminID uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM platform_admins LIMIT 1`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	createTenant := func(label string) (uuid.UUID, uuid.UUID) {
		var userID, tenantID uuid.UUID
		phone := "09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]
		if err := db.QueryRow(ctx, `INSERT INTO users(phone,full_name,password_hash) VALUES($1,$2,'x') RETURNING id`, phone, label).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES($1,$2,$3) RETURNING id`, label, label+uuid.NewString()[:8], userID).Scan(&tenantID); err != nil {
			t.Fatal(err)
		}
		return userID, tenantID
	}
	user1, tenant1 := createTenant("catalogone")
	_, tenant2 := createTenant("catalogtwo")
	user3, tenant3 := createTenant("catalogthree")
	_, tenant4 := createTenant("catalogfour")
	svc := NewService(db)
	files, err := storage.NewLocal(t.TempDir(), "https://cdn.example.test")
	if err != nil {
		t.Fatal(err)
	}
	svc.SetStorage(files)

	// ثبت رویداد بخشی از همان تراکنش است؛ اگر هویت مدیر معتبر نباشد، خود
	// پیش‌نویس نیز نباید بدون ردپای مدیریتی در کتابخانه باقی بماند.
	auditRollbackTemplate := validTemplatePackage()
	auditRollbackTemplate.Key = "audit-rollback-" + uuid.NewString()[:8]
	auditRollbackTemplate.Name = "قالب rollback ممیزی"
	auditRollbackRaw, _ := json.Marshal(auditRollbackTemplate)
	if _, err := svc.SaveCatalogTemplate(ctx, uuid.New(), CatalogPackageInput{Package: auditRollbackRaw, CatalogMetadata: CatalogMetadata{Category: "general"}}); err == nil {
		t.Fatal("catalog draft without a valid audit actor was saved")
	}
	var rolledBackDrafts int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM storefront_templates WHERE tenant_id IS NULL AND template_key=$1`, auditRollbackTemplate.Key).Scan(&rolledBackDrafts); err != nil || rolledBackDrafts != 0 {
		t.Fatalf("audit failure left catalog draft count=%d err=%v", rolledBackDrafts, err)
	}

	// همان ZIP قابل‌حمل فروشگاه باید بتواند یک قالب و تصاویر وابسته‌اش را
	// بدون انتشار خودکار، به پیش‌نویس کتابخانه مرکزی تبدیل کند.
	picture := image.NewRGBA(image.Rect(0, 0, 48, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 48; x++ {
			picture.Set(x, y, color.RGBA{R: 80, G: 45, B: 180, A: 255})
		}
	}
	var original bytes.Buffer
	if err := png.Encode(&original, picture); err != nil {
		t.Fatal(err)
	}
	media, err := svc.UploadMedia(ctx, tenant1, user1, "catalog-cover.png", "تصویر قالب", int64(original.Len()), bytes.NewReader(original.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	portableTemplate := validTemplatePackage()
	portableTemplate.Key = "portable-catalog-" + uuid.NewString()[:8]
	portableTemplate.Name = "قالب ZIP مرکزی"
	portableTemplate.Sections[0].Settings = &TemplateSectionSettings{Title: "ویترین", ImageURL: media.LargeURL}
	portableRaw, _ := json.Marshal(portableTemplate)
	if _, err := svc.ImportTemplate(ctx, tenant1, user1, portableRaw); err != nil {
		t.Fatal(err)
	}
	archive, err := svc.ExportBundleArchive(ctx, tenant1)
	if err != nil {
		t.Fatal(err)
	}
	archivePreview, err := svc.PreviewCatalogArchive(ctx, archive)
	if err != nil || len(archivePreview.Templates) == 0 {
		t.Fatalf("catalog archive preview=%+v err=%v", archivePreview, err)
	}
	var archiveImport *CatalogArchiveImportResult
	assertCatalogAdminOperationWaits(t, ctx, db, func() error {
		var importErr error
		archiveImport, importErr = svc.ImportCatalogArchive(ctx, adminID, archive, "templates", portableTemplate.Key, CatalogMetadata{Category: "fashion", Tags: []string{"zip"}})
		return importErr
	})
	err = nil
	if err != nil || archiveImport.Template == nil || archiveImport.Media != 1 || !archiveImport.Template.HasDraft || archiveImport.Template.Status != "draft" {
		t.Fatalf("catalog archive import=%+v err=%v", archiveImport, err)
	}
	if archiveImport.Template.PreviewImageURL == "" || archiveImport.Template.Package.Sections[0].Settings.ImageURL == media.LargeURL {
		t.Fatalf("catalog media was not relocated: %+v", archiveImport.Template)
	}
	if len(archiveImport.Template.GalleryImageURLs) != 1 {
		t.Fatalf("catalog gallery was not generated: %+v", archiveImport.Template.GalleryImageURLs)
	}
	var centralAssets int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM storefront_catalog_assets`).Scan(&centralAssets); err != nil || centralAssets != 1 {
		t.Fatalf("central assets=%d err=%v", centralAssets, err)
	}

	template := validTemplatePackage()
	template.Key = "catalog-template-" + uuid.NewString()[:8]
	template.Name = "قالب مرکزی تست"
	templateRaw, _ := json.Marshal(template)
	var draftTemplate *CatalogTemplate
	assertCatalogAdminOperationWaits(t, ctx, db, func() error {
		var saveErr error
		draftTemplate, saveErr = svc.SaveCatalogTemplate(ctx, adminID, CatalogPackageInput{
			Package:         templateRaw,
			CatalogMetadata: CatalogMetadata{Category: "fashion", Tags: []string{"پوشاک", "ویژه"}, GalleryImageURLs: []string{"https://cdn.example.test/gallery.jpg"}, ReleaseNotes: "نسخه نخست Marketplace", Featured: true},
		})
		return saveErr
	})
	err = nil
	if err != nil || draftTemplate.Status != "draft" || !draftTemplate.HasDraft {
		t.Fatalf("template draft=%+v err=%v", draftTemplate, err)
	}
	if containsTemplateKey(t, svc, tenant1, template.Key) {
		t.Fatal("central template draft leaked to tenant catalog")
	}
	if err := svc.PublishCatalogItem(ctx, adminID, draftTemplate.ID, "templates"); err != nil {
		t.Fatal(err)
	}
	if !containsTemplateKey(t, svc, tenant1, template.Key) {
		t.Fatal("published central template is missing from tenant catalog")
	}
	marketplaceVersions, err := svc.ListMarketplaceCatalogVersions(ctx, tenant1, draftTemplate.ID, "templates")
	if err != nil || len(marketplaceVersions) != 1 || marketplaceVersions[0].ReleaseNotes != "نسخه نخست Marketplace" {
		t.Fatalf("marketplace versions=%+v err=%v", marketplaceVersions, err)
	}
	tenantTemplates, err := svc.ListTemplates(ctx, tenant1)
	if err != nil {
		t.Fatal(err)
	}
	var marketplaceTemplate *StorefrontTemplate
	for _, item := range tenantTemplates {
		if item.Package.Key == template.Key {
			marketplaceTemplate = item
		}
	}
	if marketplaceTemplate == nil || marketplaceTemplate.Category != "fashion" || !marketplaceTemplate.Featured || len(marketplaceTemplate.Tags) != 2 || len(marketplaceTemplate.GalleryImageURLs) != 1 || marketplaceTemplate.ReleaseNotes != "نسخه نخست Marketplace" {
		t.Fatalf("template marketplace metadata=%+v", marketplaceTemplate)
	}
	template.Version = 2
	templateRaw, _ = json.Marshal(template)
	centralDraft, err := svc.SaveCatalogTemplate(ctx, adminID, CatalogPackageInput{Package: templateRaw, CatalogMetadata: CatalogMetadata{Category: "new-category", ReleaseNotes: "یادداشت منتشرنشده"}})
	if err != nil || centralDraft.ReleaseNotes != "یادداشت منتشرنشده" {
		t.Fatalf("central metadata draft=%+v err=%v", centralDraft, err)
	}
	tenantTemplates, err = svc.ListTemplates(ctx, tenant1)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range tenantTemplates {
		if item.Package.Key == template.Key && (item.ReleaseNotes != "نسخه نخست Marketplace" || item.Category != "fashion") {
			t.Fatalf("unpublished catalog metadata leaked to tenant: %+v", item.CatalogMetadata)
		}
	}
	assertCatalogAdminOperationWaits(t, ctx, db, func() error {
		return svc.DiscardCatalogDraft(ctx, adminID, draftTemplate.ID, "templates")
	})
	if _, err := svc.ActivateTemplate(ctx, tenant1, user1, draftTemplate.ID); err != nil {
		t.Fatal(err)
	}
	template.Version = 2
	templateRaw, _ = json.Marshal(template)
	if _, err := svc.SaveCatalogTemplate(ctx, adminID, CatalogPackageInput{Package: templateRaw, CatalogMetadata: CatalogMetadata{Category: "fashion", ReleaseNotes: "نسخه دوم"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, draftTemplate.ID, "templates"); err != nil {
		t.Fatal(err)
	}
	pinnedTemplate, err := svc.templateByKey(ctx, tenant1, template.Key)
	if err != nil || pinnedTemplate.Package.Version != 1 {
		t.Fatalf("central template changed without tenant update: %+v err=%v", pinnedTemplate, err)
	}
	tenantTemplates, err = svc.ListTemplates(ctx, tenant1)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range tenantTemplates {
		if item.Package.Key == template.Key && (!item.UpdateAvailable || item.InstalledVersion != 1) {
			t.Fatalf("template update state=%+v", item)
		}
	}
	versions, err := svc.ListCatalogVersions(ctx, draftTemplate.ID, "templates")
	if err != nil || len(versions) != 2 {
		t.Fatalf("catalog versions=%+v err=%v", versions, err)
	}
	if _, err := svc.InstallMarketplaceTemplateVersion(ctx, tenant1, draftTemplate.ID, versions[0].ID); err != nil {
		t.Fatal(err)
	}
	pinnedTemplate, _ = svc.templateByKey(ctx, tenant1, template.Key)
	if pinnedTemplate.Package.Version != 2 {
		t.Fatalf("template update was not installed: %+v", pinnedTemplate.Package)
	}
	if _, err := svc.InstallMarketplaceTemplateVersion(ctx, tenant1, draftTemplate.ID, versions[1].ID); err != nil {
		t.Fatal(err)
	}
	pinnedTemplate, _ = svc.templateByKey(ctx, tenant1, template.Key)
	if pinnedTemplate.Package.Version != 1 {
		t.Fatalf("template rollback was not pinned: %+v", pinnedTemplate.Package)
	}
	if err := svc.ArchiveCatalogItem(ctx, adminID, draftTemplate.ID, "templates"); err != nil {
		t.Fatal(err)
	}
	if !containsTemplateKey(t, svc, tenant1, template.Key) {
		t.Fatal("archiving broke the tenant already using the template")
	}
	if containsTemplateKey(t, svc, tenant2, template.Key) {
		t.Fatal("archived template is offered to a new tenant")
	}
	if _, err := svc.ActivateTemplate(ctx, tenant2, user1, draftTemplate.ID); err == nil {
		t.Fatal("new tenant activated an archived template")
	}
	versions, err = svc.ListCatalogVersions(ctx, draftTemplate.ID, "templates")
	if err != nil || len(versions) != 2 || versions[1].Revision != 1 || versions[1].ReleaseNotes != "نسخه نخست Marketplace" {
		t.Fatalf("catalog versions=%+v err=%v", versions, err)
	}
	assertCatalogAdminOperationWaits(t, ctx, db, func() error {
		return svc.RestoreCatalogVersion(ctx, adminID, draftTemplate.ID, versions[1].ID, "templates")
	})
	var restoredDraft, restoredMetadataRaw []byte
	if err := db.QueryRow(ctx, `SELECT draft_manifest,draft_catalog_metadata FROM storefront_templates WHERE id=$1`, draftTemplate.ID).Scan(&restoredDraft, &restoredMetadataRaw); err != nil {
		t.Fatal(err)
	}
	var restoredTemplate TemplatePackage
	if json.Unmarshal(restoredDraft, &restoredTemplate) != nil || restoredTemplate.Version != 3 {
		t.Fatalf("restored catalog template=%+v", restoredTemplate)
	}
	var restoredMetadata CatalogMetadata
	if json.Unmarshal(restoredMetadataRaw, &restoredMetadata) != nil || restoredMetadata.ReleaseNotes != "نسخه نخست Marketplace" || restoredMetadata.Category != "fashion" || len(restoredMetadata.Tags) != 2 {
		t.Fatalf("restored catalog metadata=%+v", restoredMetadata)
	}
	auditEvents, err := svc.ListCatalogAudit(ctx, 50)
	if err != nil || len(auditEvents) == 0 || auditEvents[0].Action != "version_restored" || auditEvents[0].AdminID != adminID || auditEvents[0].PackageKey != template.Key || auditEvents[0].PackageVersion != 3 {
		t.Fatalf("catalog audit after restore=%+v err=%v", auditEvents, err)
	}

	module := ModulePackage{
		SchemaVersion: 1, Key: "catalog-module-" + uuid.NewString()[:8], Name: "ماژول مرکزی تست", Version: 1,
		Slot: "before_catalog", Kind: "announcement",
		Config: json.RawMessage(`{"text":"ارسال رایگان","link":"/","background_color":"#111111","text_color":"#ffffff"}`),
	}
	moduleRaw, _ := json.Marshal(module)
	var draftModule *CatalogModule
	assertCatalogAdminOperationWaits(t, ctx, db, func() error {
		var saveErr error
		draftModule, saveErr = svc.SaveCatalogModule(ctx, adminID, CatalogPackageInput{Package: moduleRaw, CatalogMetadata: CatalogMetadata{Category: "marketing"}})
		return saveErr
	})
	err = nil
	if err != nil || draftModule.Status != "draft" || !draftModule.HasDraft {
		t.Fatalf("module draft=%+v err=%v", draftModule, err)
	}
	if containsModuleKey(t, svc, tenant1, module.Key) {
		t.Fatal("central module draft leaked to tenant catalog")
	}
	if err := svc.PublishCatalogItem(ctx, adminID, draftModule.ID, "modules"); err != nil {
		t.Fatal(err)
	}

	// فعال‌سازی بسته مرکزی باید هم در فهرست و هم در مسیر نوشتن، به نسخه
	// موتور و ماژول‌های پیش‌نیاز احترام بگذارد.
	dependentTemplate := validTemplatePackage()
	dependentTemplate.Key = "dependent-template-" + uuid.NewString()[:8]
	dependentTemplate.Name = "قالب وابسته"
	dependentRaw, _ := json.Marshal(dependentTemplate)
	dependentDraft, err := svc.SaveCatalogTemplate(ctx, adminID, CatalogPackageInput{
		Package: dependentRaw,
		CatalogMetadata: CatalogMetadata{
			Category:           "fashion",
			MinEngineVersion:   1,
			RequiredModuleKeys: []string{module.Key},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, dependentDraft.ID, "templates"); err != nil {
		t.Fatal(err)
	}
	tenantTemplates, err = svc.ListTemplates(ctx, tenant1)
	if err != nil {
		t.Fatal(err)
	}
	var listedDependent *StorefrontTemplate
	for _, item := range tenantTemplates {
		if item.ID == dependentDraft.ID {
			listedDependent = item
		}
	}
	if listedDependent == nil || listedDependent.Compatible || len(listedDependent.MissingDependencies) != 1 || listedDependent.MissingDependencies[0] != module.Key {
		t.Fatalf("dependent template compatibility=%+v", listedDependent)
	}
	if _, err := svc.ActivateTemplate(ctx, tenant1, user1, dependentDraft.ID); catalogErrorCode(err) != "SHOP_CATALOG_DEPENDENCIES" {
		t.Fatalf("dependency activation error=%v", err)
	}
	installResult, err := svc.InstallMarketplaceCatalogItem(ctx, tenant3, dependentDraft.ID, "templates")
	if err != nil || installResult.Template == nil || !installResult.Template.Compatible || len(installResult.InstalledDependencies) != 1 || installResult.InstalledDependencies[0] != module.Key {
		t.Fatalf("atomic dependency install=%+v err=%v", installResult, err)
	}
	tenant3Modules, err := svc.ListModules(ctx, tenant3)
	if err != nil {
		t.Fatal(err)
	}
	dependencyEnabled := false
	var dependencyRequiredBy []string
	for index := range tenant3Modules {
		if tenant3Modules[index].ID == draftModule.ID {
			dependencyEnabled = tenant3Modules[index].Enabled
			dependencyRequiredBy = tenant3Modules[index].RequiredBy
		}
	}
	if !dependencyEnabled || len(dependencyRequiredBy) != 1 {
		t.Fatalf("guided dependency state enabled=%v required_by=%v", dependencyEnabled, dependencyRequiredBy)
	}
	if _, err := svc.SetModuleState(ctx, tenant3, draftModule.ID, false, 1); catalogErrorCode(err) != "SHOP_MODULE_IN_USE" {
		t.Fatalf("required module disable error=%v", err)
	}
	tenant3Templates, err := svc.ListTemplates(ctx, tenant3)
	if err != nil {
		t.Fatal(err)
	}
	var classicID uuid.UUID
	for _, item := range tenant3Templates {
		if item.Package.Key == "classic" {
			classicID = item.ID
		}
	}
	if classicID == uuid.Nil {
		t.Fatal("classic replacement template was not found")
	}
	if _, err := svc.ActivateTemplate(ctx, tenant3, user3, classicID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetModuleState(ctx, tenant3, draftModule.ID, false, 1); err != nil {
		t.Fatalf("dependency remained locked after switching template: %v", err)
	}
	// درخواست نصب و درخواست غیرفعال‌سازی هم‌زمان باید روی یک قفل tenant
	// صف شوند؛ پس از نصب قالب وابسته، درخواست دوم باید وابستگی جدید را ببیند.
	stateLock, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockStorefrontCatalogState(ctx, stateLock, tenant3); err != nil {
		t.Fatal(err)
	}
	installDone := make(chan error, 1)
	go func() {
		_, installErr := svc.InstallMarketplaceCatalogItem(ctx, tenant3, dependentDraft.ID, "templates")
		installDone <- installErr
	}()
	select {
	case installErr := <-installDone:
		_ = stateLock.Rollback(ctx)
		t.Fatalf("catalog install bypassed tenant lock: %v", installErr)
	case <-time.After(250 * time.Millisecond):
	}
	disableDone := make(chan error, 1)
	go func() {
		_, disableErr := svc.SetModuleState(ctx, tenant3, draftModule.ID, false, 1)
		disableDone <- disableErr
	}()
	select {
	case disableErr := <-disableDone:
		_ = stateLock.Rollback(ctx)
		t.Fatalf("module disable bypassed tenant lock: %v", disableErr)
	case <-time.After(100 * time.Millisecond):
	}
	if err := stateLock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case installErr := <-installDone:
		if installErr != nil {
			t.Fatalf("queued catalog install failed: %v", installErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queued catalog install timed out")
	}
	select {
	case disableErr := <-disableDone:
		if catalogErrorCode(disableErr) != "SHOP_MODULE_IN_USE" {
			t.Fatalf("concurrent disable did not observe installed dependency: %v", disableErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queued module disable timed out")
	}

	missingTemplate := validTemplatePackage()
	missingTemplate.Key = "missing-dependency-" + uuid.NewString()[:8]
	missingTemplate.Name = "قالب با پیش‌نیاز ناموجود"
	missingRaw, _ := json.Marshal(missingTemplate)
	missingDraft, err := svc.SaveCatalogTemplate(ctx, adminID, CatalogPackageInput{
		Package: missingRaw,
		CatalogMetadata: CatalogMetadata{
			Category:           "fashion",
			MinEngineVersion:   1,
			RequiredModuleKeys: []string{module.Key, "not-published-module"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, missingDraft.ID, "templates"); catalogErrorCode(err) != "SHOP_CATALOG_DEPENDENCY_UNPUBLISHED" {
		t.Fatalf("missing dependency publication error=%v", err)
	}
	// داده‌های قدیمی یا ورود مستقیم به پایگاه داده ممکن است قاعده انتشار جدید
	// را دور زده باشند؛ مسیر نصب همچنان باید دفاعی و اتمیک باقی بماند.
	if _, err := db.Exec(ctx, `UPDATE storefront_templates SET manifest=draft_manifest,draft_manifest=NULL,
		catalog_status='published',draft_catalog_metadata=NULL,published_at=NOW() WHERE id=$1`, missingDraft.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InstallMarketplaceCatalogItem(ctx, tenant4, missingDraft.ID, "templates"); catalogErrorCode(err) != "SHOP_CATALOG_DEPENDENCY_NOT_FOUND" {
		t.Fatalf("missing dependency error=%v", err)
	}
	var tenant4Installations int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM storefront_module_installations WHERE tenant_id=$1`, tenant4).Scan(&tenant4Installations); err != nil || tenant4Installations != 0 {
		t.Fatalf("failed guided install left partial modules=%d err=%v", tenant4Installations, err)
	}
	cycleAKey := "cycle-a-" + uuid.NewString()[:8]
	cycleBKey := "cycle-b-" + uuid.NewString()[:8]
	cycleA := module
	cycleA.Key, cycleA.Name, cycleA.Version = cycleAKey, "ماژول حلقوی اول", 1
	cycleARaw, _ := json.Marshal(cycleA)
	cycleADraft, err := svc.SaveCatalogModule(ctx, adminID, CatalogPackageInput{Package: cycleARaw, CatalogMetadata: CatalogMetadata{Category: "marketing"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, cycleADraft.ID, "modules"); err != nil {
		t.Fatal(err)
	}
	cycleB := module
	cycleB.Key, cycleB.Name, cycleB.Version = cycleBKey, "ماژول حلقوی دوم", 1
	cycleBRaw, _ := json.Marshal(cycleB)
	cycleBDraft, err := svc.SaveCatalogModule(ctx, adminID, CatalogPackageInput{Package: cycleBRaw, CatalogMetadata: CatalogMetadata{Category: "marketing", RequiredModuleKeys: []string{cycleAKey}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, cycleBDraft.ID, "modules"); err != nil {
		t.Fatal(err)
	}
	cycleA.Version = 2
	cycleARaw, _ = json.Marshal(cycleA)
	if _, err := svc.SaveCatalogModule(ctx, adminID, CatalogPackageInput{Package: cycleARaw, CatalogMetadata: CatalogMetadata{Category: "marketing", RequiredModuleKeys: []string{cycleBKey}}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, cycleADraft.ID, "modules"); catalogErrorCode(err) != "SHOP_CATALOG_DEPENDENCY_CYCLE" {
		t.Fatalf("dependency cycle publication error=%v", err)
	}
	// شبیه‌سازی یک رکورد منتشرشده قدیمی برای اثبات دفاع مسیر نصب.
	if _, err := db.Exec(ctx, `UPDATE storefront_module_packages SET required_module_keys=ARRAY[$2]::text[] WHERE id=$1`, cycleADraft.ID, cycleBKey); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InstallMarketplaceCatalogItem(ctx, tenant4, cycleADraft.ID, "modules"); catalogErrorCode(err) != "SHOP_CATALOG_DEPENDENCY_CYCLE" {
		t.Fatalf("dependency cycle error=%v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE storefront_module_packages SET required_module_keys='{}'::text[] WHERE id=$1`, cycleADraft.ID); err != nil {
		t.Fatal(err)
	}
	dependentModule := module
	dependentModule.Key = "dependent-module-" + uuid.NewString()[:8]
	dependentModule.Name = "ماژول وابسته"
	dependentModuleRaw, _ := json.Marshal(dependentModule)
	dependentModuleDraft, err := svc.SaveCatalogModule(ctx, adminID, CatalogPackageInput{
		Package: dependentModuleRaw,
		CatalogMetadata: CatalogMetadata{
			Category:           "marketing",
			RequiredModuleKeys: []string{module.Key},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, dependentModuleDraft.ID, "modules"); err != nil {
		t.Fatal(err)
	}
	centralCatalog, err := svc.StorefrontCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var centralRequiredBy []string
	for index := range centralCatalog.Modules {
		if centralCatalog.Modules[index].ID == draftModule.ID {
			centralRequiredBy = centralCatalog.Modules[index].RequiredBy
		}
	}
	if !containsStringFragment(centralRequiredBy, dependentTemplate.Name) || !containsStringFragment(centralRequiredBy, dependentModule.Name) {
		t.Fatalf("central module required_by=%v", centralRequiredBy)
	}
	if _, err := svc.InstallMarketplaceCatalogItem(ctx, tenant4, dependentModuleDraft.ID, "modules"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetModuleState(ctx, tenant4, draftModule.ID, false, 1); catalogErrorCode(err) != "SHOP_MODULE_IN_USE" {
		t.Fatalf("module-to-module dependency disable error=%v", err)
	}
	if _, err := svc.SetModuleState(ctx, tenant4, dependentModuleDraft.ID, false, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetModuleState(ctx, tenant4, draftModule.ID, false, 1); err != nil {
		t.Fatalf("module dependency remained locked after dependent was disabled: %v", err)
	}

	// دامنه سازگاری ماژول پیش‌نیاز باید کل دامنه بسته والد را پوشش دهد.
	futureDependency := module
	futureDependency.Key = "future-dependency-" + uuid.NewString()[:8]
	futureDependency.Name = "ماژول موتور آینده"
	futureDependency.Version = 1
	futureDependencyRaw, _ := json.Marshal(futureDependency)
	futureDependencyDraft, err := svc.SaveCatalogModule(ctx, adminID, CatalogPackageInput{
		Package: futureDependencyRaw,
		CatalogMetadata: CatalogMetadata{
			Category:         "marketing",
			MinEngineVersion: storefrontEngineVersion + 1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, futureDependencyDraft.ID, "modules"); err != nil {
		t.Fatal(err)
	}
	rangeTemplate := validTemplatePackage()
	rangeTemplate.Key = "range-template-" + uuid.NewString()[:8]
	rangeTemplate.Name = "قالب با دامنه ناسازگار"
	rangeTemplateRaw, _ := json.Marshal(rangeTemplate)
	rangeTemplateDraft, err := svc.SaveCatalogTemplate(ctx, adminID, CatalogPackageInput{
		Package: rangeTemplateRaw,
		CatalogMetadata: CatalogMetadata{
			Category:           "fashion",
			MinEngineVersion:   storefrontEngineVersion,
			RequiredModuleKeys: []string{futureDependency.Key},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, rangeTemplateDraft.ID, "templates"); catalogErrorCode(err) != "SHOP_CATALOG_DEPENDENCY_RANGE" {
		t.Fatalf("dependency engine range publication error=%v", err)
	}

	incompatibleTemplate := validTemplatePackage()
	incompatibleTemplate.Key = "future-template-" + uuid.NewString()[:8]
	incompatibleTemplate.Name = "قالب نسخه آینده"
	incompatibleRaw, _ := json.Marshal(incompatibleTemplate)
	incompatibleDraft, err := svc.SaveCatalogTemplate(ctx, adminID, CatalogPackageInput{
		Package: incompatibleRaw,
		CatalogMetadata: CatalogMetadata{
			Category:         "fashion",
			MinEngineVersion: storefrontEngineVersion + 1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, incompatibleDraft.ID, "templates"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ActivateTemplate(ctx, tenant1, user1, incompatibleDraft.ID); catalogErrorCode(err) != "SHOP_CATALOG_INCOMPATIBLE" {
		t.Fatalf("engine compatibility error=%v", err)
	}

	if _, err := svc.SetModuleState(ctx, tenant1, draftModule.ID, true, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ActivateTemplate(ctx, tenant1, user1, dependentDraft.ID); err != nil {
		t.Fatalf("dependent template did not activate after enabling requirement: %v", err)
	}
	tenantModules, err := svc.ListModules(ctx, tenant1)
	if err != nil {
		t.Fatal(err)
	}
	var marketplaceModule *StorefrontModule
	for index := range tenantModules {
		if tenantModules[index].Package.Key == module.Key {
			marketplaceModule = &tenantModules[index]
		}
	}
	if marketplaceModule == nil || marketplaceModule.Category != "marketing" {
		t.Fatalf("module marketplace metadata=%+v", marketplaceModule)
	}
	module.Version = 2
	module.Config = json.RawMessage(`{"text":"نسخه دوم","link":"/","background_color":"#111111","text_color":"#ffffff"}`)
	moduleRaw, _ = json.Marshal(module)
	if _, err := svc.SaveCatalogModule(ctx, adminID, CatalogPackageInput{Package: moduleRaw, CatalogMetadata: CatalogMetadata{Category: "marketing", ReleaseNotes: "نسخه دوم ماژول"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.PublishCatalogItem(ctx, adminID, draftModule.ID, "modules"); err != nil {
		t.Fatal(err)
	}
	public, err := svc.publicModules(ctx, tenant1)
	if err != nil || len(public) != 1 || public[0].Version != 1 {
		t.Fatalf("module changed without tenant update: %+v err=%v", public, err)
	}
	tenantModules, err = svc.ListModules(ctx, tenant1)
	if err != nil {
		t.Fatal(err)
	}
	for index := range tenantModules {
		if tenantModules[index].Package.Key == module.Key && (!tenantModules[index].UpdateAvailable || tenantModules[index].InstalledVersion != 1) {
			t.Fatalf("module update state=%+v", tenantModules[index])
		}
	}
	moduleVersions, err := svc.ListCatalogVersions(ctx, draftModule.ID, "modules")
	if err != nil || len(moduleVersions) != 2 {
		t.Fatalf("module versions=%+v err=%v", moduleVersions, err)
	}
	if _, err := svc.InstallMarketplaceModuleVersion(ctx, tenant1, draftModule.ID, moduleVersions[0].ID); err != nil {
		t.Fatal(err)
	}
	public, _ = svc.publicModules(ctx, tenant1)
	if public[0].Version != 2 {
		t.Fatalf("module update was not installed: %+v", public[0])
	}
	if _, err := svc.InstallMarketplaceModuleVersion(ctx, tenant1, draftModule.ID, moduleVersions[1].ID); err != nil {
		t.Fatal(err)
	}
	public, _ = svc.publicModules(ctx, tenant1)
	if public[0].Version != 1 {
		t.Fatalf("module rollback was not pinned: %+v", public[0])
	}
	if err := svc.ArchiveCatalogItem(ctx, adminID, draftModule.ID, "modules"); catalogErrorCode(err) != "SHOP_CATALOG_IN_USE" {
		t.Fatalf("required central module archive error=%v", err)
	}
	if err := svc.ArchiveCatalogItem(ctx, adminID, dependentDraft.ID, "templates"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ArchiveCatalogItem(ctx, adminID, missingDraft.ID, "templates"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ArchiveCatalogItem(ctx, adminID, dependentModuleDraft.ID, "modules"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ArchiveCatalogItem(ctx, adminID, draftModule.ID, "modules"); err != nil {
		t.Fatal(err)
	}
	if !containsModuleKey(t, svc, tenant1, module.Key) {
		t.Fatal("archiving removed an installed module from tenant management")
	}
	public, err = svc.publicModules(ctx, tenant1)
	if err != nil || len(public) != 1 || public[0].Key != module.Key {
		t.Fatalf("installed archived module no longer renders: modules=%+v err=%v", public, err)
	}
	if containsModuleKey(t, svc, tenant2, module.Key) {
		t.Fatal("archived module is offered to a new tenant")
	}
	if _, err := svc.SetModuleState(ctx, tenant2, draftModule.ID, true, 1); err == nil {
		t.Fatal("new tenant installed an archived module")
	}
	auditEvents, err = svc.ListCatalogAudit(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]bool{}
	for _, event := range auditEvents {
		actions[event.Action] = true
		if event.AdminName == "" || event.PackageKey == "" || event.PackageVersion < 1 {
			t.Fatalf("incomplete catalog audit event=%+v", event)
		}
	}
	for _, action := range []string{"draft_saved", "archive_imported", "published", "archived", "draft_discarded", "version_restored"} {
		if !actions[action] {
			t.Fatalf("catalog audit action %s is missing: %+v", action, actions)
		}
	}
}

func catalogErrorCode(err error) string {
	var appErr *apperror.AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func containsStringFragment(values []string, fragment string) bool {
	for _, value := range values {
		if strings.Contains(value, fragment) {
			return true
		}
	}
	return false
}

func assertCatalogAdminOperationWaits(t *testing.T, ctx context.Context, db *pgxpool.Pool, work func() error) {
	t.Helper()
	lockTx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockStorefrontCatalogAdmin(ctx, lockTx); err != nil {
		_ = lockTx.Rollback(ctx)
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- work() }()
	select {
	case operationErr := <-done:
		_ = lockTx.Rollback(ctx)
		t.Fatalf("catalog admin operation bypassed global lock: %v", operationErr)
	case <-time.After(100 * time.Millisecond):
	}
	if err := lockTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case operationErr := <-done:
		if operationErr != nil {
			t.Fatal(operationErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("catalog admin operation timed out after lock release")
	}
}

func containsTemplateKey(t *testing.T, svc *Service, tenantID uuid.UUID, key string) bool {
	t.Helper()
	items, err := svc.ListTemplates(context.Background(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Package.Key == key {
			return true
		}
	}
	return false
}

func containsModuleKey(t *testing.T, svc *Service, tenantID uuid.UUID, key string) bool {
	t.Helper()
	items, err := svc.ListModules(context.Background(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Package.Key == key {
			return true
		}
	}
	return false
}
