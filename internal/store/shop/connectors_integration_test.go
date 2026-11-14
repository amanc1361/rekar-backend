package shop

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type captureOTPSender struct{ code string }

func (s *captureOTPSender) SendOTP(_ context.Context, _ string, code string) error {
	s.code = code
	return nil
}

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
		Name: "سایت اصلی", Scopes: []string{ConnectorScopeCatalogRead, ConnectorScopeOrdersWrite, ConnectorScopeOrdersRead, ConnectorScopeEventsRead},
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
	if err != nil || principal.TenantID != tenantID || !principal.Scopes[ConnectorScopeCatalogRead] || !principal.Scopes[ConnectorScopeEventsRead] || !principal.Scopes[ConnectorScopeOrdersRead] {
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
	if _, err := db.Exec(ctx, `UPDATE storefront_settings SET warehouse_id=$2 WHERE tenant_id=$1`, tenantID, warehouseID); err != nil {
		t.Fatal(err)
	}
	next, err = svc.ChangeCursor(ctx, tenantID)
	if err != nil {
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
	var orderID uuid.UUID
	if err := db.QueryRow(ctx, `INSERT INTO shop_orders (tenant_id, order_number, customer_name, mobile, payment_method) VALUES ($1, 987654, 'مشتری تست', '09123456789', 'cod') RETURNING id`, tenantID).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	sender := &captureOTPSender{}
	svc.SetOTPSender(sender)
	if _, err := svc.RequestOTP(ctx, subdomain, "09123456789"); err != nil {
		t.Fatal(err)
	}
	session, _, err := svc.CreateCustomerSession(ctx, subdomain, "09123456789", sender.code)
	if err != nil || !strings.HasPrefix(session, "rcs_") {
		t.Fatalf("session=%q err=%v", session, err)
	}
	customerOrders, err := svc.CustomerOrders(ctx, subdomain, session)
	if err != nil || len(customerOrders) != 1 || customerOrders[0].OrderNumber != 987654 {
		t.Fatalf("customer orders=%+v err=%v", customerOrders, err)
	}
	profile, err := svc.CustomerProfile(ctx, subdomain, session)
	if err != nil || profile.Mobile != "09123456789" || profile.CustomerName != "مشتری تست" {
		t.Fatalf("customer profile=%+v err=%v", profile, err)
	}
	var customerSessionID uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM storefront_customer_sessions WHERE token_hash=$1`, customerSessionHash(session)).Scan(&customerSessionID); err != nil {
		t.Fatal(err)
	}
	var returnRequestID uuid.UUID
	if err := db.QueryRow(ctx, `INSERT INTO storefront_return_requests (tenant_id,order_id,customer_session_id,reason) VALUES ($1,$2,$3,'کالا با سفارش مطابقت ندارد') RETURNING id`, tenantID, orderID, customerSessionID).Scan(&returnRequestID); err != nil {
		t.Fatal(err)
	}
	requests, err := svc.CustomerReturnRequests(ctx, subdomain, session)
	if err != nil || len(requests) != 1 || requests[0].ID != returnRequestID || requests[0].Status != "pending" {
		t.Fatalf("customer return requests=%+v err=%v", requests, err)
	}
	reviewed, err := svc.ReviewReturnRequest(ctx, tenantID, userID, returnRequestID, false, "شرایط مرجوعی را ندارد")
	if err != nil || reviewed.Status != "rejected" || reviewed.ReviewedAt == nil {
		t.Fatalf("reviewed return=%+v err=%v", reviewed, err)
	}
	if err := svc.RevokeCustomerSession(ctx, subdomain, session); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CustomerOrders(ctx, subdomain, session); err == nil {
		t.Fatal("revoked customer session must be rejected")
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
	if _, err := db.Exec(ctx, `UPDATE storefront_settings SET auto_list_products=TRUE WHERE tenant_id=$1`, tenantID); err != nil {
		t.Fatal(err)
	}
	sitemap, err := svc.Sitemap(ctx, subdomain)
	if err != nil || len(sitemap) != 1 || sitemap[0].Kind != "product" || sitemap[0].ID != productID.String() {
		t.Fatalf("sitemap=%+v err=%v", sitemap, err)
	}
	manifest := `{"schema_version":1,"slug":"shipping-guide","title":"راهنمای ارسال","meta_description":"روش‌های ارسال","blocks":[{"id":"intro","kind":"text","text":"متن راهنما"}]}`
	if _, err := db.Exec(ctx, `INSERT INTO storefront_pages (tenant_id,slug,title,is_published,published_manifest,published_at) VALUES ($1,'shipping-guide','راهنمای ارسال',TRUE,$2,NOW())`, tenantID, manifest); err != nil {
		t.Fatal(err)
	}
	pages, err := svc.PublicPages(ctx, subdomain)
	if err != nil || len(pages) != 1 || pages[0].Slug != "shipping-guide" || pages[0].Title != "راهنمای ارسال" {
		t.Fatalf("public pages=%+v err=%v", pages, err)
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
