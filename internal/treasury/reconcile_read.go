package treasury

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/shopspring/decimal"
)

// RecSummary — خلاصه‌ی تطبیق (زنده برای تطبیق باز؛ ثابت‌شده برای تطبیق نهایی)
type RecSummary struct {
	StatementCount    int              `json:"statement_count"`
	StatementIn       decimal.Decimal  `json:"statement_in"`
	StatementOut      decimal.Decimal  `json:"statement_out"`
	Matched           int              `json:"matched"`
	Discrepancy       int              `json:"discrepancy"`
	Suggested         int              `json:"suggested"`
	Unmatched         int              `json:"unmatched"`
	InternalCount     int              `json:"internal_count"`
	InternalUnmatched int              `json:"internal_unmatched"`
	DiscrepancyAmount decimal.Decimal  `json:"discrepancy_amount"`
	StatementClosing  *decimal.Decimal `json:"statement_closing"`
	SystemBalance     decimal.Decimal  `json:"system_balance"` // مانده‌ی دفتر حساب بانکی تا پایان دوره
	Difference        *decimal.Decimal `json:"difference"`     // مانده‌ی صورتحساب − مانده‌ی دفتر
}

type StatementLine struct {
	ID          uuid.UUID        `json:"id"`
	LineNo      int              `json:"line_no"`
	Date        time.Time        `json:"txn_date"`
	Direction   string           `json:"direction"`
	Amount      decimal.Decimal  `json:"amount"`
	Description string           `json:"description"`
	Reference   string           `json:"reference"`
	BankTxnID   string           `json:"bank_txn_id"`
	Balance     *decimal.Decimal `json:"balance"`
	Source      string           `json:"source"`
	Status      string           `json:"status"`
	MatchNote   string           `json:"match_note"`
	Ledger      *ledgerLine      `json:"ledger,omitempty"` // ردیف دفتر تطبیق‌شده
}

type RecEvent struct {
	Event     string    `json:"event"`
	Note      string    `json:"note"`
	UserName  string    `json:"user_name"`
	CreatedAt time.Time `json:"created_at"`
}

type Reconciliation struct {
	ID               uuid.UUID        `json:"id"`
	CashAccountID    uuid.UUID        `json:"cash_account_id"`
	AccountTitle     string           `json:"account_title"`
	BankName         string           `json:"bank_name"`
	From             time.Time        `json:"period_from"`
	To               time.Time        `json:"period_to"`
	StatementOpening *decimal.Decimal `json:"statement_opening"`
	StatementClosing *decimal.Decimal `json:"statement_closing"`
	Status           string           `json:"status"`
	Notes            string           `json:"notes"`
	Version          int              `json:"version"`
	CreatedBy        string           `json:"created_by_name"`
	CreatedAt        time.Time        `json:"created_at"`
	FinalizedAt      *time.Time       `json:"finalized_at"`
	Summary          *RecSummary      `json:"summary"`
	Lines            []StatementLine  `json:"lines,omitempty"`
	InternalOnly     []ledgerLine     `json:"internal_unmatched,omitempty"` // ردیف دفتر بی‌معادل در صورتحساب
	Events           []RecEvent       `json:"events,omitempty"`
}

