package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Match Links
// ════════════════════════════════════════════════════════════════

func (r *bankRepo) CreateMatch(
	ctx context.Context, link *domain.BankMatchLink,
) (*domain.BankMatchLink, error) {
	mType := link.MatchType
	if mType == "" {
		mType = domain.BankMatchManual
	}
	confidence := link.ConfidenceScore
	if confidence == 0 {
		confidence = 100
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	// 1) ساخت match
	err = tx.QueryRow(ctx, `
		INSERT INTO bank_match_links
		  (tenant_id, bank_transaction_id, journal_line_id,
		   matched_amount, match_type, confidence_score, matched_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING id, matched_at`,
		link.TenantID, link.BankTransactionID, link.JournalLineID,
		link.MatchedAmount, string(mType), confidence, link.MatchedBy,
	).Scan(&link.ID, &link.MatchedAt)
	if err != nil {
		if pgErr, ok := err.(interface{ SQLState() string }); ok && pgErr.SQLState() == "23505" {
			return nil, apperror.New("ALREADY_MATCHED",
				"این تراکنش قبلاً با این خط دفتر تطبیق داده شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// 2) به‌روزرسانی match_status تراکنش
	// اگر مجموع matched_amount = مبلغ tx → matched
	// اگر کمتر → partial
	if err := r.recomputeTxStatus(ctx, tx, link.TenantID, link.BankTransactionID); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	link.MatchType = mType
	link.ConfidenceScore = confidence
	return link, nil
}

func (r *bankRepo) recomputeTxStatus(
	ctx context.Context, tx pgx.Tx, tenantID, txID uuid.UUID,
) error {
	var totalMatched, txAmount decimal.Decimal
	err := tx.QueryRow(ctx, `
		SELECT
		  COALESCE((SELECT SUM(matched_amount) FROM bank_match_links WHERE bank_transaction_id=$1), 0),
		  (SELECT debit_amount + credit_amount FROM bank_transactions WHERE id=$1)
		`, txID).Scan(&totalMatched, &txAmount)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	var newStatus string
	if totalMatched.IsZero() {
		newStatus = "unmatched"
	} else if totalMatched.Equal(txAmount) {
		newStatus = "matched"
	} else {
		newStatus = "partial"
	}

	_, err = tx.Exec(ctx,
		`UPDATE bank_transactions SET match_status=$3 WHERE id=$1 AND tenant_id=$2`,
		txID, tenantID, newStatus)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *bankRepo) DeleteMatch(ctx context.Context, tenantID, id uuid.UUID) error {
	// پیدا کردن txID قبل از حذف
	var txID uuid.UUID
	err := r.db.QueryRow(ctx,
		`SELECT bank_transaction_id FROM bank_match_links WHERE id=$1 AND tenant_id=$2`,
		id, tenantID).Scan(&txID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("MATCH_NOT_FOUND", "تطبیق یافت نشد", 404)
		}
		return apperror.ErrInternal.Wrap(err)
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx,
		`DELETE FROM bank_match_links WHERE id=$1 AND tenant_id=$2`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if err := r.recomputeTxStatus(ctx, tx, tenantID, txID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const matchCols = `
	ml.id, ml.tenant_id, ml.bank_transaction_id, ml.journal_line_id,
	ml.matched_amount, ml.match_type, ml.confidence_score,
	ml.matched_at, ml.matched_by,
	je.id, je.document_number, je.entry_date,
	COALESCE(jl.description, ''), jl.debit, jl.credit
`

func scanMatch(row pgx.Row) (*domain.BankMatchLink, error) {
	m := &domain.BankMatchLink{}
	var mType string
	err := row.Scan(
		&m.ID, &m.TenantID, &m.BankTransactionID, &m.JournalLineID,
		&m.MatchedAmount, &mType, &m.ConfidenceScore,
		&m.MatchedAt, &m.MatchedBy,
		&m.JournalEntryID, &m.DocumentNumber, &m.EntryDate,
		&m.LineDescription, &m.LineDebit, &m.LineCredit,
	)
	if err != nil {
		return nil, err
	}
	m.MatchType = domain.BankMatchType(mType)
	return m, nil
}

func (r *bankRepo) ListMatchesForTransaction(
	ctx context.Context, tenantID, txID uuid.UUID,
) ([]*domain.BankMatchLink, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+matchCols+`
		FROM bank_match_links ml
		JOIN journal_lines jl ON jl.id = ml.journal_line_id
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE ml.tenant_id=$1 AND ml.bank_transaction_id=$2
		ORDER BY ml.matched_at`,
		tenantID, txID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.BankMatchLink{}
	for rows.Next() {
		m, err := scanMatch(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, m)
	}
	return result, nil
}

func (r *bankRepo) ListMatchesForJournalLine(
	ctx context.Context, tenantID, lineID uuid.UUID,
) ([]*domain.BankMatchLink, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+matchCols+`
		FROM bank_match_links ml
		JOIN journal_lines jl ON jl.id = ml.journal_line_id
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE ml.tenant_id=$1 AND ml.journal_line_id=$2`,
		tenantID, lineID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.BankMatchLink{}
	for rows.Next() {
		m, err := scanMatch(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, m)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Suggestions
// ════════════════════════════════════════════════════════════════

// SuggestMatches — برای یک bank_tx، خطوط مشابه ledger را پیدا کن
// منطق:
//   - حساب ledger همان حساب bank_account است
//   - تاریخ در بازه ±dateRange روز (پیش‌فرض ۷)
//   - مبلغ مشابه:
//   - credit_tx (واریز به بانک) → debit در ledger همان حساب
//   - debit_tx (برداشت از بانک) → credit در ledger
//   - خطی که قبلاً در match_links نباشد
//
// scoring:
//   - مبلغ دقیق: 100
//   - تاریخ یکسان: +20
//   - reference در description: +30
func (r *bankRepo) SuggestMatches(
	ctx context.Context, tenantID, txID uuid.UUID, dateRange int,
) ([]*domain.MatchSuggestion, error) {
	if dateRange <= 0 {
		dateRange = 7
	}

	// دریافت اطلاعات تراکنش
	tx, err := r.GetTransaction(ctx, tenantID, txID)
	if err != nil {
		return nil, err
	}

	// دریافت bank_account → ledger_account_id
	bankAcc, err := r.GetAccount(ctx, tenantID, tx.BankAccountID)
	if err != nil {
		return nil, err
	}

	// مبلغ هدف
	var targetAmount decimal.Decimal
	var isDebit bool // در ledger
	if tx.CreditAmount.IsPositive() {
		// واریز به حساب بانک → debit در ledger
		targetAmount = tx.CreditAmount
		isDebit = true
	} else {
		// برداشت → credit در ledger
		targetAmount = tx.DebitAmount
		isDebit = false
	}

	fromDate := tx.TransactionDate.AddDate(0, 0, -dateRange)
	toDate := tx.TransactionDate.AddDate(0, 0, dateRange)

	column := "credit"
	if isDebit {
		column = "debit"
	}

	q := `
		SELECT
			jl.id, je.id, je.document_number, je.entry_date,
			COALESCE(jl.description,''), jl.debit, jl.credit,
			` + column + ` AS match_amount
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE je.tenant_id = $1
		  AND jl.account_id = $2
		  AND je.entry_date BETWEEN $3 AND $4
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND jl.` + column + ` = $5
		  AND NOT EXISTS (
		    SELECT 1 FROM bank_match_links ml WHERE ml.journal_line_id = jl.id
		  )
		ORDER BY je.entry_date, je.document_number
		LIMIT 20
	`

	rows, err := r.db.Query(ctx, q, tenantID, bankAcc.LedgerAccountID, fromDate, toDate, targetAmount)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.MatchSuggestion{}
	for rows.Next() {
		s := &domain.MatchSuggestion{
			BankTransactionID: txID,
			Confidence:        70, // base
			Reasons:           []string{},
		}
		var matchAmount decimal.Decimal
		err := rows.Scan(
			&s.JournalLineID, &s.JournalEntryID, &s.DocumentNumber, &s.EntryDate,
			&s.LineDescription, &s.LineDebit, &s.LineCredit, &matchAmount,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}

		// مبلغ یکسان است (در query شرط گذاشتیم)
		s.Confidence = 70
		s.Reasons = append(s.Reasons, "مبلغ دقیقاً مطابقت دارد")

		// همان تاریخ
		if s.EntryDate.Year() == tx.TransactionDate.Year() &&
			s.EntryDate.Month() == tx.TransactionDate.Month() &&
			s.EntryDate.Day() == tx.TransactionDate.Day() {
			s.Confidence += 25
			s.Reasons = append(s.Reasons, "تاریخ یکسان")
		} else {
			daysDiff := int(s.EntryDate.Sub(tx.TransactionDate).Hours() / 24)
			if daysDiff < 0 {
				daysDiff = -daysDiff
			}
			if daysDiff <= 3 {
				s.Confidence += 10
				s.Reasons = append(s.Reasons, "تاریخ نزدیک")
			}
		}

		// reference در description
		if tx.ReferenceNumber != "" &&
			(containsCaseInsensitive(s.LineDescription, tx.ReferenceNumber)) {
			s.Confidence += 30
			s.Reasons = append(s.Reasons, "شماره پیگیری مطابق")
		}

		if s.Confidence > 100 {
			s.Confidence = 100
		}
		result = append(result, s)
	}
	return result, nil
}

func containsCaseInsensitive(haystack, needle string) bool {
	if needle == "" {
		return false
	}
	hLen, nLen := len(haystack), len(needle)
	if nLen > hLen {
		return false
	}
	for i := 0; i <= hLen-nLen; i++ {
		match := true
		for j := 0; j < nLen; j++ {
			c1 := haystack[i+j]
			c2 := needle[j]
			if c1 >= 'A' && c1 <= 'Z' {
				c1 += 32
			}
			if c2 >= 'A' && c2 <= 'Z' {
				c2 += 32
			}
			if c1 != c2 {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func (r *bankRepo) ListUnmatchedJournalLines(
	ctx context.Context, tenantID, bankAccountID uuid.UUID, fromDate, toDate time.Time,
) ([]*domain.UnmatchedJournalLine, error) {
	// دریافت ledger_account_id
	bankAcc, err := r.GetAccount(ctx, tenantID, bankAccountID)
	if err != nil {
		return nil, err
	}

	q := `
		SELECT
			jl.id, je.id, je.document_number, je.entry_date,
			COALESCE(jl.description, ''), jl.debit, jl.credit
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE je.tenant_id = $1
		  AND jl.account_id = $2
		  AND je.entry_date BETWEEN $3 AND $4
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND NOT EXISTS (
		    SELECT 1 FROM bank_match_links ml WHERE ml.journal_line_id = jl.id
		  )
		ORDER BY je.entry_date, je.document_number
	`
	rows, err := r.db.Query(ctx, q, tenantID, bankAcc.LedgerAccountID, fromDate, toDate)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.UnmatchedJournalLine{}
	for rows.Next() {
		l := &domain.UnmatchedJournalLine{}
		if err := rows.Scan(
			&l.JournalLineID, &l.JournalEntryID, &l.DocumentNumber, &l.EntryDate,
			&l.Description, &l.Debit, &l.Credit,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		// net از منظر حساب بانک: debit = موجودی افزایش، credit = موجودی کاهش
		l.NetAmount = l.Debit.Sub(l.Credit)
		result = append(result, l)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Reconciliations
// ════════════════════════════════════════════════════════════════

func (r *bankRepo) CreateReconciliation(
	ctx context.Context, rec *domain.BankReconciliation,
) error {
	return r.db.QueryRow(ctx, `
		INSERT INTO bank_reconciliations
		  (tenant_id, bank_account_id, statement_id, reconciliation_date,
		   bank_closing_balance, ledger_closing_balance, difference,
		   total_matched, total_unmatched, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id, created_at`,
		rec.TenantID, rec.BankAccountID, rec.StatementID, rec.ReconciliationDate,
		rec.BankClosingBalance, rec.LedgerClosingBalance, rec.Difference,
		rec.TotalMatched, rec.TotalUnmatched, rec.Notes, rec.CreatedBy,
	).Scan(&rec.ID, &rec.CreatedAt)
}

func (r *bankRepo) GetReconciliation(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.BankReconciliation, error) {
	rec := &domain.BankReconciliation{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, bank_account_id, statement_id, reconciliation_date,
		       bank_closing_balance, ledger_closing_balance, difference,
		       total_matched, total_unmatched, COALESCE(notes,''),
		       status, created_at, created_by
		FROM bank_reconciliations WHERE id=$1 AND tenant_id=$2`,
		id, tenantID).Scan(
		&rec.ID, &rec.TenantID, &rec.BankAccountID, &rec.StatementID, &rec.ReconciliationDate,
		&rec.BankClosingBalance, &rec.LedgerClosingBalance, &rec.Difference,
		&rec.TotalMatched, &rec.TotalUnmatched, &rec.Notes,
		&rec.Status, &rec.CreatedAt, &rec.CreatedBy,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("RECON_NOT_FOUND", "مغایرت‌گیری یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return rec, nil
}

func (r *bankRepo) ListReconciliations(
	ctx context.Context, tenantID, bankAccountID uuid.UUID,
) ([]*domain.BankReconciliation, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, bank_account_id, statement_id, reconciliation_date,
		       bank_closing_balance, ledger_closing_balance, difference,
		       total_matched, total_unmatched, COALESCE(notes,''),
		       status, created_at, created_by
		FROM bank_reconciliations
		WHERE tenant_id=$1 AND bank_account_id=$2
		ORDER BY reconciliation_date DESC`,
		tenantID, bankAccountID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.BankReconciliation{}
	for rows.Next() {
		rec := &domain.BankReconciliation{}
		if err := rows.Scan(
			&rec.ID, &rec.TenantID, &rec.BankAccountID, &rec.StatementID, &rec.ReconciliationDate,
			&rec.BankClosingBalance, &rec.LedgerClosingBalance, &rec.Difference,
			&rec.TotalMatched, &rec.TotalUnmatched, &rec.Notes,
			&rec.Status, &rec.CreatedAt, &rec.CreatedBy,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, rec)
	}
	return result, nil
}

func (r *bankRepo) GetLedgerBalance(
	ctx context.Context, tenantID, bankAccountID uuid.UUID, asOf time.Time,
) (decimal.Decimal, error) {
	bankAcc, err := r.GetAccount(ctx, tenantID, bankAccountID)
	if err != nil {
		return decimal.Zero, err
	}

	var balance decimal.Decimal
	err = r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(jl.debit - jl.credit), 0)
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE je.tenant_id = $1
		  AND jl.account_id = $2
		  AND je.entry_date <= $3
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL`,
		tenantID, bankAcc.LedgerAccountID, asOf,
	).Scan(&balance)
	if err != nil {
		return decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	return balance, nil
}
