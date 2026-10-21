package sale_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/internal/store/sale"
	"github.com/shopspring/decimal"
)

// surfaceProduct — کالا با واحد اصلی از گروه سطحی (نام واحد فقط برای انتخاب واحد آزمون؛ تشخیص سیستم با گروه واحد است)
func (e *env) surfaceProduct(code, unitName string) uuid.UUID {
	var unit, pid, vid uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM units WHERE tenant_id = $1 AND name = $2 AND unit_group = 'area'`, e.tn, unitName).Scan(&unit); err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active)
	      VALUES ($1, $2, $2, 'goods', $3, 'simple', 'none', TRUE) RETURNING id`, e.tn, code, unit).Scan(&pid); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.db.Exec(e.ctx, `INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active) VALUES ($1, $2, $3, 1, TRUE, TRUE)`, e.tn, pid, unit); err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO product_variants (tenant_id, product_id, sku, combination_key, is_default, is_active) VALUES ($1, $2, $3, '', TRUE, TRUE) RETURNING id`,
		e.tn, pid, code).Scan(&vid); err != nil {
		e.t.Fatal(err)
	}
	return vid
}

func dim(l invoicing.LineInput, length, width string) invoicing.LineInput {
	ln, wd := dec(length), dec(width)
	l.Length, l.Width = &ln, &wd
	return l
}

func TestSurfaceUnitQuantity(t *testing.T) {
	e := setup(t)
	m2 := e.surfaceProduct("S-M2", "مترمربع")
	cm2 := e.surfaceProduct("S-CM2", "سانتی‌مترمربع")
	e.buy(m2, e.w1, "100", "500000")
	e.buy(cm2, e.w1, "100000", "10")
	line := dim(e.goods(m2, e.w1, "999", "1000000"), "2.4", "1.2") // مقدار ارسالی ۹۹۹ نادیده گرفته می‌شود
	inv, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, line,
		dim(e.goods(cm2, e.w1, "1", "10"), "120", "80"),
		dim(e.goods(m2, e.w1, "1", "1000"), "1.25", "0.333"),
		dim(e.goods(e.g1, e.w1, "3", "100"), "5", "5"))) // واحد عادی: ابعاد پاک، مقدار کاربر
	if err != nil {
		t.Fatalf("فاکتور سطحی: %v", code(err))
	}
	got, err := e.s.Get(e.ctx, e.tn, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ qty, gross, length, width, group string }{
		{"2.88", "2880000", "2.4", "1.2", "area"},
		{"9600", "96000", "120", "80", "area"},
		{"0.4163", "416", "1.25", "0.333", "area"}, // ۱٫۲۵ × ۰٫۳۳۳ = ۰٫۴۱۶۲۵ ← دقت ۴ رقم
		{"3", "300", "", "", "count"},
	}
	for i, w := range want {
		l := got.Lines[i]
		if !l.Quantity.Equal(dec(w.qty)) || !l.GrossAmount.Equal(dec(w.gross)) || l.UnitGroup != w.group {
			t.Errorf("ردیف %d: مقدار %s مبلغ %s گروه %s (انتظار %s %s %s)", i+1, l.Quantity, l.GrossAmount, l.UnitGroup, w.qty, w.gross, w.group)
		}
		if w.length == "" {
			if l.Length != nil || l.Width != nil {
				t.Errorf("ردیف %d: واحد عادی نباید ابعاد ذخیره کند", i+1)
			}
		} else if l.Length == nil || !l.Length.Equal(dec(w.length)) || !l.Width.Equal(dec(w.width)) {
			t.Errorf("ردیف %d: ابعاد %v × %v", i+1, l.Length, l.Width)
		}
	}
	// Inventory فقط مقدار نهایی را می‌گیرد (بدون اطلاع از ابعاد)
	var invQty decimal.Decimal
	if err := e.db.QueryRow(e.ctx, `SELECT il.quantity FROM sale_invoice_issues s JOIN inventory_transaction_lines il ON il.transaction_id = s.transaction_id
	      WHERE s.invoice_id = $1 AND il.line_no = 1`, inv.ID).Scan(&invQty); err != nil || !invQty.Equal(dec("2.88")) {
		t.Errorf("مقدار سند انبار: %s (انتظار 2.88) %v", invQty, err)
	}
	if n := e.count(`SELECT count(*) FROM information_schema.columns WHERE table_name LIKE 'inventory%' AND column_name IN ('length', 'width')`); n != 0 {
		t.Error("Inventory نباید ستون ابعاد داشته باشد")
	}
	if fs := e.stock(m2, e.w1); !fs.Equal(dec("100").Sub(dec("2.88")).Sub(dec("0.4163"))) {
		t.Errorf("موجودی پس از فروش سطحی: %s", fs)
	}
	// حسابداری: بدون تغییر منطق — سند تراز با مبالغ نهایی فاکتور (مقدار نهایی × فی)
	var debit, credit int64
	lines := e.voucher(inv.ID)
	for _, x := range lines {
		debit, credit = debit+x.debit, credit+x.credit
	}
	if len(lines) == 0 || debit != credit || credit < got.LinesNetTotal.IntPart() {
		t.Errorf("سند حسابداری: %d ردیف، بدهکار %d بستانکار %d، خالص فاکتور %s", len(lines), debit, credit, got.LinesNetTotal)
	}
	// ویرایش: ابعاد تازه ← مقدار و جمع دوباره در سرور
	if _, err := e.s.Update(e.ctx, e.tn, e.user, inv.ID, e.input(false, dim(e.goods(m2, e.w1, "1", "1000000"), "3", "2"))); err != nil {
		t.Fatalf("ویرایش: %v", code(err))
	}
	if got, _ = e.s.Get(e.ctx, e.tn, inv.ID); !got.Lines[0].Quantity.Equal(dec("6")) || !got.Lines[0].GrossAmount.Equal(dec("6000000")) {
		t.Errorf("پس از ویرایش: %s %s", got.Lines[0].Quantity, got.Lines[0].GrossAmount)
	}
	// اعتبارسنجی: بدون ابعاد، ابعاد صفر یا منفی
	for name, l := range map[string]invoicing.LineInput{
		"بدون ابعاد": e.goods(m2, e.w1, "1", "1000"),
		"طول صفر":    dim(e.goods(m2, e.w1, "1", "1000"), "0", "1"),
		"عرض منفی":   dim(e.goods(m2, e.w1, "1", "1000"), "1", "-2"),
	} {
		if _, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, l)); code(err) != "SURFACE_DIMENSIONS_REQUIRED" {
			t.Errorf("%s: %s", name, code(err))
		}
	}
	if q := sale.SurfaceQuantity(dec("2.4"), dec("1.2")); !q.Equal(dec("2.88")) {
		t.Errorf("SurfaceQuantity: %s", q)
	}
}

func TestSurfacePieceCount(t *testing.T) {
	e := setup(t)
	product := e.surfaceProduct("S-COUNT", "مترمربع")
	e.buy(product, e.w1, "100", "100")
	l := dim(e.goods(product, e.w1, "999", "1000"), "1", "2")
	count := dec("5")
	l.PieceCount = &count
	inv, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, l))
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.s.Get(e.ctx, e.tn, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	row := got.Lines[0]
	if row.PieceCount == nil || !row.PieceCount.Equal(count) || !row.Quantity.Equal(dec("10")) || !row.GrossAmount.Equal(dec("10000")) {
		t.Fatalf("unexpected surface row: %+v", row)
	}
	if !e.stock(product, e.w1).Equal(dec("90")) {
		t.Fatal("stock must use total surface quantity")
	}
	count = dec("3")
	if _, err := e.s.Update(e.ctx, e.tn, e.user, inv.ID, e.input(false, l)); err != nil {
		t.Fatal(err)
	}
	got, err = e.s.Get(e.ctx, e.tn, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Lines[0].Quantity.Equal(dec("6")) || !got.Lines[0].PieceCount.Equal(count) {
		t.Fatal("updated count was not retained")
	}
	for _, invalid := range []string{"0", "-1", "1.5"} {
		count = dec(invalid)
		if _, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, l)); code(err) != "SURFACE_COUNT_INVALID" {
			t.Errorf("count %s: %v", invalid, err)
		}
	}
}
