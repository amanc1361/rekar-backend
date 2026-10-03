// Package numbering — شماره‌ی مدارک کسب‌وکار: بیشترین شماره + ۱ در شرکت، با قفل مشورتی تراکنشی
// (دو ثبت هم‌زمان یک شماره نگیرند). مشترک فروشگاه، خزانه‌داری و ماژول‌های بعدی.
package numbering

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Next — شماره‌ی بعدی ستون column در جدول table برای شرکت؛ scope (اختیاری) شماره‌گذاری جدا در همان جدول
// (مثلاً قبض دریافت و پرداخت) را با شرط column2 = scope ممکن می‌کند.
func Next(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, table, column, scopeColumn, scope string) (int64, error) {
	lock := table + ":" + scope
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($2 || ':' || $1::text))`, tenantID, lock); err != nil {
		return 0, err
	}
	q := `SELECT COALESCE(MAX(` + pgx.Identifier{column}.Sanitize() + `), 0) + 1 FROM ` + pgx.Identifier{table}.Sanitize() + ` WHERE tenant_id = $1`
	args := []any{tenantID}
	if scopeColumn != "" {
		q += ` AND ` + pgx.Identifier{scopeColumn}.Sanitize() + ` = $2`
		args = append(args, scope)
	}
	var n int64
	err := tx.QueryRow(ctx, q, args...).Scan(&n)
	return n, err
}
