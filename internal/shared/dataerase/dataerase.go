// Package dataerase — حذف همه‌ی داده‌ی یک شرکت یا یک سال مالی، بدون فهرست
// دستی جدول‌ها.
//
// جدول‌ها از کاتالوگ خود دیتابیس پیدا می‌شوند (هر جدولی که ستون tenant_id
// یا fiscal_year_id دارد)، پس جدول‌های تازه خودکار پوشش داده می‌شوند. ترتیب
// حذف لازم نیست از پیش معلوم باشد: هر جدول در یک savepoint حذف می‌شود و اگر
// ارجاعی (FK) مانع شد، در دور بعد دوباره امتحان می‌شود. جدول‌های فرزند بدون
// این ستون (ردیف‌های سند و…) با CASCADE والدشان پاک می‌شوند.
package dataerase

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ByColumn — حذف همه‌ی سطرهای «column = id» از هر جدولی که این ستون را
// دارد (جز skip). باید داخل تراکنش فراخوان اجرا شود. تعداد حذف هر جدول.
func ByColumn(ctx context.Context, tx pgx.Tx, column string, id uuid.UUID, skip ...string) (map[string]int64, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.table_name
		  FROM information_schema.columns c
		  JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		 WHERE c.table_schema = current_schema() AND t.table_type = 'BASE TABLE'
		   AND c.column_name = $1 AND NOT (c.table_name = ANY($2))
		 ORDER BY c.table_name`, column, skip)
	if err != nil {
		return nil, fmt.Errorf("فهرست جدول‌ها: %w", err)
	}
	var pending []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return nil, err
		}
		pending = append(pending, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	deleted := map[string]int64{}
	for round := 0; len(pending) > 0; round++ {
		var blocked []string
		var lastErr error
		for _, t := range pending {
			if _, err := tx.Exec(ctx, "SAVEPOINT dataerase"); err != nil {
				return nil, err
			}
			tag, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = $1`,
				pgx.Identifier{t}.Sanitize(), pgx.Identifier{column}.Sanitize()), id)
			if err != nil {
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23503" { // ارجاع مانع شد: دور بعد
					if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT dataerase"); rbErr != nil {
						return nil, rbErr
					}
					blocked = append(blocked, t)
					lastErr = err
					continue
				}
				return nil, fmt.Errorf("حذف از %s: %w", t, err)
			}
			if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT dataerase"); err != nil {
				return nil, err
			}
			if n := tag.RowsAffected(); n > 0 {
				deleted[t] += n
			}
		}
		if len(blocked) == len(pending) { // هیچ پیشرفتی: ارجاعی از بیرون این داده
			sort.Strings(blocked)
			return nil, fmt.Errorf("داده‌ی این جدول‌ها به داده‌ی دیگری ارجاع دارد و حذف نشد: %s (%v)", strings.Join(blocked, "، "), lastErr)
		}
		pending = blocked
	}
	return deleted, nil
}

// Remaining — جدول‌هایی که هنوز سطری با «column = id» دارند (برای بررسی پس از حذف)
func Remaining(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}, column string, id uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `
		SELECT c.table_name FROM information_schema.columns c
		  JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name
		 WHERE c.table_schema = current_schema() AND t.table_type = 'BASE TABLE' AND c.column_name = $1`, column)
	if err != nil {
		return nil, err
	}
	var tables []string
	for rows.Next() {
		var t string
		_ = rows.Scan(&t)
		tables = append(tables, t)
	}
	rows.Close()
	var left []string
	for _, t := range tables {
		var n int
		if err := q.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE %s = $1`,
			pgx.Identifier{t}.Sanitize(), pgx.Identifier{column}.Sanitize()), id).Scan(&n); err != nil {
			return nil, err
		}
		if n > 0 {
			left = append(left, fmt.Sprintf("%s(%d)", t, n))
		}
	}
	return left, nil
}
