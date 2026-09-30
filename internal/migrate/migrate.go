// Package migrate — اجرای migrationهای SQL هنگام شروع برنامه.
//
// schema پایه در 000001_schema.up.sql است (ادغام ۱۰۵ migration قبلی). هر
// تغییر بعدی یک فایل تازه از 000106 به بعد (make new-migration). شماره‌های
// ۲ تا ۱۰۵ رزرو سوابق قدیمی‌اند: دیتابیس‌های موجود آن‌ها را ثبت‌شده دارند و
// نگه‌شان می‌داریم تا بازگشت به نسخه‌ی قبلی برنامه (rollback) امن بماند.
// هر فایل و ثبت نسخه‌اش در یک تراکنش اجرا می‌شوند: یا کامل، یا هیچ.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// squashedThrough — آخرین migration قدیمی که در 000001_schema ادغام شد
	squashedThrough = "000105"
	// squashMarker — «این دیتابیس با schema پایه‌ی ادغام‌شده هم‌گام است»؛
	// دیتابیس ساخته‌شده از 000001 را از دیتابیس نیمه‌کاره‌ی قدیمی جدا می‌کند
	squashMarker = "squashed_v1"
	baseline     = "000001"
)

// Runner — اجرای ترتیبی migrationها با ثبت در schema_migrations
type Runner struct {
	db    *pgxpool.Pool
	files fs.FS
}

func New(db *pgxpool.Pool, files fs.FS) *Runner { return &Runner{db: db, files: files} }

// Up — اجرای migrationهایی که هنوز اجرا نشده‌اند
func (r *Runner) Up(ctx context.Context) error {
	if err := r.adoptLegacy(ctx); err != nil {
		return err
	}
	applied, err := r.applied(ctx)
	if err != nil {
		return err
	}
	files, err := r.upFiles()
	if err != nil {
		return err
	}
	for _, f := range files {
		version := versionOf(f)
		if version == "" {
			continue
		}
		if _, ok := applied[version]; ok {
			continue
		}
		sqlBytes, err := fs.ReadFile(r.files, f)
		if err != nil {
			return fmt.Errorf("خواندن %s: %w", f, err)
		}
		fmt.Printf("[migrate] applying %s...\n", f)
		start := time.Now()
		if err := r.apply(ctx, version, string(sqlBytes)); err != nil {
			return fmt.Errorf("اجرای %s: %w", f, err)
		}
		fmt.Printf("[migrate] ✓ %s (%.2fs)\n", f, time.Since(start).Seconds())
	}
	return nil
}

// apply — فایل و ثبت نسخه در یک تراکنش
func (r *Runner) apply(ctx context.Context, version, sql string) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, sql); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version)
		return err
	})
}

