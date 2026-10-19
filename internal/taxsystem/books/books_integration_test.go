package books_test

// گزارش دفاتر تجاری: داده‌ی ردیف‌ها و خروجی Excel دقیقاً بر قالب اداره‌ی مالیات

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"

	"github.com/saas-accounting/backend/internal/taxsystem/books"
)

func TestCommercialBooksExcelMatchesTemplate(t *testing.T) {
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
	var user, tn, fy uuid.UUID
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('دفاتر', $1, $2) RETURNING id`, "bk"+uuid.NewString()[:8], user).Scan(&tn))
	must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, tn).Scan(&fy))
	acc := func(code string) uuid.UUID {
		var id uuid.UUID
		must(db.QueryRow(ctx, `SELECT id FROM ledger_accounts WHERE tenant_id = $1 AND code = $2`, tn, code).Scan(&id))
		return id
	}
	cash, sales := acc("10101"), acc("60101")
	entry := func(no int, date string, status, desc string, lines ...[3]any) {
		var id uuid.UUID
		jn := any(nil)
		if status == "final" {
			jn = no
		}
		must(db.QueryRow(ctx, `INSERT INTO journal_entries (tenant_id, fiscal_year_id, document_number, journal_number, entry_date, description, status, total_debit, total_credit, created_by)
		                       VALUES ($1, $2, $3, $4, $5, $6, $7, 1500000, 1500000, $8) RETURNING id`, tn, fy, no, jn, date, desc, status, user).Scan(&id))
		for i, l := range lines {
			_, err := db.Exec(ctx, `INSERT INTO journal_lines (entry_id, line_no, account_id, debit, credit, description) VALUES ($1, $2, $3, $4, $5, $6)`,
				id, i+1, l[0], l[1], l[2], "")
			must(err)
		}
	}
	entry(1, "2026-04-05", "final", "فروش نقدی", [3]any{cash, 1500000.4, 0}, [3]any{sales, 0, 1500000.4})
	entry(2, "2026-04-06", "temp", "سند موقت", [3]any{cash, 1500000, 0}, [3]any{sales, 0, 1500000})
	entry(3, "2026-06-01", "final", "خارج از بازه", [3]any{cash, 1500000, 0}, [3]any{sales, 0, 1500000})

	svc := books.NewService(db)
	f := books.Filter{From: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)}
	p, err := svc.List(ctx, tn, f, 100, 0)
	must(err)
	if p.Total != 2 || p.Documents != 1 {
		t.Fatalf("فقط اسناد دائم درون بازه: ردیف %d، سند %d (انتظار ۲، ۱)", p.Total, p.Documents)
	}
	r := p.Rows[0]
	if r.KolCode != "101" || r.MoenCode != "10101" || r.Description != "فروش نقدی" {
		t.Fatalf("حساب کل = والد معین، شرح = شرح سند: %+v", r)
	}
	f.IncludeTemp = true
	if p2, _ := svc.List(ctx, tn, f, 100, 0); p2.Total != 4 {
		t.Fatalf("با اسناد موقت باید ۴ ردیف باشد: %d", p2.Total)
	}
	f.IncludeTemp = false

	buf, n, err := svc.Excel(ctx, tn, f)
	must(err)
	if n != 2 {
		t.Fatalf("ردیف‌های Excel: %d", n)
	}
	out, err := excelize.OpenReader(bytes.NewReader(buf))
	must(err)
	tplBytes, err := os.ReadFile("template.xlsx")
	must(err)
	tpl, err := excelize.OpenReader(bytes.NewReader(tplBytes))
	must(err)
	if sh := out.GetSheetList(); len(sh) != 1 || sh[0] != "Sheet1" {
		t.Fatalf("شیت‌ها: %v", sh)
	}
	// سربرگ، جهت، عرض ستون‌ها و سبک سربرگ = قالب
	for c := 1; c <= 9; c++ {
		cell, _ := excelize.CoordinatesToCellName(c, 1)
		a, _ := tpl.GetCellValue("Sheet1", cell)
		b, _ := out.GetCellValue("Sheet1", cell)
		sa, _ := tpl.GetCellStyle("Sheet1", cell)
		sb, _ := out.GetCellStyle("Sheet1", cell)
		col, _ := excelize.ColumnNumberToName(c)
		wa, _ := tpl.GetColWidth("Sheet1", col)
		wb, _ := out.GetColWidth("Sheet1", col)
		if a != b || sa != sb || wa != wb {
			t.Fatalf("ستون %s با قالب فرق دارد: «%s»/«%s» سبک %d/%d عرض %v/%v", col, a, b, sa, sb, wa, wb)
		}
	}
	if v, _ := out.GetCellValue("Sheet1", "B1"); v != "تاریخ " {
		t.Fatalf("سربرگ تاریخ عیناً «تاریخ » (با فاصله) باشد: %q", v)
	}
	if opts, _ := out.GetSheetView("Sheet1", 0); opts.RightToLeft == nil || !*opts.RightToLeft {
		t.Fatal("جهت راست‌به‌چپ قالب باید حفظ شود")
	}
	row, _ := out.GetRows("Sheet1")
	want := []string{"1", "1405/01/16", "101", "", "10101", "", "", "1500000", "0"} // ستون ردیف = شماره‌ی سند ۱
	for i, w := range want {
		if w != "" && row[1][i] != w {
			t.Fatalf("ردیف ۲ ستون %d: %q (انتظار %q) — %v", i+1, row[1][i], w, row[1])
		}
	}
	if row[2][0] != "1" { // هر دو ردیف سند ۱: ستون «ردیف» شماره‌ی سند است نه شمارنده
		t.Fatalf("ستون ردیف باید شماره‌ی سند باشد: %v", row[2])
	}
	if row[1][6] != "فروش نقدی" || row[2][8] != "1500000" {
		t.Fatalf("شرح/بستانکار: %v", row[1:3])
	}
	for cell, style := range map[string]int{"A2": 1, "B2": 1, "C2": 3, "D3": 1, "G3": 1, "H2": 2, "I3": 2} {
		if s, _ := out.GetCellStyle("Sheet1", cell); s != style {
			t.Fatalf("سبک %s = %d (انتظار سبک قالب %d)", cell, s, style)
		}
	}
	// کد حساب عددی (مثل سلول عددی قالب)
	if typ, _ := out.GetCellType("Sheet1", "C2"); typ != excelize.CellTypeNumber && typ != excelize.CellTypeUnset {
		t.Fatalf("کد حساب کل باید عددی باشد: %v", typ)
	}
}
