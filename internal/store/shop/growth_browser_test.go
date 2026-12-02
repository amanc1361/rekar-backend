package shop

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/shopspring/decimal"
)

// Explicit opt-in local browser harness. It is compiled only by go test and is
// never reachable from the application server or a production image.
func TestGrowthBrowserHarness(t *testing.T) {
	directory := os.Getenv("REKAR_BROWSER_QA_DIR")
	if directory == "" {
		t.Skip("browser harness disabled")
	}
	if filepath.Clean(directory) != "/tmp/rekar-growth-browser-qa" {
		t.Fatal("unexpected QA directory")
	}
	f := growthSetup(t)
	if manifestPath := os.Getenv("REKAR_BROWSER_DESIGN_MANIFEST"); manifestPath != "" {
		raw, err := os.ReadFile(manifestPath)
		f.must(t, err)
		design, err := f.s.ImportTemplate(f.ctx, f.tenant, f.user, raw)
		f.must(t, err)
		_, err = f.s.ActivateTemplate(f.ctx, f.tenant, f.user, design.ID)
		f.must(t, err)
		f.exec(t, `UPDATE storefront_settings SET display_name='قادرزاده — محیط آزمون محلی',tagline='پیش‌نمایش طراحی اختصاصی',description='کالاهای این محیط فقط برای بررسی طراحی و عملکرد هستند.' WHERE tenant_id=$1`, f.tenant)
		var category string
		f.must(t, f.db.QueryRow(f.ctx, `INSERT INTO product_categories(tenant_id,name) VALUES($1,'کالاهای نمونه') RETURNING id::text`, f.tenant).Scan(&category))
		f.exec(t, `UPDATE products SET category_id=$2 WHERE tenant_id=$1`, f.tenant, category)
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `INSERT INTO stock_items(tenant_id,variant_id,warehouse_id,quantity) VALUES($1,$2,$3,10)`, f.tenant, f.variant, f.warehouse)
	brand := "برند آزمون"
	f.must(t, f.s.SaveListing(f.ctx, f.tenant, f.product, ListingInput{IsListed: true, OnlineTitle: "کالای قابل خرید", Brand: &brand}))
	_, err := f.s.SaveCoupon(f.ctx, f.tenant, Coupon{Code: "BROWSER10", Title: "تخفیف مرورگر", Kind: "percent", Value: decimal.NewFromInt(10), PerCustomerLimit: 2, IsActive: true})
	f.must(t, err)
	_, err = f.s.SaveGrowthSettings(f.ctx, f.tenant, GrowthSettings{AnalyticsEnabled: true, ReminderHours: 24})
	f.must(t, err)
	key, err := f.s.CreateConnectorKey(f.ctx, f.tenant, f.user, CreateConnectorKeyInput{Name: "Local browser QA", Scopes: []string{ConnectorScopeCatalogRead, ConnectorScopeOrdersRead, ConnectorScopeOrdersWrite, ConnectorScopeEventsRead}})
	f.must(t, err)
	router := chi.NewRouter()
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer qa-admin-local-only" {
				http.Error(w, "unauthorized", 401)
				return
			}
			ctx := contextkey.WithTenantID(r.Context(), f.tenant)
			ctx = contextkey.WithUserID(ctx, f.user)
			ctx = contextkey.WithIsOwner(ctx, true)
			ctx = contextkey.WithActiveModules(ctx, []string{"SHOP"})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	pass := func(next http.Handler) http.Handler { return next }
	router.Route("/api/v1", func(r chi.Router) { NewHandler(f.s).RegisterRoutes(r, auth, pass) })
	router.Get("/qa-ui", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html lang="fa" dir="rtl"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><div id="root"></div><script src="/qa-ui.js"></script></html>`))
	})
	router.Get("/qa-ui.js", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, directory+"/qa-ui.js") })
	router.Get("/qa-native.css", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, directory+"/qa-native.css") })
	listener, err := net.Listen("tcp", "127.0.0.1:3197")
	f.must(t, err)
	server := &http.Server{Handler: router, ReadHeaderTimeout: 5 * time.Second}
	go server.Serve(listener)
	defer server.Close()
	raw, err := json.Marshal(map[string]string{"sub": f.sub, "token": f.token, "key": key.Secret, "product": f.product.String(), "unavailable": f.otherProduct.String(), "variant": f.variant.String(), "tenant": f.tenant.String()})
	f.must(t, err)
	f.must(t, os.WriteFile(directory+"/fixture.json", raw, 0600))
	t.Log("local QA backend ready on 127.0.0.1:3197")
	deadline := time.After(15 * time.Minute)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-deadline:
			t.Fatal("browser QA timed out")
		case <-ticker.C:
			if _, err := os.Stat(directory + "/stop"); err == nil {
				return
			}
		}
	}
}
