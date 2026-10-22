package retaildraft

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/migrate"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/migrations"
)

func TestStoreLifecycleAndIsolation(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	testStoreLifecycleAndIsolation(t, db)
}

func TestFreshDatabaseMigrationsAndStoreLifecycle(t *testing.T) {
	adminDSN := os.Getenv("MIGRATE_TEST_ADMIN")
	if adminDSN == "" {
		t.Skip("MIGRATE_TEST_ADMIN تنظیم نشده")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	database := "retail_draft_" + uuid.NewString()[:8]
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+database); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(ctx, `DROP DATABASE `+database+` WITH (FORCE)`) }()
	config, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Database = database
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sqlFS, err := fs.Sub(migrations.FS, "sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.New(db, sqlFS).Up(ctx); err != nil {
		t.Fatalf("اجرای همه migrationها روی دیتابیس تازه: %v", err)
	}
	testStoreLifecycleAndIsolation(t, db)
}

func testStoreLifecycleAndIsolation(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()

	newUser := func() uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := db.QueryRow(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ($1, 'کاربر تست', 'x') RETURNING id`, "09"+uuid.NewString()[:9]).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	newTenant := func(owner uuid.UUID) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('فروشگاه تست', $1, $2) RETURNING id`, "draft"+uuid.NewString()[:8], owner).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	code := func(err error) string {
		if app, ok := apperror.IsAppError(err); ok {
			return app.Code
		}
		return ""
	}

	userA, userB := newUser(), newUser()
	tenantA, tenantB := newTenant(userA), newTenant(userB)
	store := &Store{db: db}
	requestA := uuid.New()
	payloadA := json.RawMessage(`{"clientRequestId":"` + requestA.String() + `","amount":"100","lines":[1]}`)

	created, err := store.Create(ctx, tenantA, userA, "receipt", requestA, payloadA, "دریافت ۱۰۰ ریال")
	if err != nil || created.Status != "pending" || created.ClientRequestID != requestA {
		t.Fatalf("ایجاد رکورد در انتظار: draft=%+v err=%v", created, err)
	}
	// ترتیب کلیدهای JSON نباید درخواست یکسان را متفاوت جلوه دهد.
	samePayload := json.RawMessage(`{"lines":[1],"amount":"100","clientRequestId":"` + requestA.String() + `"}`)
	if _, err := store.Create(ctx, tenantA, userA, "receipt", requestA, samePayload, "خلاصه جدید"); err != nil {
		t.Fatalf("تکرار همان درخواست باید idempotent باشد: %v", err)
	}
	changedPayload := json.RawMessage(`{"clientRequestId":"` + requestA.String() + `","amount":"900","lines":[1]}`)
	if _, err := store.Create(ctx, tenantA, userA, "receipt", requestA, changedPayload, "تغییر"); code(err) != "RETAIL_DRAFT_IMMUTABLE" {
		t.Fatalf("تغییر محتوای درخواست باید رد شود: %v", err)
	}
	requestB := uuid.New()
	payloadB := json.RawMessage(`{"clientRequestId":"` + requestB.String() + `","amount":"200"}`)
	if _, err := store.Create(ctx, tenantA, userA, "receipt", requestB, payloadB, "دریافت دوم"); code(err) != "RETAIL_DRAFT_EXISTS" {
		t.Fatalf("عملیات دوم در همان دامنه باید رد شود: %v", err)
	}

	// همان نوع عملیات برای کاربر دیگر یا شرکت دیگر رکورد مستقل دارد.
	if _, err := store.Create(ctx, tenantA, userB, "receipt", requestB, payloadB, "کاربر دیگر"); err != nil {
		t.Fatalf("جداسازی کاربر: %v", err)
	}
	requestC := uuid.New()
	payloadC := json.RawMessage(`{"clientRequestId":"` + requestC.String() + `","amount":"300"}`)
	if _, err := store.Create(ctx, tenantB, userA, "receipt", requestC, payloadC, "شرکت دیگر"); err != nil {
		t.Fatalf("جداسازی شرکت: %v", err)
	}

	href := "/retail/" + tenantA.String() + "/receipts/" + uuid.NewString()
	completed, err := store.Complete(ctx, tenantA, userA, "receipt", requestA, href)
	if err != nil || completed.Status != "completed" || completed.SuccessHref != href {
		t.Fatalf("تکمیل رکورد: draft=%+v err=%v", completed, err)
	}
	if again, err := store.Complete(ctx, tenantA, userA, "receipt", requestA, href); err != nil || again.Status != "completed" {
		t.Fatalf("تکرار تکمیل باید idempotent باشد: draft=%+v err=%v", again, err)
	}
	if err := store.Delete(ctx, tenantA, userA, "receipt", requestA); err != nil {
		t.Fatalf("حذف پس از شروع سند جدید: %v", err)
	}
	if got, err := store.Get(ctx, tenantA, userA, "receipt"); err != nil || got != nil {
		t.Fatalf("رکورد حذف‌شده نباید بازیابی شود: draft=%+v err=%v", got, err)
	}
}
