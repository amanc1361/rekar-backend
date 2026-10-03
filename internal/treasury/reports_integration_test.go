package treasury_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/treasury"
	"github.com/xuri/excelize/v2"
)

func q(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return v
}

func TestReports(t *testing.T) {
	e := setup(t)
	rep := treasury.NewReports(e.db, detailactivity.NewReader(e.db))
	mk := func(kind treasury.VoucherKind, date string, party uuid.UUID, lines ...treasury.LineInput) *treasury.Voucher {
		v, err := e.v.Create(e.ctx, e.tn, e.user, kind, &treasury.VoucherInput{Date: date, PartyID: party, Lines: lines})
		if err != nil {
			t.Fatalf("قبض %s: %v", date, code(err))
		}
		return v
	}
	ch := func(n, due string, amount int64) treasury.LineInput {
		return treasury.LineInput{Method: treasury.MChequeIn, Amount: d(amount), Cheque: &treasury.ChequeInput{Number: n, DueDate: due, BankName: "ملی", DrawerName: "صادرکننده " + n}}
	}
	today := treasury.TodayForTest()
	// دوره‌ی تیر: دو قبض ساده و ترکیبی؛ خرداد: یک چک خارج از بازه
	mk(treasury.Receipt, "2026-06-15", e.p1, ch("100", "2026-08-01", 400))
	r1 := mk(treasury.Receipt, "2026-07-01", e.p1, treasury.LineInput{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(1000)})
	mk(treasury.Receipt, "2026-07-05", e.p1,
		treasury.LineInput{Method: treasury.MTransfer, CashAccountID: &e.bank.ID, Amount: d(2000), Reference: "TR-9"},
		ch("101", today, 3000), ch("102", "2026-01-01", 500))
	mk(treasury.Payment, "2026-07-06", e.p2, treasury.LineInput{Method: treasury.MChequeOut, CashAccountID: &e.bank.ID, Amount: d(700),
		Cheque: &treasury.ChequeInput{Number: "900", DueDate: today}})
	julyRcv := q("f.received_date.min", "2026-07-01", "f.received_date.max", "2026-07-31")

	// ── صورت چک‌های وارده: در بازه دو چک (۳۵۰۰)، چک خرداد بیرون ──
	res, err := rep.Tabular(e.ctx, e.tn, "cheques-received", julyRcv)
	if err != nil || res.Total != 2 || res.Totals["amount"] != "3500" {
		t.Fatalf("چک‌های وارده: %v total=%d %v", code(err), res.Total, res.Totals)
	}
	// ── صادره ──
	if res, _ = rep.Tabular(e.ctx, e.tn, "cheques-issued", q()); res.Total != 1 || res.Rows[0]["account_title"] != "بانک ملت" {
		t.Errorf("چک‌های صادره: %+v", res.Rows)
	}
	// ── سررسید امروز (دریافتی و صادره) و گذشته ──
	if res, _ = rep.Tabular(e.ctx, e.tn, "cheques-due", q("preset", "today")); res.Total != 2 || res.Totals["amount"] != "3700" || res.Rows[0]["days"] != int64(0) {
		t.Errorf("سررسید امروز: total=%d %v", res.Total, res.Totals)
	}
	// گذشته از سررسید: چک ۱۰۲ (دی ۱۴۰۴) و چک ۱۰۰ (مرداد ۱۴۰۵) — امروز پس از هر دو
	if res, _ = rep.Tabular(e.ctx, e.tn, "cheques-due", q("preset", "overdue", "direction", "received", "sort", "due_date")); res.Total != 2 || res.Rows[0]["cheque_number"] != "102" {
		t.Errorf("سررسید گذشته: %+v", res.Rows)
	}
	// ── حواله‌های بانکی وارده ──
	if res, _ = rep.Tabular(e.ctx, e.tn, "transfers-in", q()); res.Total != 1 || res.Rows[0]["reference"] != "TR-9" || res.Totals["amount"] != "2000" {
		t.Errorf("حواله‌ها: %+v", res.Rows)
	}
	// ── قبض‌های دریافت: جمع کل حتی با صفحه‌ی یک‌ردیفی، فیلتر روش و حساب ──
	all := q("f.voucher_date.min", "2026-07-01", "f.voucher_date.max", "2026-07-31", "page_size", "1")
	if res, _ = rep.Tabular(e.ctx, e.tn, "receipts", all); res.Total != 2 || len(res.Rows) != 1 || res.Totals["amount"] != "6500" {
		t.Errorf("قبض‌های دریافت: total=%d rows=%d %v", res.Total, len(res.Rows), res.Totals)
	}
	if res, _ = rep.Tabular(e.ctx, e.tn, "receipts", q("method", "cheque_in")); res.Total != 2 {
		t.Errorf("فیلتر روش چک: %d", res.Total)
	}
	if res, _ = rep.Tabular(e.ctx, e.tn, "receipts", q("account_id", e.cashA.ID.String())); res.Total != 1 || res.Rows[0]["voucher_number"] != r1.Number {
		t.Errorf("فیلتر صندوق: %+v", res.Rows)
	}
	if res, _ = rep.Tabular(e.ctx, e.tn, "receipts", q("party_id", e.p2.String())); res.Total != 0 {
		t.Errorf("فیلتر طرف حساب: %d", res.Total)
	}
	// ── گردش حساب نقدی (از دفتر): بانک ۲۰۰۰ دریافت، ۰ پیش از دوره ──
	tv, err := rep.CashAccountTurnover(e.ctx, e.tn, e.bank.ID, q("from", "2026-07-01", "to", "2026-07-31"))
	if err != nil || !tv.Opening.IsZero() || !tv.Closing.Equal(d(2000)) || tv.Total != 1 || treasury.OperationLabel(&tv.Rows[0]) != "قبض دریافت" {
		t.Fatalf("گردش بانک: %v %+v", code(err), tv)
	}
	// ── نقدینگی امروز و پیش از دریافت‌ها ──
	liq, _ := rep.Liquidity(e.ctx, e.tn, mustDate("2027-01-01"))
	if !liq.Totals[treasury.KindCash].Equal(d(1000)) || !liq.Totals[treasury.KindBank].Equal(d(2000)) || !liq.Total.Equal(d(3000)) {
		t.Errorf("نقدینگی: %+v", liq.Totals)
	}
	if liq, _ = rep.Liquidity(e.ctx, e.tn, mustDate("2026-06-30")); !liq.Total.IsZero() {
		t.Errorf("نقدینگی در تاریخ گذشته: %s", liq.Total)
	}
	// ── گردش حساب شخص (دفتر): چک دریافتی زیر تفصیلی همان شخص در چک‌های دریافتنی می‌نشیند، پس تا وصول
	// مانده‌ی خالص شخص را صفر نمی‌کند: خرداد (فقط چک) ← اول دوره صفر؛ تیر: بستانکار ۶۵۰۰، بدهکار (چک) ۳۵۰۰ ──
	pt, err := rep.PartyTurnover(e.ctx, e.tn, e.p1, q("from", "2026-07-01", "to", "2026-07-31"))
	if err != nil || !pt.Opening.IsZero() || !pt.TotalCredit.Equal(d(6500)) || !pt.TotalDebit.Equal(d(3500)) || !pt.Closing.Equal(d(-3000)) || pt.Subject["code"] != "1" {
		t.Fatalf("گردش شخص: %v اول=%s بستانکار=%s پایان=%s", code(err), pt.Opening, pt.TotalCredit, pt.Closing)
	}
	// هم‌قاعده با مانده‌ی طرف حساب در فرم‌ها (تا پایان همه‌ی ثبت‌ها)
	whole, _ := rep.PartyTurnover(e.ctx, e.tn, e.p1, q("from", "2020-01-01", "to", "2030-01-01"))
	bal, _ := detailactivity.NewReader(e.db).Balances(e.ctx, e.tn, []uuid.UUID{e.p1Det})
	if !whole.Closing.Equal(bal[e.p1Det]) {
		t.Errorf("ناسازگار با مانده‌ی فرم: %s ≠ %s", whole.Closing, bal[e.p1Det])
	}
	if pt, _ = rep.PartyTurnover(e.ctx, e.tn, e.p1, q("from", "2026-07-01", "to", "2026-07-31", "source_module", "STORE")); pt.Total != 0 {
		t.Errorf("فیلتر ماژول: %d", pt.Total)
	}
	// شخص یا حساب شرکت دیگر ← یافت نشد
	if _, err := rep.PartyTurnover(e.ctx, uuid.New(), e.p1, q("from", "2026-07-01", "to", "2026-07-31")); code(err) != "TREASURY_NOT_FOUND" {
		t.Errorf("جداسازی شرکت: %v", code(err))
	}

	// ── خروجی Excel از مسیر: همه‌ی ردیف‌ها (نه صفحه) با ردیف جمع ──
	h := treasury.NewHandler(e.db, e.acc, e.v, rep)
	router := chi.NewRouter()
	h.RegisterRoutes(router, func(n http.Handler) http.Handler { return n }, func(n http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := contextkey.WithActiveModules(contextkey.WithTenantID(r.Context(), e.tn), []string{"TREASURY"})
			ctx = contextkey.WithPermissions(ctx, []string{"treasury:report:read", "treasury:read"})
			n.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/treasury/reports/receipts?format=xlsx&page_size=1", nil))
	f, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if w.Code != 200 || err != nil {
		t.Fatalf("Excel: %d %v", w.Code, err)
	}
	rows, _ := f.GetRows("Sheet1")
	last := rows[len(rows)-1]
	if len(rows) < 8 || last[0] != "جمع (3 ردیف)" {
		t.Errorf("Excel باید همه‌ی ردیف‌ها و جمع را داشته باشد: %d سطر، آخر=%v", len(rows), last)
	}
	// JSON با فراداده‌ی صفحه‌بندی
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/treasury/reports/cheques-status?direction=received", nil))
	var body struct {
		Data struct {
			Rows   []map[string]any  `json:"rows"`
			Totals map[string]string `json:"totals"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != 200 || len(body.Data.Rows) != 3 || body.Data.Totals["amount"] != "3900" {
		t.Errorf("وضعیت چک‌ها: %d %s", w.Code, w.Body.String()[:200])
	}
	_ = context.Background
}
