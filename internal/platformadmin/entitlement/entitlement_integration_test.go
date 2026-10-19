package entitlement_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/platformadmin/entitlement"
	platformadminrepo "github.com/saas-accounting/backend/internal/platformadmin/repository"
	platformadminuc "github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	subrepo "github.com/saas-accounting/backend/internal/subscription/repository"
)

func setup(t *testing.T) (context.Context, *pgxpool.Pool, *platformadminuc.CatalogUseCase, *entitlement.Cache, uuid.UUID, uuid.UUID) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(db.Close)
	uc := platformadminuc.NewCatalogUseCase(subrepo.NewPlanRepo(db), platformadminrepo.NewCatalogRepo(db))
	cache := entitlement.NewCache(time.Hour, uc.EffectiveModules) // TTL بلند: تازه شدن فقط از پاک‌سازی فوری
	uc.OnEntitlementsChange(cache.Invalidate)
	var user, a, b uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	for _, id := range []*uuid.UUID{&a, &b} {
		if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('دسترسی', $1, $2) RETURNING id`, "en"+uuid.NewString()[:8], user).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	return ctx, db, uc, cache, a, b
}

func featureID(t *testing.T, ctx context.Context, db *pgxpool.Pool, code string) uuid.UUID {
	var id uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM module_features WHERE feature_code = $1`, code).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func get(t *testing.T, ctx context.Context, c *entitlement.Cache, tn uuid.UUID) ([]string, []string) {
	t.Helper()
	m, d, err := c.Get(ctx, tn)
	if err != nil {
		t.Fatal(err)
	}
	return m, d
}

