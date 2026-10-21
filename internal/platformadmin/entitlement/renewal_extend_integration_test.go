package entitlement_test

// تمدید اشتراک ماژول از پایان طرح فعلی (نه از امروز)؛ ردیف قبلی برای تاریخچه غیرفعال می‌ماند

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	platformadminrepo "github.com/saas-accounting/backend/internal/platformadmin/repository"
)

func TestGrantExtendsFromCurrentPlanEnd(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	var user, tn uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('تمدید', $1, $2) RETURNING id`, "rn"+uuid.NewString()[:8], user).Scan(&tn); err != nil {
		t.Fatal(err)
	}
	// تریگر ساخت شرکت ماژول‌های هسته را با دوره‌ی آزمایشی می‌دهد؛ برای آزمون فقط ACC با پایان ۱۰ روز دیگر
	if _, err := db.Exec(ctx, `DELETE FROM tenant_subscriptions WHERE tenant_id = $1`, tn); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
	if _, err := db.Exec(ctx, `INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, is_trial)
	                           VALUES ($1, 'ACC', 'monthly', NOW(), $2, TRUE, FALSE)`, tn, end); err != nil {
		t.Fatal(err)
	}
	repo := platformadminrepo.NewCatalogRepo(db)
	if err := repo.GrantModules(ctx, tn, []string{"ACC", "INV"}, "monthly", 1, decimal.NewFromInt(1000)); err != nil {
		t.Fatal(err)
	}
	var acc, inv time.Time
	var oldActive bool
	var rows int
	if err := db.QueryRow(ctx, `SELECT expires_at FROM tenant_subscriptions WHERE tenant_id = $1 AND module_code = 'ACC' AND is_active`, tn).Scan(&acc); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT expires_at FROM tenant_subscriptions WHERE tenant_id = $1 AND module_code = 'INV' AND is_active`, tn).Scan(&inv); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT COUNT(*), bool_or(is_active AND expires_at = $2) FROM tenant_subscriptions WHERE tenant_id = $1 AND module_code = 'ACC'`, tn, end).Scan(&rows, &oldActive); err != nil {
		t.Fatal(err)
	}
	if want := nextCalendarMonth(end); acc.Sub(want).Abs() > time.Minute {
		t.Fatalf("تمدید ACC باید از پایان طرح فعلی باشد: %s (انتظار %s)", acc, want)
	}
	if want := nextCalendarMonth(time.Now()); inv.Sub(want).Abs() > time.Minute {
		t.Fatalf("ماژول بدون طرح فعال از امروز: %s (انتظار ~%s)", inv, want)
	}
	if rows != 2 || oldActive {
		t.Fatalf("ردیف قبلی برای تاریخچه بماند و غیرفعال شود: ردیف %d، قبلی فعال %v", rows, oldActive)
	}
}

// PostgreSQL calendar intervals clamp dates such as October 31 to November 30.
func nextCalendarMonth(value time.Time) time.Time {
	next := time.Date(value.Year(), value.Month()+1, 1, value.Hour(), value.Minute(), value.Second(), value.Nanosecond(), value.Location())
	last := time.Date(next.Year(), next.Month()+1, 0, 0, 0, 0, 0, value.Location()).Day()
	day := value.Day()
	if day > last {
		day = last
	}
	return time.Date(next.Year(), next.Month(), day, value.Hour(), value.Minute(), value.Second(), value.Nanosecond(), value.Location())
}
