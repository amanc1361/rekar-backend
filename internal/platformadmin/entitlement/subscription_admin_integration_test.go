package entitlement_test

import (
	"bytes"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	adminhttp "github.com/saas-accounting/backend/internal/platformadmin/delivery/http"
	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	repo "github.com/saas-accounting/backend/internal/platformadmin/repository"
	uc "github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"github.com/shopspring/decimal"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestAdminSubscriptionPreservesAccessAndSupportsReductionAndCancellation(t *testing.T) {
	ctx, db, catalog, cache, a, b := setup(t)
	repository := repo.NewCatalogRepo(db)
	repository.OnSubscriptionChange(cache.Invalidate)
	admin := uc.NewAdminUseCase(nil, nil, nil, nil)
	admin.SetSubscriptionManager(repository)
	if _, err := db.Exec(ctx, `DELETE FROM tenant_subscriptions WHERE tenant_id=$1`, a); err != nil {
		t.Fatal(err)
	}
	// A has one module only, with an explicit disabled subfeature. B is independent.
	if err := repository.GrantModules(ctx, a, []string{"SAL"}, "monthly", 1, decimal.NewFromInt(1000)); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SetOverride(ctx, &domain.TenantModuleOverride{TenantID: a, ModuleCode: "SAL", FeatureCode: "sal.services", IsEnabled: false}); err != nil {
		t.Fatal(err)
	}
	before, _ := catalog.EffectiveModules(ctx, a)
	otherBefore, _ := catalog.EffectiveModules(ctx, b)
	get(t, ctx, cache, a)
	var notifications int
	repository.OnSubscriptionChange(func(id *uuid.UUID) { notifications++; cache.Invalidate(id) })
	if err := admin.ManualSubscription(ctx, a, nil, "2028-03-20"); err != nil {
		t.Fatal(err)
	}
	after, _ := catalog.EffectiveModules(ctx, a)
	beforeJSON, _ := json.Marshal(before)
	afterJSON, _ := json.Marshal(after)
	if !bytes.Equal(beforeJSON, afterJSON) {
		t.Fatalf("renewal changed access: before %s after %s", beforeJSON, afterJSON)
	}
	entries, err := admin.ListModuleSubscriptions(ctx, a)
	if err != nil || len(entries) != 1 || entries[0].ModuleCode != "SAL" || entries[0].IsTrial {
		t.Fatalf("unexpected subscriptions: %+v, %v", entries, err)
	}
	wantEnd, _ := uc.SubscriptionEndDate("2028-03-20")
	if !entries[0].ExpiresAt.Equal(wantEnd) {
		t.Fatalf("date mismatch: %v", entries[0].ExpiresAt)
	}
	// Invalid mixed selections roll back entirely.
	if err := admin.ManualSubscription(ctx, a, []string{"SAL", "INV"}, "2029-01-01"); err == nil {
		t.Fatal("must reject missing module")
	}
	entries, _ = admin.ListModuleSubscriptions(ctx, a)
	if !entries[0].ExpiresAt.Equal(wantEnd) {
		t.Fatal("failed selection changed valid row")
	}
	// Reduce to yesterday. An empty active set must not open all paid modules.
	if err := admin.ManualSubscription(ctx, a, []string{"SAL"}, "2000-01-01"); err != nil {
		t.Fatal(err)
	}
	modules, _ := get(t, ctx, cache, a)
	for _, code := range []string{"SAL", "INV", "ACC"} {
		if slices.Contains(modules, code) {
			t.Fatalf("expired subscription opened %s: %v", code, modules)
		}
	}
	stats := repo.NewStatsRepo(db)
	detail, err := stats.GetTenantDetail(ctx, a)
	if err != nil || detail.SubStatus != "expired" {
		t.Fatalf("detail status: %+v %v", detail, err)
	}
	if err := admin.ManualSubscription(ctx, a, nil, "2028-03-20"); err != nil {
		t.Fatal(err)
	}
	// Existing feature settings remain effective after reactivation.
	_, disabled := get(t, ctx, cache, a)
	if !slices.Contains(disabled, "sal.services") {
		t.Fatal("disabled feature lost on renewal")
	}
	if err := admin.CancelSubscription(ctx, a, []string{"SAL"}, "test cancel"); err != nil {
		t.Fatal(err)
	}
	modules, _ = get(t, ctx, cache, a)
	if slices.Contains(modules, "SAL") {
		t.Fatal("cancel did not invalidate cached access")
	}
	if notifications != 4 {
		t.Fatalf("expected 4 committed changes, got %d", notifications)
	}
	detail, err = stats.GetTenantDetail(ctx, a)
	if err != nil || detail.SubStatus != "cancelled" {
		t.Fatalf("cancel status: %+v %v", detail, err)
	}
	if err := admin.ManualSubscription(ctx, a, nil, "2029-01-01"); err == nil {
		t.Fatal("must not implicitly grant cancelled modules")
	}
	otherAfter, _ := catalog.EffectiveModules(ctx, b)
	b1, _ := json.Marshal(otherBefore)
	b2, _ := json.Marshal(otherAfter)
	if !bytes.Equal(b1, b2) {
		t.Fatal("changed another tenant")
	}
	list, total, err := stats.ListSubscriptions(ctx, "cancelled", 1, 100)
	if err != nil || total == 0 || len(list) == 0 {
		t.Fatalf("subscription list: %v %d %v", list, total, err)
	}
	// Reactivation must be explicit, atomic, and preserve cancellation history and feature settings.
	for _, codes := range [][]string{{"SAL", "INV"}, {"INV"}} {
		if err := admin.ManualSubscription(ctx, a, codes, "2029-01-01"); err == nil {
			t.Fatal("must reject modules with no previous subscription")
		}
	}
	if err := admin.ManualSubscription(ctx, a, []string{"SAL"}, "2000-01-01"); err == nil {
		t.Fatal("must reject a past reactivation date")
	}
	modules, _ = get(t, ctx, cache, a)
	if slices.Contains(modules, "SAL") {
		t.Fatal("failed reactivation changed access")
	}
	if err := admin.ManualSubscription(ctx, a, []string{"SAL", "SAL"}, "2029-01-01"); err != nil {
		t.Fatal(err)
	}
	modules, disabled = get(t, ctx, cache, a)
	if !slices.Contains(modules, "SAL") || slices.Contains(modules, "INV") || !slices.Contains(disabled, "sal.services") {
		t.Fatalf("reactivation lost settings or changed unrelated access: %v %v", modules, disabled)
	}
	entries, err = admin.ListModuleSubscriptions(ctx, a)
	wantEnd, _ = uc.SubscriptionEndDate("2029-01-01")
	if err != nil || len(entries) != 1 || !entries[0].IsActive || entries[0].CancelledAt != nil || !entries[0].ExpiresAt.Equal(wantEnd) {
		t.Fatalf("reactivated subscription: %+v %v", entries, err)
	}
	var active, cancelled int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE is_active), COUNT(*) FILTER (WHERE cancelled_at IS NOT NULL)
        FROM tenant_subscriptions WHERE tenant_id=$1 AND module_code='SAL'`, a).Scan(&active, &cancelled); err != nil {
		t.Fatal(err)
	}
	if active != 1 || cancelled != 1 || notifications != 5 {
		t.Fatalf("history or invalidation mismatch: active=%d cancelled=%d notifications=%d", active, cancelled, notifications)
	}
	otherAfter, _ = catalog.EffectiveModules(ctx, b)
	b2, _ = json.Marshal(otherAfter)
	if !bytes.Equal(b1, b2) {
		t.Fatal("reactivation changed another tenant")
	}
	if _, _, err := stats.ListTenants(ctx, domain.TenantListFilter{Page: 1, PerPage: 10}); err != nil {
		t.Fatal(err)
	}
}

func TestRevokeModuleInvalidatesEntitlements(t *testing.T) {
	ctx, db, _, cache, a, _ := setup(t)
	r := repo.NewCatalogRepo(db)
	billing := uc.NewBillingUseCase(r)
	billing.OnGrant(cache.Invalidate)
	get(t, ctx, cache, a)
	if err := billing.RevokeModule(ctx, a, "SAL"); err != nil {
		t.Fatal(err)
	}
	modules, _ := get(t, ctx, cache, a)
	if slices.Contains(modules, "SAL") {
		t.Fatal("revoked module still cached")
	}
}

func TestAdminSubscriptionDateHTTP(t *testing.T) {
	ctx, db, catalog, _, a, _ := setup(t)
	admin := uc.NewAdminUseCase(nil, nil, nil, nil)
	admin.SetSubscriptionManager(repo.NewCatalogRepo(db))
	handler := adminhttp.NewHandler(admin, catalog, nil)
	router := chi.NewRouter()
	router.Post("/tenants/{tenantId}/subscription", handler.ManualSubscription)
	for _, body := range []string{`{"expires_on":"not-a-date"}`, `{"expires_on":"2026-02-30"}`, `{"plan_id":"00000000-0000-0000-0000-000000000000","duration_days":365}`} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/tenants/"+a.String()+"/subscription", bytes.NewBufferString(body)).WithContext(ctx))
		if w.Code != 400 {
			t.Fatalf("invalid date status %d: %s", w.Code, w.Body.String())
		}
	}
}
