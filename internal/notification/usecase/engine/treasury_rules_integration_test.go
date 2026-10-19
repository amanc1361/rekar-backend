package engine_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	notifrepo "github.com/saas-accounting/backend/internal/notification/repository"
	"github.com/saas-accounting/backend/internal/notification/usecase/engine"
)

// قاعده‌های هشدار چک و تطبیق از جدول‌های خزانه‌ی تازه (پس از حذف سیستم‌های قدیمی)
func TestTreasuryAlertRules(t *testing.T) {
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
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var user, tn, det, party, bank, bankDet, rec uuid.UUID
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('هشدار', $1, $2) RETURNING id`, "al"+uuid.NewString()[:8], user).Scan(&tn))
	must(db.QueryRow(ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, '1190001', 'مشتری') RETURNING id`, tn).Scan(&det))
	must(db.QueryRow(ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id) VALUES ($1, '1', 'مشتری', 'buyer_seller', $2) RETURNING id`, tn, det).Scan(&party))
	must(db.QueryRow(ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 21, '2190001', 'بانک') RETURNING id`, tn).Scan(&bankDet))
	must(db.QueryRow(ctx, `INSERT INTO cash_accounts (tenant_id, kind, code, title, accounting_detail_id) VALUES ($1, 'bank', '1', 'بانک', $2) RETURNING id`, tn, bankDet).Scan(&bank))
	day := func(n int) time.Time { return time.Now().AddDate(0, 0, n) }
	cheque := func(dir, status, no string, due time.Time) {
		var acc any
		if dir == "issued" {
			acc = bank
		}
		_, err := db.Exec(ctx, `INSERT INTO treasury_cheques (tenant_id, direction, cheque_number, amount, due_date, party_id, cash_account_id, status, drawer_name)
		                        VALUES ($1, $2, $3, 1000, $4, $5, $6, $7, 'صادرکننده')`, tn, dir, no, due, party, acc, status)
		must(err)
	}
	cheque("received", "on_hand", "1", day(2))    // سررسید نزدیک
	cheque("issued", "issued", "2", day(1))       // سررسید نزدیک
	cheque("received", "collected", "3", day(1))  // وصول‌شده ← بی‌هشدار
	cheque("received", "deposited", "4", day(-5)) // گذشته
	must(db.QueryRow(ctx, `INSERT INTO treasury_reconciliations (tenant_id, cash_account_id, period_from, period_to) VALUES ($1, $2, $3, $4) RETURNING id`,
		tn, bank, day(-30), day(0)).Scan(&rec))
	_, err = db.Exec(ctx, `INSERT INTO treasury_statement_lines (tenant_id, reconciliation_id, line_no, txn_date, direction, amount) VALUES ($1, $2, 1, $3, 'in', 50)`, tn, rec, day(-10))
	must(err)
	rule := func(typ, params string) uuid.UUID {
		var id uuid.UUID
		must(db.QueryRow(ctx, `INSERT INTO alert_rules (tenant_id, name, rule_type, params, schedule, is_active, severity)
		                       VALUES ($1, $2, $3, $4::jsonb, 'daily', TRUE, 'warning') RETURNING id`, tn, "قاعده "+typ, typ, params).Scan(&id))
		return id
	}
	eng := engine.New(db, notifrepo.New(db))
	for _, c := range []struct {
		typ, params string
		want        int
	}{{"cheque_due_soon", `{"days_ahead": 7}`, 2}, {"cheque_overdue", `{}`, 1}, {"unreconciled_bank", `{}`, 1}} {
		n, err := eng.RunRuleNow(ctx, tn, rule(c.typ, c.params))
		if err != nil || n != c.want {
			t.Errorf("%s: %d هشدار (انتظار %d) %v", c.typ, n, c.want, err)
		}
	}
	var url string
	must(db.QueryRow(ctx, `SELECT action_url FROM notifications WHERE tenant_id = $1 AND type = 'cheque_overdue' LIMIT 1`, tn).Scan(&url))
	if len(url) < 18 || url[:26] != "/treasury/cheques/received" {
		t.Errorf("پیوند هشدار چک: %s", url)
	}
}
