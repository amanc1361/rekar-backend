package treasury

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/shopspring/decimal"
)

// تطبیق بانکی — مقایسه‌ی گردش بانک (صورتحساب) با گردش دفتر حسابداریِ تفصیلی همان حساب بانکی. فقط ارتباط
// تطبیق ثبت می‌شود؛ هیچ سند حسابداری ساخته نمی‌شود (عملیات جاافتاده از مسیر عادی خزانه ثبت می‌شود).

// MatchToleranceDays — بیشترین فاصله‌ی تاریخ برای تطبیق پیشنهادی/بی‌مغایرت
const MatchToleranceDays = 3

type Reconciliations struct {
	db     *pgxpool.Pool
	ledger *detailactivity.Reader
}

func NewReconciliations(db *pgxpool.Pool, ledger *detailactivity.Reader) *Reconciliations {
	return &Reconciliations{db: db, ledger: ledger}
}

type RecInput struct {
	CashAccountID    uuid.UUID        `json:"cash_account_id"`
	From             string           `json:"period_from"`
	To               string           `json:"period_to"`
	StatementOpening *decimal.Decimal `json:"statement_opening"`
	StatementClosing *decimal.Decimal `json:"statement_closing"`
	Notes            string           `json:"notes"`
}

type StatementLineInput struct {
	Date        string           `json:"txn_date"`
	Direction   string           `json:"direction"`
	Amount      decimal.Decimal  `json:"amount"`
	Description string           `json:"description"`
	Reference   string           `json:"reference"`
	BankTxnID   string           `json:"bank_txn_id"`
	Balance     *decimal.Decimal `json:"balance"`
}

type recRow struct {
	id, account, detail uuid.UUID
	from, to            time.Time
	status              string
	closing             *decimal.Decimal
}

func recEvent(ctx context.Context, tx pgx.Tx, id, user uuid.UUID, ev, note string) error {
	_, err := tx.Exec(ctx, `INSERT INTO treasury_reconciliation_events (reconciliation_id, event, note, user_id) VALUES ($1, $2, NULLIF($3, ''), $4)`, id, ev, note, user)
	return err
}

// lockRec — تطبیق قفل‌شده؛ want: وضعیت‌های مجاز (خالی = همه)
func lockRec(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, want ...string) (*recRow, error) {
	r := &recRow{id: id}
	err := tx.QueryRow(ctx, `SELECT r.cash_account_id, a.accounting_detail_id, r.period_from, r.period_to, r.status, r.statement_closing
	                         FROM treasury_reconciliations r JOIN cash_accounts a ON a.id = r.cash_account_id
	                        WHERE r.id = $1 AND r.tenant_id = $2 FOR UPDATE OF r`, id, tenantID).
		Scan(&r.account, &r.detail, &r.from, &r.to, &r.status, &r.closing)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("تطبیق بانکی یافت نشد")
	}
	if err != nil {
		return nil, err
	}
	if len(want) > 0 {
		for _, w := range want {
			if r.status == w {
				return r, nil
			}
		}
		msg := map[string]string{"finalized": "این تطبیق نهایی شده است؛ برای تغییر ابتدا آن را بازگشایی کنید", "cancelled": "این تطبیق ابطال شده است",
			"open": "این تطبیق هنوز نهایی نشده است"}[r.status]
		return nil, conflict("RECONCILIATION_STATE_INVALID", msg)
	}
	return r, nil
}

