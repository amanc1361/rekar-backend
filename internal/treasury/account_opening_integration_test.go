package treasury_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/treasury"
	"github.com/shopspring/decimal"
)

// Exercise the JSON/form API and then the same listing use case and DTO used
// by GET /accounting/journal, rather than only inspecting journal tables.
func TestAccountOpeningHTTPVisibleInAccounting(t *testing.T) {
	e := setup(t)
	var fiscalYearID uuid.UUID
	if err := e.db.QueryRow(e.ctx, `UPDATE fiscal_years SET start_date = CURRENT_DATE - INTERVAL '1 year', end_date = CURRENT_DATE + INTERVAL '1 year' WHERE tenant_id = $1 RETURNING id`, e.tn).Scan(&fiscalYearID); err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	pass := func(next http.Handler) http.Handler { return next }
	treasury.NewHandler(e.db, e.acc, e.v, nil).RegisterRoutes(router, pass, pass)
	ctx := contextkey.WithTenantID(contextkey.WithUserID(e.ctx, e.user), e.tn)
	ctx = contextkey.WithActiveModules(ctx, []string{"TREASURY"})
	ctx = contextkey.WithPermissions(ctx, []string{"treasury:account:manage", "treasury:read"})
	listing := journal.NewListUseCase(accrepo.NewJournalRepo(e.db))
	for _, kind := range []treasury.AccountKind{treasury.KindBank, treasury.KindCash, treasury.KindPetty} {
		t.Run(string(kind), func(t *testing.T) {
			title := "ثبت آزمایشی موجودی " + string(kind)
			body := fmt.Sprintf(`{"kind":%q,"title":%q,"opening_balance":"125000"}`, kind, title)
			r := httptest.NewRequest(http.MethodPost, "/treasury/accounts", strings.NewReader(body)).WithContext(ctx)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != http.StatusCreated {
				t.Fatalf("account registration: %d %s", w.Code, w.Body.String())
			}
			var response struct {
				Data treasury.CashAccount `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			account := response.Data
			if account.OpeningVoucherID == nil || !account.Balance.Equal(d(125000)) {
				t.Fatalf("registration did not return posted balance and journal: %+v", account)
			}
			entries, total, err := listing.Execute(ctx, e.tn, domain.JournalFilter{FiscalYearID: &fiscalYearID, SearchQuery: title}, 1, 25)
			if err != nil || total != 1 || len(entries) != 1 {
				t.Fatalf("opening missing from accounting list: total=%d entries=%d err=%v", total, len(entries), err)
			}
			entry := dto.ToJournalResponse(entries[0])
			if entry.ID != *account.OpeningVoucherID || entry.Status != "temp" || entry.Source != "auto" || entry.DocumentNumber < 1 || !entry.IsBalanced || entry.TotalDebit != "125000" || entry.TotalCredit != "125000" || entry.PostingSource == nil || entries[0].SourceDocumentID != account.ID.String() || entries[0].PostingDocumentTypeTitle != "موجودی ابتدای دوره حساب نقدی" {
				t.Fatalf("incorrect accounting entry: %+v", entry)
			}
			t.Logf("HTTP 201; accounting document #%d; status=%s; debit=%s; credit=%s; account balance=%s", entry.DocumentNumber, entry.Status, entry.TotalDebit, entry.TotalCredit, account.Balance)
		})
	}
}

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
