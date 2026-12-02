package shop

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAutoListingUsesCoreCatalogWithoutCopyingProducts(t *testing.T) {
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

	var userID, tenantID, warehouseID, unitID uuid.UUID
	if err := db.QueryRow(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ($1, 'shop integration', 'x') RETURNING id`, "09"+uuid.NewString()[:9]).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	subdomain := "shop" + uuid.NewString()[:8]
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('فروشگاه تست', $1, $2) RETURNING id`, subdomain, userID).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	}()
	if err := db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, 'W', 'انبار سایت', TRUE) RETURNING id`, tenantID).Scan(&warehouseID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT id FROM units WHERE tenant_id = $1 ORDER BY created_at LIMIT 1`, tenantID).Scan(&unitID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO storefront_settings (tenant_id, is_enabled, warehouse_id, auto_list_products) VALUES ($1, TRUE, $2, TRUE)
		ON CONFLICT (tenant_id) DO UPDATE SET is_enabled = TRUE, warehouse_id = $2, auto_list_products = TRUE`, tenantID, warehouseID); err != nil {
		t.Fatal(err)
	}

	createProduct := func(code, name string) uuid.UUID {
		t.Helper()
		var productID uuid.UUID
		if err := db.QueryRow(ctx, `INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active)
			VALUES ($1, $2, $3, 'goods', $4, 'simple', 'none', TRUE) RETURNING id`, tenantID, code, name, unitID).Scan(&productID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active)
			VALUES ($1, $2, $3, 1, TRUE, TRUE)`, tenantID, productID, unitID); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO product_variants (tenant_id, product_id, is_default, is_active) VALUES ($1, $2, TRUE, TRUE)`, tenantID, productID); err != nil {
			t.Fatal(err)
		}
		return productID
	}

	svc := NewService(db)
	firstID := createProduct("AUTO-1", "کالای خودکار اول")
	items, total, err := svc.AdminProducts(ctx, tenantID, "", "listed", 1, 50)
	if err != nil || total != 1 || len(items) != 1 || !items[0].IsListed || items[0].ID != firstID {
		t.Fatalf("new core product must be effectively listed: total=%d items=%+v err=%v", total, items, err)
	}
	if _, err := svc.SaveSettings(ctx, tenantID, SettingsInput{WarehouseID: &warehouseID, OrderExpiryMinutes: 60}); err != nil {
		t.Fatal(err)
	}
	if st, err := svc.Settings(ctx, tenantID); err != nil || !st.AutoListProducts {
		t.Fatalf("legacy settings update must preserve auto-list: settings=%+v err=%v", st, err)
	}

	if err := svc.SaveListing(ctx, tenantID, firstID, ListingInput{IsListed: false}); err != nil {
		t.Fatal(err)
	}
	secondID := createProduct("AUTO-2", "کالای خودکار دوم")
	items, total, err = svc.AdminProducts(ctx, tenantID, "", "listed", 1, 50)
	if err != nil || total != 1 || len(items) != 1 || items[0].ID != secondID {
		t.Fatalf("explicit hidden override must win while later products auto-list: total=%d items=%+v err=%v", total, items, err)
	}
	public, publicTotal, err := svc.Catalog(ctx, subdomain, CatalogQuery{Page: 1, Limit: 20})
	if err != nil || publicTotal != 1 || len(public) != 1 || public[0].ID != secondID {
		t.Fatalf("public catalog must follow effective listing: total=%d items=%+v err=%v", publicTotal, public, err)
	}
	if err := svc.SaveListing(ctx, tenantID, secondID, ListingInput{IsListed: true, IsFeatured: true}); err != nil {
		t.Fatal(err)
	}
	createProduct("AUTO-3", "کالای عادی")
	featured, featuredTotal, err := svc.Catalog(ctx, subdomain, CatalogQuery{Featured: true, Page: 1, Limit: 8})
	if err != nil || featuredTotal != 1 || len(featured) != 1 || featured[0].ID != secondID {
		t.Fatalf("featured catalog must be independent from normal pagination: total=%d items=%+v err=%v", featuredTotal, featured, err)
	}
	request := httptest.NewRequest("GET", "/products?featured=true&limit=8", nil)
	request = request.WithContext(context.WithValue(ctx, connectorPrincipalContextKey{}, &ConnectorPrincipal{Subdomain: subdomain}))
	recorder := httptest.NewRecorder()
	NewHandler(svc).connectorCatalog(recorder, request)
	var result struct {
		Data struct {
			Items []ProductCard `json:"items"`
			Total int           `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || result.Data.Total != 1 || len(result.Data.Items) != 1 || result.Data.Items[0].ID != secondID {
		t.Fatalf("connector must apply featured filter: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