// Create — تطبیق تازه برای یک حساب بانکی و یک دوره (بدون هم‌پوشانی با تطبیق فعال دیگر همان حساب)
func (s *Reconciliations) Create(ctx context.Context, tenantID, userID uuid.UUID, in *RecInput) (*Reconciliation, error) {
	from, err := parseDate(in.From, "تاریخ شروع")
	if err != nil {
		return nil, err
	}
	to, err := parseDate(in.To, "تاریخ پایان")
	if err != nil {
		return nil, err
	}
	if to.Before(from) {
		return nil, ruleErr("RECONCILIATION_PERIOD_INVALID", "تاریخ پایان نمی‌تواند پیش از تاریخ شروع باشد")
	}
	var id uuid.UUID
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		acc, err := loadAccount(ctx, tx, tenantID, in.CashAccountID, KindBank)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('reconcile:' || $1::text))`, acc.ID); err != nil {
			return err
		}
		var overlap bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM treasury_reconciliations WHERE cash_account_id = $1 AND status <> 'cancelled'
		                            AND period_from <= $3 AND period_to >= $2)`, acc.ID, from, to).Scan(&overlap); err != nil {
			return err
		}
		if overlap {
			return conflict("RECONCILIATION_OVERLAP", "برای این حساب در این بازه تطبیق فعال دیگری وجود دارد")
		}
		if err := tx.QueryRow(ctx, `INSERT INTO treasury_reconciliations (tenant_id, cash_account_id, period_from, period_to, statement_opening, statement_closing, notes, created_by)
		       VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8) RETURNING id`, tenantID, acc.ID, from, to, in.StatementOpening, in.StatementClosing, clean(in.Notes), userID).Scan(&id); err != nil {
			return err
		}
		return recEvent(ctx, tx, id, userID, "created", "")
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

func (s *Reconciliations) insertLines(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, r *recRow, lines []ParsedLine, source string) (int, error) {
	var next int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(line_no), 0) FROM treasury_statement_lines WHERE reconciliation_id = $1`, r.id).Scan(&next); err != nil {
		return 0, err
	}
	added := 0
	for _, l := range lines {
		if l.Date.Before(r.from) || l.Date.After(r.to) {
			continue // خارج از دوره‌ی تطبیق
		}
		next++
		tag, err := tx.Exec(ctx, `INSERT INTO treasury_statement_lines (tenant_id, reconciliation_id, line_no, txn_date, direction, amount, description, reference, bank_txn_id, balance, source)
		       VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), $10, $11)
		       ON CONFLICT (reconciliation_id, bank_txn_id) WHERE bank_txn_id IS NOT NULL DO NOTHING`,
			tenantID, r.id, next, l.Date, l.Direction, l.Amount, l.Description, l.Reference, l.BankTxnID, l.Balance, source)
		if err != nil {
			return 0, err
		}
		added += int(tag.RowsAffected())
	}
	return added, nil
}

// AddLines — ثبت دستی ردیف‌های صورتحساب
func (s *Reconciliations) AddLines(ctx context.Context, tenantID, userID, id uuid.UUID, in []StatementLineInput) (*Reconciliation, error) {
	var parsed []ParsedLine
	for i, l := range in {
		d, err := parseDate(l.Date, fmt.Sprintf("ردیف %d: تاریخ", i+1))
		if err != nil {
			return nil, err
		}
		if l.Direction != "in" && l.Direction != "out" {
			return nil, ruleErr("STATEMENT_ROW_INVALID", fmt.Sprintf("ردیف %d: واریز یا برداشت را مشخص کنید", i+1))
		}
		if !l.Amount.IsPositive() {
			return nil, ruleErr("STATEMENT_ROW_INVALID", fmt.Sprintf("ردیف %d: مبلغ باید بیشتر از صفر باشد", i+1))
		}
		parsed = append(parsed, ParsedLine{Date: d, Direction: l.Direction, Amount: l.Amount, Description: clean(l.Description), Reference: clean(l.Reference),
			BankTxnID: clean(l.BankTxnID), Balance: l.Balance})
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		r, err := lockRec(ctx, tx, tenantID, id, "open")
		if err != nil {
			return err
		}
		n, err := s.insertLines(ctx, tx, tenantID, r, parsed, "manual")
		if err != nil {
			return err
		}
		return recEvent(ctx, tx, id, userID, "lines_added", fmt.Sprintf("%d ردیف دستی", n))
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

// Import — خواندن فایل صورتحساب با آداپتور انتخابی؛ ردیف‌های خارج از دوره و تراکنش‌های تکراری (شناسه‌ی تراکنش) کنار می‌روند
func (s *Reconciliations) Import(ctx context.Context, tenantID, userID, id uuid.UUID, adapter, filename string, file io.Reader) (*Reconciliation, int, error) {
	a, ok := adapters[adapter]
	if !ok {
		return nil, 0, ruleErr("STATEMENT_ADAPTER_INVALID", "قالب صورتحساب نامعتبر است")
	}
	lines, err := a.Parse(filename, file)
	if err != nil {
		return nil, 0, err
	}
	var added int
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		r, err := lockRec(ctx, tx, tenantID, id, "open")
		if err != nil {
			return err
		}
		if added, err = s.insertLines(ctx, tx, tenantID, r, lines, a.Key()); err != nil {
			return err
		}
		return recEvent(ctx, tx, id, userID, "imported", fmt.Sprintf("%s: %d ردیف از %d", filename, added, len(lines)))
	})
	if err != nil {
		return nil, 0, wrap(err)
	}
	rec, err := s.Get(ctx, tenantID, id)
	return rec, added, err
}

// DeleteLine — حذف ردیف تطبیق‌نشده‌ی صورتحساب (تطبیق باز)
func (s *Reconciliations) DeleteLine(ctx context.Context, tenantID, userID, id, lineID uuid.UUID) (*Reconciliation, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := lockRec(ctx, tx, tenantID, id, "open"); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM treasury_statement_lines WHERE id = $1 AND reconciliation_id = $2 AND status = 'unmatched'`, lineID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("STATEMENT_LINE_LOCKED", "فقط ردیف تطبیق‌نشده حذف می‌شود؛ ابتدا تطبیق آن را بردارید")
		}
		return recEvent(ctx, tx, id, userID, "line_deleted", "")
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