type querier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func (s *Reconciliations) summary(ctx context.Context, q querier, tenantID uuid.UUID, r *recRow) (*RecSummary, error) {
	sum := &RecSummary{}
	rows, err := q.Query(ctx, `SELECT l.status, l.direction, l.amount, l.balance, jl.debit, jl.credit FROM treasury_statement_lines l
	                           LEFT JOIN journal_lines jl ON jl.id = l.journal_line_id WHERE l.reconciliation_id = $1 ORDER BY l.txn_date, l.line_no`, r.id)
	if err != nil {
		return nil, err
	}
	var lastBalance *decimal.Decimal
	for rows.Next() {
		var st, dir string
		var amt decimal.Decimal
		var bal, debit, credit *decimal.Decimal
		if err := rows.Scan(&st, &dir, &amt, &bal, &debit, &credit); err != nil {
			rows.Close()
			return nil, err
		}
		sum.StatementCount++
		if dir == "in" {
			sum.StatementIn = sum.StatementIn.Add(amt)
		} else {
			sum.StatementOut = sum.StatementOut.Add(amt)
		}
		if bal != nil {
			lastBalance = bal
		}
		switch st {
		case "matched":
			sum.Matched++
		case "discrepancy":
			sum.Discrepancy++
			if debit != nil {
				sum.DiscrepancyAmount = sum.DiscrepancyAmount.Add(amt.Sub(debit.Add(*credit)).Abs())
			}
		case "suggested":
			sum.Suggested++
		default:
			sum.Unmatched++
		}
	}
	rows.Close()
	if err := q.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM treasury_statement_lines sl WHERE sl.reconciliation_id = $5 AND sl.journal_line_id = jl.id AND sl.status IN ('matched', 'discrepancy')))
	  FROM journal_line_tafsilis t JOIN journal_lines jl ON jl.id = t.line_id JOIN journal_entries j ON j.id = jl.entry_id
	 WHERE j.tenant_id = $1 AND t.tafsili_id = $2 AND `+detailactivity.LiveEntries+` AND j.entry_date BETWEEN $3 AND $4`,
		tenantID, r.detail, r.from, r.to, r.id).Scan(&sum.InternalCount, &sum.InternalUnmatched); err != nil {
		return nil, err
	}
	bal, err := s.ledger.BalancesAsOf(ctx, tenantID, []uuid.UUID{r.detail}, &r.to)
	if err != nil {
		return nil, err
	}
	sum.SystemBalance = bal[r.detail]
	sum.StatementClosing = r.closing
	if sum.StatementClosing == nil {
		sum.StatementClosing = lastBalance
	}
	if sum.StatementClosing != nil {
		d := sum.StatementClosing.Sub(sum.SystemBalance)
		sum.Difference = &d
	}
	return sum, nil
}

// Get — تطبیق با ردیف‌ها، ردیف‌های دفترِ بی‌معادل، خلاصه و تاریخچه (فقط خواندن)
func (s *Reconciliations) Get(ctx context.Context, tenantID, id uuid.UUID) (*Reconciliation, error) {
	rec := &Reconciliation{}
	var raw []byte
	r := &recRow{id: id}
	err := s.db.QueryRow(ctx, `SELECT r.cash_account_id, a.title, COALESCE(a.bank_name, ''), a.accounting_detail_id, r.period_from, r.period_to, r.statement_opening,
	       r.statement_closing, r.status, COALESCE(r.notes, ''), r.version, COALESCE(u.full_name, ''), r.created_at, r.finalized_at, r.summary
	  FROM treasury_reconciliations r JOIN cash_accounts a ON a.id = r.cash_account_id LEFT JOIN users u ON u.id = r.created_by
	 WHERE r.id = $1 AND r.tenant_id = $2`, id, tenantID).Scan(&rec.CashAccountID, &rec.AccountTitle, &rec.BankName, &r.detail, &rec.From, &rec.To,
		&rec.StatementOpening, &rec.StatementClosing, &rec.Status, &rec.Notes, &rec.Version, &rec.CreatedBy, &rec.CreatedAt, &rec.FinalizedAt, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("تطبیق بانکی یافت نشد")
	}
	if err != nil {
		return nil, wrap(err)
	}
	rec.ID, r.from, r.to, r.status, r.closing, r.account = id, rec.From, rec.To, rec.Status, rec.StatementClosing, rec.CashAccountID
	if rec.Status == "finalized" && raw != nil {
		rec.Summary = &RecSummary{}
		_ = json.Unmarshal(raw, rec.Summary)
	} else if rec.Summary, err = s.summary(ctx, s.db, tenantID, r); err != nil {
		return nil, wrap(err)
	}
	internal, err := s.ledgerLines(ctx, s.db, tenantID, r.account, r.detail, r.from.AddDate(0, 0, -MatchToleranceDays), r.to.AddDate(0, 0, MatchToleranceDays))
	if err != nil {
		return nil, wrap(err)
	}
	byID := map[uuid.UUID]*ledgerLine{}
	for i := range internal {
		byID[internal[i].ID] = &internal[i]
	}
	rows, err := s.db.Query(ctx, `SELECT id, line_no, txn_date, direction, amount, COALESCE(description, ''), COALESCE(reference, ''), COALESCE(bank_txn_id, ''),
	       balance, source, status, COALESCE(match_note, ''), journal_line_id FROM treasury_statement_lines WHERE reconciliation_id = $1 ORDER BY txn_date, line_no`, id)
	if err != nil {
		return nil, wrap(err)
	}
	matched := map[uuid.UUID]bool{}
	for rows.Next() {
		var l StatementLine
		var j *uuid.UUID
		if err := rows.Scan(&l.ID, &l.LineNo, &l.Date, &l.Direction, &l.Amount, &l.Description, &l.Reference, &l.BankTxnID, &l.Balance, &l.Source,
			&l.Status, &l.MatchNote, &j); err != nil {
			rows.Close()
			return nil, wrap(err)
		}
		if j != nil {
			matched[*j] = true
			l.Ledger = byID[*j]
		}
		rec.Lines = append(rec.Lines, l)
	}
	rows.Close()
	for _, l := range internal {
		if !matched[l.ID] && !l.Date.Before(r.from) && !l.Date.After(r.to) {
			rec.InternalOnly = append(rec.InternalOnly, l)
		}
	}
	erows, err := s.db.Query(ctx, `SELECT e.event, COALESCE(e.note, ''), COALESCE(u.full_name, ''), e.created_at FROM treasury_reconciliation_events e
	                               LEFT JOIN users u ON u.id = e.user_id WHERE e.reconciliation_id = $1 ORDER BY e.created_at, e.id`, id)
	if err != nil {
		return nil, wrap(err)
	}
	defer erows.Close()
	for erows.Next() {
		var e RecEvent
		if err := erows.Scan(&e.Event, &e.Note, &e.UserName, &e.CreatedAt); err != nil {
			return nil, wrap(err)
		}
		rec.Events = append(rec.Events, e)
	}
	return rec, wrap(erows.Err())
}

// List — تطبیق‌های یک حساب یا همه (بدون ردیف‌ها)
func (s *Reconciliations) List(ctx context.Context, tenantID uuid.UUID, accountID *uuid.UUID, status string) ([]*Reconciliation, error) {
	rows, err := s.db.Query(ctx, `SELECT r.id, r.cash_account_id, a.title, COALESCE(a.bank_name, ''), r.period_from, r.period_to, r.status, r.created_at, r.finalized_at
	  FROM treasury_reconciliations r JOIN cash_accounts a ON a.id = r.cash_account_id
	 WHERE r.tenant_id = $1 AND ($2::uuid IS NULL OR r.cash_account_id = $2) AND ($3 = '' OR r.status = $3)
	 ORDER BY r.period_from DESC, r.created_at DESC LIMIT 500`, tenantID, accountID, status)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []*Reconciliation{}
	for rows.Next() {
		x := &Reconciliation{}
		if err := rows.Scan(&x.ID, &x.CashAccountID, &x.AccountTitle, &x.BankName, &x.From, &x.To, &x.Status, &x.CreatedAt, &x.FinalizedAt); err != nil {
			return nil, wrap(err)
		}
		out = append(out, x)
	}
	return out, wrap(rows.Err())
}
