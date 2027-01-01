package usecase

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	subdomain "github.com/saas-accounting/backend/internal/subscription/domain"
)

// فاز ۱: پشتیبان‌گیری داخل برنامه نباید فروخته یا تبلیغ شود، ولی دسترسی
// فعلی شرکت‌ها (ماژول فعالِ غیرفروشی = پایه) باید سر جایش بماند.

type fakeCatalogRepo struct {
	modules []*domain.Module
}

func (f *fakeCatalogRepo) ListModules(context.Context) ([]*domain.Module, error) {
	return f.modules, nil
}
func (f *fakeCatalogRepo) SetUserActive(context.Context, uuid.UUID, bool) error { return nil }
func (f *fakeCatalogRepo) PlanHasSubscribers(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}
func (f *fakeCatalogRepo) SetModuleActive(context.Context, string, bool) error { return nil }
func (f *fakeCatalogRepo) SetFeatureActive(context.Context, uuid.UUID, bool) error {
	return nil
}
func (f *fakeCatalogRepo) ListFeatures(context.Context) ([]*domain.ModuleFeature, error) {
	return nil, nil
}
func (f *fakeCatalogRepo) ListTenantOverrides(context.Context, uuid.UUID) ([]*domain.TenantModuleOverride, error) {
	return nil, nil
}
func (f *fakeCatalogRepo) UpsertOverride(context.Context, *domain.TenantModuleOverride) error {
	return nil
}
func (f *fakeCatalogRepo) DeleteOverride(context.Context, uuid.UUID, string, string) error {
	return nil
}
func (f *fakeCatalogRepo) TenantPlanModules(context.Context, uuid.UUID) ([]string, error) {
	return nil, nil
}
func (f *fakeCatalogRepo) TenantPlanFeatures(context.Context, uuid.UUID) ([]string, error) {
	return nil, nil
}

type fakePlanRepo struct{}

func (fakePlanRepo) List(context.Context, bool) ([]*subdomain.Plan, error) { return nil, nil }
func (fakePlanRepo) GetByID(context.Context, uuid.UUID) (*subdomain.Plan, error) {
	return nil, nil
}
func (fakePlanRepo) GetByCode(context.Context, string) (*subdomain.Plan, error) {
	return nil, nil
}
func (fakePlanRepo) Create(context.Context, *subdomain.Plan) error { return nil }
func (fakePlanRepo) Update(context.Context, *subdomain.Plan) error { return nil }
func (fakePlanRepo) Delete(context.Context, uuid.UUID) error       { return nil }

type fakeBillingRepo struct {
	prices  []*domain.ModulePrice
	updated *domain.ModulePrice
}

func (f *fakeBillingRepo) ListModulePrices(context.Context) ([]*domain.ModulePrice, error) {
	return f.prices, nil
}
func (f *fakeBillingRepo) UpdateModulePrice(_ context.Context, p *domain.ModulePrice) error {
	f.updated = p
	return nil
}
func (f *fakeBillingRepo) ListBillingPeriods(context.Context) ([]*domain.BillingPeriod, error) {
	return []*domain.BillingPeriod{
		{Code: "monthly", Name: "ماهانه", Months: 1, PriceFactor: decimal.NewFromInt(1)},
	}, nil
}
func (f *fakeBillingRepo) UpsertBillingPeriod(context.Context, *domain.BillingPeriod) error {
	return nil
}
func (f *fakeBillingRepo) GetBillingSettings(context.Context) (*domain.BillingSettings, error) {
	return &domain.BillingSettings{}, nil
}
func (f *fakeBillingRepo) UpdateBillingSettings(context.Context, *domain.BillingSettings) error {
	return nil
}
func (f *fakeBillingRepo) GrantModules(context.Context, uuid.UUID, []string, string, int, decimal.Decimal) error {
	return nil
}
func (f *fakeBillingRepo) RevokeModule(context.Context, uuid.UUID, string) error { return nil }
func (f *fakeBillingRepo) ModuleExpiries(context.Context, uuid.UUID) ([]domain.ModuleCoverage, error) {
	return nil, nil
}

