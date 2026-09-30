package migrate

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// آزمون runner روی PostgreSQL واقعی. هر سناریو دیتابیس خودش را می‌سازد.
//
//	MIGRATE_TEST_ADMIN='postgres:///postgres?host=/tmp&port=5433&user=postgres'
//	MIGRATE_TEST_LEGACY_TEMPLATE=old105   (دیتابیسی که ۱۰۵ migration قدیمی را اجرا کرده)
func TestRunner(t *testing.T) {
	admin := os.Getenv("MIGRATE_TEST_ADMIN")
	if admin == "" {
		t.Skip("MIGRATE_TEST_ADMIN تنظیم نشده")
	}
	ctx := context.Background()
	adm, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Skip(err)
	}
	defer adm.Close()
	baseSQL, err := os.ReadFile("../../migrations/sql/000001_schema.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	newDB := func(template string) (*pgxpool.Pool, func()) {
		name := "mt_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
		q := `CREATE DATABASE ` + name
		if template != "" {
			q += ` TEMPLATE ` + template
		}
		if _, err := adm.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
		dsn := strings.Replace(admin, "/postgres?", "/"+name+"?", 1)
		db, err := pgxpool.New(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		return db, func() { db.Close(); _, _ = adm.Exec(ctx, `DROP DATABASE `+name+` WITH (FORCE)`) }
	}
	dir := func(extra map[string]string) string {
		d := t.TempDir()
		_ = os.WriteFile(filepath.Join(d, "000001_schema.up.sql"), baseSQL, 0o644)
		for n, s := range extra {
			_ = os.WriteFile(filepath.Join(d, n), []byte(s), 0o644)
		}
		return d
	}
	versions := func(db *pgxpool.Pool) string {
		rows, _ := db.Query(ctx, `SELECT version FROM schema_migrations`)
		var vs []string
		for rows.Next() {
			var v string
			_ = rows.Scan(&v)
			vs = append(vs, v)
		}
		rows.Close()
		sort.Strings(vs)
		return strings.Join(vs, ",")
	}
	count := func(db *pgxpool.Pool, q string) (n int) { _ = db.QueryRow(ctx, q).Scan(&n); return }

	t.Run("دیتابیس تازه", func(t *testing.T) {
		db, done := newDB("")
		defer done()
		r := New(db, os.DirFS(dir(nil)))
		if err := r.Up(ctx); err != nil {
			t.Fatal(err)
		}
		if v := versions(db); v != "000001,squashed_v1" {
			t.Errorf("سوابق: %s", v)
		}
		if n := count(db, `SELECT count(*) FROM permissions`); n < 100 {
			t.Errorf("داده‌ی مرجع (مجوزها) نیامد: %d", n)
		}
		if err := r.Up(ctx); err != nil || versions(db) != "000001,squashed_v1" {
			t.Errorf("اجرای دوم باید بی‌اثر باشد: %v %s", err, versions(db))
		}
	})

	legacy := os.Getenv("MIGRATE_TEST_LEGACY_TEMPLATE")
	t.Run("۱۰۵ migration قدیمی در قالب runner", func(t *testing.T) {
		if legacy == "" {
			t.Skip()
		}
		db, done := newDB(legacy)
		defer done()
		legacyRecords(t, db)
		tables := count(db, `SELECT count(*) FROM information_schema.tables WHERE table_schema='public'`)
		_, _ = db.Exec(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ('0912', 'داده‌ی موجود', 'x')`)
		if err := New(db, os.DirFS(dir(nil))).Up(ctx); err != nil {
			t.Fatal(err)
		}
		if n := count(db, `SELECT count(*) FROM schema_migrations`); n != 106 || !strings.HasSuffix(versions(db), ",squashed_v1") {
			t.Errorf("سوابق قدیمی برای rollback امن باید بمانند و نشانگر اضافه شود: %d %s", n, versions(db)[len(versions(db))-30:])
		}
		if n := count(db, `SELECT count(*) FROM information_schema.tables WHERE table_schema='public'`); n != tables {
			t.Errorf("schema نباید تغییر کند: %d → %d", tables, n)
		}
		if count(db, `SELECT count(*) FROM users WHERE full_name = 'داده‌ی موجود'`) != 1 {
			t.Error("داده‌ی موجود باید دست نخورد")
		}
	})

	t.Run("۱۰۵ migration قدیمی در قالب golang-migrate", func(t *testing.T) {
		if legacy == "" {
			t.Skip()
		}
		db, done := newDB(legacy)
		defer done()
		if _, err := db.Exec(ctx, `DROP TABLE IF EXISTS schema_migrations; CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL); INSERT INTO schema_migrations VALUES (105, false)`); err != nil {
			t.Fatal(err)
		}
		if err := New(db, os.DirFS(dir(nil))).Up(ctx); err != nil {
			t.Fatal(err)
		}
		if n := count(db, `SELECT count(*) FROM schema_migrations`); n != 106 || !strings.Contains(versions(db), "000105,squashed_v1") {
			t.Errorf("قالب golang-migrate باید با همان ۱۰۵ سابقه تبدیل شود: %d", n)
		}
	})

	t.Run("schema بدون سابقه", func(t *testing.T) {
		if legacy == "" {
			t.Skip()
		}
		db, done := newDB(legacy)
		defer done()
		if err := New(db, os.DirFS(dir(nil))).Up(ctx); err == nil || !strings.Contains(err.Error(), "سابقه‌ی migration ندارد") {
			t.Errorf("باید با پیام روشن رد شود: %v", err)
		}
	})

	t.Run("بخشی از migrationهای قدیمی", func(t *testing.T) {
		db, done := newDB("")
		defer done()
		_, _ = db.Exec(ctx, `CREATE TABLE schema_migrations (version VARCHAR(50) PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()); INSERT INTO schema_migrations (version) VALUES ('000001'), ('000050')`)
		if err := New(db, os.DirFS(dir(nil))).Up(ctx); err == nil || !strings.Contains(err.Error(), "از نو ساخته شود") {
			t.Errorf("باید با پیام روشن رد شود: %v", err)
		}
	})

	t.Run("migrationهای آینده از ۱۰۶، روی دیتابیس تازه و قدیمی", func(t *testing.T) {
		d := dir(map[string]string{
			"000106_future.up.sql": `CREATE TABLE future_106 (id int);`,
			"000107_future.up.sql": `CREATE TABLE future_107 (id int);`,
		})
		for _, tpl := range []string{"", legacy} {
			db, done := newDB(tpl)
			if tpl != "" {
				legacyRecords(t, db)
			}
			for i := 0; i < 2; i++ {
				if err := New(db, os.DirFS(d)).Up(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if count(db, `SELECT count(*) FROM information_schema.tables WHERE table_name IN ('future_106','future_107')`) != 2 ||
				!strings.Contains(versions(db), "000106,000107") {
				t.Errorf("migrationهای آینده (الگو=%q): %s", tpl, versions(db))
			}
			done()
			if legacy == "" {
				break
			}
		}
	})

	t.Run("شماره‌ی رزرو ۲ تا ۱۰۵ رد می‌شود", func(t *testing.T) {
		db, done := newDB("")
		defer done()
		d := dir(map[string]string{"000002_mistake.up.sql": `SELECT 1;`})
		if err := New(db, os.DirFS(d)).Up(ctx); err == nil || !strings.Contains(err.Error(), "رزرو") {
			t.Errorf("باید رد شود: %v", err)
		}
	})

	t.Run("migration خراب: همه یا هیچ", func(t *testing.T) {
		db, done := newDB("")
		defer done()
		d := dir(map[string]string{"000106_broken.up.sql": `CREATE TABLE half_done (id int); SELECT * FROM no_such_table;`})
		if err := New(db, os.DirFS(d)).Up(ctx); err == nil {
			t.Fatal("باید خطا بدهد")
		}
		if count(db, `SELECT count(*) FROM information_schema.tables WHERE table_name='half_done'`) != 0 || strings.Contains(versions(db), "000106") {
			t.Error("نیمه‌کاره نباید چیزی بماند، نه جدول و نه سابقه")
		}
	})
}

// legacyRecords — سوابق ۱۰۵ migration قدیمی، همان‌طور که روی سرور هست
func legacyRecords(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.Exec(ctx, `
		CREATE TABLE schema_migrations (version VARCHAR(50) PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
		INSERT INTO schema_migrations (version) SELECT lpad(g::text, 6, '0') FROM generate_series(1, 105) g`); err != nil {
		t.Fatal(err)
	}
}
