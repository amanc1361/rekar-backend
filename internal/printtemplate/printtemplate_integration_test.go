package printtemplate_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	pt "github.com/saas-accounting/backend/internal/printtemplate"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

func code(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// پیش‌فرض خودکار نخستین قالب، تعویض پیش‌فرض (یکتا)، حذف پیش‌فرض ← جانشین، جداسازی شرکت‌ها، اعتبارسنجی
func TestTemplatesDefaultsAndIsolation(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	var user uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user)
	mk := func() uuid.UUID {
		var id uuid.UUID
		if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('قالب چاپ', $1, $2) RETURNING id`, "pt"+uuid.NewString()[:8], user).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	tA, tB := mk(), mk()
	svc := pt.NewService(db)
	cfg := json.RawMessage(`{"version":1,"blocks":[]}`)
	a1, err := svc.Create(ctx, tA, user, pt.Input{DocType: "sale", Paper: "a4", Name: "رسمی", Config: cfg})
	if err != nil || !a1.IsDefault {
		t.Fatalf("نخستین قالب باید پیش‌فرض شود: %v %s", a1, code(err))
	}
	a2, err := svc.Create(ctx, tA, user, pt.Input{DocType: "sale", Paper: "a4", Name: "مدرن", Config: cfg})
	if err != nil || a2.IsDefault {
		t.Fatalf("قالب دوم نباید پیش‌فرض شود: %s", code(err))
	}
	a5, _ := svc.Create(ctx, tA, user, pt.Input{DocType: "sale", Paper: "a5", Name: "A5", Config: cfg})
	if !a5.IsDefault {
		t.Fatalf("کاغذ دیگر پیش‌فرض جدای خودش را دارد")
	}
	if err := svc.SetDefault(ctx, tA, a2.ID); err != nil {
		t.Fatal(code(err))
	}
	g1, _ := svc.Get(ctx, tA, a1.ID)
	g2, _ := svc.Get(ctx, tA, a2.ID)
	if g1.IsDefault || !g2.IsDefault {
		t.Fatalf("تعویض پیش‌فرض: %v %v", g1.IsDefault, g2.IsDefault)
	}
	if err := svc.Delete(ctx, tA, a2.ID); err != nil {
		t.Fatal(code(err))
	}
	g1, _ = svc.Get(ctx, tA, a1.ID)
	if !g1.IsDefault {
		t.Fatalf("با حذف پیش‌فرض، قالب دیگر همان نوع پیش‌فرض شود")
	}
	if _, err := svc.Get(ctx, tB, a1.ID); code(err) != "NOT_FOUND" {
		t.Fatalf("شرکت دیگر نباید قالب را ببیند: %s", code(err))
	}
	if list, _ := svc.List(ctx, tB, ""); len(list) != 0 {
		t.Fatalf("فهرست شرکت دیگر خالی است")
	}
	if _, err := svc.Create(ctx, tA, user, pt.Input{DocType: "x", Paper: "a4", Name: "n", Config: cfg}); code(err) != "INVALID_DOC_TYPE" {
		t.Fatalf("نوع سند نامعتبر: %s", code(err))
	}
	if _, err := svc.Create(ctx, tA, user, pt.Input{DocType: "sale", Paper: "a4", Name: "n", Config: json.RawMessage(`[1]`)}); code(err) != "INVALID_CONFIG" {
		t.Fatalf("محتوای نامعتبر: %s", code(err))
	}
}

func TestConcurrentDefaults(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var user, tenant uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES ('concurrent print',$1,$2) RETURNING id`, uuid.NewString(), user).Scan(&tenant); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenant)
	svc := pt.NewService(db)
	const n = 12
	ids := make(chan uuid.UUID, n)
	errs := make(chan error, n)
	var group sync.WaitGroup
	for i := 0; i < n; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			tpl, e := svc.Create(ctx, tenant, user, pt.Input{DocType: "sale", Paper: "a4", Name: "Concurrent", Config: json.RawMessage(`{"version":1}`)})
			if e == nil {
				ids <- tpl.ID
			}
			errs <- e
		}()
	}
	group.Wait()
	close(ids)
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	for id := range ids {
		group.Add(1)
		go func(id uuid.UUID) { defer group.Done(); errs <- svc.SetDefault(ctx, tenant, id) }(id)
	}
	group.Wait()
	for i := 0; i < n; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	var total, defaults int
	if err := db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE is_default) FROM print_templates WHERE tenant_id=$1`, tenant).Scan(&total, &defaults); err != nil {
		t.Fatal(err)
	}
	if total != n || defaults != 1 {
		t.Fatalf("total=%d defaults=%d", total, defaults)
	}
}
