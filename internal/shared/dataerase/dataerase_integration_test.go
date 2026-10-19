package dataerase

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// حذف کامل هر شرکت موجود در دیتابیس آزمون (که آزمون‌های دیگر با داده‌ی
// واقعی پر کرده‌اند) و بررسی اینکه هیچ سطری از آن نماند و شرکت‌های دیگر
// دست نخورند.
//
//	DATAERASE_TEST_DB='postgres:///erase1?host=/tmp&port=5433&user=postgres'
func TestEraseEveryTenant(t *testing.T) {
	dsn := os.Getenv("DATAERASE_TEST_DB")
	if dsn == "" {
		t.Skip()
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	rows, _ := db.Query(ctx, `SELECT id FROM tenants ORDER BY created_at`)
	var tenants []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		_ = rows.Scan(&id)
		tenants = append(tenants, id)
	}
	rows.Close()
	if len(tenants) < 2 {
		t.Skip("دیتابیس آزمون شرکت کافی ندارد")
	}
	t.Logf("%d شرکت", len(tenants))
	for i, tn := range tenants {
		var otherRows int
		if i+1 < len(tenants) {
			_ = db.QueryRow(ctx, `SELECT count(*) FROM ledger_accounts WHERE tenant_id = $1`, tenants[i+1]).Scan(&otherRows)
		}
		var total int64
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			del, err := ByColumn(ctx, tx, "tenant_id", tn, "tenants")
			for _, n := range del {
				total += n
			}
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tn)
			return err
		})
		if err != nil {
			t.Fatalf("شرکت %d: %v", i, err)
		}
		if left, _ := Remaining(ctx, db, "tenant_id", tn); len(left) > 0 {
			t.Errorf("شرکت %d: سطرهای باقی‌مانده: %v", i, left)
		}
		if i+1 < len(tenants) {
			var after int
			_ = db.QueryRow(ctx, `SELECT count(*) FROM ledger_accounts WHERE tenant_id = $1`, tenants[i+1]).Scan(&after)
			if after != otherRows {
				t.Errorf("حذف شرکت %d به شرکت بعدی دست زد: %d → %d", i, otherRows, after)
			}
		}
		if i < 3 || total > 2000 {
			t.Logf("شرکت %d: %d سطر حذف شد", i, total)
		}
	}
}
