package treasury_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasury"
	"github.com/shopspring/decimal"
)

type env struct {
	t            *testing.T
	ctx          context.Context
	db           *pgxpool.Pool
	acc          *treasury.Accounts
	v            *treasury.Vouchers
	tn, user     uuid.UUID
	p1, p2       uuid.UUID // طرف حساب‌ها
	p1Det, p2Det uuid.UUID
	cashA, cashB *treasury.CashAccount
	bank, petty  *treasury.CashAccount
}

func code(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err != nil {
		return "OTHER:" + err.Error()
	}
	return ""
}

func d(n int64) decimal.Decimal { return decimal.NewFromInt(n) }

func setup(t *testing.T) *env {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(db.Close)
	engine := posting.NewEngine(accrepo.NewPostingRepo(db))
	e := &env{t: t, ctx: ctx, db: db, acc: treasury.NewAccounts(db, posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(db)), detailactivity.NewReader(db), engine),
		v: treasury.NewVouchers(db, engine)}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('خزانه', $1, $2) RETURNING id`, "tr"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(new(uuid.UUID)))
	for i, p := range []*uuid.UUID{&e.p1, &e.p2} {
		det := []*uuid.UUID{&e.p1Det, &e.p2Det}[i]
		must(db.QueryRow(ctx, `INSERT INTO tafsili_accounts (tenant_id, type_id, code, name) VALUES ($1, 11, $2, $3) RETURNING id`, e.tn, []string{"1170001", "1170002"}[i], []string{"مشتری", "تأمین‌کننده"}[i]).Scan(det))
		must(db.QueryRow(ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id) VALUES ($1, $2, $3, 'buyer_seller', $4) RETURNING id`,
			e.tn, []string{"1", "2"}[i], []string{"مشتری", "تأمین‌کننده"}[i], *det).Scan(p))
	}
	mk := func(kind treasury.AccountKind, title string) *treasury.CashAccount {
		a, err := e.acc.Create(ctx, e.tn, e.user, &treasury.AccountInput{Kind: kind, Title: title})
		must(err)
		return a
	}
	e.cashA, e.cashB, e.bank, e.petty = mk(treasury.KindCash, "صندوق الف"), mk(treasury.KindCash, "صندوق ب"), mk(treasury.KindBank, "بانک ملت"), mk(treasury.KindPetty, "تنخواه")
	return e
}

type jline struct {
	Code   string
	Tafs   *uuid.UUID
	Debit  decimal.Decimal
	Credit decimal.Decimal
}

// journal — ردیف‌های سند (کد معین، تفصیلی، بدهکار، بستانکار) به ترتیب
func (e *env) journal(id uuid.UUID) (string, []jline) {
	var status string
	_ = e.db.QueryRow(e.ctx, `SELECT status FROM journal_entries WHERE id = $1`, id).Scan(&status)
	rows, err := e.db.Query(e.ctx, `SELECT a.code, t.tafsili_id, l.debit, l.credit FROM journal_lines l JOIN ledger_accounts a ON a.id = l.account_id
	                                LEFT JOIN journal_line_tafsilis t ON t.line_id = l.id WHERE l.entry_id = $1 ORDER BY l.line_no`, id)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []jline
	for rows.Next() {
		var l jline
		_ = rows.Scan(&l.Code, &l.Tafs, &l.Debit, &l.Credit)
		out = append(out, l)
	}
	return status, out
}

func has(lines []jline, code string, tafs uuid.UUID, debit, credit int64) bool {
	for _, l := range lines {
		if l.Code == code && l.Tafs != nil && *l.Tafs == tafs && l.Debit.Equal(d(debit)) && l.Credit.Equal(d(credit)) {
			return true
		}
	}
	return false
}