// ledgerLine — ردیف دفتر تفصیلی حساب بانکی (طرف داخلی تطبیق)
type ledgerLine struct {
	ID          uuid.UUID       `json:"journal_line_id"`
	EntryID     uuid.UUID       `json:"entry_id"`
	Date        time.Time       `json:"entry_date"`
	DocNumber   int             `json:"document_number"`
	Direction   string          `json:"direction"`
	Amount      decimal.Decimal `json:"amount"`
	Description string          `json:"description"`
	Operation   string          `json:"operation"`
	Module      string          `json:"source_module"`
	DocType     string          `json:"source_document_type"`
	DocID       string          `json:"source_document_id"`
	Reference   string          `json:"reference"`          // شماره‌ی مدرک مبدأ
	Tracking    string          `json:"tracking_reference"` // شماره‌ی پیگیری عملیات خزانه (ردیف همین حساب)
}

func (s *Reconciliations) ledgerLines(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, tenantID, account, detail uuid.UUID, from, to time.Time) ([]ledgerLine, error) {
	rows, err := q.Query(ctx, `SELECT jl.id, j.id, j.entry_date, j.document_number, jl.debit, jl.credit, COALESCE(NULLIF(jl.description, ''), j.description, ''),
	       COALESCE(d.title, ''), j.source::text, COALESCE(j.source_module, ''), COALESCE(j.source_document_type, ''), COALESCE(j.source_document_id, ''),
	       COALESCE(j.source_document_number, ''),
	       COALESCE(CASE WHEN j.source_module = 'TREASURY' AND j.source_document_type IN ('RECEIPT', 'PAYMENT') THEN
	                  (SELECT string_agg(vl.reference, ' ') FROM treasury_voucher_lines vl
	                    WHERE vl.voucher_id::text = j.source_document_id AND vl.cash_account_id = $5 AND vl.reference IS NOT NULL)
	                WHEN j.source_module = 'TREASURY' AND j.source_document_type = 'TRANSFER' THEN
	                  (SELECT tr.reference FROM treasury_transfers tr WHERE tr.id::text = j.source_document_id) END, '')
	  FROM journal_line_tafsilis t JOIN journal_lines jl ON jl.id = t.line_id JOIN journal_entries j ON j.id = jl.entry_id
	  LEFT JOIN posting_document_types d ON d.id = j.posting_document_type_id
	 WHERE j.tenant_id = $1 AND t.tafsili_id = $2 AND `+detailactivity.LiveEntries+` AND j.entry_date BETWEEN $3 AND $4
	 ORDER BY j.entry_date, j.document_number, jl.line_no`, tenantID, detail, from, to, account)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ledgerLine
	for rows.Next() {
		var l ledgerLine
		var debit, credit decimal.Decimal
		var title, source string
		if err := rows.Scan(&l.ID, &l.EntryID, &l.Date, &l.DocNumber, &debit, &credit, &l.Description, &title, &source, &l.Module, &l.DocType, &l.DocID, &l.Reference, &l.Tracking); err != nil {
			return nil, err
		}
		l.Direction, l.Amount = "in", debit
		if credit.IsPositive() {
			l.Direction, l.Amount = "out", credit
		}
		l.Operation = OperationLabel(&detailactivity.TurnoverRow{DocTypeTitle: title, Source: source})
		out = append(out, l)
	}
	return out, rows.Err()
}

