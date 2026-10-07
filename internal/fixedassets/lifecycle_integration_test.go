package fixedassets_test

// چرخه‌ی کامل دارایی با بررسی سند واقعی موتور مرکزی (معین، بدهکار/بستانکار، تفصیلی)

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	fa "github.com/saas-accounting/backend/internal/fixedassets"
)

func dt(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func dec(v int64) decimal.Decimal { return decimal.NewFromInt(v) }

// fiscalYear — سال مالی باز ۲۰۲۶ برای شرکت آزمون
func (e *env) fiscalYear(t *testing.T) {
	t.Helper()
	_, err := e.db.Exec(e.ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '1405', '2026-01-01', '2026-12-31')`, e.tn)
	e.must(t, err)
}

func (e *env) person(t *testing.T, name string) uuid.UUID {
	t.Helper()
	tx, _ := e.db.Begin(e.ctx)
	id, err := posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(e.db)).Provision(e.ctx, tx, e.tn, posting.EntityBuyerSeller, name)
	e.must(t, err)
	e.must(t, tx.Commit(e.ctx))
	return id
}

// voucher — ردیف‌های سند یک رویداد: «معین بدهکار/بستانکار [تفصیلی]» مرتب
func (e *env) voucher(t *testing.T, journalID uuid.UUID) []string {
	t.Helper()
	rows, err := e.db.Query(e.ctx, `SELECT a.code, l.debit, l.credit, COALESCE((SELECT string_agg(ta.code, ',') FROM journal_line_tafsilis jt
	         JOIN tafsili_accounts ta ON ta.id = jt.tafsili_id WHERE jt.line_id = l.id), '')
	    FROM journal_lines l JOIN ledger_accounts a ON a.id = l.account_id WHERE l.entry_id = $1`, journalID)
	e.must(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var code, tafs string
		var dr, cr decimal.Decimal
		e.must(t, rows.Scan(&code, &dr, &cr, &tafs))
		side := "Dr " + dr.StringFixed(0)
		if cr.IsPositive() {
			side = "Cr " + cr.StringFixed(0)
		}
		out = append(out, code+" "+side+" ["+tafs+"]")
	}
	sort.Strings(out)
	return out
}

func (e *env) lastJournal(t *testing.T, assetID uuid.UUID, evType string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	e.must(t, e.db.QueryRow(e.ctx, `SELECT journal_entry_id FROM fa_asset_events WHERE asset_id = $1 AND event_type = $2 ORDER BY created_at DESC LIMIT 1`, assetID, evType).Scan(&id))
	return id
}

func tafsCode(e *env, t *testing.T, id uuid.UUID) string {
	var c string
	e.must(t, e.db.QueryRow(e.ctx, `SELECT code FROM tafsili_accounts WHERE id = $1`, id).Scan(&c))
	return c
}

func expect(t *testing.T, what string, got, want []string) {
	t.Helper()
	sort.Strings(want)
	if strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Fatalf("%s:\n  سند: %v\n  انتظار: %v", what, got, want)
	}
}

func TestAcquisitionDepreciationSaleCycle(t *testing.T) {
	e := setup(t)
	e.fiscalYear(t)
	cat := e.category(t, e.tn, "MACH")
	ct := tafsCode(e, t, cat.AccountingDetailID)
	cc := e.costCenter(t, e.tn)
	cct := tafsCode(e, t, cc)
	sup := e.person(t, "فروشنده ماشین‌آلات")
	supt := tafsCode(e, t, sup)
	a, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "دستگاه CNC", CategoryID: cat.ID, UsefulLifeMonths: 12, CostCenterDetailID: &cc})
	e.must(t, err)
	svc := dt(2026, 1, 1)
	// خرید با ارزش افزوده (پرداخت با خزانه‌داری؛ این ماژول بستانکار فروشنده)
	a, err = e.svc.Acquire(e.ctx, e.tn, e.user, a.ID, fa.AcquireInput{Type: fa.AcqPurchase, Date: dt(2026, 1, 1), Cost: dec(12000000), VAT: dec(1200000),
		CounterpartyID: &sup, InvoiceNo: "F-77", InServiceDate: &svc})
	e.must(t, err)
	if a.Status != fa.StatusActive || !a.Cost.Equal(dec(12000000)) || a.SupplierName == "" {
		t.Fatalf("پس از تحصیل: وضعیت %s بها %s فروشنده %q", a.Status, a.Cost, a.SupplierName)
	}
	expect(t, "سند تحصیل", e.voucher(t, e.lastJournal(t, a.ID, "acquisition")), []string{
		"20101 Dr 12000000 [" + ct + "]", "10603 Dr 1200000 []", "30201 Cr 13200000 [" + supt + "]"})
	// پیش‌نمایش و ثبت استهلاک سه ماه
	p, err := e.svc.PreviewDepreciation(e.ctx, e.tn, dt(2026, 1, 1), dt(2026, 3, 31), fa.DepreciationFilter{})
	e.must(t, err)
	if p.AssetCount != 1 || !p.Total.IsPositive() {
		t.Fatalf("پیش‌نمایش: %d دارایی، جمع %s", p.AssetCount, p.Total)
	}
	run, err := e.svc.PostDepreciation(e.ctx, e.tn, e.user, dt(2026, 1, 1), dt(2026, 3, 31), fa.DepreciationFilter{}, "")
	e.must(t, err)
	if !run.TotalAmount.Equal(p.Total) || run.JournalEntryID == nil {
		t.Fatalf("ثبت استهلاک با پیش‌نمایش برابر نیست: %s ≠ %s", run.TotalAmount, p.Total)
	}
	amt := p.Total.StringFixed(0)
	expect(t, "سند استهلاک", e.voucher(t, *run.JournalEntryID), []string{"70312 Dr " + amt + " [" + cct + "]", "20102 Cr " + amt + " [" + ct + "]"})
	// استهلاک تکراری همان دوره
	if _, err := e.svc.PostDepreciation(e.ctx, e.tn, e.user, dt(2026, 1, 1), dt(2026, 3, 31), fa.DepreciationFilter{}, ""); code(err) != "NOTHING_TO_DEPRECIATE" {
		t.Fatalf("استهلاک تکراری: %s", code(err))
	}
	// عملیات پیش از آخرین استهلاک ممنوع (دوره‌ی ثبت‌شده بی‌صدا تغییر نمی‌کند)
	if _, err := e.svc.Impair(e.ctx, e.tn, e.user, a.ID, fa.ImpairInput{Date: dt(2026, 3, 15), Amount: dec(100), Reason: "x"}); code(err) != "DATE_BEFORE_DEPRECIATION" {
		t.Fatalf("عملیات در دوره‌ی مستهلک‌شده: %s", code(err))
	}
	// فروش ۳۰ ژوئن: استهلاک تا تاریخ فروش خودکار، سپس سود/زیان
	buyer := e.person(t, "خریدار دستگاه")
	bt := tafsCode(e, t, buyer)
	a, err = e.svc.Sell(e.ctx, e.tn, e.user, a.ID, fa.DisposeInput{Date: dt(2026, 6, 30), Proceeds: dec(7000000), CounterpartyID: &buyer})
	e.must(t, err)
	// ۶ ماه از ۱۲ ماه عمر (روزشمار): حدود ۶٬۰۰۰٬۰۰۰
	if a.Status != fa.StatusSold || a.AccumulatedDep.Sub(dec(6000000)).Abs().GreaterThan(dec(60000)) {
		t.Fatalf("پس از فروش: وضعیت %s استهلاک انباشته %s", a.Status, a.AccumulatedDep)
	}
	gl := dec(7000000).Sub(dec(12000000).Sub(a.AccumulatedDep))
	glLine := "60302 Cr " + gl.StringFixed(0) + " []"
	if gl.IsNegative() {
		glLine = "70702 Dr " + gl.Neg().StringFixed(0) + " []"
	}
	expect(t, "سند فروش", e.voucher(t, e.lastJournal(t, a.ID, "sale")), []string{"10401 Dr 7000000 [" + bt + "]",
		"20102 Dr " + a.AccumulatedDep.StringFixed(0) + " [" + ct + "]", "20101 Cr 12000000 [" + ct + "]", glLine})
	var n int
	e.must(t, e.db.QueryRow(e.ctx, `SELECT count(*) FROM fa_depreciation_runs WHERE tenant_id = $1 AND status = 'posted'`, e.tn).Scan(&n))
	if n != 2 {
		t.Fatalf("استهلاک تا تاریخ فروش باید اجرای جدا داشته باشد: %d اجرا", n)
	}
}

func TestCIPCapitalizationAndImprovement(t *testing.T) {
	e := setup(t)
	e.fiscalYear(t)
	cat := e.category(t, e.tn, "BLDG")
	ct := tafsCode(e, t, cat.AccountingDetailID)
	sup := e.person(t, "پیمانکار ساختمان")
	supt := tafsCode(e, t, sup)
	e.costCenter(t, e.tn)
	a, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "سوله", CategoryID: cat.ID, UsefulLifeMonths: 240})
	e.must(t, err)
	a, err = e.svc.Acquire(e.ctx, e.tn, e.user, a.ID, fa.AcquireInput{Type: fa.AcqPurchase, Date: dt(2026, 2, 1), Cost: dec(50000000), CounterpartyID: &sup})
	e.must(t, err)
	if a.Status != fa.StatusCIP || a.InServiceDate != nil {
		t.Fatalf("بدون تاریخ بهره‌برداری باید در جریان تکمیل باشد: %s", a.Status)
	}
	expect(t, "سند تحصیل در جریان تکمیل", e.voucher(t, e.lastJournal(t, a.ID, "acquisition")), []string{"20103 Dr 50000000 [" + ct + "]", "30201 Cr 50000000 [" + supt + "]"})
	// دارایی در جریان تکمیل استهلاک نمی‌گیرد
	if p, _ := e.svc.PreviewDepreciation(e.ctx, e.tn, dt(2026, 1, 1), dt(2026, 12, 31), fa.DepreciationFilter{}); p.AssetCount != 0 {
		t.Fatalf("دارایی در جریان تکمیل نباید مستهلک شود")
	}
	a, err = e.svc.AddCost(e.ctx, e.tn, e.user, a.ID, fa.AddCostInput{Date: dt(2026, 3, 1), Amount: dec(10000000), CounterpartyID: &sup, Description: "نصب و راه‌اندازی"})
	e.must(t, err)
	expect(t, "سند مخارج در جریان تکمیل", e.voucher(t, e.lastJournal(t, a.ID, "cip_cost")), []string{"20103 Dr 10000000 [" + ct + "]", "30201 Cr 10000000 [" + supt + "]"})
	a, err = e.svc.Capitalize(e.ctx, e.tn, e.user, a.ID, fa.CapitalizeInput{InServiceDate: dt(2026, 4, 1)})
	e.must(t, err)
	if a.Status != fa.StatusActive || !a.Cost.Equal(dec(60000000)) {
		t.Fatalf("پس از سرمایه‌ای شدن: %s بها %s", a.Status, a.Cost)
	}
	expect(t, "سند سرمایه‌ای شدن", e.voucher(t, e.lastJournal(t, a.ID, "capitalization")), []string{"20101 Dr 60000000 [" + ct + "]", "20103 Cr 60000000 [" + ct + "]"})
	// استهلاک از تاریخ بهره‌برداری (نه تاریخ خرید)
	p, err := e.svc.PreviewDepreciation(e.ctx, e.tn, dt(2026, 1, 1), dt(2026, 4, 30), fa.DepreciationFilter{})
	e.must(t, err)
	if p.AssetCount != 1 || !p.Lines[0].From.Equal(dt(2026, 4, 1)) {
		t.Fatalf("آغاز استهلاک باید تاریخ بهره‌برداری باشد: %v", p.Lines)
	}
	a, err = e.svc.AddCost(e.ctx, e.tn, e.user, a.ID, fa.AddCostInput{Date: dt(2026, 5, 1), Amount: dec(2000000), CounterpartyID: &sup, Description: "بهسازی"})
	e.must(t, err)
	expect(t, "سند افزایش بها", e.voucher(t, e.lastJournal(t, a.ID, "improvement")), []string{"20101 Dr 2000000 [" + ct + "]", "30201 Cr 2000000 [" + supt + "]"})
}

func TestOpeningRevaluationImpairmentScrap(t *testing.T) {
	e := setup(t)
	e.fiscalYear(t)
	cat := e.category(t, e.tn, "VEH")
	ct := tafsCode(e, t, cat.AccountingDetailID)
	e.costCenter(t, e.tn)
	a, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "وانت", CategoryID: cat.ID})
	e.must(t, err)
	in := dt(2023, 1, 1)
	a, err = e.svc.Opening(e.ctx, e.tn, e.user, a.ID, fa.OpeningInput{Date: dt(2026, 1, 1), OriginalCost: dec(30000000), PriorAccumulatedDep: dec(18000000),
		RemainingLifeMonths: 24, InServiceDate: &in})
	e.must(t, err)
	if !a.NetBookValue.Equal(dec(12000000)) || a.UsefulLifeMonths != 24 || a.Status != fa.StatusActive {
		t.Fatalf("افتتاحیه: ارزش دفتری %s عمر %d وضعیت %s", a.NetBookValue, a.UsefulLifeMonths, a.Status)
	}
	expect(t, "سند افتتاحیه", e.voucher(t, e.lastJournal(t, a.ID, "opening")), []string{"20101 Dr 30000000 [" + ct + "]",
		"20102 Cr 18000000 [" + ct + "]", "80901 Cr 12000000 []"})
	// افتتاحیه روی عمر باقی‌مانده مستهلک می‌شود: ۱۲٬۰۰۰٬۰۰۰ در ۲۴ ماه ≈ ۵۰۰٬۰۰۰ ماهانه
	p, err := e.svc.PreviewDepreciation(e.ctx, e.tn, dt(2026, 1, 1), dt(2026, 1, 31), fa.DepreciationFilter{})
	e.must(t, err)
	if p.AssetCount != 1 || p.Total.Sub(dec(500000)).Abs().GreaterThan(dec(20000)) {
		t.Fatalf("استهلاک ماه اول افتتاحیه: %s", p.Total)
	}
	// تجدید ارزیابی افزایشی و سپس کاهشی (اول از مازاد، بقیه زیان)
	a, err = e.svc.Revalue(e.ctx, e.tn, e.user, a.ID, fa.RevalueInput{Date: dt(2026, 1, 10), FairValue: dec(15000000), Reason: "کارشناس رسمی"})
	e.must(t, err)
	expect(t, "سند تجدید ارزیابی افزایشی", e.voucher(t, e.lastJournal(t, a.ID, "revaluation")), []string{"20101 Dr 3000000 [" + ct + "]", "50303 Cr 3000000 [" + ct + "]"})
	a, err = e.svc.Revalue(e.ctx, e.tn, e.user, a.ID, fa.RevalueInput{Date: dt(2026, 1, 20), FairValue: dec(11000000), Reason: "افت بازار"})
	e.must(t, err)
	expect(t, "سند تجدید ارزیابی کاهشی", e.voucher(t, e.lastJournal(t, a.ID, "revaluation")), []string{"50303 Dr 3000000 [" + ct + "]",
		"70704 Dr 1000000 []", "20101 Cr 4000000 [" + ct + "]"})
	if !a.RevaluationSurplus.IsZero() || !a.NetBookValue.Equal(dec(11000000)) {
		t.Fatalf("پس از کاهش: مازاد %s ارزش دفتری %s", a.RevaluationSurplus, a.NetBookValue)
	}
	a, err = e.svc.Impair(e.ctx, e.tn, e.user, a.ID, fa.ImpairInput{Date: dt(2026, 1, 25), Amount: dec(1000000), Reason: "آسیب"})
	e.must(t, err)
	expect(t, "سند کاهش ارزش", e.voucher(t, e.lastJournal(t, a.ID, "impairment")), []string{"70704 Dr 1000000 []", "20104 Cr 1000000 [" + ct + "]"})
	// اسقاط بدون مبلغ: زیان = ارزش دفتری؛ حذف بها، استهلاک و کاهش ارزش انباشته
	a, err = e.svc.Dispose(e.ctx, e.tn, e.user, a.ID, fa.DisposeInput{Date: dt(2026, 1, 31), Reason: "تصادف"})
	e.must(t, err)
	if a.Status != fa.StatusDisposed {
		t.Fatalf("وضعیت پس از اسقاط: %s", a.Status)
	}
	v := e.voucher(t, e.lastJournal(t, a.ID, "disposal"))
	joined := strings.Join(v, " | ")
	// بها پس از تجدید ارزیابی‌ها: ۳۰ + ۳ − ۴ = ۲۹ میلیون
	for _, want := range []string{"20101 Cr 29000000", "20104 Dr 1000000", "20102 Dr 18", "70702 Dr"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("سند اسقاط فاقد %q: %v", want, v)
		}
	}
	if _, err := e.svc.Transfer(e.ctx, e.tn, e.user, a.ID, fa.TransferInput{Date: dt(2026, 2, 1), Reason: "x"}); code(err) == "" {
		t.Fatalf("دارایی واگذارشده نباید منتقل شود")
	}
}

func TestDepreciationCancelAndFinalVoucherProtection(t *testing.T) {
	e := setup(t)
	e.fiscalYear(t)
	cat := e.category(t, e.tn, "IT")
	e.costCenter(t, e.tn)
	sup := e.person(t, "فروشنده رایانه")
	a, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "سرور", CategoryID: cat.ID, UsefulLifeMonths: 36})
	e.must(t, err)
	d1 := dt(2026, 1, 1)
	_, err = e.svc.Acquire(e.ctx, e.tn, e.user, a.ID, fa.AcquireInput{Date: d1, Cost: dec(36000000), CounterpartyID: &sup, InServiceDate: &d1})
	e.must(t, err)
	run, err := e.svc.PostDepreciation(e.ctx, e.tn, e.user, dt(2026, 1, 1), dt(2026, 1, 31), fa.DepreciationFilter{}, "")
	e.must(t, err)
	// ابطال: سند موقت حذف، مقادیر برمی‌گردند، دوباره قابل ثبت
	e.must(t, e.svc.CancelRun(e.ctx, e.tn, run.ID))
	g, err := e.svc.GetAsset(e.ctx, e.tn, a.ID)
	e.must(t, err)
	if !g.AccumulatedDep.IsZero() || g.DepreciatedThrough != nil {
		t.Fatalf("پس از ابطال: انباشته %s تا %v", g.AccumulatedDep, g.DepreciatedThrough)
	}
	run, err = e.svc.PostDepreciation(e.ctx, e.tn, e.user, dt(2026, 1, 1), dt(2026, 1, 31), fa.DepreciationFilter{}, "")
	e.must(t, err)
	// سند قطعی‌شده توسط حسابداری: ابطال اجرا ممنوع (حسابداری منبع حقیقت)
	_, err = e.db.Exec(e.ctx, `UPDATE journal_entries SET status = 'final', journal_number = 900001 WHERE id = $1`, *run.JournalEntryID)
	e.must(t, err)
	if err := e.svc.CancelRun(e.ctx, e.tn, run.ID); err == nil {
		t.Fatalf("ابطال اجرای دارای سند قطعی باید رد شود")
	}
}

func TestPostingFailureIsAtomic(t *testing.T) {
	e := setup(t)
	e.fiscalYear(t)
	cat := e.category(t, e.tn, "FURN")
	a, err := e.svc.CreateAsset(e.ctx, e.tn, e.user, fa.AssetInput{Title: "میز", CategoryID: cat.ID})
	e.must(t, err)
	sup := e.person(t, "فروشنده اثاثیه")
	// سرفصل ردیف بستانکار فروشنده در این شرکت حذف/غیرفعال ← ثبت شکست می‌خورد و تحصیل هم ثبت نمی‌شود
	_, err = e.db.Exec(e.ctx, `UPDATE ledger_accounts SET is_active = FALSE WHERE tenant_id = $1 AND code = '30201'`, e.tn)
	e.must(t, err)
	d1 := dt(2026, 1, 1)
	if _, err := e.svc.Acquire(e.ctx, e.tn, e.user, a.ID, fa.AcquireInput{Date: d1, Cost: dec(1000000), CounterpartyID: &sup, InServiceDate: &d1}); err == nil {
		t.Fatalf("تحصیل با سرفصل غیرفعال باید شکست بخورد")
	}
	g, err := e.svc.GetAsset(e.ctx, e.tn, a.ID)
	e.must(t, err)
	var events int
	e.must(t, e.db.QueryRow(e.ctx, `SELECT count(*) FROM fa_asset_events WHERE asset_id = $1`, a.ID).Scan(&events))
	if g.Status != fa.StatusDraft || !g.Cost.IsZero() || events != 0 {
		t.Fatalf("شکست ثبت باید کل عملیات را برگرداند: وضعیت %s بها %s رویداد %d", g.Status, g.Cost, events)
	}
	// تاریخ خارج از سال مالی
	d2 := dt(2027, 1, 1)
	if _, err := e.svc.Acquire(e.ctx, e.tn, e.user, a.ID, fa.AcquireInput{Date: d2, Cost: dec(1000000), CounterpartyID: &sup, InServiceDate: &d2}); code(err) != "NO_FISCAL_YEAR" {
		t.Fatalf("تاریخ خارج از سال مالی: %s", code(err))
	}
}
