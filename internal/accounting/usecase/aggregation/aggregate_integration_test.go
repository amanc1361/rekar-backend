package aggregation_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/accounting/usecase/aggregation"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type fixture struct {
	ctx              context.Context
	db               *pgxpool.Pool
	tenant, fy, user uuid.UUID
	accounts         []uuid.UUID
	journals         domain.JournalRepository
	agg              domain.AggregationRepository
	uc               *aggregation.AggregateUseCase
}

func setup(t *testing.T) *fixture {
	t.Helper()
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB not configured")
	}
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	e := &fixture{ctx: context.Background(), db: db}
	if err := db.QueryRow(e.ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(e.ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('ادغام',$1,$2) RETURNING id`, "agg"+uuid.NewString()[:8], e.user).Scan(&e.tenant); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(e.ctx, `INSERT INTO fiscal_years(tenant_id,name,start_date,end_date) VALUES($1,'ادغام','2026-01-01','2026-12-31') RETURNING id`, e.tenant).Scan(&e.fy); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(e.ctx, `SELECT id FROM ledger_accounts WHERE tenant_id=$1 AND is_postable ORDER BY code LIMIT 2`, e.tenant)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		e.accounts = append(e.accounts, id)
	}
	rows.Close()
	if len(e.accounts) != 2 {
		t.Fatal("missing account fixtures")
	}
	e.journals = repository.NewJournalRepo(db)
	e.agg = repository.NewAggregationRepo(db)
	e.uc = aggregation.NewAggregateUseCase(e.journals, e.agg, repository.NewAccountRepo(db), repository.NewFiscalYearRepo(db), repository.NewAuditLogRepo(db))
	return e
}
func (e *fixture) entry(t *testing.T, status domain.JournalStatus, reverse bool) *domain.JournalEntry {
	t.Helper()
	a, b := e.accounts[0], e.accounts[1]
	if reverse {
		a, b = b, a
	}
	p, err := e.journals.Create(e.ctx, &domain.CreateJournalInput{TenantID: e.tenant, FiscalYearID: e.fy, EntryDate: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), Description: "شرح اصلی", ReferenceNumber: "عطف اصلی", Source: domain.SourceManual, Lines: []domain.CreateLineInput{
		{AccountID: a, Debit: decimal.NewFromInt(100), Description: "بدهکار اصلی"},
		{AccountID: b, Credit: decimal.NewFromInt(100), Description: "بستانکار اصلی"},
	}}, e.user)
	if err != nil {
		t.Fatal(err)
	}
	if status == domain.StatusTemp || status == domain.StatusFinal {
		if err := e.journals.PromoteToTemp(e.ctx, e.tenant, p.ID, e.user); err != nil {
			t.Fatal(err)
		}
	}
	if status == domain.StatusFinal {
		if err := e.journals.PostFinal(e.ctx, e.tenant, p.ID, e.user); err != nil {
			t.Fatal(err)
		}
	}
	p, err = e.journals.GetByID(e.ctx, e.tenant, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func (e *fixture) merge(ids ...uuid.UUID) (*aggregation.AggregateResult, error) {
	return e.uc.Execute(e.ctx, &domain.AggregateEntriesInput{TenantID: e.tenant, FiscalYearID: e.fy, EntryIDs: ids, Description: "ادغام آزمایشی", Period: domain.AggDaily}, e.user)
}
func (e *fixture) active(t *testing.T) (int, string) {
	t.Helper()
	var n int
	var debit string
	if err := e.db.QueryRow(e.ctx, `SELECT count(*),coalesce(sum(total_debit),0)::text FROM journal_entries WHERE tenant_id=$1 AND deleted_at IS NULL`, e.tenant).Scan(&n, &debit); err != nil {
		t.Fatal(err)
	}
	return n, debit
}
func TestReplacementAndUndo(t *testing.T) {
	for _, status := range []domain.JournalStatus{domain.StatusDraft, domain.StatusTemp, domain.StatusFinal} {
		t.Run(string(status), func(t *testing.T) {
			e := setup(t)
			a, b := e.entry(t, status, false), e.entry(t, status, true)
			beforeReports := e.reportTotals(t)
			result, err := e.merge(a.ID, b.ID)
			if err != nil {
				t.Fatal(err)
			}
			summary := result.AggregateEntry
			if got := e.reportTotals(t); got != beforeReports {
				t.Fatalf("report changed: %s -> %s", beforeReports, got)
			}
			if summary.Status != status || result.SourceCount != 2 || !summary.TotalDebit.Equal(decimal.NewFromInt(200)) || len(summary.Lines) != 4 {
				t.Fatalf("summary=%+v", summary)
			}
			if n, d := e.active(t); n != 1 || d != "200.0000" {
				t.Fatalf("active=%d sum=%s", n, d)
			}
			hidden, err := e.journals.GetByID(e.ctx, e.tenant, a.ID)
			if err != nil || hidden.MergedIntoEntryID == nil || *hidden.MergedIntoEntryID != summary.ID || hidden.DeletedAt == nil {
				t.Fatalf("source=%+v err=%v", hidden, err)
			}
			if err := e.journals.Restore(e.ctx, e.tenant, a.ID, e.user); err == nil {
				t.Fatal("standalone restore allowed")
			}
			if err := e.journals.SoftDelete(e.ctx, e.tenant, summary.ID, e.user, "حذف مستقل"); err == nil {
				t.Fatal("standalone summary delete allowed")
			}
			restored, err := e.uc.Undo(e.ctx, e.tenant, summary.ID, e.user)
			if err != nil || restored != 2 {
				t.Fatalf("undo=%d err=%v", restored, err)
			}
			if n, d := e.active(t); n != 2 || d != "200.0000" {
				t.Fatalf("after undo active=%d sum=%s", n, d)
			}
			if got := e.reportTotals(t); got != beforeReports {
				t.Fatalf("report changed after undo: %s -> %s", beforeReports, got)
			}
			original, err := e.journals.GetByID(e.ctx, e.tenant, a.ID)
			if err != nil || original.DeletedAt != nil || original.Status != a.Status || original.DocumentNumber != a.DocumentNumber || original.ReferenceNumber != a.ReferenceNumber || original.Lines[0].ID != a.Lines[0].ID || original.Lines[0].Description != a.Lines[0].Description {
				t.Fatalf("original changed: %+v %v", original, err)
			}
			if _, err := e.uc.Undo(e.ctx, e.tenant, summary.ID, e.user); err == nil {
				t.Fatal("undo allowed twice")
			}
			if err := e.journals.Restore(e.ctx, e.tenant, summary.ID, e.user); err == nil {
				t.Fatal("restored retired summary")
			}
			if _, err := e.merge(a.ID, b.ID); err != nil {
				t.Fatalf("cannot merge restored sources: %v", err)
			}
		})
	}
}
func TestMergeFailuresAreAtomic(t *testing.T) {
	e := setup(t)
	a, b := e.entry(t, domain.StatusDraft, false), e.entry(t, domain.StatusTemp, false)
	if _, err := e.merge(a.ID, b.ID); err == nil {
		t.Fatal("mixed statuses accepted")
	}
	if _, err := e.merge(a.ID, a.ID); err == nil {
		t.Fatal("one unique source accepted")
	}
	other := setup(t)
	foreign := other.entry(t, domain.StatusDraft, false)
	if _, err := e.merge(a.ID, foreign.ID); err == nil {
		t.Fatal("cross tenant source accepted")
	}
	if n, _ := e.active(t); n != 2 {
		t.Fatalf("partial merge persisted: %d", n)
	}
}
func TestConcurrentMergeDoesNotDoubleCount(t *testing.T) {
	e := setup(t)
	a, b := e.entry(t, domain.StatusTemp, false), e.entry(t, domain.StatusTemp, false)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := e.merge(a.ID, b.ID); results <- err }()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful concurrent merges: %d", successes)
	}
	if n, d := e.active(t); n != 1 || d != "200.0000" {
		t.Fatalf("active=%d sum=%s", n, d)
	}
	var count int
	if err := e.db.QueryRow(e.ctx, `SELECT count(*) FROM journal_entries WHERE tenant_id=$1 AND source='aggregated'`, e.tenant).Scan(&count); err != nil || count != 1 {
		t.Fatalf("orphan summaries=%d %v", count, err)
	}
}
func TestAutomaticSourceCannotBeRepostedWhileMerged(t *testing.T) {
	e := setup(t)
	a, b := e.entry(t, domain.StatusTemp, false), e.entry(t, domain.StatusTemp, false)
	if _, err := e.db.Exec(e.ctx, `UPDATE journal_entries SET source_module='STORE',source_document_type='TEST',source_document_id='doc1' WHERE id=$1`, a.ID); err != nil {
		t.Fatal(err)
	}
	result, err := e.merge(a.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := e.db.Begin(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(e.ctx) }()
	_, err = repository.NewPostingRepo(e.db).PersistVoucher(e.ctx, tx, &domain.PostingVoucherHeader{TenantID: e.tenant, SourceModule: "STORE", SourceDocumentType: "TEST", SourceDocumentID: "doc1"}, nil)
	var ae *apperror.AppError
	if !errors.As(err, &ae) || ae.Code != "SOURCE_VOUCHER_MERGED" {
		t.Fatalf("repost err=%v", err)
	}
	_ = tx.Rollback(e.ctx)
	if _, err := e.uc.Undo(e.ctx, e.tenant, result.AggregateEntry.ID, e.user); err != nil {
		t.Fatal(err)
	}
}

func (e *fixture) reportTotals(t *testing.T) string {
	t.Helper()
	to := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	result := ""
	for _, include := range []bool{false, true} {
		rows, err := repository.NewReportRepo(e.db).AccountBalances(e.ctx, domain.ReportFilter{TenantID: e.tenant, FiscalYearID: e.fy, ToDate: &to, IncludeNonFinal: include}, &e.accounts[0])
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			result += fmt.Sprintf("%v:%s:%s;", include, row.PeriodDebit.String(), row.PeriodCredit.String())
		}
	}
	return result
}
func TestMergeRollsBackWhenReferenceCreationFails(t *testing.T) {
	e := setup(t)
	a, b := e.entry(t, domain.StatusTemp, false), e.entry(t, domain.StatusTemp, false)
	_, err := e.uc.Execute(e.ctx, &domain.AggregateEntriesInput{TenantID: e.tenant, FiscalYearID: e.fy, EntryIDs: []uuid.UUID{a.ID, b.ID}, Description: "ادغام نامعتبر", Period: "invalid"}, e.user)
	if err == nil {
		t.Fatal("invalid reference period accepted")
	}
	if n, _ := e.active(t); n != 2 {
		t.Fatalf("partial replacement persisted: %d", n)
	}
	var count int
	if err := e.db.QueryRow(e.ctx, `SELECT count(*) FROM journal_entries WHERE tenant_id=$1 AND source='aggregated'`, e.tenant).Scan(&count); err != nil || count != 0 {
		t.Fatalf("orphan=%d err=%v", count, err)
	}
}
func TestClosedYearCannotMergeOrUndo(t *testing.T) {
	e := setup(t)
	a, b := e.entry(t, domain.StatusTemp, false), e.entry(t, domain.StatusTemp, false)
	result, err := e.merge(a.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(e.ctx, `UPDATE fiscal_years SET status='closed' WHERE id=$1`, e.fy); err != nil {
		t.Fatal(err)
	}
	if _, err := e.uc.Undo(e.ctx, e.tenant, result.AggregateEntry.ID, e.user); err == nil {
		t.Fatal("undo allowed in closed year")
	}
	if _, err := e.merge(a.ID, b.ID); err == nil {
		t.Fatal("merge allowed in closed year")
	}
}

func TestMergeKeepsCurrencyAmountsAndRates(t *testing.T) {
	e := setup(t)
	ids := []uuid.UUID{}
	for _, rate := range []int64{100, 200, 100} {
		amount := decimal.NewFromInt(rate)
		p, err := e.journals.Create(e.ctx, &domain.CreateJournalInput{TenantID: e.tenant, FiscalYearID: e.fy, EntryDate: time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), Description: "سند ارزی", Source: domain.SourceManual, Lines: []domain.CreateLineInput{
			{AccountID: e.accounts[0], Debit: amount, CurrencyCode: "USD", FCAmount: decimal.NewFromInt(1), ExchangeRate: amount},
			{AccountID: e.accounts[1], Credit: amount, CurrencyCode: "USD", FCAmount: decimal.NewFromInt(1), ExchangeRate: amount},
		}}, e.user)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	result, err := e.merge(ids...)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.AggregateEntry.Lines) != 4 || !result.TotalAmount.Equal(decimal.NewFromInt(400)) {
		t.Fatalf("unexpected summary: %+v", result)
	}
	for _, line := range result.AggregateEntry.Lines {
		expectedFC := decimal.NewFromInt(1)
		if line.ExchangeRate.Equal(decimal.NewFromInt(100)) {
			expectedFC = decimal.NewFromInt(2)
		}
		if line.CurrencyCode != "USD" || !line.FCAmount.Equal(expectedFC) {
			t.Fatalf("currency lost: %+v", line)
		}
	}
}

func TestDateRangeMergeStaysInsideFiscalYear(t *testing.T) {
	e := setup(t)
	e.entry(t, domain.StatusTemp, false)
	e.entry(t, domain.StatusTemp, false)
	result, err := e.uc.Execute(e.ctx, &domain.AggregateEntriesInput{TenantID: e.tenant, FiscalYearID: e.fy, Status: domain.StatusTemp, FromDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), ToDate: time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC), Description: "بازه گسترده", Period: domain.AggMonthly}, e.user)
	if err != nil {
		t.Fatal(err)
	}
	if result.AggregateEntry.EntryDate.Year() != 2026 {
		t.Fatalf("entry outside fiscal year: %s", result.AggregateEntry.EntryDate)
	}
	if n, d := e.active(t); n != 1 || d != "200.0000" {
		t.Fatalf("active=%d sum=%s", n, d)
	}
}

func TestMergeAndUndoWithSingleConnectionPool(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB not configured")
	}
	t.Setenv("REKAR_TEST_DB", dsn+"&pool_max_conns=1")
	e := setup(t)
	ctx, cancel := context.WithTimeout(e.ctx, 5*time.Second)
	defer cancel()
	e.ctx = ctx
	a, b := e.entry(t, domain.StatusTemp, false), e.entry(t, domain.StatusTemp, false)
	result, err := e.merge(a.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.uc.Undo(e.ctx, e.tenant, result.AggregateEntry.ID, e.user); err != nil {
		t.Fatal(err)
	}
}
