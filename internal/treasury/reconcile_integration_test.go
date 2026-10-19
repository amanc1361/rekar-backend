package treasury_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/treasury"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

const statementCSV = "\ufeffتاریخ,شرح,واریز,برداشت,مانده,شماره پیگیری,شناسه تراکنش\n" +
	"1405/04/14,حواله,\"2,000\",,2000,TR-1,T1\n" +
	"1405/04/16,کارتخوان,1500,,3500,,T2\n" +
	"1405/04/18,,900,,4400,A1,T3\n" +
	"1405/04/20,کارمزد بانک,,50,4350,,T4\n" +
	"1405/05/20,خارج از دوره,10,,4360,,T5\n"

func TestBankReconciliation(t *testing.T) {
	e := setup(t)
	recs := treasury.NewReconciliations(e.db, detailactivity.NewReader(e.db))
	rcv := func(date string, m treasury.Method, amount int64, ref string) {
		if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: date, PartyID: e.p1,
			Lines: []treasury.LineInput{{Method: m, CashAccountID: &e.bank.ID, Amount: d(amount), Reference: ref, Description: "مرجع " + ref}}}); err != nil {
			t.Fatal(code(err))
		}
	}
	rcv("2026-07-05", treasury.MTransfer, 2000, "TR-1")
	rcv("2026-07-06", treasury.MPOS, 1500, "")
	rcv("2026-07-08", treasury.MTransfer, 900, "A1")
	rcv("2026-07-09", treasury.MTransfer, 900, "B2")
	if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Payment, &treasury.VoucherInput{Date: "2026-07-07", PartyID: e.p2,
		Lines: []treasury.LineInput{{Method: treasury.MBank, CashAccountID: &e.bank.ID, Amount: d(700)}}}); err != nil {
		t.Fatal(code(err))
	}
	var journals int
	count := func() int {
		var n int
		_ = e.db.QueryRow(e.ctx, `SELECT count(*) FROM journal_entries WHERE tenant_id = $1`, e.tn).Scan(&n)
		return n
	}
	journals = count()

	rec, err := recs.Create(e.ctx, e.tn, e.user, &treasury.RecInput{CashAccountID: e.bank.ID, From: "2026-07-01", To: "2026-07-31"})
	if err != nil {
		t.Fatal(code(err))
	}
	if _, err := recs.Create(e.ctx, e.tn, e.user, &treasury.RecInput{CashAccountID: e.bank.ID, From: "2026-07-15", To: "2026-08-15"}); code(err) != "RECONCILIATION_OVERLAP" {
		t.Errorf("هم‌پوشانی: %v", code(err))
	}
	if _, err := recs.Create(e.ctx, e.tn, e.user, &treasury.RecInput{CashAccountID: e.cashA.ID, From: "2026-07-01", To: "2026-07-31"}); code(err) != "CASH_ACCOUNT_KIND_MISMATCH" {
		t.Errorf("تطبیق صندوق: %v", code(err))
	}
	// ── Import (CSV با تاریخ شمسی)؛ ردیف خارج از دوره کنار؛ Import دوباره تکراری نمی‌سازد ──
	rec, added, err := recs.Import(e.ctx, e.tn, e.user, rec.ID, "generic", "statement.csv", strings.NewReader(statementCSV))
	if err != nil || added != 4 || len(rec.Lines) != 4 {
		t.Fatalf("Import: %v added=%d", code(err), added)
	}
	if _, added, _ = recs.Import(e.ctx, e.tn, e.user, rec.ID, "generic", "statement.csv", strings.NewReader(statementCSV)); added != 0 {
		t.Errorf("Import دوباره: %d ردیف تازه", added)
	}
	// ── پیشنهاد: T1←TR-1، T2←کارت‌خوان (۱ روز اختلاف)، T3←A1 (شماره‌ی پیگیری بر تاریخ نزدیک‌تر B2 برتری دارد) ──
	rec, n, err := recs.Suggest(e.ctx, e.tn, e.user, rec.ID)
	if err != nil || n != 3 {
		t.Fatalf("پیشنهاد: %v n=%d", code(err), n)
	}
	byTxn := map[string]treasury.StatementLine{}
	for _, l := range rec.Lines {
		byTxn[l.BankTxnID] = l
	}
	if byTxn["T3"].Ledger == nil || byTxn["T3"].Ledger.Tracking != "A1" {
		t.Errorf("ترجیح شماره‌ی پیگیری: %+v", byTxn["T3"].Ledger)
	}
	if byTxn["T4"].Status != "unmatched" || len(rec.InternalOnly) != 2 {
		t.Errorf("بی‌معادل‌ها: T4=%s داخلی=%d", byTxn["T4"].Status, len(rec.InternalOnly))
	}
	// ── نهایی‌سازی با پیشنهاد تأییدنشده ← رد ──
	if _, err := recs.Finalize(e.ctx, e.tn, e.user, rec.ID); code(err) != "RECONCILIATION_PENDING_SUGGESTIONS" {
		t.Errorf("نهایی‌سازی با پیشنهاد باز: %v", code(err))
	}
	rec, _ = recs.Confirm(e.ctx, e.tn, e.user, rec.ID, nil)
	// ── تطبیق دستی با مغایرت: کارمزد ۵۰ با پرداخت ۷۰۰ ──
	var pay700 uuid.UUID
	for _, l := range rec.InternalOnly {
		if l.Amount.Equal(d(700)) {
			pay700 = l.ID
		}
	}
	rec, err = recs.Match(e.ctx, e.tn, e.user, rec.ID, byTxn["T4"].ID, pay700, "")
	if err != nil {
		t.Fatal(code(err))
	}
	for _, l := range rec.Lines {
		if l.BankTxnID == "T4" && (l.Status != "discrepancy" || !strings.Contains(l.MatchNote, "اختلاف مبلغ 650")) {
			t.Errorf("مغایرت: %+v", l)
		}
	}
	// همان ردیف دفتر برای ردیف دیگر ← رد
	if _, err := recs.Match(e.ctx, e.tn, e.user, rec.ID, byTxn["T1"].ID, pay700, ""); code(err) != "RECONCILIATION_LEDGER_LINE_USED" {
		t.Errorf("ردیف دفتر تکراری: %v", code(err))
	}
	// ── نهایی‌سازی: خلاصه؛ مانده‌ی دفتر ۴۶۰۰، صورتحساب ۴۳۵۰ ← اختلاف −۲۵۰ ──
	rec, err = recs.Finalize(e.ctx, e.tn, e.user, rec.ID)
	if err != nil {
		t.Fatal(code(err))
	}
	s := rec.Summary
	if rec.Status != "finalized" || s.Matched != 3 || s.Discrepancy != 1 || s.InternalUnmatched != 1 || !s.SystemBalance.Equal(d(4600)) ||
		s.Difference == nil || !s.Difference.Equal(decimal.NewFromInt(-250)) {
		t.Fatalf("خلاصه: %+v", s)
	}
	if _, err := recs.Unmatch(e.ctx, e.tn, e.user, rec.ID, byTxn["T1"].ID); code(err) != "RECONCILIATION_STATE_INVALID" {
		t.Errorf("تغییر تطبیق نهایی: %v", code(err))
	}
	// ── تطبیق هیچ سند حسابداری نمی‌سازد ──
	if c := count(); c != journals {
		t.Errorf("تطبیق سند ساخت: %d ← %d", journals, c)
	}
	// ── بازگشایی و ابطال با دلیل؛ جداسازی شرکت ──
	if rec, err = recs.Reopen(e.ctx, e.tn, e.user, rec.ID, "اصلاح"); err != nil || rec.Status != "open" {
		t.Errorf("بازگشایی: %v", code(err))
	}
	if _, err := recs.Get(e.ctx, uuid.New(), rec.ID); code(err) != "TREASURY_NOT_FOUND" {
		t.Errorf("شرکت دیگر: %v", code(err))
	}
	// ── گزارش Excel از مسیر ──
	h := treasury.NewHandler(e.db, e.acc, e.v, treasury.NewReports(e.db, detailactivity.NewReader(e.db)))
	h.SetReconciliations(recs)
	router := chi.NewRouter()
	h.RegisterRoutes(router, func(n http.Handler) http.Handler { return n }, func(n http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := contextkey.WithPermissions(contextkey.WithActiveModules(contextkey.WithTenantID(r.Context(), e.tn), []string{"TREASURY"}), []string{"treasury:report:read"})
			n.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/treasury/reports/reconciliation/"+rec.ID.String()+"?format=xlsx", nil))
	f, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if w.Code != 200 || err != nil {
		t.Fatalf("گزارش تطبیق: %d %v", w.Code, err)
	}
	rows, _ := f.GetRows("Sheet1")
	if len(rows) < 10 {
		t.Errorf("ردیف‌های گزارش تطبیق: %d", len(rows))
	}
	if rec, err = recs.Cancel(e.ctx, e.tn, e.user, rec.ID, "دوباره از نو"); err != nil || rec.Status != "cancelled" || len(rec.Events) < 8 {
		t.Errorf("ابطال/تاریخچه: %v %d", code(err), len(rec.Events))
	}
}
