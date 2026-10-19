package fixedassets_test

// آزمون‌های Integration ماژول دارایی ثابت روی دیتابیس واقعی
//	REKAR_TEST_DB='postgres://postgres@/v44?host=/tmp&port=5433&sslmode=disable'

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	fa "github.com/saas-accounting/backend/internal/fixedassets"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type env struct {
	ctx  context.Context
	db   *pgxpool.Pool
	tn   uuid.UUID
	user uuid.UUID
	svc  *fa.Service
}

func setup(t *testing.T) *env {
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
	e := &env{ctx: ctx, db: db}
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user)
	e.tn = e.newTenant(t)
	e.svc = fa.NewService(db, posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(db)), posting.NewEngine(accrepo.NewPostingRepo(db)))
	return e
}

func (e *env) newTenant(t *testing.T) uuid.UUID {
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('دارایی ثابت', $1, $2) RETURNING id`,
		"fa"+uuid.NewString()[:8], e.user).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func code(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err != nil {
		return "OTHER:" + err.Error()
	}
	return ""
}

func (e *env) must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s", code(err))
	}
}

func (e *env) category(t *testing.T, tn uuid.UUID, c string) *fa.Category {
	t.Helper()
	cat, err := e.svc.CreateCategory(e.ctx, tn, fa.CategoryInput{Code: c, Name: "گروه " + c, DefaultUsefulLifeMonths: 120, DefaultMethod: fa.MethodStraightLine})
	e.must(t, err)
	return cat
}

// costCenter — تفصیلی مرکز هزینه (نوع ۳۱) برای شرکت
func (e *env) costCenter(t *testing.T, tn uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM tafsili_accounts WHERE tenant_id = $1 AND type_id = 31 AND is_active LIMIT 1`, tn).Scan(&id); err == nil {
		return id
	}
	tx, _ := e.db.Begin(e.ctx)
	id, err := posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(e.db)).Provision(e.ctx, tx, tn, posting.EntityKind(31), "مرکز هزینه اداری")
	e.must(t, err)
	e.must(t, tx.Commit(e.ctx))
	return id
}

func TestCategoryOwnsAccountingDetail(t *testing.T) {
	e := setup(t)
	c := e.category(t, e.tn, "MACH")
	var typ int16
	var tenant uuid.UUID
	var name, dcode string
	e.must(t, e.db.QueryRow(e.ctx, `SELECT type_id, tenant_id, name, code FROM tafsili_accounts WHERE id = $1`, c.AccountingDetailID).Scan(&typ, &tenant, &name, &dcode))
	if typ != 61 || tenant != e.tn || name != "گروه MACH" || len(dcode) != 7 || !strings.HasPrefix(dcode, "61") {
		t.Fatalf("تفصیلی گروه: نوع %d، شرکت %v، نام %q، کد %q", typ, tenant == e.tn, name, dcode)
	}
	// تغییر نام گروه ← نام تفصیلی
	_, err := e.svc.UpdateCategory(e.ctx, e.tn, c.ID, fa.CategoryInput{Code: "MACH", Name: "ماشین‌آلات", DefaultUsefulLifeMonths: 120})
	e.must(t, err)
	e.must(t, e.db.QueryRow(e.ctx, `SELECT name FROM tafsili_accounts WHERE id = $1`, c.AccountingDetailID).Scan(&name))
	if name != "ماشین‌آلات" {
		t.Fatalf("نام تفصیلی پس از تغییر نام گروه: %q", name)
	}
	// کد تکراری
	if _, err := e.svc.CreateCategory(e.ctx, e.tn, fa.CategoryInput{Code: "MACH", Name: "دوباره"}); code(err) != "DUPLICATE" {
		t.Fatalf("کد تکراری گروه: %s", code(err))
	}
	// گروه دارای دارایی حذف نمی‌شود؛ گروه بی‌دارایی با تفصیلی‌اش حذف می‌شود
	_, err = e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "دستگاه تراش", CategoryID: c.ID})
	e.must(t, err)
	if err := e.svc.DeleteCategory(e.ctx, e.tn, c.ID); code(err) != "CATEGORY_IN_USE" {
		t.Fatalf("حذف گروه دارای دارایی: %s", code(err))
	}
	empty := e.category(t, e.tn, "TOOLS")
	e.must(t, e.svc.DeleteCategory(e.ctx, e.tn, empty.ID))
	var n int
	e.must(t, e.db.QueryRow(e.ctx, `SELECT count(*) FROM tafsili_accounts WHERE id = $1`, empty.AccountingDetailID).Scan(&n))
	if n != 0 {
		t.Fatalf("تفصیلی گروه حذف‌شده باید حذف شود")
	}
}

