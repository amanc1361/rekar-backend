package entitlement_test

import (
	"encoding/json"
	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	repo "github.com/saas-accounting/backend/internal/platformadmin/repository"
	uc "github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"github.com/saas-accounting/backend/migrations"
	"github.com/shopspring/decimal"
	"slices"
	"testing"
)

func TestRetailCatalogMigrationAndExplicitGrant(t *testing.T) {
	ctx, db, catalog, cache, a, b := setup(t)
	repository := repo.NewCatalogRepo(db)
	billing := uc.NewBillingUseCase(repository)
	billing.OnGrant(cache.Invalidate)
	var oldPOS bool
	var oldPrice string
	if err := db.QueryRow(ctx, `SELECT is_active FROM modules WHERE code='STOREFRONT'`).Scan(&oldPOS); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT monthly_price::text FROM module_prices WHERE module_code='RETAIL'`).Scan(&oldPrice); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec(ctx, `UPDATE modules SET is_active=$1 WHERE code='STOREFRONT'`, oldPOS)
		db.Exec(ctx, `UPDATE module_prices SET monthly_price=$1 WHERE module_code='RETAIL'`, oldPrice)
	})
	if _, err := db.Exec(ctx, `DELETE FROM tenant_subscriptions WHERE tenant_id IN ($1,$2)`, a, b); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE module_prices SET monthly_price=1234567 WHERE module_code='RETAIL'`); err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		var value string
		if err := db.QueryRow(ctx, `SELECT md5(COALESCE(string_agg(row_to_json(s)::text, '' ORDER BY id),'')) FROM tenant_subscriptions s`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	if _, err := db.Exec(ctx, `UPDATE modules SET is_active=FALSE WHERE code='STOREFRONT'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO module_dependencies(module_code, requires) VALUES ('RETAIL','STOREFRONT') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	before := snapshot()
	if _, err := billing.GrantFromQuote(ctx, a, domain.QuoteRequest{ModuleCodes: []string{"RETAIL"}, PeriodCode: "monthly"}); err == nil {
		t.Fatal("missing globally disabled prerequisite must not silently create an incomplete grant")
	}
	if snapshot() != before {
		t.Fatal("failed grant created subscriptions")
	}
	migration, err := migrations.FS.ReadFile("sql/000180_retail_manual_catalog.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	if snapshot() != before {
		t.Fatal("catalog migration changed existing company subscriptions")
	}
	mods, _, err := billing.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var retail *domain.ModulePrice
	for _, m := range mods {
		if m.ModuleCode == "RETAIL" {
			retail = m
		}
	}
	if retail == nil || retail.IsCore || !retail.IsPurchasable || !retail.MonthlyPrice.Equal(decimal.NewFromInt(1234567)) {
		t.Fatalf("retail catalog: %+v", retail)
	}
	catalog.SetBilling(billing)
	public, err := catalog.PublicCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range public.Pricing {
		if m.Code == "RETAIL" {
			found = true
		}
	}
	if !found {
		t.Fatal("retail missing from public pricing")
	}
	if err := billing.UpdateModulePrice(ctx, &domain.ModulePrice{ModuleCode: "RETAIL", IsCore: true}); err == nil {
		t.Fatal("RETAIL must not be automatically granted as core")
	}
	get(t, ctx, cache, a)
	otherBefore, _ := catalog.EffectiveModules(ctx, b)
	q, err := billing.GrantFromQuote(ctx, a, domain.QuoteRequest{ModuleCodes: []string{"RETAIL"}, PeriodCode: "monthly"})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"RETAIL", "SAL", "INV", "ACC", "TREASURY"} {
		if !slices.ContainsFunc(q.Lines, func(l domain.QuoteLine) bool { return l.ModuleCode == code }) {
			t.Fatalf("missing prerequisite %s", code)
		}
	}
	if slices.ContainsFunc(q.Lines, func(l domain.QuoteLine) bool { return l.ModuleCode == "STOREFRONT" }) {
		t.Fatal("retail purchased legacy POS")
	}
	active, _ := get(t, ctx, cache, a)
	if !slices.Contains(active, "RETAIL") || slices.Contains(active, "STOREFRONT") {
		t.Fatalf("access: %v", active)
	}
	otherAfter, _ := catalog.EffectiveModules(ctx, b)
	x, _ := json.Marshal(otherBefore)
	y, _ := json.Marshal(otherAfter)
	if string(x) != string(y) {
		t.Fatal("grant changed another company")
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM tenant_subscriptions WHERE tenant_id=$1 AND module_code='RETAIL'`, b).Scan(&count); err != nil || count != 0 {
		t.Fatalf("another company received RETAIL: %d %v", count, err)
	}
}