func days(a, b time.Time) int {
	d := int(a.Sub(b).Hours() / 24)
	if d < 0 {
		return -d
	}
	return d
}

// Suggest — تطبیق پیشنهادی ردیف‌های تطبیق‌نشده: هم‌جهت، هم‌مبلغ، حداکثر MatchToleranceDays روز؛ برتری با شماره‌ی
// پیگیری هم‌خوان و سپس نزدیک‌ترین تاریخ. پیشنهاد تا تأیید کاربر «پیشنهادی» می‌ماند.
func (s *Reconciliations) Suggest(ctx context.Context, tenantID, userID, id uuid.UUID) (*Reconciliation, int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		r, err := lockRec(ctx, tx, tenantID, id, "open")
		if err != nil {
			return err
		}
		tol := time.Duration(MatchToleranceDays) * 24 * time.Hour
		internal, err := s.ledgerLines(ctx, tx, tenantID, r.account, r.detail, r.from.Add(-tol), r.to.Add(tol))
		if err != nil {
			return err
		}
		used := map[uuid.UUID]bool{}
		rows, err := tx.Query(ctx, `SELECT journal_line_id FROM treasury_statement_lines WHERE reconciliation_id = $1 AND journal_line_id IS NOT NULL`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var j uuid.UUID
			_ = rows.Scan(&j)
			used[j] = true
		}
		rows.Close()
		type sl struct {
			id       uuid.UUID
			date     time.Time
			dir, ref string
			amount   decimal.Decimal
		}
		var lines []sl
		rows, err = tx.Query(ctx, `SELECT id, txn_date, direction, COALESCE(reference, ''), amount FROM treasury_statement_lines
		                          WHERE reconciliation_id = $1 AND status = 'unmatched' ORDER BY txn_date, line_no`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var x sl
			if err := rows.Scan(&x.id, &x.date, &x.dir, &x.ref, &x.amount); err != nil {
				rows.Close()
				return err
			}
			lines = append(lines, x)
		}
		rows.Close()
		for _, l := range lines {
			var cands []ledgerLine
			for _, in := range internal {
				if !used[in.ID] && in.Direction == l.dir && in.Amount.Equal(l.amount) && days(in.Date, l.date) <= MatchToleranceDays {
					cands = append(cands, in)
				}
			}
			if len(cands) == 0 {
				continue
			}
			refHit := func(c ledgerLine) bool {
				return l.ref != "" && (strings.Contains(c.Tracking, l.ref) || strings.Contains(c.Description, l.ref))
			}
			sort.SliceStable(cands, func(i, j int) bool {
				if refHit(cands[i]) != refHit(cands[j]) {
					return refHit(cands[i])
				}
				return days(cands[i].Date, l.date) < days(cands[j].Date, l.date)
			})
			best := cands[0]
			used[best.ID] = true
			if _, err := tx.Exec(ctx, `UPDATE treasury_statement_lines SET status = 'suggested', journal_line_id = $2, match_note = NULL WHERE id = $1`, l.id, best.ID); err != nil {
				return err
			}
			n++
		}
		return recEvent(ctx, tx, id, userID, "suggested", fmt.Sprintf("%d پیشنهاد", n))
	})
	if err != nil {
		return nil, 0, wrap(err)
	}
	rec, err := s.Get(ctx, tenantID, id)
	return rec, n, err
}