func TestAssetCardNumberingAndDefaults(t *testing.T) {
	e := setup(t)
	c := e.category(t, e.tn, "IT")
	a1, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "لپ‌تاپ", CategoryID: c.ID, AssetTag: "P-1001"})
	e.must(t, err)
	a2, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "چاپگر", CategoryID: c.ID, UsefulLifeMonths: 36, SalvageValue: decimal.NewFromInt(500000)})
	e.must(t, err)
	if a1.AssetCode != "FA-000001" || a2.AssetCode != "FA-000002" {
		t.Fatalf("کد دارایی: %s، %s", a1.AssetCode, a2.AssetCode)
	}
	if a1.UsefulLifeMonths != 120 || a1.DepreciationMethod != fa.MethodStraightLine || a1.Status != fa.StatusDraft || a2.UsefulLifeMonths != 36 {
		t.Fatalf("پیش‌فرض‌های گروه: عمر %d روش %s وضعیت %s | عمر دلخواه %d", a1.UsefulLifeMonths, a1.DepreciationMethod, a1.Status, a2.UsefulLifeMonths)
	}
	if _, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "تکراری", CategoryID: c.ID, AssetTag: "P-1001"}); code(err) != "DUPLICATE" {
		t.Fatalf("پلاک تکراری: %s", code(err))
	}
	// مرکز هزینه باید تفصیلی مرکز هزینه باشد (نه شخص)
	var person uuid.UUID
	tx, _ := e.db.Begin(e.ctx)
	person, err = posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(e.db)).Provision(e.ctx, tx, e.tn, posting.EntityBuyerSeller, "فروشنده تجهیزات")
	e.must(t, err)
	e.must(t, tx.Commit(e.ctx))
	if _, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "میز", CategoryID: c.ID, CostCenterDetailID: &person}); code(err) != "INVALID_DETAIL" {
		t.Fatalf("مرکز هزینه از نوع شخص: %s", code(err))
	}
	cc := e.costCenter(t, e.tn)
	a3, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "میز", CategoryID: c.ID, CostCenterDetailID: &cc})
	e.must(t, err)
	if a3.CostCenterName == "" {
		t.Fatalf("نام مرکز هزینه در کارت دارایی خالی است")
	}
}

func TestMultiCompanyIsolation(t *testing.T) {
	e := setup(t)
	other := e.newTenant(t)
	oc := e.category(t, other, "LAND")
	oLoc, err := e.svc.SaveLocation(e.ctx, other, nil, fa.LocationInput{Code: "HQ", Name: "دفتر مرکزی"})
	e.must(t, err)
	occ := e.costCenter(t, other)
	mine := e.category(t, e.tn, "LAND")
	if _, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "زمین", CategoryID: oc.ID}); code(err) != "INVALID_CATEGORY" {
		t.Fatalf("گروه شرکت دیگر: %s", code(err))
	}
	if _, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "زمین", CategoryID: mine.ID, LocationID: &oLoc}); code(err) != "INVALID_LOCATION" {
		t.Fatalf("محل شرکت دیگر: %s", code(err))
	}
	if _, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "زمین", CategoryID: mine.ID, CostCenterDetailID: &occ}); code(err) != "INVALID_DETAIL" {
		t.Fatalf("مرکز هزینه‌ی شرکت دیگر: %s", code(err))
	}
	theirs, err := e.svc.CreateAsset(e.ctx, other, e.user, fa.AssetInput{Title: "زمین دیگران", CategoryID: oc.ID})
	e.must(t, err)
	if _, err := e.svc.GetAsset(e.ctx, e.tn, theirs.ID); code(err) != "NOT_FOUND" {
		t.Fatalf("دیدن دارایی شرکت دیگر: %s", code(err))
	}
	if err := e.svc.DeleteAsset(e.ctx, e.tn, theirs.ID); code(err) != "NOT_FOUND" {
		t.Fatalf("حذف دارایی شرکت دیگر: %s", code(err))
	}
	list, total, err := e.svc.ListAssets(e.ctx, e.tn, fa.AssetFilter{})
	e.must(t, err)
	if total != 0 || len(list) != 0 {
		t.Fatalf("فهرست دارایی‌ها باید فقط دارایی‌های همین شرکت باشد: %d", total)
	}
}

func TestFinancialHistoryProtection(t *testing.T) {
	e := setup(t)
	c := e.category(t, e.tn, "VEH")
	c2 := e.category(t, e.tn, "FURN")
	a, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "خودرو", CategoryID: c.ID})
	e.must(t, err)
	_, err = e.db.Exec(e.ctx, `INSERT INTO fa_asset_events (tenant_id, asset_id, event_type, event_date, cost_delta) VALUES ($1, $2, 'acquisition', CURRENT_DATE, 1000)`, e.tn, a.ID)
	e.must(t, err)
	if err := e.svc.DeleteAsset(e.ctx, e.tn, a.ID); code(err) != "ASSET_HAS_HISTORY" {
		t.Fatalf("حذف دارایی دارای رویداد مالی: %s", code(err))
	}
	if _, err := e.svc.UpdateAsset(e.ctx, e.tn, a.ID, fa.AssetInput{Title: "خودرو", CategoryID: c2.ID}); code(err) != "CATEGORY_LOCKED" {
		t.Fatalf("تغییر گروه دارایی دارای رویداد مالی: %s", code(err))
	}
	u, err := e.svc.UpdateAsset(e.ctx, e.tn, a.ID, fa.AssetInput{Title: "خودرو سواری", CategoryID: c.ID, SerialNo: "VIN-123"})
	e.must(t, err)
	if u.Title != "خودرو سواری" || u.SerialNo != "VIN-123" {
		t.Fatalf("ویرایش اطلاعات توصیفی باید مجاز باشد")
	}
}