func backupCatalogFixture() (*CatalogUseCase, *BillingUseCase, *fakeBillingRepo) {
	catalog := NewCatalogUseCase(fakePlanRepo{}, &fakeCatalogRepo{modules: []*domain.Module{
		{Code: "ACC", Name: "حسابداری", IsActive: true, IsSellable: true},
		// وضعیت واقعی seed + مایگریشن 000257: فعال ولی غیرفروشی (پایه).
		{Code: domain.BackupModuleCode, Name: "پشتیبان‌گیری", IsActive: true, IsSellable: false},
	}})
	repo := &fakeBillingRepo{prices: []*domain.ModulePrice{
		{ModuleCode: "ACC", ModuleName: "حسابداری", MonthlyPrice: decimal.NewFromInt(100000), IsCore: true, IsPurchasable: true},
		// انحراف احتمالی دیتابیس: کسی دستی قابل‌خرید و قیمت‌دارش کرده است.
		{ModuleCode: domain.BackupModuleCode, ModuleName: "پشتیبان‌گیری", MonthlyPrice: decimal.NewFromInt(50000), IsCore: true, IsPurchasable: true},
	}}
	billing := NewBillingUseCase(repo)
	catalog.SetBilling(billing)
	return catalog, billing, repo
}

func TestBackupNotAdvertisedInPublicCatalog(t *testing.T) {
	catalog, _, _ := backupCatalogFixture()
	public, err := catalog.PublicCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range public.Modules {
		if m.Code == domain.BackupModuleCode {
			t.Fatal("BACKUP must not be advertised in the public catalog modules")
		}
	}
	for _, p := range public.Pricing {
		if p.Code == domain.BackupModuleCode {
			t.Fatal("BACKUP must not appear in public pricing")
		}
	}
	foundACC := false
	for _, m := range public.Modules {
		if m.Code == "ACC" {
			foundACC = true
		}
	}
	if !foundACC {
		t.Fatal("other active modules must stay in the public catalog")
	}
}

func TestBackupNotPurchasableEvenIfDatabaseRowDrifted(t *testing.T) {
	_, billing, _ := backupCatalogFixture()
	mods, _, err := billing.Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mods {
		if m.ModuleCode == domain.BackupModuleCode && m.IsPurchasable {
			t.Fatal("BACKUP must be forced non-purchasable in the sales catalog")
		}
	}
	if _, err := billing.Quote(context.Background(), domain.QuoteRequest{
		ModuleCodes: []string{domain.BackupModuleCode}, PeriodCode: "monthly",
	}); err == nil {
		t.Fatal("quoting BACKUP must fail")
	}
	// خرید عادی بقیه‌ی ماژول‌ها نباید بشکند و BACKUP نباید خودکار به سبد بیاید.
	q, err := billing.Quote(context.Background(), domain.QuoteRequest{
		ModuleCodes: []string{"ACC"}, PeriodCode: "monthly",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range q.Lines {
		if line.ModuleCode == domain.BackupModuleCode {
			t.Fatal("BACKUP must not be auto-added to a cart as a core module")
		}
	}
}

func TestBackupCannotBeMadePurchasableFromPricingPanel(t *testing.T) {
	_, billing, repo := backupCatalogFixture()
	err := billing.UpdateModulePrice(context.Background(), &domain.ModulePrice{
		ModuleCode: domain.BackupModuleCode, MonthlyPrice: decimal.NewFromInt(50000), IsPurchasable: true,
	})
	if err == nil {
		t.Fatal("making BACKUP purchasable must be rejected")
	}
	if repo.updated != nil {
		t.Fatal("rejected price update must not reach the repository")
	}
	// ثبت وضعیت غیرقابل‌خرید (مثلاً صفرکردن قیمت) همچنان مجاز است.
	if err := billing.UpdateModulePrice(context.Background(), &domain.ModulePrice{
		ModuleCode: domain.BackupModuleCode, IsCore: true, IsPurchasable: false,
	}); err != nil {
		t.Fatalf("keeping BACKUP non-purchasable must stay allowed: %v", err)
	}
}

func TestBackupAccessForExistingTenantsUnchanged(t *testing.T) {
	catalog, _, _ := backupCatalogFixture()
	effective, err := catalog.EffectiveModules(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range effective {
		if m.Code == domain.BackupModuleCode {
			if !m.Enabled || m.Source != "core" {
				t.Fatalf("existing tenants must keep BACKUP as an enabled core module, got enabled=%v source=%q", m.Enabled, m.Source)
			}
			return
		}
	}
	t.Fatal("BACKUP missing from effective modules")
}