// adoptLegacy — یک‌بار برای هر دیتابیس، سوابق را با schema پایه هم‌گام می‌کند:
//
//   - دیتابیس تازه: جدول سوابق و نشانگر ساخته می‌شوند
//   - دیتابیسی که همه‌ی ۱۰۵ migration قدیمی را اجرا کرده: فقط نشانگر اضافه
//     می‌شود. سوابق قدیمی می‌مانند تا اگر deploy به نسخه‌ی قبلی برنامه
//     برگشت، آن نسخه همه را اجراشده ببیند. schema پایه با آن ۱۰۵ فایل
//     هم‌ارز است، پس 000001 هم اجراشده حساب می‌شود.
//   - قالب golang-migrate (یک ردیف version/dirty): به قالب همین runner با
//     همان ۱۰۵ سابقه تبدیل می‌شود
//   - دیتابیس نیمه‌کاره‌ی قدیمی، یا schema بدون سابقه: خطای روشن
func (r *Runner) adoptLegacy(ctx context.Context) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// قفل: دو نمونه‌ی هم‌زمان برنامه با هم تبدیل نکنند
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('rekar_schema_migrations'))`); err != nil {
			return err
		}
		cols, err := tableColumns(ctx, tx)
		if err != nil {
			return err
		}
		if cols["version"] == "bigint" && cols["dirty"] == "boolean" {
			var v int
			var dirty bool
			if err := tx.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&v, &dirty); err != nil {
				return fmt.Errorf("خواندن سوابق قالب golang-migrate: %w", err)
			}
			if dirty || fmt.Sprintf("%06d", v) < squashedThrough {
				return fmt.Errorf("دیتابیس در نسخه‌ی %d (dirty=%v) است، پیش از ادغام migrationها؛ باید از نو ساخته شود", v, dirty)
			}
			if _, err := tx.Exec(ctx, `DROP TABLE schema_migrations`); err != nil {
				return err
			}
			if err := createTable(ctx, tx); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO schema_migrations (version)
				SELECT lpad(g::text, 6, '0') FROM generate_series(1, $1::int) g
				UNION ALL SELECT $2`, v, squashMarker)
			return err
		}
		if len(cols) == 0 {
			// بدون جدول سوابق: فقط اگر schema هم خالی است، دیتابیس تازه است
			var hasSchema bool
			if err := tx.QueryRow(ctx, `SELECT to_regclass('tenants') IS NOT NULL`).Scan(&hasSchema); err != nil {
				return err
			}
			if hasSchema {
				return errors.New("دیتابیس schema دارد ولی سابقه‌ی migration ندارد؛ وضعیتش نامعلوم است و باید از نو ساخته شود")
			}
			if err := createTable(ctx, tx); err != nil {
				return err
			}
			return mark(ctx, tx)
		}
		var hasMarker, hasLegacyEnd bool
		var total int
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(bool_or(version = $1), false), COALESCE(bool_or(version = $2), false), count(*)
			  FROM schema_migrations`, squashMarker, squashedThrough).Scan(&hasMarker, &hasLegacyEnd, &total); err != nil {
			return err
		}
		switch {
		case hasMarker:
			return nil
		case total == 0, hasLegacyEnd:
			return mark(ctx, tx)
		default:
			return fmt.Errorf("دیتابیس %d migration قدیمی دارد ولی نه همه‌ی ۱۰۵تا؛ پیش از ادغام است و باید از نو ساخته شود", total)
		}
	})
}

func createTable(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `
		CREATE TABLE schema_migrations (
			version    VARCHAR(50) PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`); err != nil {
		return fmt.Errorf("ساخت schema_migrations: %w", err)
	}
	return nil
}

func mark(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, squashMarker)
	return err
}

func tableColumns(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT column_name, data_type FROM information_schema.columns
		 WHERE table_schema = current_schema() AND table_name = 'schema_migrations'`)
	if err != nil {
		return nil, fmt.Errorf("خواندن ساختار schema_migrations: %w", err)
	}
	defer rows.Close()
	cols := map[string]string{}
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return nil, err
		}
		cols[name] = typ
	}
	return cols, rows.Err()
}

func (r *Runner) applied(ctx context.Context) (map[string]struct{}, error) {
	rows, err := r.db.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]struct{}{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[v] = struct{}{}
	}
	return out, rows.Err()
}

func (r *Runner) upFiles() ([]string, error) {
	var files []string
	err := fs.WalkDir(r.files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".up.sql") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, errors.New("هیچ فایل migration پیدا نشد")
	}
	for _, f := range files {
		if v := versionOf(f); v > baseline && v <= squashedThrough {
			return nil, fmt.Errorf("%s: شماره‌های ۰۰۰۰۰۲ تا %s رزرو migrationهای ادغام‌شده‌اند؛ از ۰۰۰۱۰۶ به بعد شماره بدهید", f, squashedThrough)
		}
	}
	return files, nil
}

// versionOf — `000017_subscription.up.sql` → `000017`
func versionOf(filename string) string {
	base := filename
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	if i := strings.Index(base, "_"); i > 0 {
		return base[:i]
	}
	return ""
}
