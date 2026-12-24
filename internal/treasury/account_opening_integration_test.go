package treasury_test

import (
	"testing"
	"time"

	"github.com/saas-accounting/backend/internal/treasury"
	"github.com/shopspring/decimal"
)

func TestAccountOpeningBalance(t *testing.T) {
	e := setup(t)
	if _, err := e.db.Exec(e.ctx, `UPDATE fiscal_years SET start_date = CURRENT_DATE - INTERVAL '1 year', end_date = CURRENT_DATE + INTERVAL '1 year' WHERE tenant_id = $1`, e.tn); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind treasury.AccountKind
		moen string
	}{{treasury.KindBank, "10101"}, {treasury.KindCash, "10102"}, {treasury.KindPetty, "10103"}} {
		t.Run(string(tc.kind), func(t *testing.T) {
			a, err := e.acc.Create(e.ctx, e.tn, e.user, &treasury.AccountInput{Kind: tc.kind, Title: "حساب با موجودی اولیه", OpeningBalance: d(125000)})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			if !a.Balance.Equal(d(125000)) || !a.OpeningBalance.Equal(a.Balance) || a.OpeningVoucherID == nil {
				t.Fatalf("opening balance not reflected in ledger: %+v", a)
			}
			status, lines := e.journal(*a.OpeningVoucherID)
			if status != "temp" || len(lines) != 2 || !has(lines, tc.moen, a.DetailID, 125000, 0) {
				t.Fatalf("opening journal: %s %+v", status, lines)
			}
			var offset bool
			for _, l := range lines {
				if l.Code == "80901" && l.Tafs == nil && l.Debit.IsZero() && l.Credit.Equal(d(125000)) {
					offset = true
				}
			}
			if !offset {
				t.Fatalf("missing opening offset: %+v", lines)
			}
			var source, sourceID string
			var date time.Time
			if err := e.db.QueryRow(e.ctx, `SELECT source_module, source_document_id, entry_date FROM journal_entries WHERE id = $1`, *a.OpeningVoucherID).Scan(&source, &sourceID, &date); err != nil {
				t.Fatal(err)
			}
			if source != treasury.SourceModule || sourceID != a.ID.String() || date.Format("2006-01-02") != time.Now().Format("2006-01-02") {
				t.Fatalf("wrong journal origin/date: %s %s %s", source, sourceID, date)
			}
			updated, err := e.acc.Update(e.ctx, e.tn, e.user, a.ID, &treasury.AccountInput{Kind: tc.kind, Title: "نام جدید", OpeningBalance: a.OpeningBalance})
			if err != nil || updated.OpeningVoucherID == nil || *updated.OpeningVoucherID != *a.OpeningVoucherID || !updated.Balance.Equal(a.Balance) {
				t.Fatalf("ordinary edit changed opening journal: %+v %v", updated, err)
			}
			_, err = e.acc.Update(e.ctx, e.tn, e.user, a.ID, &treasury.AccountInput{Kind: tc.kind, Title: a.Title, OpeningBalance: d(1)})
			if code(err) != "CASH_ACCOUNT_OPENING_IMMUTABLE" {
				t.Fatalf("opening edit accepted: %v", err)
			}
			if err := e.acc.Delete(e.ctx, e.tn, a.ID); code(err) != "CASH_ACCOUNT_IN_USE" {
				t.Fatalf("account with opening journal deleted: %v", err)
			}
			if _, err := e.acc.Get(e.ctx, e.tn, a.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
	if !e.cashA.Balance.IsZero() || !e.cashA.OpeningBalance.IsZero() || e.cashA.OpeningVoucherID != nil {
		t.Fatal("zero opening created a journal")
	}
	for _, amount := range []decimal.Decimal{d(-1), decimal.RequireFromString("0.001"), decimal.New(1, 18)} {
		_, err := e.acc.Create(e.ctx, e.tn, e.user, &treasury.AccountInput{Kind: treasury.KindCash, Title: "نامعتبر", OpeningBalance: amount})
		if code(err) != "CASH_ACCOUNT_OPENING_INVALID" {
			t.Fatalf("invalid opening %s accepted: %v", amount, err)
		}
	}
}

func TestAccountOpeningPostingFailureRollsBack(t *testing.T) {
	e := setup(t)
	if _, err := e.db.Exec(e.ctx, `UPDATE fiscal_years SET status = 'closed' WHERE tenant_id = $1`, e.tn); err != nil {
		t.Fatal(err)
	}
	var accountsBefore, detailsBefore int
	if err := e.db.QueryRow(e.ctx, `SELECT (SELECT count(*) FROM cash_accounts WHERE tenant_id = $1), (SELECT count(*) FROM tafsili_accounts WHERE tenant_id = $1)`, e.tn).Scan(&accountsBefore, &detailsBefore); err != nil {
		t.Fatal(err)
	}
	_, err := e.acc.Create(e.ctx, e.tn, e.user, &treasury.AccountInput{Kind: treasury.KindCash, Title: "نباید ثبت شود", OpeningBalance: d(100)})
	if err == nil {
		t.Fatal("opening posted without an open accounting period")
	}
	var accountsAfter, detailsAfter, journals int
	if err := e.db.QueryRow(e.ctx, `SELECT (SELECT count(*) FROM cash_accounts WHERE tenant_id = $1), (SELECT count(*) FROM tafsili_accounts WHERE tenant_id = $1), (SELECT count(*) FROM journal_entries WHERE tenant_id = $1)`, e.tn).Scan(&accountsAfter, &detailsAfter, &journals); err != nil {
		t.Fatal(err)
	}
	if accountsAfter != accountsBefore || detailsAfter != detailsBefore || journals != 0 {
		t.Fatalf("partial creation survived rollback: accounts %d/%d, details %d/%d, journals %d", accountsBefore, accountsAfter, detailsBefore, detailsAfter, journals)
	}
}
