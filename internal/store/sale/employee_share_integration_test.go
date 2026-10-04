package sale_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/internal/store/sale"
)

func (e *env) employee(code, name string) uuid.UUID {
	var detail, id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, $2, $3) RETURNING id`, e.tn, "117"+code, name).Scan(&detail); err != nil {
		e.t.Fatal(err)
	}
	if err := e.db.QueryRow(e.ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id) VALUES ($1, $2, $3, 'employee', $4) RETURNING id`,
		e.tn, code, name, detail).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) shared(qty, price string, emp uuid.UUID, typ, pct, amount string) invoicing.LineInput {
	l := e.service(qty, price)
	l.PerformedByPartyID, l.EmployeeShareType = &emp, typ
	if pct != "" {
		l.EmployeeSharePercent = dec(pct)
	}
	if amount != "" {
		l.EmployeeShareAmount = dec(amount)
	}
	return l
}

// ۴۹: سهم درصدی ۲۰٪ از ۱٬۰۰۰٬۰۰۰ = ۲۰۰٬۰۰۰؛ مبلغ ثابت ۱۵۰٬۰۰۰؛ مبنا = خالص ردیف پس از تخفیف (بدون مالیات)
func TestEmployeeShare(t *testing.T) {
	e := setup(t)
	emp := e.employee("0901", "کارکن الف")
	discounted := e.shared("1", "1000000", emp, sale.SharePercentage, "20", "")
	discounted.DiscountMode, discounted.DiscountPercent = invoicing.DiscountByPercent, dec("10") // خالص ۹۰۰٬۰۰۰ ← سهم ۱۸۰٬۰۰۰
	inv, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false,
		e.shared("1", "1000000", emp, sale.SharePercentage, "20", ""),
		e.shared("1", "1000000", emp, sale.ShareFixed, "", "150000"),
		discounted,
		e.shared("2", "300000", emp, "", "", ""))) // انجام‌دهنده بدون سهم
	if err != nil {
		t.Fatalf("فاکتور با سهم کارکن: %v", code(err))
	}
	got, err := e.s.Get(e.ctx, e.tn, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"200000", "150000", "180000", "0"}
	for i, w := range want {
		s := got.Lines[i].EmployeeShare
		if s == nil || s.Amount.String() != w || s.PartyName != "کارکن الف" {
			t.Errorf("ردیف %d: سهم %+v (انتظار %s)", i+1, s, w)
		}
	}
	if got.Lines[0].EmployeeShare.Percent == nil || got.Lines[0].EmployeeShare.Percent.String() != "20" || got.Lines[1].EmployeeShare.Percent != nil {
		t.Error("درصد سهم فقط برای نوع درصدی ذخیره شود")
	}
	// ویرایش فاکتور: Snapshot تازه
	in := e.input(false, e.shared("1", "500000", emp, sale.SharePercentage, "10", ""))
	if _, err := e.s.Update(e.ctx, e.tn, e.user, inv.ID, in); err != nil {
		t.Fatalf("ویرایش: %v", code(err))
	}
	if got, _ = e.s.Get(e.ctx, e.tn, inv.ID); got.Lines[0].EmployeeShare == nil || got.Lines[0].EmployeeShare.Amount.String() != "50000" {
		t.Errorf("سهم پس از ویرایش: %+v", got.Lines[0].EmployeeShare)
	}
	// اعتبارسنجی
	cases := []struct {
		name string
		line invoicing.LineInput
		want string
	}{
		{"انجام‌دهنده‌ی غیرکارکن", e.shared("1", "1000", e.party, sale.SharePercentage, "10", ""), "EMPLOYEE_INVALID"},
		{"درصد بیش از ۱۰۰", e.shared("1", "1000", emp, sale.SharePercentage, "120", ""), "EMPLOYEE_SHARE_PERCENT_INVALID"},
		{"مبلغ بیش از خالص", e.shared("1", "1000", emp, sale.ShareFixed, "", "1001"), "EMPLOYEE_SHARE_AMOUNT_INVALID"},
		{"مبلغ منفی", e.shared("1", "1000", emp, sale.ShareFixed, "", "-1"), "EMPLOYEE_SHARE_AMOUNT_INVALID"},
		{"سهم بی‌انجام‌دهنده", func() invoicing.LineInput {
			l := e.service("1", "1000")
			l.EmployeeShareType = sale.ShareFixed
			return l
		}(), "EMPLOYEE_REQUIRED"},
		{"کارکن روی ردیف کالا", func() invoicing.LineInput {
			l := e.goods(e.g1, e.w1, "1", "1000")
			l.PerformedByPartyID = &emp
			return l
		}(), "EMPLOYEE_SHARE_SERVICE_ONLY"},
	}
	for _, c := range cases {
		if _, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, c.line)); code(err) != c.want {
			t.Errorf("%s: %s (انتظار %s)", c.name, code(err), c.want)
		}
	}
	// شرکت دیگر: کارکن شرکت دیگر پذیرفته نمی‌شود
	other := setup(t)
	if _, err := other.s.Create(other.ctx, other.tn, other.user, other.input(false, other.shared("1", "1000", emp, sale.SharePercentage, "10", ""))); code(err) != "EMPLOYEE_INVALID" {
		t.Errorf("کارکن شرکت دیگر: %s", code(err))
	}
}

// ۵۳: سهم کارکن اثر حسابداری ندارد — سند فاکتور با سهم و بدون سهم یکسان است
func TestEmployeeShareNoAccountingEffect(t *testing.T) {
	e := setup(t)
	emp := e.employee("0902", "کارکن ب")
	a, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.service("1", "1000000")))
	if err != nil {
		t.Fatal(code(err))
	}
	b, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.shared("1", "1000000", emp, sale.SharePercentage, "30", "")))
	if err != nil {
		t.Fatal(code(err))
	}
	if fmt.Sprint(e.voucher(a.ID)) != fmt.Sprint(e.voucher(b.ID)) {
		t.Errorf("سند حسابداری نباید با سهم کارکن تغییر کند:\n%v\n%v", e.voucher(a.ID), e.voucher(b.ID))
	}
}
