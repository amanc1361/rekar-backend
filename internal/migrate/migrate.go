package migrate

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Runner — اجرای ترتیبی migrationهای SQL، با track در جدول schema_migrations
type Runner struct {
	db    *pgxpool.Pool
	files fs.FS
}

type migrationTableMode int

const (
	migrationTableModeInternal migrationTableMode = iota
	migrationTableModeGolangMigrate
)

func New(db *pgxpool.Pool, files fs.FS) *Runner {
	return &Runner{db: db, files: files}
}

// Up — اجرای همه‌ی migration هایی که هنوز اجرا نشده‌اند
func (r *Runner) Up(ctx context.Context) error {
	if err := r.ensureTable(ctx); err != nil {
		return err
	}
	mode, err := r.tableMode(ctx)
	if err != nil {
		return err
	}

	applied, err := r.appliedVersions(ctx, mode)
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
			return fmt.Errorf("خطا در خواندن %s: %w", f, err)
		}

		fmt.Printf("[migrate] applying %s...\n", f)
		start := time.Now()

		// اجرای کل فایل به‌صورت یک batch
		// pgx در یک Exec چندتایی SQL را پشت‌سرهم اجرا می‌کند
		if _, err := r.db.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("خطا در اجرای %s: %w", f, err)
		}

		if err := r.recordApplied(ctx, mode, version); err != nil {
			return fmt.Errorf("خطا در ثبت %s: %w", f, err)
		}

		fmt.Printf("[migrate] ✓ %s (%.2fs)\n", f, time.Since(start).Seconds())
	}

	return nil
}

func (r *Runner) tableMode(ctx context.Context) (migrationTableMode, error) {
	rows, err := r.db.Query(ctx, `
		SELECT column_name, data_type
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'schema_migrations'`)
	if err != nil {
		return migrationTableModeInternal, fmt.Errorf("خواندن ساختار schema_migrations: %w", err)
	}
	defer rows.Close()

	columns := map[string]string{}
	for rows.Next() {
		var name, dataType string
		if err := rows.Scan(&name, &dataType); err != nil {
			return migrationTableModeInternal, err
		}
		columns[name] = dataType
	}
	if err := rows.Err(); err != nil {
		return migrationTableModeInternal, err
	}

	if columns["version"] == "bigint" && columns["dirty"] == "boolean" {
		return migrationTableModeGolangMigrate, nil
	}
	return migrationTableModeInternal, nil
}

func (r *Runner) ensureTable(ctx context.Context) error {
	_, err := r.db.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    VARCHAR(50) PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`)
	if err != nil {
		return fmt.Errorf("ساخت schema_migrations: %w", err)
	}
	return nil
}

func (r *Runner) appliedVersions(ctx context.Context, mode migrationTableMode) (map[string]struct{}, error) {
	if mode == migrationTableModeGolangMigrate {
		return r.appliedGolangMigrateVersions(ctx)
	}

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
	return out, nil
}

func (r *Runner) appliedGolangMigrateVersions(ctx context.Context) (map[string]struct{}, error) {
	var version int
	var dirty bool
	err := r.db.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&version, &dirty)
	if err != nil {
		return nil, err
	}
	if dirty {
		return nil, fmt.Errorf("schema_migrations dirty است؛ ابتدا وضعیت migration دیتابیس را اصلاح کنید")
	}

	out := map[string]struct{}{}
	for i := 1; i <= version; i++ {
		out[fmt.Sprintf("%06d", i)] = struct{}{}
	}
	return out, nil
}

func (r *Runner) recordApplied(ctx context.Context, mode migrationTableMode, version string) error {
	if mode == migrationTableModeGolangMigrate {
		n, err := strconv.Atoi(version)
		if err != nil {
			return err
		}
		_, err = r.db.Exec(ctx, `UPDATE schema_migrations SET version = $1, dirty = FALSE`, n)
		return err
	}

	_, err := r.db.Exec(ctx,
		`INSERT INTO schema_migrations (version, applied_at) VALUES ($1, NOW())`,
		version,
	)
	return err
}

func (r *Runner) upFiles() ([]string, error) {
	var files []string
	err := fs.WalkDir(r.files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".up.sql") {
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
	return files, nil
}

// versionOf — استخراج version از نام فایل مثل `000017_subscription.up.sql` → `000017`
func versionOf(filename string) string {
	base := filename
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	parts := strings.SplitN(base, "_", 2)
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

// EmbedFS interface for embed.FS
type EmbedFS interface {
	fs.FS
}

var _ EmbedFS = embed.FS{}