// Confirm — تأیید پیشنهادها (همه، یا ردیف‌های داده‌شده)
func (s *Reconciliations) Confirm(ctx context.Context, tenantID, userID, id uuid.UUID, lineIDs []uuid.UUID) (*Reconciliation, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := lockRec(ctx, tx, tenantID, id, "open"); err != nil {
			return err
		}
		q := `UPDATE treasury_statement_lines SET status = 'matched', matched_by = $2, matched_at = NOW() WHERE reconciliation_id = $1 AND status = 'suggested'`
		args := []any{id, userID}
		if len(lineIDs) > 0 {
			q += ` AND id = ANY($3)`
			args = append(args, lineIDs)
		}
		tag, err := tx.Exec(ctx, q, args...)
		if err != nil {
			return err
		}
		return recEvent(ctx, tx, id, userID, "confirmed", fmt.Sprintf("%d ردیف", tag.RowsAffected()))
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

// Match — تطبیق دستی یک ردیف صورتحساب با یک ردیف دفتر همان حساب؛ اختلاف مبلغ/جهت/تاریخ ← «دارای مغایرت»
func (s *Reconciliations) Match(ctx context.Context, tenantID, userID, id, lineID, journalLineID uuid.UUID, note string) (*Reconciliation, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		r, err := lockRec(ctx, tx, tenantID, id, "open")
		if err != nil {
			return err
		}
		var date time.Time
		var dir string
		var amount decimal.Decimal
		err = tx.QueryRow(ctx, `SELECT txn_date, direction, amount FROM treasury_statement_lines WHERE id = $1 AND reconciliation_id = $2 FOR UPDATE`, lineID, id).Scan(&date, &dir, &amount)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("ردیف صورتحساب یافت نشد")
		}
		if err != nil {
			return err
		}
		var jdate time.Time
		var debit, credit decimal.Decimal
		err = tx.QueryRow(ctx, `SELECT j.entry_date, jl.debit, jl.credit FROM journal_lines jl JOIN journal_entries j ON j.id = jl.entry_id
		                        JOIN journal_line_tafsilis t ON t.line_id = jl.id
		                       WHERE jl.id = $1 AND j.tenant_id = $2 AND t.tafsili_id = $3 AND `+detailactivity.LiveEntries, journalLineID, tenantID, r.detail).Scan(&jdate, &debit, &credit)
		if errors.Is(err, pgx.ErrNoRows) {
			return ruleErr("RECONCILIATION_LEDGER_LINE_INVALID", "ردیف دفتر متعلق به این حساب بانکی نیست")
		}
		if err != nil {
			return err
		}
		jdir, jamt := "in", debit
		if credit.IsPositive() {
			jdir, jamt = "out", credit
		}
		var diffs []string
		if jdir != dir {
			diffs = append(diffs, "جهت متفاوت")
		}
		if !jamt.Equal(amount) {
			diffs = append(diffs, "اختلاف مبلغ "+amount.Sub(jamt).Abs().StringFixed(0))
		}
		if d := days(jdate, date); d > MatchToleranceDays {
			diffs = append(diffs, fmt.Sprintf("اختلاف تاریخ %d روز", d))
		}
		status := "matched"
		if len(diffs) > 0 {
			status = "discrepancy"
		}
		n := strings.Join(diffs, "، ")
		if note = clean(note); note != "" {
			n = strings.Trim(n+" — "+note, " —")
		}
		if _, err := tx.Exec(ctx, `UPDATE treasury_statement_lines SET status = $2, journal_line_id = $3, match_note = NULLIF($4, ''), matched_by = $5, matched_at = NOW()
		       WHERE id = $1`, lineID, status, journalLineID, n, userID); err != nil {
			return err
		}
		return recEvent(ctx, tx, id, userID, "matched", n)
	})
	if err != nil {
		return nil, wrapMatch(err)
	}
	return s.Get(ctx, tenantID, id)
}

