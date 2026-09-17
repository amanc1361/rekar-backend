package reports

import (
	"bytes"
	"fmt"

	"github.com/saas-accounting/backend/pkg/xlsxreport"
	"github.com/shopspring/decimal"
)

// ── خروجی Excel گزارش‌های فروش ────────────────────────────────────

// ExportSalesByPeriod — فروش به تفکیک دوره (روز/ماه/سال)
func ExportSalesByPeriod(rows []*SalesByPeriodRow, periodLabel string) (*bytes.Buffer, error) {
	sub := []string{}
	if periodLabel != "" {
		sub = append(sub, periodLabel)
	}
	t := xlsxreport.Table{
		SheetName: "فروش دوره‌ای",
		Title:     "گزارش فروش دوره‌ای",
		Subtitle:  sub,
		Columns: []xlsxreport.Column{
			{Header: "دوره", Kind: xlsxreport.KindCenter, Width: 16},
			{Header: "تعداد فاکتور", Kind: xlsxreport.KindNumber},
			{Header: "جمع خالص", Kind: xlsxreport.KindMoney},
			{Header: "تخفیف", Kind: xlsxreport.KindMoney},
			{Header: "مالیات", Kind: xlsxreport.KindMoney},
			{Header: "مبلغ کل", Kind: xlsxreport.KindMoney},
			{Header: "دریافت‌شده", Kind: xlsxreport.KindMoney},
			{Header: "مانده", Kind: xlsxreport.KindMoney},
		},
	}
	var cnt int
	var sub2, disc, tax, tot, paid, bal decimal.Decimal
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.Period, r.InvoiceCount, r.Subtotal, r.Discount, r.Tax, r.Total, r.PaidAmount, r.Balance,
		})
		cnt += r.InvoiceCount
		sub2 = sub2.Add(r.Subtotal)
		disc = disc.Add(r.Discount)
		tax = tax.Add(r.Tax)
		tot = tot.Add(r.Total)
		paid = paid.Add(r.PaidAmount)
		bal = bal.Add(r.Balance)
	}
	t.Totals = []any{"جمع کل", cnt, sub2, disc, tax, tot, paid, bal}
	return xlsxreport.Build(t)
}

// ExportTopCustomers — مشتریان برتر بر اساس مبلغ خرید
func ExportTopCustomers(rows []*TopCustomerRow, periodLabel string) (*bytes.Buffer, error) {
	sub := []string{}
	if periodLabel != "" {
		sub = append(sub, periodLabel)
	}
	t := xlsxreport.Table{
		SheetName: "مشتریان برتر",
		Title:     "مشتریان برتر",
		Subtitle:  sub,
		Columns: []xlsxreport.Column{
			{Header: "ردیف", Kind: xlsxreport.KindCenter, Width: 8},
			{Header: "کد مشتری", Kind: xlsxreport.KindCenter},
			{Header: "نام مشتری", Kind: xlsxreport.KindText, Width: 30},
			{Header: "تعداد فاکتور", Kind: xlsxreport.KindNumber},
			{Header: "مبلغ کل", Kind: xlsxreport.KindMoney},
			{Header: "دریافت‌شده", Kind: xlsxreport.KindMoney},
			{Header: "مانده", Kind: xlsxreport.KindMoney},
		},
	}
	var cnt int
	var tot, paid, bal decimal.Decimal
	for i, r := range rows {
		t.Rows = append(t.Rows, []any{
			i + 1, r.CustomerCode, r.CustomerName, r.InvoiceCount, r.TotalAmount, r.PaidAmount, r.Balance,
		})
		cnt += r.InvoiceCount
		tot = tot.Add(r.TotalAmount)
		paid = paid.Add(r.PaidAmount)
		bal = bal.Add(r.Balance)
	}
	t.Totals = []any{"", "جمع", "", cnt, tot, paid, bal}
	return xlsxreport.Build(t)
}

// ExportTopProducts — کالاهای پرفروش
func ExportTopProducts(rows []*TopProductRow, periodLabel string) (*bytes.Buffer, error) {
	sub := []string{}
	if periodLabel != "" {
		sub = append(sub, periodLabel)
	}
	t := xlsxreport.Table{
		SheetName: "کالاهای پرفروش",
		Title:     "کالاهای پرفروش",
		Subtitle:  sub,
		Columns: []xlsxreport.Column{
			{Header: "ردیف", Kind: xlsxreport.KindCenter, Width: 8},
			{Header: "کد کالا", Kind: xlsxreport.KindCenter},
			{Header: "نام کالا", Kind: xlsxreport.KindText, Width: 32},
			{Header: "مقدار فروش", Kind: xlsxreport.KindQty},
			{Header: "مبلغ فروش", Kind: xlsxreport.KindMoney},
		},
	}
	var qty, rev decimal.Decimal
	for i, r := range rows {
		t.Rows = append(t.Rows, []any{i + 1, r.ProductCode, r.ProductName, r.Quantity, r.Revenue})
		qty = qty.Add(r.Quantity)
		rev = rev.Add(r.Revenue)
	}
	t.Totals = []any{"", "جمع", "", qty, rev}
	return xlsxreport.Build(t)
}

// ExportReceivablesAging — سن مطالبات مشتریان (۵ سطل استاندارد)
func ExportReceivablesAging(rows []*ReceivablesAgingRow, asOfLabel string) (*bytes.Buffer, error) {
	sub := []string{}
	if asOfLabel != "" {
		sub = append(sub, "تاریخ مبنا: "+asOfLabel)
	}
	t := xlsxreport.Table{
		SheetName: "سن مطالبات",
		Title:     "سن مطالبات مشتریان",
		Subtitle:  sub,
		Columns: []xlsxreport.Column{
			{Header: "کد مشتری", Kind: xlsxreport.KindCenter},
			{Header: "نام مشتری", Kind: xlsxreport.KindText, Width: 30},
			{Header: "جاری (سررسید نشده)", Kind: xlsxreport.KindMoney},
			{Header: "۱ تا ۳۰ روز", Kind: xlsxreport.KindMoney},
			{Header: "۳۱ تا ۶۰ روز", Kind: xlsxreport.KindMoney},
			{Header: "۶۱ تا ۹۰ روز", Kind: xlsxreport.KindMoney},
			{Header: "بیش از ۹۰ روز", Kind: xlsxreport.KindMoney},
			{Header: "جمع", Kind: xlsxreport.KindMoney},
		},
	}
	var c, a, b, cc, d, tot decimal.Decimal
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.CustomerCode, r.CustomerName, r.Current,
			r.Overdue1_30, r.Overdue31_60, r.Overdue61_90, r.Overdue90Plus, r.Total,
		})
		c = c.Add(r.Current)
		a = a.Add(r.Overdue1_30)
		b = b.Add(r.Overdue31_60)
		cc = cc.Add(r.Overdue61_90)
		d = d.Add(r.Overdue90Plus)
		tot = tot.Add(r.Total)
	}
	t.Totals = []any{"جمع کل", "", c, a, b, cc, d, tot}
	// درصد هر سطل نسبت به کل — برای تحلیل سریع ریسک
	if tot.IsPositive() {
		pct := func(v decimal.Decimal) string {
			return fmt.Sprintf("%s%%", v.Mul(decimal.NewFromInt(100)).Div(tot).StringFixed(1))
		}
		t.Rows = append(t.Rows, []any{
			"درصد از کل", "", pct(c), pct(a), pct(b), pct(cc), pct(d), "۱۰۰٪",
		})
	}
	return xlsxreport.Build(t)
}