func TestEditReceiptKeepsNumberAndRepostsAtomically(t *testing.T) {
	e := setup(t)
	original, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{
		Date: "2026-07-01", PartyID: e.p1, Lines: []treasury.LineInput{
			{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(100)},
			chequeIn("908001", 200),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	oldCheque := *original.Lines[1].ChequeID
	updated, err := e.v.Update(e.ctx, e.tn, e.user, treasury.Receipt, original.ID, &treasury.VoucherInput{
		Version: original.Version, Date: "2026-07-02", PartyID: e.p2, Description: "اصلاح قبض",
		Lines: []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashB.ID, Amount: d(150)}},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.ID != original.ID || updated.Number != original.Number || updated.Version != original.Version+1 || !updated.Total.Equal(d(150)) || len(updated.Lines) != 1 {
		t.Fatalf("updated voucher: %+v", updated)
	}
	if updated.JournalVoucherID == nil || *updated.JournalVoucherID != *original.JournalVoucherID {
		t.Fatal("journal identity changed")
	}
	if status, _ := e.chequeStatus(oldCheque); status != treasury.ChqCancelled {
		t.Fatalf("old cheque: %s", status)
	}
	if status, lines := e.journal(*updated.JournalVoucherID); status != "temp" || !has(lines, "10102", e.cashB.DetailID, 150, 0) || !has(lines, "10301", e.p2Det, 0, 150) {
		t.Fatalf("journal after edit: %s %+v", status, lines)
	}
	if _, err := e.v.Update(e.ctx, e.tn, e.user, treasury.Receipt, original.ID, &treasury.VoucherInput{
		Version: original.Version, Date: "2026-07-02", PartyID: e.p2,
		Lines: []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashB.ID, Amount: d(999)}},
	}); code(err) != "VOUCHER_VERSION_CONFLICT" {
		t.Fatalf("stale update: %v", err)
	}
	if _, err := e.v.Update(e.ctx, e.tn, e.user, treasury.Receipt, original.ID, &treasury.VoucherInput{
		Version: updated.Version, Date: "2026-07-02", PartyID: e.p2,
		Lines: []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.bank.ID, Amount: d(999)}},
	}); code(err) != "CASH_ACCOUNT_KIND_MISMATCH" {
		t.Fatalf("invalid update: %v", err)
	}
	after, err := e.v.Get(e.ctx, e.tn, treasury.Receipt, original.ID)
	if err != nil || after.Version != updated.Version || !after.Total.Equal(d(150)) {
		t.Fatalf("rollback: %+v %v", after, err)
	}
}

