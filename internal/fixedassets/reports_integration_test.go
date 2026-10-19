package fixedassets_test

import (
	"testing"

	"github.com/shopspring/decimal"

	fa "github.com/saas-accounting/backend/internal/fixedassets"
)

func num(v any) decimal.Decimal {
	switch x := v.(type) {
	case decimal.Decimal:
		return x
	case int64:
		return decimal.NewFromInt(x)
	}
	return decimal.Zero
}

func TestReportsTransfersCountsReconciliation(t *testing.T) {
	e := setup(t)
	e.fiscalYear(t)
	cat := e.category(t, e.tn, "MACH")
	e.costCenter(t, e.tn)
	sup := e.person(t, "فروشنده")
	buyer := e.person(t, "خریدار")
	hq, err := e.svc.SaveLocation(e.ctx, e.tn, nil, fa.LocationInput{Code: "HQ", Name: "دفتر مرکزی"})
	e.must(t, err)
	plant, err := e.svc.SaveLocation(e.ctx, e.tn, nil, fa.LocationInput{Code: "PL", Name: "کارخانه"})
	e.must(t, err)
	cust, err := e.svc.SaveCustodian(e.ctx, e.tn, nil, fa.CustodianInput{Name: "علی رضایی", Title: "مدیر تولید"})
	e.must(t, err)
	d1 := dt(2026, 1, 1)
	mk := func(title string) *fa.Asset {
		a, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: title, CategoryID: cat.ID, UsefulLifeMonths: 24, LocationID: &hq})
		e.must(t, err)
		a, err = e.svc.Acquire(e.ctx, e.tn, e.user, a.ID, fa.AcquireInput{Date: d1, Cost: dec(24000000), CounterpartyID: &sup, InServiceDate: &d1})
		e.must(t, err)
		return a
	}
	a1, a2 := mk("پرس"), mk("کوره")
	_, err = e.svc.PostDepreciation(e.ctx, e.tn, e.user, dt(2026, 1, 1), dt(2026, 3, 31), fa.DepreciationFilter{}, "")
	e.must(t, err)
	// انتقال محل و تحویل‌گیرنده (بدون سند حسابداری)
	a1, err = e.svc.Transfer(e.ctx, e.tn, e.user, a1.ID, fa.TransferInput{Date: dt(2026, 4, 5), LocationID: &plant, CustodianID: &cust, Reason: "انتقال به خط تولید"})
	e.must(t, err)
	if a1.LocationName != "کارخانه" || a1.CustodianName != "علی رضایی" {
		t.Fatalf("پس از انتقال: محل %q تحویل‌گیرنده %q", a1.LocationName, a1.CustodianName)
	}
	h, err := e.svc.History(e.ctx, e.tn, a1.ID)
	e.must(t, err)
	if len(h.Transfers) != 1 || h.Transfers[0].FromLocation != "دفتر مرکزی" || h.Transfers[0].ToLocation != "کارخانه" {
		t.Fatalf("تاریخچه‌ی انتقال: %+v", h.Transfers)
	}
	_, err = e.svc.Impair(e.ctx, e.tn, e.user, a2.ID, fa.ImpairInput{Date: dt(2026, 4, 10), Amount: dec(1000000), Reason: "آسیب"})
	e.must(t, err)
	a2s, err := e.svc.Sell(e.ctx, e.tn, e.user, a2.ID, fa.DisposeInput{Date: dt(2026, 6, 30), Proceeds: dec(10000000), CounterpartyID: &buyer})
	e.must(t, err)
	// شمارش فیزیکی: کارخانه ← پرس مفقود
	cnt, err := e.svc.CreateCount(e.ctx, e.tn, e.user, fa.CountInput{Date: dt(2026, 7, 1), LocationID: &plant})
	e.must(t, err)
	if cnt.Total != 1 {
		t.Fatalf("شمارش کارخانه باید ۱ دارایی داشته باشد: %d", cnt.Total)
	}
	e.must(t, e.svc.UpdateCountLine(e.ctx, e.tn, cnt.ID, cnt.Lines[0].ID, fa.CountLineInput{Result: "missing", Note: "یافت نشد"}))
	e.must(t, e.svc.CloseCount(e.ctx, e.tn, cnt.ID))
	if err := e.svc.UpdateCountLine(e.ctx, e.tn, cnt.ID, cnt.Lines[0].ID, fa.CountLineInput{Result: "found"}); code(err) != "COUNT_CLOSED" {
		t.Fatalf("ویرایش شمارش بسته: %s", code(err))
	}
	// همه‌ی گزارش‌ها اجرا شوند (درستی پرس‌وجو با داده‌ی واقعی)
	from, to, asOf := dt(2026, 1, 1), dt(2026, 12, 31), dt(2026, 12, 31)
	for _, info := range fa.ReportCatalog {
		f := fa.ReportFilter{From: &from, To: &to, AsOf: &asOf, Limit: 100}
		if info.Name == "asset_depreciation" {
			f.AssetID = &a1.ID
		}
		rep, err := e.svc.RunReport(e.ctx, e.tn, info.Name, f)
		if err != nil {
			t.Fatalf("گزارش %s (%s): %s", info.Name, info.Title, code(err))
		}
		if len(rep.Columns) == 0 {
			t.Fatalf("گزارش %s ستون ندارد", info.Name)
		}
	}
	// دفتر دارایی‌ها تا ۳۱ مارس (پیش از فروش): ۲ دارایی، بها ۴۸ میلیون
	mar := dt(2026, 3, 31)
	reg, err := e.svc.RunReport(e.ctx, e.tn, "register", fa.ReportFilter{AsOf: &mar, Limit: 100})
	e.must(t, err)
	if reg.Total != 2 || !num(reg.Totals["cost"]).Equal(dec(48000000)) || !num(reg.Totals["accumulated_depreciation"]).IsPositive() {
		t.Fatalf("دفتر دارایی تا ۳۱ مارس: %d ردیف، بها %v، انباشته %v", reg.Total, reg.Totals["cost"], reg.Totals["accumulated_depreciation"])
	}
	// پایان سال: فقط پرس (کوره فروخته شده)
	reg, err = e.svc.RunReport(e.ctx, e.tn, "register", fa.ReportFilter{AsOf: &asOf, Limit: 100})
	e.must(t, err)
	if reg.Total != 1 {
		t.Fatalf("دفتر دارایی پایان سال باید فقط دارایی فروخته‌نشده را داشته باشد: %d", reg.Total)
	}
	gl, err := e.svc.RunReport(e.ctx, e.tn, "gain_loss", fa.ReportFilter{From: &from, To: &to, Limit: 100})
	e.must(t, err)
	want := dec(10000000).Sub(a2s.NetBookValue.Add(decimal.Zero))
	_ = want
	if gl.Total != 1 || !num(gl.Rows[0]["proceeds"]).Equal(dec(10000000)) {
		t.Fatalf("گزارش سود و زیان واگذاری: %+v", gl.Rows)
	}
	cv, err := e.svc.RunReport(e.ctx, e.tn, "count_variances", fa.ReportFilter{From: &from, To: &to, Limit: 100})
	e.must(t, err)
	if cv.Total != 1 || cv.Rows[0]["result"] != "missing" {
		t.Fatalf("مغایرت شمارش: %+v", cv.Rows)
	}
	// تطبیق با حسابداری: اختلاف صفر (همه‌ی سندها از همین ماژول)
	rec, err := e.svc.RunReport(e.ctx, e.tn, "reconciliation", fa.ReportFilter{From: &from, To: &to, AsOf: &asOf, Limit: 100})
	e.must(t, err)
	for _, row := range rec.Rows {
		for _, k := range []string{"diff_cost", "diff_cip", "diff_accdep", "diff_imp"} {
			if !num(row[k]).IsZero() {
				t.Fatalf("تطبیق با حسابداری: %s = %v در گروه %v (%+v)", k, row[k], row["category"], row)
			}
		}
	}
	if !num(rec.Totals["depreciation_expense_diff"]).IsZero() || !num(rec.Totals["depreciation_expense_fa"]).IsPositive() {
		t.Fatalf("تطبیق هزینه‌ی استهلاک: دارایی %v دفاتر %v", rec.Totals["depreciation_expense_fa"], rec.Totals["depreciation_expense_gl"])
	}
}
