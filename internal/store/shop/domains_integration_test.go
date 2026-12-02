package shop

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fixedTXTResolver struct{ records map[string][]string }

func (r fixedTXTResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	return r.records[name], nil
}

func TestCustomDomainVerificationAndResolution(t *testing.T) {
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
	var userID, tenantID, adminID uuid.UUID
	if err := db.QueryRow(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ($1, 'domain integration', 'x') RETURNING id`, "09"+uuid.NewString()[:9]).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	subdomain := "domain" + uuid.NewString()[:8]
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('دامنه تست', $1, $2) RETURNING id`, subdomain, userID).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO platform_admins (username, password_hash, full_name) VALUES ($1, 'x', 'domain integration') RETURNING id`, "domain_"+uuid.NewString()[:8]).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
		_, _ = db.Exec(ctx, `DELETE FROM platform_admins WHERE id = $1`, adminID)
	}()
	if _, err := db.Exec(ctx, `INSERT INTO storefront_settings (tenant_id, is_enabled) VALUES ($1, TRUE) ON CONFLICT (tenant_id) DO UPDATE SET is_enabled = TRUE`, tenantID); err != nil {
		t.Fatal(err)
	}

	svc := NewService(db)
	previous, err := svc.DomainRoutingSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := svc.SaveDomainRoutingSettings(ctx, *previous, adminID); err != nil {
			t.Errorf("restore routing settings: %v", err)
		}
	}()
	if _, err := svc.SaveDomainRoutingSettings(ctx, DomainRoutingSettings{PlatformHosts: []string{"rekar.ir"}, StorefrontBaseDomain: "rekar.shop", CNAMETarget: "rekar.ir"}, adminID); err != nil {
		t.Fatal(err)
	}
	domain, err := svc.CreateDomain(ctx, tenantID, " Shop.Example.COM. ")
	if err != nil {
		t.Fatal(err)
	}
	if domain.Hostname != "shop.example.com" || domain.Status != "pending" {
		t.Fatalf("unexpected created domain: %+v", domain)
	}
	if _, err := svc.ResolveDomain(ctx, domain.Hostname); err == nil {
		t.Fatal("pending domain must not resolve")
	}
	svc.resolver = fixedTXTResolver{records: map[string][]string{domain.VerificationName: {domain.VerificationValue}}}
	verified, err := svc.VerifyDomain(ctx, tenantID, domain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if verified.Status != "verified" || verified.VerifiedAt == nil {
		t.Fatalf("domain was not verified: %+v", verified)
	}
	got, err := svc.ResolveDomain(ctx, domain.Hostname)
	if err != nil || got != subdomain {
		t.Fatalf("resolved=%q err=%v", got, err)
	}
	if _, err := svc.CreateDomain(ctx, tenantID, domain.Hostname); err == nil {
		t.Fatal("duplicate hostname must be rejected")
	}
	platform, err := svc.ResolveHost(ctx, "rekar.ir")
	if err != nil || platform.Kind != "platform" {
		t.Fatalf("platform host resolution: %+v err=%v", platform, err)
	}
	storefront, err := svc.ResolveHost(ctx, subdomain+".rekar.shop")
	if err != nil || storefront.Kind != "storefront" || storefront.Subdomain != subdomain {
		t.Fatalf("base domain resolution: %+v err=%v", storefront, err)
	}
	custom, err := svc.ResolveHost(ctx, domain.Hostname)
	if err != nil || custom.Kind != "storefront" || custom.Subdomain != subdomain {
		t.Fatalf("custom host resolution: %+v err=%v", custom, err)
	}
	updated, err := svc.SaveDomainRoutingSettings(ctx, DomainRoutingSettings{PlatformHosts: []string{"app.example.com"}, StorefrontBaseDomain: "stores.example.com", CNAMETarget: "edge.example.com"}, adminID)
	if err != nil || updated.CNAMETarget != "edge.example.com" {
		t.Fatalf("save routing settings: %+v err=%v", updated, err)
	}
	platform, err = svc.ResolveHost(ctx, "app.example.com")
	if err != nil || platform.Kind != "platform" {
		t.Fatalf("updated platform host: %+v err=%v", platform, err)
	}
	storefront, err = svc.ResolveHost(ctx, subdomain+".stores.example.com")
	if err != nil || storefront.Subdomain != subdomain {
		t.Fatalf("updated base domain: %+v err=%v", storefront, err)
	}
}
