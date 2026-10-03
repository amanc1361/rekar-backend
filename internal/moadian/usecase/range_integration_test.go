package usecase

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// بازه‌ی دلخواه: روز پایانی شامل است، روز بعد از آن نه؛ گزارش فصلی و اظهارنامه یکسان
func TestSeasonalAndVATRange(t *testing.T) {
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
	var user, tn, fy, det, party uuid.UUID
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('بازه', $1, $2) RETURNING id`, "rg"+uuid.NewString()[:8], user).Scan(&tn))
	must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, tn).Scan(&fy))
	must(db.QueryRow(ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, '1170001', 'مشتری') RETURNING id`, tn).Scan(&det))
	must(db.QueryRow(ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id) VALUES ($1, '1', 'مشتری', 'buyer_seller', $2) RETURNING id`, tn, det).Scan(&party))
	for i, day := range []string{"2026-07-01", "2026-07-10", "2026-07-11"} { // ۱۰ تیر روز پایانی بازه
		_, err := db.Exec(ctx, `INSERT INTO sale_invoices (tenant_id, fiscal_year_id, invoice_number, invoice_date, party_id, settlement_type, final_amount, vat_total)
		                        VALUES ($1, $2, $3, $4, $5, 'cash', 1100, 100)`, tn, fy, i+1, day, party)
		must(err)
	}
	from, to := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	rep, err := (&SeasonalReportUseCase{db: db}).GenerateRange(ctx, tn, from, to)
	must(err)
	if rep.SalesTotal.InvoiceCount != 2 || !rep.SalesTotal.GrandTotal.Equal(decimal.NewFromInt(2200)) || rep.ToDate != "2026-07-10" {
		t.Errorf("گزارش بازه: %+v", rep.SalesTotal)
	}
	vat, err := (&VATReturnUseCase{db: db}).GenerateRange(ctx, tn, from, to)
	must(err)
	if !vat.OutputVAT.Equal(decimal.NewFromInt(200)) || vat.Sales.InvoiceCount != 2 {
		t.Errorf("اظهارنامه‌ی بازه: %+v", vat.Sales)
	}
	// حالت فصل همچنان کار می‌کند (فصل دوم ۱۴۰۵: تیر تا شهریور ← هر سه)
	q, err := (&SeasonalReportUseCase{db: db}).Generate(ctx, tn, 1405, 2)
	must(err)
	if q.SalesTotal.InvoiceCount != 3 || q.Quarter != 2 {
		t.Errorf("گزارش فصلی: %+v", q.SalesTotal)
	}
}