func TestEditPaymentReusesSpentChequeAndReissuesCheque(t *testing.T) {
	e := setup(t)
	receipt, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{
		Date: "2026-07-01", PartyID: e.p1, Lines: []treasury.LineInput{chequeIn("908002", 200)},
	})
	if err != nil {
		t.Fatal(err)
	}
	spentID := *receipt.Lines[0].ChequeID
	payment, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Payment, &treasury.VoucherInput{
		Date: "2026-07-02", PartyID: e.p2, Lines: []treasury.LineInput{
			{Method: treasury.MChequeSpend, ChequeID: &spentID, Amount: d(200)},
			{Method: treasury.MChequeOut, CashAccountID: &e.bank.ID, Amount: d(100), Cheque: &treasury.ChequeInput{Number: "908003", DueDate: "2026-09-01"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	oldIssued := *payment.Lines[1].ChequeID
	updated, err := e.v.Update(e.ctx, e.tn, e.user, treasury.Payment, payment.ID, &treasury.VoucherInput{
		Version: payment.Version, Date: "2026-07-03", PartyID: e.p2, Lines: []treasury.LineInput{
			{Method: treasury.MChequeSpend, ChequeID: &spentID, Amount: d(200)},
			{Method: treasury.MChequeOut, CashAccountID: &e.bank.ID, Amount: d(150), Cheque: &treasury.ChequeInput{Number: "908003", DueDate: "2026-09-02"}},
		},
	})
	if err != nil {
		t.Fatalf("payment edit: %v", err)
	}
	if !updated.Total.Equal(d(350)) || updated.Lines[0].ChequeID == nil || *updated.Lines[0].ChequeID != spentID || updated.Lines[1].ChequeID == nil || *updated.Lines[1].ChequeID == oldIssued {
		t.Fatalf("updated payment: %+v", updated)
	}
	if status, _ := e.chequeStatus(oldIssued); status != treasury.ChqCancelled {
		t.Fatalf("old issued cheque: %s", status)
	}
	if status, _ := e.chequeStatus(spentID); status != treasury.ChqSpent {
		t.Fatalf("spent cheque: %s", status)
	}
	if status, _ := e.chequeStatus(*updated.Lines[1].ChequeID); status != treasury.ChqIssued {
		t.Fatalf("new issued cheque: %s", status)
	}
}

func chequeIn(n string, amount int64) treasury.LineInput {
	return treasury.LineInput{Method: treasury.MChequeIn, Amount: d(amount), Cheque: &treasury.ChequeInput{Number: n, DueDate: "2026-09-01", BankName: "ملی"}}
}

func (e *env) chequeStatus(id uuid.UUID) (status string, events int) {
	_ = e.db.QueryRow(e.ctx, `SELECT status, (SELECT count(*) FROM treasury_cheque_events WHERE cheque_id = c.id) FROM treasury_cheques c WHERE id = $1`, id).Scan(&status, &events)
	return
}

func TestReceiptPaymentChequesAndCancel(t *testing.T) {
	e := setup(t)
	// ── دریافت ترکیبی: دو صندوق، کارت‌خوان، چک ← یک سند با تفصیلی هر حساب ──
	rcpt, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-01", PartyID: e.p1, Lines: []treasury.LineInput{
		{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(1000)},
		{Method: treasury.MCash, CashAccountID: &e.cashB.ID, Amount: d(500)},
		{Method: treasury.MPOS, CashAccountID: &e.bank.ID, Amount: d(2000), Reference: "123456"},
		chequeIn("111", 3000),
	}})
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			t.Fatalf("قبض دریافت: %v — %v", code(err), errors.Unwrap(ae))
		}
		t.Fatalf("قبض دریافت: %v", code(err))
	}
	_, jl := e.journal(*rcpt.JournalVoucherID)
	if len(jl) != 5 || !has(jl, "10102", e.cashA.DetailID, 1000, 0) || !has(jl, "10102", e.cashB.DetailID, 500, 0) ||
		!has(jl, "10101", e.bank.DetailID, 2000, 0) || !has(jl, "10302", e.p1Det, 3000, 0) || !has(jl, "10301", e.p1Det, 0, 6500) {
		t.Fatalf("سند دریافت: %+v", jl)
	}
	chq := *rcpt.Lines[3].ChequeID
	if s, n := e.chequeStatus(chq); s != treasury.ChqOnHand || n != 1 {
		t.Errorf("چک دریافتی: %s، رویداد %d", s, n)
	}
	// مانده از Accounting
	if a, _ := e.acc.Get(e.ctx, e.tn, e.cashA.ID); !a.Balance.Equal(d(1000)) {
		t.Errorf("مانده‌ی صندوق الف: %s", a.Balance)
	}
	// ── روش/حساب ناسازگار رد ──
	if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-01", PartyID: e.p1,
		Lines: []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.bank.ID, Amount: d(1)}}}); code(err) != "CASH_ACCOUNT_KIND_MISMATCH" {
		t.Errorf("نقد به حساب بانکی: %v", code(err))
	}
	// ── پرداخت: بانک + خرج چک + صدور چک ──
	pay, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Payment, &treasury.VoucherInput{Date: "2026-07-02", PartyID: e.p2, Lines: []treasury.LineInput{
		{Method: treasury.MBank, CashAccountID: &e.bank.ID, Amount: d(1000)},
		{Method: treasury.MChequeSpend, ChequeID: &chq, Amount: d(3000)},
		{Method: treasury.MChequeOut, CashAccountID: &e.bank.ID, Amount: d(2000), Cheque: &treasury.ChequeInput{Number: "900001", DueDate: "2026-10-01"}},
	}})
	if err != nil {
		t.Fatalf("قبض پرداخت: %v", code(err))
	}
	_, jl = e.journal(*pay.JournalVoucherID)
	if len(jl) != 4 || !has(jl, "30101", e.p2Det, 6000, 0) || !has(jl, "10101", e.bank.DetailID, 0, 1000) ||
		!has(jl, "10302", e.p1Det, 0, 3000) || !has(jl, "30102", e.p2Det, 0, 2000) {
		t.Fatalf("سند پرداخت (خرج چک به تفصیلی صادرکننده): %+v", jl)
	}
	if s, n := e.chequeStatus(chq); s != treasury.ChqSpent || n != 2 {
		t.Errorf("چک خرج‌شده: %s، رویداد %d", s, n)
	}
	issued := *pay.Lines[2].ChequeID
	// خرج دوباره و خرج به صادرکننده‌ی خودش رد
	if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Payment, &treasury.VoucherInput{Date: "2026-07-02", PartyID: e.p2,
		Lines: []treasury.LineInput{{Method: treasury.MChequeSpend, ChequeID: &chq, Amount: d(3000)}}}); code(err) != "CHEQUE_NOT_SPENDABLE" {
		t.Errorf("خرج دوباره: %v", code(err))
	}
	// چک تکراری صادره (همان شماره از همان حساب) رد
	if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Payment, &treasury.VoucherInput{Date: "2026-07-02", PartyID: e.p2, Lines: []treasury.LineInput{
		{Method: treasury.MChequeOut, CashAccountID: &e.bank.ID, Amount: d(5), Cheque: &treasury.ChequeInput{Number: "900001", DueDate: "2026-10-01"}}}}); code(err) != "CHEQUE_NUMBER_DUPLICATE" {
		t.Errorf("چک تکراری: %v", code(err))
	}
	// ── ابطال دریافتی که چکش خرج شده ← رد ──
	if _, err := e.v.Cancel(e.ctx, e.tn, e.user, treasury.Receipt, rcpt.ID, "اشتباه"); code(err) != "CHEQUE_HAS_OPERATIONS" {
		t.Errorf("ابطال با چک خرج‌شده: %v", code(err))
	}
	// ── ابطال پرداخت (سند موقت ← باطل): چک خرج‌شده نزد صندوق، صادره ابطال ──
	if _, err := e.v.Cancel(e.ctx, e.tn, e.user, treasury.Payment, pay.ID, "اشتباه در مبلغ"); err != nil {
		t.Fatalf("ابطال پرداخت: %v", code(err))
	}
	if st, _ := e.journal(*pay.JournalVoucherID); st != "voided" {
		t.Errorf("سند موقت پرداخت باید باطل شود: %s", st)
	}
	if s, _ := e.chequeStatus(chq); s != treasury.ChqOnHand {
		t.Errorf("چک پس از ابطال پرداخت: %s", s)
	}
	if s, _ := e.chequeStatus(issued); s != treasury.ChqCancelled {
		t.Errorf("چک صادره پس از ابطال: %s", s)
	}
	// ── سند قطعی ← سند معکوس (سند اصلی دست نمی‌خورد) ──
	if _, err := e.db.Exec(e.ctx, `UPDATE journal_entries SET status = 'final', journal_number = 1, posted_at = NOW(), posted_by = $2 WHERE id = $1`, *rcpt.JournalVoucherID, e.user); err != nil {
		t.Fatal(err)
	}
	if _, err := e.v.Cancel(e.ctx, e.tn, e.user, treasury.Receipt, rcpt.ID, "برگشت"); err != nil {
		t.Fatalf("ابطال دریافت قطعی: %v", code(err))
	}
	if st, _ := e.journal(*rcpt.JournalVoucherID); st != "final" {
		t.Errorf("سند قطعی نباید تغییر کند: %s", st)
	}
	var rev uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM journal_entries WHERE source = 'reversal' AND source_ref = $1`, *rcpt.JournalVoucherID).Scan(&rev); err != nil {
		t.Fatalf("سند معکوس ثبت نشد: %v", err)
	}
	if _, rl := e.journal(rev); len(rl) != 5 || !has(rl, "10102", e.cashA.DetailID, 0, 1000) || !has(rl, "10301", e.p1Det, 6500, 0) {
		t.Errorf("سند معکوس (جابه‌جایی بدهکار/بستانکار با همان تفصیلی): %+v", rl)
	}
	if s, _ := e.chequeStatus(chq); s != treasury.ChqCancelled {
		t.Errorf("چک قبض ابطال‌شده: %s", s)
	}
	if a, _ := e.acc.Get(e.ctx, e.tn, e.cashA.ID); !a.Balance.IsZero() {
		t.Errorf("مانده‌ی صندوق پس از معکوس: %s", a.Balance)
	}
	if _, err := e.v.Cancel(e.ctx, e.tn, e.user, treasury.Receipt, rcpt.ID, "دوباره"); code(err) != "VOUCHER_ALREADY_CANCELLED" {
		t.Errorf("ابطال دوباره: %v", code(err))
	}
}

func TestSpendConcurrencyAndIdempotency(t *testing.T) {
	e := setup(t)
	rcpt, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-01", PartyID: e.p1, Lines: []treasury.LineInput{chequeIn("222", 700)}})
	if err != nil {
		t.Fatal(code(err))
	}
	chq := *rcpt.Lines[0].ChequeID
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Payment, &treasury.VoucherInput{Date: "2026-07-02", PartyID: e.p2,
				Lines: []treasury.LineInput{{Method: treasury.MChequeSpend, ChequeID: &chq, Amount: d(700)}}})
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				ok++
			} else if code(err) != "CHEQUE_NOT_SPENDABLE" {
				t.Errorf("خطای غیرمنتظره: %v", code(err))
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Errorf("خرج هم‌زمان یک چک: موفق=%d", ok)
	}
	// درخواست تکراری ← همان قبض
	req := uuid.New()
	in := &treasury.VoucherInput{ClientRequestID: &req, Date: "2026-07-03", PartyID: e.p1, Lines: []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(10)}}}
	a, _ := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, in)
	b, _ := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, in)
	if a == nil || b == nil || a.ID != b.ID {
		t.Error("درخواست تکراری باید همان قبض را برگرداند")
	}
	// حساب با گردش حذف نمی‌شود
	if err := e.acc.Delete(e.ctx, e.tn, e.cashA.ID); code(err) != "CASH_ACCOUNT_IN_USE" {
		t.Errorf("حذف حساب با گردش: %v", code(err))
	}
	if err := e.acc.Delete(e.ctx, e.tn, e.petty.ID); err != nil {
		t.Errorf("حذف حساب بی‌گردش: %v", code(err))
	}
}

func (e *env) storeInvoice(kind string, party uuid.UUID, amount int64, number int64) uuid.UUID {
	e.t.Helper()
	var fy, id uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM fiscal_years WHERE tenant_id = $1 LIMIT 1`, e.tn).Scan(&fy); err != nil {
		e.t.Fatal(err)
	}
	table := "sale_invoices"
	if kind == "purchase" {
		table = "purchase_invoices"
	}
	query := `INSERT INTO ` + table + ` (tenant_id, fiscal_year_id, invoice_number, invoice_date, party_id, settlement_type, final_amount)
		VALUES ($1,$2,$3,'2026-07-01',$4,'credit',$5) RETURNING id`
	if err := e.db.QueryRow(e.ctx, query, e.tn, fy, number, party, d(amount)).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestInvoiceAllocationsPartialReturnCancelAndConcurrency(t *testing.T) {
	e := setup(t)
	saleID := e.storeInvoice("sale", e.p1, 1000, 101)
	var fy uuid.UUID
	if err := e.db.QueryRow(e.ctx, `SELECT id FROM fiscal_years WHERE tenant_id = $1 LIMIT 1`, e.tn).Scan(&fy); err != nil {
		t.Fatal(err)
	}
	// برگشت ۲۰۰ ریالی، سقف قابل دریافت را به ۸۰۰ می رساند.
	if _, err := e.db.Exec(e.ctx, `INSERT INTO sale_returns
		(tenant_id, fiscal_year_id, return_number, return_date, original_invoice_id, party_id, final_amount)
		VALUES ($1,$2,1,'2026-07-02',$3,$4,200)`, e.tn, fy, saleID, e.p1); err != nil {
		t.Fatal(err)
	}
	first, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-03", PartyID: e.p1,
		Lines:       []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(300)}},
		Allocations: []treasury.AllocationInput{{InvoiceID: saleID, Amount: d(300)}}})
	if err != nil {
		t.Fatalf("تخصیص جزئی: %s", code(err))
	}
	if len(first.Allocations) != 1 || first.Allocations[0].InvoiceID != saleID || !first.Allocations[0].Amount.Equal(d(300)) {
		t.Fatalf("تخصیص خوانده شده: %+v", first.Allocations)
	}
	if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-03", PartyID: e.p2,
		Lines:       []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(1)}},
		Allocations: []treasury.AllocationInput{{InvoiceID: saleID, Amount: d(1)}}}); code(err) != "VOUCHER_ALLOCATION_PARTY_MISMATCH" {
		t.Fatalf("طرف حساب ناسازگار: %s", code(err))
	}
	if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-03", PartyID: e.p1,
		Lines:       []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(501)}},
		Allocations: []treasury.AllocationInput{{InvoiceID: saleID, Amount: d(501)}}}); code(err) != "VOUCHER_ALLOCATION_EXCEEDS_OUTSTANDING" {
		t.Fatalf("بیش از مانده: %s", code(err))
	}

	// دو دریافت هم زمان برای مانده ۵۰۰: قفل فاکتور فقط یکی را عبور می دهد.
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, rejected := 0, 0
	var winner *treasury.Voucher
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-03", PartyID: e.p1,
				Lines:       []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(500)}},
				Allocations: []treasury.AllocationInput{{InvoiceID: saleID, Amount: d(500)}}})
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				ok++
				winner = v
			} else if code(err) == "VOUCHER_ALLOCATION_EXCEEDS_OUTSTANDING" {
				rejected++
			} else {
				t.Errorf("خطای رقابت: %s", code(err))
			}
		}()
	}
	wg.Wait()
	if ok != 1 || rejected != 1 || winner == nil {
		t.Fatalf("نتیجه رقابت: موفق=%d رد=%d", ok, rejected)
	}
	if _, err := e.v.Cancel(e.ctx, e.tn, e.user, treasury.Receipt, winner.ID, "آزمون آزادسازی مانده"); err != nil {
		t.Fatal(err)
	}
	var posted decimal.Decimal
	if err := e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(a.amount),0) FROM treasury_invoice_allocations a
		JOIN treasury_vouchers v ON v.id=a.voucher_id WHERE a.sale_invoice_id=$1 AND v.status='posted'`, saleID).Scan(&posted); err != nil {
		t.Fatal(err)
	}
	if !posted.Equal(d(300)) {
		t.Fatalf("تخصیص موثر پس از ابطال: %s", posted)
	}
	requestID := uuid.New()
	ids := make([]uuid.UUID, 0, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{ClientRequestID: &requestID, Date: "2026-07-03", PartyID: e.p1,
				Lines:       []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(100)}},
				Allocations: []treasury.AllocationInput{{InvoiceID: saleID, Amount: d(100)}}})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Errorf("تکرار هم زمان: %s", code(err))
				return
			}
			ids = append(ids, v.ID)
		}()
	}
	wg.Wait()
	if len(ids) != 2 || ids[0] != ids[1] {
		t.Fatalf("تکرار هم زمان باید یک قبض برگرداند: %v", ids)
	}
	var allocationCount int
	if err := e.db.QueryRow(e.ctx, `SELECT count(*) FROM treasury_invoice_allocations WHERE voucher_id = $1`, ids[0]).Scan(&allocationCount); err != nil || allocationCount != 1 {
		t.Fatalf("تخصیص تکراری: count=%d err=%v", allocationCount, err)
	}

	// قبض پرداخت فقط به خرید نگاشت می شود.
	purchaseID := e.storeInvoice("purchase", e.p2, 700, 202)
	pay, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Payment, &treasury.VoucherInput{Date: "2026-07-04", PartyID: e.p2,
		Lines:       []treasury.LineInput{{Method: treasury.MBank, CashAccountID: &e.bank.ID, Amount: d(700)}},
		Allocations: []treasury.AllocationInput{{InvoiceID: purchaseID, Amount: d(700)}}})
	if err != nil || len(pay.Allocations) != 1 || pay.Allocations[0].InvoiceKind != "purchase" {
		t.Fatalf("تخصیص خرید: %s %+v", code(err), pay)
	}
}

func mustDate(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}