func TestEntitlementsGlobalAndPerTenant(t *testing.T) {
	ctx, db, uc, cache, a, b := setup(t)
	// دوره‌ی آزمایشی: ماژول‌های فعال (از جمله خزانه‌داری مستقل) روشن، ماژول سراسری خاموش (CSH) خاموش، هیچ زیرمجموعه‌ای خاموش نیست
	mods, dis := get(t, ctx, cache, a)
	if !slices.Contains(mods, "SAL") || !slices.Contains(mods, "MOADIAN") || slices.Contains(mods, "CSH") || !slices.Contains(mods, "TREASURY") || len(dis) != 0 {
		t.Fatalf("پایه: ماژول‌ها=%v خاموش‌ها=%v", mods, dis)
	}

	// ── تنظیم دستی یک شرکت: «فهرست خدمات» برای A خاموش ← فوراً (بدون انتظار کش) ──
	if err := uc.SetOverride(ctx, &domain.TenantModuleOverride{TenantID: a, ModuleCode: "SAL", FeatureCode: "sal.services", IsEnabled: false}); err != nil {
		t.Fatal(err)
	}
	if _, dis := get(t, ctx, cache, a); !slices.Contains(dis, "sal.services") {
		t.Errorf("تنظیم دستی زیرمجموعه اعمال نشد: %v", dis)
	}
	if _, dis := get(t, ctx, cache, b); slices.Contains(dis, "sal.services") {
		t.Error("تنظیم یک شرکت نباید روی شرکت دیگر اثر کند")
	}
	// ── خاموشی کل ماژول برای A ──
	if err := uc.SetOverride(ctx, &domain.TenantModuleOverride{TenantID: a, ModuleCode: "SAL", IsEnabled: false}); err != nil {
		t.Fatal(err)
	}
	if mods, _ := get(t, ctx, cache, a); slices.Contains(mods, "SAL") {
		t.Error("ماژول خاموش‌شده برای شرکت هنوز روشن است")
	}
	if err := uc.ClearOverride(ctx, a, "SAL", ""); err != nil {
		t.Fatal(err)
	}
	if err := uc.ClearOverride(ctx, a, "SAL", "sal.services"); err != nil {
		t.Fatal(err)
	}
	if mods, dis := get(t, ctx, cache, a); !slices.Contains(mods, "SAL") || slices.Contains(dis, "sal.services") {
		t.Errorf("بازگشت به پیش‌فرض: %v %v", mods, dis)
	}

	// ── خاموشی سراسری زیرمجموعه ← برای همه؛ تنظیم دستی هم روشنش نمی‌کند ──
	fid := featureID(t, ctx, db, "tax.settings")
	t.Cleanup(func() { _ = uc.SetFeatureActive(context.Background(), fid, true) })
	if err := uc.SetOverride(ctx, &domain.TenantModuleOverride{TenantID: b, ModuleCode: "MOADIAN", FeatureCode: "tax.settings", IsEnabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := uc.SetFeatureActive(ctx, fid, false); err != nil {
		t.Fatal(err)
	}
	for _, tn := range []uuid.UUID{a, b} {
		if _, dis := get(t, ctx, cache, tn); !slices.Contains(dis, "tax.settings") {
			t.Errorf("خاموشی سراسری زیرمجموعه برای %s اعمال نشد: %v", tn, dis)
		}
	}
	eff, _ := uc.EffectiveModules(ctx, a)
	for _, m := range eff {
		for _, f := range m.Features {
			if f.FeatureCode == "tax.settings" && (f.Enabled || f.Source != "global_off") {
				t.Errorf("وضعیت گزارش‌شده برای پنل/منو: %+v", f)
			}
		}
	}
	_ = uc.SetFeatureActive(ctx, fid, true)

	// ── خاموشی سراسری ماژول ← برای همه، و در خروجی (برای منو) به‌صورت خاموش، نه حذف ──
	t.Cleanup(func() { _ = uc.SetModuleActive(context.Background(), "MOADIAN", true) })
	if err := uc.SetModuleActive(ctx, "MOADIAN", false); err != nil {
		t.Fatal(err)
	}
	if mods, _ := get(t, ctx, cache, b); slices.Contains(mods, "MOADIAN") {
		t.Error("ماژول سراسری خاموش هنوز روشن است")
	}
	eff, _ = uc.EffectiveModules(ctx, b)
	found := false
	for _, m := range eff {
		if m.Code == "MOADIAN" {
			found = true
			if m.Enabled || m.Source != "global_off" {
				t.Errorf("ماژول سراسری خاموش در خروجی: %+v", m)
			}
		}
	}
	if !found {
		t.Error("ماژول سراسری خاموش باید در خروجی بیاید تا منو آن را پنهان کند")
	}
}

// نگهبان‌های API: ماژول و زیرمجموعه‌ی خاموش ← بسته، با کد خطای روشن
func TestGuards(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	h := middleware.RequireModule("SAL")(middleware.RequireFeature("sal.services")(ok))
	run := func(mods, disabled []string) (int, string) {
		ctx := contextkey.WithDisabledFeatures(contextkey.WithActiveModules(context.Background(), mods), disabled)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/store/services", nil).WithContext(ctx))
		var body struct {
			Error struct{ Code string } `json:"error"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return w.Code, body.Error.Code
	}
	if c, _ := run([]string{"SAL"}, nil); c != 200 {
		t.Errorf("روشن: %d", c)
	}
	if c, code := run([]string{"SAL"}, []string{"sal.services"}); c != 403 || code != "FEATURE_DISABLED" {
		t.Errorf("زیرمجموعه‌ی خاموش: %d %s", c, code)
	}
	if c, _ := run([]string{"ACC"}, nil); c == 200 {
		t.Error("ماژول خاموش باید بسته باشد")
	}
}

// خطای محاسبه به لایه‌ی بالا برمی‌گردد (بارگذار زمینه‌ی شرکت در این حالت رفتار پیشین را نگه می‌دارد)
func TestCacheLoadError(t *testing.T) {
	c := entitlement.NewCache(time.Minute, func(context.Context, uuid.UUID) ([]*domain.EffectiveModule, error) { return nil, errors.New("db") })
	if _, _, err := c.Get(context.Background(), uuid.New()); err == nil {
		t.Error("خطا باید برگردد")
	}
}
