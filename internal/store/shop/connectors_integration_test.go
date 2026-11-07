package shop

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestConnectorKeyLifecycle(t *testing.T) {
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
	if err := db.QueryRow(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ($1, 'connector integration', 'x') RETURNING id`, phone).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	subdomain := "connector" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('اتصال تست', $1, $2) RETURNING id`, subdomain, userID).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	}()
	if _, err := db.Exec(ctx, `INSERT INTO storefront_settings (tenant_id, is_enabled) VALUES ($1, TRUE) ON CONFLICT (tenant_id) DO UPDATE SET is_enabled=TRUE`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO storefront_domains (tenant_id, hostname, verification_token, status, verified_at) VALUES ($1, 'shop.connector-example.com', 'x', 'verified', NOW())`, tenantID); err != nil {
		t.Fatal(err)
	}

	svc := NewService(db)
	created, err := svc.CreateConnectorKey(ctx, tenantID, userID, CreateConnectorKeyInput{
		Name: "سایت اصلی", Scopes: []string{ConnectorScopeCatalogRead, ConnectorScopeOrdersWrite, ConnectorScopeEventsRead},
		AllowedOrigins: []string{"https://shop.connector-example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Secret, "rks_") || strings.Contains(created.KeyPrefix, created.Secret) {
		t.Fatalf("unexpected secret/prefix: %q / %q", created.Secret, created.KeyPrefix)
	}
	var storedHash string
	if err := db.QueryRow(ctx, `SELECT key_hash FROM storefront_connector_keys WHERE id=$1`, created.ID).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash == created.Secret || strings.Contains(storedHash, created.Secret) {
		t.Fatal("plaintext secret must not be stored")
	}
	principal, err := svc.AuthenticateConnectorKey(ctx, created.Secret)
	if err != nil || principal.TenantID != tenantID || !principal.Scopes[ConnectorScopeCatalogRead] || !principal.Scopes[ConnectorScopeEventsRead] || principal.Scopes[ConnectorScopeOrdersRead] {
		t.Fatalf("principal=%+v err=%v", principal, err)
	}
	if _, err := db.Exec(ctx, `UPDATE storefront_settings SET display_name='نسخه اول' WHERE tenant_id=$1`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE storefront_settings SET display_name='نسخه دوم' WHERE tenant_id=$1`, tenantID); err != nil {
		t.Fatal(err)
	}
	changes, next, err := svc.Changes(ctx, tenantID, 0, 100)
	if err != nil || len(changes) != 1 || changes[0].EventType != "store.updated" || changes[0].ResourceID != "store" || next != changes[0].Version {
		t.Fatalf("changes=%+v next=%d err=%v", changes, next, err)
	}
	empty, same, err := svc.Changes(ctx, tenantID, next, 100)
	if err != nil || len(empty) != 0 || same != next {
		t.Fatalf("empty changes=%+v cursor=%d err=%v", empty, same, err)
	}
	var unitID, productID, variantID, warehouseID uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM units WHERE tenant_id=$1 ORDER BY created_at LIMIT 1`, tenantID).Scan(&unitID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, 'SYNC', 'انبار همگام‌سازی', TRUE) RETURNING id`, tenantID).Scan(&warehouseID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active)
		VALUES ($1, 'SYNC-1', 'کالای همگام‌سازی', 'goods', $2, 'simple', 'none', TRUE) RETURNING id`, tenantID, unitID).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO product_variants (tenant_id, product_id, is_default, is_active) VALUES ($1,$2,TRUE,TRUE) RETURNING id`, tenantID, productID).Scan(&variantID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO stock_items (tenant_id, variant_id, warehouse_id, quantity) VALUES ($1,$2,$3,5)`, tenantID, variantID, warehouseID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO shipping_methods (tenant_id, name) VALUES ($1, 'ارسال تست')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO shop_orders (tenant_id, order_number, customer_name, mobile, payment_method) VALUES ($1, 987654, 'مشتری تست', '09123456789', 'cod')`, tenantID); err != nil {
		t.Fatal(err)
	}
	changes, next, err = svc.Changes(ctx, tenantID, next, 100)
	if err != nil || len(changes) != 3 {
		t.Fatalf("product/order/shipping changes=%+v next=%d err=%v", changes, next, err)
	}
	seen := map[string]bool{}
	for _, change := range changes {
		seen[change.ResourceType] = true
	}
	if !seen["product"] || !seen["shipping"] || !seen["order"] {
		t.Fatalf("missing resource changes: %+v", changes)
	}
	listed, err := svc.ListConnectorKeys(ctx, tenantID)
	if err != nil || len(listed) != 1 || listed[0].LastUsedAt == nil {
		t.Fatalf("keys=%+v err=%v", listed, err)
	}
	if err := svc.RevokeConnectorKey(ctx, tenantID, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateConnectorKey(ctx, created.Secret); err == nil {
		t.Fatal("revoked key must not authenticate")
	}
}
