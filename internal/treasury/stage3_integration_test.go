package treasury_test

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/treasury"
)

func (e *env) lastJournal(chequeID uuid.UUID) uuid.UUID {
	var j uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT journal_voucher_id FROM treasury_cheque_events WHERE cheque_id = $1 AND journal_voucher_id IS NOT NULL
	                                ORDER BY created_at DESC LIMIT 1`, chequeID).Scan(&j); err != nil {
		e.t.Fatal(err)
	}
	return j
}

func TestChequeOperations(t *testing.T) {
	e := setup(t)
	ops := treasury.NewChequeOps(e.db, posting.NewEngine(accrepo.NewPostingRepo(e.db)))
	rc := func(n string) uuid.UUID {
		v, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-01", PartyID: e.p1, Lines: []treasury.LineInput{chequeIn(n, 5000)}})
		if err != nil {
			t.Fatal(code(err))
		}
		return *v.Lines[0].ChequeID
	}
	// ── وصول مستقیم از صندوق: بانک بدهکار، چک دریافتنی بستانکار (تفصیلی شخص) ──
	c1 := rc("201")
	if _, err := ops.Operate(e.ctx, e.tn, e.user, "received", c1, treasury.OpCollect, &treasury.OpInput{Date: "2026-07-10", CashAccountID: &e.bank.ID}); err != nil {
		t.Fatalf("وصول: %v", code(err))
	}
	if _, jl := e.journal(e.lastJournal(c1)); len(jl) != 2 || !has(jl, "10101", e.bank.DetailID, 5000, 0) || !has(jl, "10302", e.p1Det, 0, 5000) {
		t.Errorf("سند وصول: %+v", jl)
	}
	// وصول دوباره و گذار نامعتبر ← رد
	if _, err := ops.Operate(e.ctx, e.tn, e.user, "received", c1, treasury.OpCollect, &treasury.OpInput{CashAccountID: &e.bank.ID}); code(err) != "CHEQUE_TRANSITION_INVALID" {
		t.Errorf("وصول دوباره: %v", code(err))
	}
	if _, err := ops.Operate(e.ctx, e.tn, e.user, "received", c1, treasury.OpClear, &treasury.OpInput{}); code(err) != "CHEQUE_OP_INVALID" {
		t.Errorf("عملیات صادره روی دریافتی: %v", code(err))
	}
	// ── واگذاری ← وصول از در جریان وصول (بانک واگذاری) ──
	c2 := rc("202")
	if _, err := ops.Operate(e.ctx, e.tn, e.user, "received", c2, treasury.OpDeposit, &treasury.OpInput{CashAccountID: &e.bank.ID}); err != nil {
		t.Fatalf("واگذاری: %v", code(err))
	}
	if _, jl := e.journal(e.lastJournal(c2)); !has(jl, "10303", e.p1Det, 5000, 0) || !has(jl, "10302", e.p1Det, 0, 5000) {
		t.Errorf("سند واگذاری: %+v", jl)
	}
	if _, err := ops.Operate(e.ctx, e.tn, e.user, "received", c2, treasury.OpCollect, &treasury.OpInput{}); err != nil {
		t.Fatalf("وصول واگذارشده: %v", code(err))
	}
	if _, jl := e.journal(e.lastJournal(c2)); !has(jl, "10101", e.bank.DetailID, 5000, 0) || !has(jl, "10303", e.p1Det, 0, 5000) {
		t.Errorf("سند وصول از در جریان وصول: %+v", jl)
	}
	// ── برگشت بی‌علت رد؛ با علت ← چک برگشتی؛ برگشت عملیات ← نزد صندوق و سند باطل ──
	c3 := rc("203")
	if _, err := ops.Operate(e.ctx, e.tn, e.user, "received", c3, treasury.OpBounce, &treasury.OpInput{}); code(err) != "CHEQUE_BOUNCE_REASON_REQUIRED" {
		t.Errorf("برگشت بی‌علت: %v", code(err))
	}
	if _, err := ops.Operate(e.ctx, e.tn, e.user, "received", c3, treasury.OpBounce, &treasury.OpInput{Date: "2026-07-12", Reason: "کسری موجودی"}); err != nil {
		t.Fatal(code(err))
	}
	j3 := e.lastJournal(c3)
	if _, jl := e.journal(j3); !has(jl, "10304", e.p1Det, 5000, 0) || !has(jl, "10302", e.p1Det, 0, 5000) {
		t.Errorf("سند برگشت: %+v", jl)
	}
	rep := treasury.NewReports(e.db, detailactivity.NewReader(e.db))
	if res, _ := rep.Tabular(e.ctx, e.tn, "cheques-bounced", url.Values{}); res.Total != 1 || res.Rows[0]["reason"] != "کسری موجودی" {
		t.Errorf("گزارش برگشتی: %+v", res.Rows)
	}
	c, err := ops.Revert(e.ctx, e.tn, e.user, "received", c3, "اشتباه ثبت")
	if err != nil || c.Status != treasury.ChqOnHand {
		t.Fatalf("برگشت عملیات: %v %+v", code(err), c)
	}
	if st, _ := e.journal(j3); st != "voided" {
		t.Errorf("سند عملیات برگشت‌خورده باید باطل شود: %s", st)
	}
	if res, _ := rep.Tabular(e.ctx, e.tn, "cheques-bounced", url.Values{}); res.Total != 0 {
		t.Errorf("برگشتِ برگشت‌خورده نباید در گزارش بماند: %d", res.Total)
	}
	if c, _ = ops.Revert(e.ctx, e.tn, e.user, "received", c2, "اشتباه"); c.Status != treasury.ChqDeposited || c.CashAccountID == nil || *c.CashAccountID != e.bank.ID {
		t.Errorf("برگشت وصول ← واگذارشده با همان بانک: %+v", c)
	}
	if len(c.Events) != 4 { // دریافت، واگذاری، وصول، برگشت عملیات
		t.Errorf("تاریخچه: %d رویداد", len(c.Events))
	}
	// ── چک صادره: وصول (بانک همان چک) و برگشت ──
	pay, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Payment, &treasury.VoucherInput{Date: "2026-07-02", PartyID: e.p2, Lines: []treasury.LineInput{
		{Method: treasury.MChequeOut, CashAccountID: &e.bank.ID, Amount: d(800), Cheque: &treasury.ChequeInput{Number: "5001", DueDate: "2026-08-01"}},
		{Method: treasury.MChequeOut, CashAccountID: &e.bank.ID, Amount: d(300), Cheque: &treasury.ChequeInput{Number: "5002", DueDate: "2026-08-01"}}}})
	if err != nil {
		t.Fatal(code(err))
	}
	i1, i2 := *pay.Lines[0].ChequeID, *pay.Lines[1].ChequeID
	if _, err := ops.Operate(e.ctx, e.tn, e.user, "issued", i1, treasury.OpClear, &treasury.OpInput{}); err != nil {
		t.Fatal(code(err))
	}
	if _, jl := e.journal(e.lastJournal(i1)); !has(jl, "30102", e.p2Det, 800, 0) || !has(jl, "10101", e.bank.DetailID, 0, 800) {
		t.Errorf("سند وصول صادره: %+v", jl)
	}
	if _, err := ops.Operate(e.ctx, e.tn, e.user, "issued", i2, treasury.OpBounce, &treasury.OpInput{Reason: "امضا"}); err != nil {
		t.Fatal(code(err))
	}
	if _, jl := e.journal(e.lastJournal(i2)); !has(jl, "30102", e.p2Det, 300, 0) || !has(jl, "30101", e.p2Det, 0, 300) {
		t.Errorf("سند برگشت صادره: %+v", jl)
	}
	if res, _ := rep.Tabular(e.ctx, e.tn, "cheques-issued", url.Values{"f.status.in": {"cleared"}}); res.Total != 1 || res.Rows[0]["cleared_date"] == nil {
		t.Errorf("تاریخ وصول صادره در گزارش: %+v", res.Rows)
	}
	// ── وصول هم‌زمان یک چک ← فقط یکی ──
	c5 := rc("205")
	var wg sync.WaitGroup
	var mu sync.Mutex
	okN := 0
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := ops.Operate(e.ctx, e.tn, e.user, "received", c5, treasury.OpCollect, &treasury.OpInput{CashAccountID: &e.bank.ID})
			mu.Lock()
			if err == nil {
				okN++
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if okN != 1 {
		t.Errorf("وصول هم‌زمان: %d موفق", okN)
	}
}

func TestInternalTransfers(t *testing.T) {
	e := setup(t)
	trf := treasury.NewTransfers(e.db, posting.NewEngine(accrepo.NewPostingRepo(e.db)))
	mk := func(src, dst *treasury.CashAccount, amount, fee int64) (*treasury.Transfer, error) {
		return trf.Create(e.ctx, e.tn, e.user, &treasury.TransferInput{Date: "2026-07-03", SourceAccountID: src.ID, DestAccountID: dst.ID, Amount: d(amount), Fee: d(fee), Reference: "R1"})
	}
	bank2, _ := e.acc.Create(e.ctx, e.tn, e.user, &treasury.AccountInput{Kind: treasury.KindBank, Title: "بانک ملی"})
	// بانک ← بانک با کارمزد: مقصد ۱۰۰، مبدأ ۱۰۱، کارمزد ۱ به هزینه
	t1, err := mk(e.bank, bank2, 100000, 1000)
	if err != nil {
		t.Fatal(code(err))
	}
	if _, jl := e.journal(*t1.JournalVoucherID); len(jl) != 3 || !has(jl, "10101", bank2.DetailID, 100000, 0) || !has(jl, "10101", e.bank.DetailID, 0, 101000) {
		t.Errorf("بانک به بانک: %+v", jl)
	}
	// بانک ← صندوق بی‌کارمزد (ردیف کارمزد صفر ساخته نمی‌شود)، صندوق ← تنخواه، تنخواه ← بانک
	for _, c := range []struct {
		src, dst *treasury.CashAccount
		in, out  string
	}{{e.bank, e.cashA, "10102", "10101"}, {e.cashA, e.petty, "10103", "10102"}, {e.petty, e.bank, "10101", "10103"}} {
		x, err := mk(c.src, c.dst, 500, 0)
		if err != nil {
			t.Fatal(code(err))
		}
		if _, jl := e.journal(*x.JournalVoucherID); len(jl) != 2 || !has(jl, c.in, c.dst.DetailID, 500, 0) || !has(jl, c.out, c.src.DetailID, 0, 500) {
			t.Errorf("%s ← %s: %+v", c.dst.Title, c.src.Title, jl)
		}
	}
	if _, err := mk(e.bank, e.bank, 1, 0); code(err) != "TRANSFER_SAME_ACCOUNT" {
		t.Errorf("مبدأ = مقصد: %v", code(err))
	}
	if _, err := mk(e.bank, bank2, 0, 0); code(err) != "TRANSFER_AMOUNT_INVALID" {
		t.Errorf("مبلغ صفر: %v", code(err))
	}
	// ابطال ← سند باطل؛ گزارش: فیلتر مبدأ و جمع فقط ثبت‌شده‌ها
	if _, err := trf.Cancel(e.ctx, e.tn, e.user, t1.ID, "اشتباه"); err != nil {
		t.Fatal(code(err))
	}
	if st, _ := e.journal(*t1.JournalVoucherID); st != "voided" {
		t.Errorf("ابطال انتقال: %s", st)
	}
	rep := treasury.NewReports(e.db, detailactivity.NewReader(e.db))
	res, _ := rep.Tabular(e.ctx, e.tn, "transfers", url.Values{"source_account_id": {e.bank.ID.String()}})
	if res.Total != 2 || res.Totals["amount"] != "500" {
		t.Errorf("گزارش انتقال: total=%d %v", res.Total, res.Totals)
	}
}

type fakeSMS struct {
	fail bool
	sent []string
}

func (f *fakeSMS) SendSMS(_ context.Context, _, _ uuid.UUID, mobile, text, _ string) error {
	if f.fail {
		return errors.New("provider down")
	}
	f.sent = append(f.sent, mobile+"|"+text)
	return nil
}

func TestDueReminders(t *testing.T) {
	e := setup(t)
	_, _ = e.db.Exec(e.ctx, `UPDATE parties SET mobile = '09120000001', send_activity_sms = TRUE WHERE id = $1`, e.p1)
	_, _ = e.db.Exec(e.ctx, `UPDATE parties SET mobile = '09120000002', send_activity_sms = FALSE WHERE id = $1`, e.p2)
	mk := func(party uuid.UUID, n, phone string) uuid.UUID {
		l := chequeIn(n, 1250000)
		l.Cheque.Phone, l.Cheque.DueDate = phone, treasury.TodayForTest()
		v, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-01", PartyID: party, Lines: []treasury.LineInput{l}})
		if err != nil {
			t.Fatal(code(err))
		}
		return *v.Lines[0].ChequeID
	}
	a, b, c := mk(e.p1, "301", "09121111111"), mk(e.p1, "302", "bad"), mk(e.p2, "303", "")
	sms := &fakeSMS{}
	res, err := treasury.NewReminders(e.db, sms).SendDue(e.ctx, e.tn, e.user, []uuid.UUID{a, b, c})
	if err != nil {
		t.Fatal(code(err))
	}
	// a: شماره‌ی چک؛ b: شماره‌ی نامعتبر روی چک ← موبایل طرف حساب؛ c: پیام طرف حساب خاموش ← رد
	if res[0].Status != "sent" || res[0].Recipient != "09121111111" || res[1].Status != "sent" || res[1].Recipient != "09120000001" ||
		res[2].Status != "skipped" || len(sms.sent) != 2 {
		t.Fatalf("یادآوری: %+v", res)
	}
	var events int
	_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM treasury_cheque_events WHERE cheque_id = $1 AND event = 'reminder' AND reason = 'sent'`, a).Scan(&events)
	if events != 1 {
		t.Errorf("ثبت در تاریخچه‌ی چک: %d", events)
	}
	// شکست سرویس‌دهنده: نتیجه «ناموفق»، وضعیت و سند چک دست نمی‌خورد
	res, _ = treasury.NewReminders(e.db, &fakeSMS{fail: true}).SendDue(e.ctx, e.tn, e.user, []uuid.UUID{a})
	if res[0].Status != "failed" {
		t.Errorf("شکست ارسال: %+v", res)
	}
	if s, _ := e.chequeStatus(a); s != treasury.ChqOnHand {
		t.Errorf("وضعیت چک پس از شکست پیامک: %s", s)
	}
}
