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

func TestTemplateImportUpgradeActivateAndDelete(t *testing.T) {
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
	var userID, tenantID uuid.UUID
	phone := "09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]
	if err := db.QueryRow(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ($1, 'template integration', 'x') RETURNING id`, phone).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	subdomain := "template" + uuid.NewString()[:8]
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('قالب تست', $1, $2) RETURNING id`, subdomain, userID).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	}()

	svc := NewService(db)
	pkg := validTemplatePackage()
	raw, _ := json.Marshal(pkg)
	imported, err := svc.ImportTemplate(ctx, tenantID, userID, raw)
	if err != nil || !imported.Owned || imported.Package.Key != pkg.Key {
		t.Fatalf("imported=%+v err=%v", imported, err)
	}
	templates, err := svc.ListTemplates(ctx, tenantID)
	if err != nil || len(templates) != 11 {
		t.Fatalf("templates=%d err=%v", len(templates), err)
	}
	activated, err := svc.ActivateTemplate(ctx, tenantID, userID, imported.ID)
	if err != nil || activated.Package.Key != pkg.Key {
		t.Fatalf("activated=%+v err=%v", activated, err)
	}
	var activeKey, color string
	if err := db.QueryRow(ctx, `SELECT template_key, theme_color FROM storefront_settings WHERE tenant_id=$1`, tenantID).Scan(&activeKey, &color); err != nil || activeKey != pkg.Key || color != pkg.Design.AccentColor {
		t.Fatalf("active=%s color=%s err=%v", activeKey, color, err)
	}
	var warehouseID uuid.UUID
	if err := db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1,'WEB','انبار سایت',TRUE) RETURNING id`, tenantID).Scan(&warehouseID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE storefront_settings SET is_enabled=TRUE, warehouse_id=$2 WHERE tenant_id=$1`, tenantID, warehouseID); err != nil {
		t.Fatal(err)
	}
	info, err := svc.Info(ctx, subdomain)
	if err != nil || info.Template == nil || info.Template.Key != pkg.Key || info.Template.Design.Layout != pkg.Design.Layout {
		t.Fatalf("public template info=%+v err=%v", info, err)
	}
	if err := svc.DeleteTemplate(ctx, tenantID, imported.ID); err == nil {
		t.Fatal("active template must not be deleted")
	}
	pkg.Version = 2
	pkg.Description = "نسخه دوم"
	raw, _ = json.Marshal(pkg)
	upgraded, err := svc.ImportTemplate(ctx, tenantID, userID, raw)
	if err != nil || upgraded.ID != imported.ID || upgraded.Package.Version != 2 || !upgraded.HasDraft {
		t.Fatalf("upgraded=%+v err=%v", upgraded, err)
	}
	info, err = svc.Info(ctx, subdomain)
	if err != nil || info.Template == nil || info.Template.Version != 1 {
		t.Fatalf("draft leaked to public storefront: info=%+v err=%v", info, err)
	}
	pkg.Version = 1
	raw, _ = json.Marshal(pkg)
	if _, err := svc.ImportTemplate(ctx, tenantID, userID, raw); err == nil {
		t.Fatal("template downgrade must be rejected")
	}
	if _, err := svc.ActivateTemplate(ctx, tenantID, userID, imported.ID); err != nil {
		t.Fatal(err)
	}
	versions, err := svc.ListTemplateVersions(ctx, tenantID, imported.ID)
	if err != nil || len(versions) != 2 || versions[0].Package.Version != 2 {
		t.Fatalf("versions=%+v err=%v", versions, err)
	}
	restored, err := svc.RestoreTemplateVersion(ctx, tenantID, imported.ID, versions[1].ID)
	if err != nil || !restored.HasDraft || restored.Package.Version != 1 {
		t.Fatalf("restored=%+v err=%v", restored, err)
	}
	info, err = svc.Info(ctx, subdomain)
	if err != nil || info.Template == nil || info.Template.Version != 2 {
		t.Fatalf("restored draft leaked before publish: info=%+v err=%v", info, err)
	}
	var classic *StorefrontTemplate
	for _, template := range templates {
		if template.Package.Key == "classic" {
			classic = template
		}
	}
	if classic == nil {
		t.Fatal("classic template not seeded")
	}
	if _, err := svc.ActivateTemplate(ctx, tenantID, userID, classic.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteTemplate(ctx, tenantID, imported.ID); err != nil {
		t.Fatal(err)
	}
}