func wrapMatch(err error) error {
	if err != nil && strings.Contains(err.Error(), "treasury_statement_lines_journal_unique") {
		return conflict("RECONCILIATION_LEDGER_LINE_USED", "این ردیف دفتر قبلاً با ردیف دیگری تطبیق شده است")
	}
	return wrap(err)
}

// Unmatch — برداشتن تطبیق یا پیشنهاد یک ردیف
func (s *Reconciliations) Unmatch(ctx context.Context, tenantID, userID, id, lineID uuid.UUID) (*Reconciliation, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := lockRec(ctx, tx, tenantID, id, "open"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE treasury_statement_lines SET status = 'unmatched', journal_line_id = NULL, match_note = NULL, matched_by = NULL, matched_at = NULL
		       WHERE id = $1 AND reconciliation_id = $2`, lineID, id); err != nil {
			return err
		}
		return recEvent(ctx, tx, id, userID, "unmatched", "")
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

// Finalize — نهایی‌سازی: پیشنهاد تأییدنشده نباید بماند؛ خلاصه‌ی آن لحظه ثابت می‌شود
func (s *Reconciliations) Finalize(ctx context.Context, tenantID, userID, id uuid.UUID) (*Reconciliation, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		r, err := lockRec(ctx, tx, tenantID, id, "open")
		if err != nil {
			return err
		}
		var pending int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM treasury_statement_lines WHERE reconciliation_id = $1 AND status = 'suggested'`, id).Scan(&pending); err != nil {
			return err
		}
		if pending > 0 {
			return conflict("RECONCILIATION_PENDING_SUGGESTIONS", fmt.Sprintf("%d تطبیق پیشنهادی تأیید یا رد نشده است", pending))
		}
		sum, err := s.summary(ctx, tx, tenantID, r)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(sum)
		if _, err := tx.Exec(ctx, `UPDATE treasury_reconciliations SET status = 'finalized', summary = $2, finalized_by = $3, finalized_at = NOW(), version = version + 1
		       WHERE id = $1`, id, raw, userID); err != nil {
			return err
		}
		return recEvent(ctx, tx, id, userID, "finalized", "")
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

// Reopen — بازگشایی تطبیق نهایی (با دلیل؛ تاریخچه می‌ماند)
func (s *Reconciliations) Reopen(ctx context.Context, tenantID, userID, id uuid.UUID, reason string) (*Reconciliation, error) {
	return s.transition(ctx, tenantID, userID, id, reason, "finalized", "open", "reopened")
}

// Cancel — ابطال تطبیق باز (ردیف‌ها و تاریخچه می‌مانند)
func (s *Reconciliations) Cancel(ctx context.Context, tenantID, userID, id uuid.UUID, reason string) (*Reconciliation, error) {
	return s.transition(ctx, tenantID, userID, id, reason, "open", "cancelled", "cancelled")
}

func (s *Reconciliations) transition(ctx context.Context, tenantID, userID, id uuid.UUID, reason, from, to, ev string) (*Reconciliation, error) {
	if reason = clean(reason); reason == "" {
		return nil, ruleErr("RECONCILIATION_REASON_REQUIRED", "دلیل را بنویسید")
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := lockRec(ctx, tx, tenantID, id, from); err != nil {
			return err
		}
		q, args := `UPDATE treasury_reconciliations SET status = $2, version = version + 1, summary = NULL, finalized_by = NULL, finalized_at = NULL WHERE id = $1`, []any{id, to}
		if to == "cancelled" {
			q, args = `UPDATE treasury_reconciliations SET status = $2, version = version + 1, cancelled_by = $3, cancelled_at = NOW() WHERE id = $1`, []any{id, to, userID}
		}
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			return err
		}
		return recEvent(ctx, tx, id, userID, ev, reason)
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}
