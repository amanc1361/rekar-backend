package repository

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

func TestStorefrontTemplateRoundTrip(t *testing.T) {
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
	if err := db.QueryRow(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ($1, 'template integration', 'x') RETURNING id`, "09"+uuid.NewString()[:9]).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	subdomain := "theme" + uuid.NewString()[:8]
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('قالب تست', $1, $2) RETURNING id`, subdomain, userID).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	}()

	repo := NewStorefrontSettingsRepo(db)
	want := &domain.StorefrontSettings{
		TenantID: tenantID, IsEnabled: true, DisplayName: "قالب تست",
		ThemeColor: "#123456", TemplateKey: "minimal", CurrencyLabel: "تومان",
		AllowGuestCheckout: true, CashOnDelivery: true, SEOIndexable: true, ShowContactInFooter: true,
		FooterText: "ارسال به سراسر ایران", NavigationItems: []domain.StorefrontNavigationItem{{Label: "خانه", URL: "/"}},
	}
	if err := repo.Upsert(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, resolvedTenantID, err := repo.GetBySubdomain(ctx, subdomain)
	if err != nil {
		t.Fatal(err)
	}
	if resolvedTenantID != tenantID || got.TemplateKey != "minimal" || got.ThemeColor != "#123456" ||
		!got.SEOIndexable || !got.ShowContactInFooter || got.FooterText != want.FooterText || len(got.NavigationItems) != 1 {
		t.Fatalf("template settings did not round-trip: tenant=%s settings=%+v", resolvedTenantID, got)
	}
	if _, err := db.Exec(ctx, `UPDATE storefront_settings SET template_key = 'unknown' WHERE tenant_id = $1`, tenantID); err == nil {
		t.Fatal("database must reject unsupported template keys")
	}
}
