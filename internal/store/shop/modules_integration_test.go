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

func TestModuleImportEnablePublicUpgradeAndDelete(t *testing.T) {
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
	var userID, tenantID, warehouseID uuid.UUID
	phone := "09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]
	if db.QueryRow(ctx, `INSERT INTO users(phone,full_name,password_hash) VALUES($1,'module integration','x') RETURNING id`, phone).Scan(&userID) != nil {
		t.Fatal("user")
	}
	sub := "module" + uuid.NewString()[:8]
	if db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('module test',$1,$2) RETURNING id`, sub, userID).Scan(&tenantID) != nil {
		t.Fatal("tenant")
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	}()
	if db.QueryRow(ctx, `INSERT INTO warehouses(tenant_id,code,name,is_default) VALUES($1,'WEB','web',true) RETURNING id`, tenantID).Scan(&warehouseID) != nil {
		t.Fatal("warehouse")
	}
	_, _ = db.Exec(ctx, `INSERT INTO storefront_settings(tenant_id,warehouse_id,is_enabled) VALUES($1,$2,true)`, tenantID, warehouseID)
	p := ModulePackage{SchemaVersion: 1, Key: "free-shipping", Name: "ارسال رایگان", Version: 1, Slot: "before_catalog", Kind: "announcement", Config: json.RawMessage(`{"text":"ارسال رایگان","link":"/","background_color":"#111111","text_color":"#ffffff"}`)}
	raw, _ := json.Marshal(p)
	svc := NewService(db)
	imported, err := svc.ImportModule(ctx, tenantID, userID, raw)
	if err != nil || imported.Enabled || !imported.HasDraft {
		t.Fatalf("import=%+v err=%v", imported, err)
	}
	if _, err := svc.SetModuleState(ctx, tenantID, imported.ID, true, 7); err == nil {
		t.Fatal("module with unpublished draft must not be enabled")
	}
	imported, err = svc.PublishModule(ctx, tenantID, userID, imported.ID)
	if err != nil || imported.HasDraft {
		t.Fatalf("publish=%+v err=%v", imported, err)
	}
	active, err := svc.SetModuleState(ctx, tenantID, imported.ID, true, 7)
	if err != nil || !active.Enabled || active.SortOrder != 7 {
		t.Fatalf("active=%+v err=%v", active, err)
	}
	info, err := svc.Info(ctx, sub)
	if err != nil || len(info.Modules) != 1 || info.Modules[0].Key != p.Key {
		t.Fatalf("public=%+v err=%v", info, err)
	}
	if svc.DeleteModule(ctx, tenantID, imported.ID) == nil {
		t.Fatal("active delete accepted")
	}
	p.Version = 2
	raw, _ = json.Marshal(p)
	upgraded, err := svc.ImportModule(ctx, tenantID, userID, raw)
	if err != nil || upgraded.ID != imported.ID || !upgraded.HasDraft {
		t.Fatalf("upgrade=%+v err=%v", upgraded, err)
	}
	info, err = svc.Info(ctx, sub)
	if err != nil || len(info.Modules) != 1 || info.Modules[0].Version != 1 {
		t.Fatalf("draft leaked to public storefront: info=%+v err=%v", info, err)
	}
	p.Version = 1
	raw, _ = json.Marshal(p)
	if _, err = svc.ImportModule(ctx, tenantID, userID, raw); err == nil {
		t.Fatal("downgrade accepted")
	}
	if _, err = svc.PublishModule(ctx, tenantID, userID, imported.ID); err != nil {
		t.Fatal(err)
	}
	versions, err := svc.ListModuleVersions(ctx, tenantID, imported.ID)
	if err != nil || len(versions) != 2 || versions[0].Package.Version != 2 {
		t.Fatalf("versions=%+v err=%v", versions, err)
	}
	restored, err := svc.RestoreModuleVersion(ctx, tenantID, imported.ID, versions[1].ID)
	if err != nil || !restored.HasDraft || restored.Package.Version != 1 {
		t.Fatalf("restored=%+v err=%v", restored, err)
	}
	info, err = svc.Info(ctx, sub)
	if err != nil || len(info.Modules) != 1 || info.Modules[0].Version != 2 {
		t.Fatalf("restored draft leaked before publish: info=%+v err=%v", info, err)
	}
	_, err = svc.SetModuleState(ctx, tenantID, imported.ID, false, 7)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.DeleteModule(ctx, tenantID, imported.ID); err != nil {
		t.Fatal(err)
	}
}
