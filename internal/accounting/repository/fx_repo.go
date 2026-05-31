package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type fxRepo struct{ db *pgxpool.Pool }

func NewFxRepo(db *pgxpool.Pool) domain.FxRepository {
	return &fxRepo{db: db}
}

// ── Settings ─────────────────────────────────────────────────────

func (r *fxRepo) GetSettings(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.FxSettings, error) {
	s := &domain.FxSettings{}
	err := r.db.QueryRow(ctx, `
		SELECT base_currency_code, fx_gain_account_id, fx_loss_account_id,
		       COALESCE(rate_source, 'manual')
		FROM tenant_settings WHERE tenant_id=$1`,
		tenantID).Scan(&s.BaseCurrency, &s.FxGainAccountID, &s.FxLossAccountID, &s.RateSource)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.FxSettings{BaseCurrency: "IRR", RateSource: "manual"}, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *fxRepo) UpdateSettings(
	ctx context.Context, tenantID uuid.UUID, s *domain.FxSettings,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tenant_settings
		SET fx_gain_account_id = $2, fx_loss_account_id = $3, rate_source = $4,
		    updated_at = NOW()
		WHERE tenant_id = $1`,
		tenantID, s.FxGainAccountID, s.FxLossAccountID, s.RateSource)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ── FC Balances — مانده ارزی هر حساب ────────────────────────────
//
// محاسبه: برای هر (account, currency) که حساب دارای CurrencyCode غیرریال است:
//   - مجموع fc_debit - fc_credit = FC balance
//   - مجموع (debit - credit) IRR = IRR balance ثبت‌شده
//   - avg_rate = IRR balance / FC balance (متوسط نرخ تاریخی)
func (r *fxRepo) GetForeignCurrencyBalances(
	ctx context.Context, tenantID, fyID uuid.UUID, asOf time.Time,
) ([]*domain.CurrencyBalance, error) {
	q := `
		SELECT
			a.id, a.code, a.name, jl.currency_code,
			COALESCE(SUM(CASE WHEN jl.debit > 0 THEN jl.fc_amount ELSE -jl.fc_amount END), 0) AS fc_balance,
			COALESCE(SUM(jl.debit - jl.credit), 0) AS irr_balance
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		WHERE je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND je.entry_date <= $3
		  AND jl.currency_code IS NOT NULL
		  AND jl.currency_code != 'IRR'
		GROUP BY a.id, a.code, a.name, jl.currency_code
		HAVING ABS(COALESCE(SUM(CASE WHEN jl.debit > 0 THEN jl.fc_amount ELSE -jl.fc_amount END), 0)) > 0
		ORDER BY a.code, jl.currency_code
	`
	rows, err := r.db.Query(ctx, q, tenantID, fyID, asOf)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.CurrencyBalance{}
	for rows.Next() {
		b := &domain.CurrencyBalance{}
		if err := rows.Scan(
			&b.AccountID, &b.AccountCode, &b.AccountName, &b.CurrencyCode,
			&b.FCBalance, &b.IRRBalance,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		// محاسبه نرخ متوسط
		if !b.FCBalance.IsZero() {
			b.AvgRate = b.IRRBalance.Div(b.FCBalance)
		}
		result = append(result, b)
	}
	return result, nil
}

// ── Revaluation CRUD ─────────────────────────────────────────────

const fxRevalCols = `
	id, tenant_id, fiscal_year_id, revaluation_date, rates_snapshot,
	total_gain, total_loss, net_amount, journal_entry_id, status,
	COALESCE(notes,''), created_at, created_by, executed_at, executed_by
`

func scanRevaluation(row pgx.Row) (*domain.FxRevaluation, error) {
	rev := &domain.FxRevaluation{}
	var snapshot []byte
	var status string
	err := row.Scan(
		&rev.ID, &rev.TenantID, &rev.FiscalYearID, &rev.RevaluationDate, &snapshot,
		&rev.TotalGain, &rev.TotalLoss, &rev.NetAmount, &rev.JournalEntryID, &status,
		&rev.Notes, &rev.CreatedAt, &rev.CreatedBy, &rev.ExecutedAt, &rev.ExecutedBy,
	)
	if err != nil {
		return nil, err
	}
	rev.Status = domain.FxRevaluationStatus(status)
	if len(snapshot) > 0 {
		raw := map[string]string{}
		if err := json.Unmarshal(snapshot, &raw); err == nil {
			rev.RatesSnapshot = map[string]decimal.Decimal{}
			for k, v := range raw {
				if d, err := decimal.NewFromString(v); err == nil {
					rev.RatesSnapshot[k] = d
				}
			}
		}
	}
	return rev, nil
}

func (r *fxRepo) CreateRevaluation(
	ctx context.Context, rev *domain.FxRevaluation,
) error {
	// تبدیل snapshot به JSON
	snapshotJSON := map[string]string{}
	for k, v := range rev.RatesSnapshot {
		snapshotJSON[k] = v.String()
	}
	snapshotBytes, _ := json.Marshal(snapshotJSON)

	return r.db.QueryRow(ctx, `
		INSERT INTO fx_revaluations
		  (tenant_id, fiscal_year_id, revaluation_date, rates_snapshot,
		   total_gain, total_loss, net_amount, notes, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id, created_at`,
		rev.TenantID, rev.FiscalYearID, rev.RevaluationDate, snapshotBytes,
		rev.TotalGain, rev.TotalLoss, rev.NetAmount, rev.Notes, rev.CreatedBy,
	).Scan(&rev.ID, &rev.CreatedAt)
}

func (r *fxRepo) GetRevaluation(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.FxRevaluation, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+fxRevalCols+` FROM fx_revaluations WHERE id=$1 AND tenant_id=$2`,
		id, tenantID)
	rev, err := scanRevaluation(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("REVAL_NOT_FOUND", "تجدید ارزیابی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	// load lines
	lines, err := r.ListRevaluationLines(ctx, tenantID, id)
	if err == nil {
		rev.Lines = lines
	}
	return rev, nil
}

func (r *fxRepo) ListRevaluations(
	ctx context.Context, tenantID, fyID uuid.UUID,
) ([]*domain.FxRevaluation, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+fxRevalCols+` FROM fx_revaluations
		 WHERE tenant_id=$1 AND fiscal_year_id=$2
		 ORDER BY revaluation_date DESC, created_at DESC`,
		tenantID, fyID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.FxRevaluation{}
	for rows.Next() {
		rev, err := scanRevaluation(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, rev)
	}
	return result, nil
}

func (r *fxRepo) SetRevaluationExecuted(
	ctx context.Context, tenantID, id, journalID, userID uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE fx_revaluations
		SET status='executed', journal_entry_id=$3, executed_at=NOW(), executed_by=$4
		WHERE id=$1 AND tenant_id=$2 AND status='pending'`,
		id, tenantID, journalID, userID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("REVAL_NOT_PENDING", "تجدید ارزیابی در وضعیت pending نیست", 409)
	}
	return nil
}

func (r *fxRepo) SetRevaluationCancelled(
	ctx context.Context, tenantID, id uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE fx_revaluations SET status='cancelled'
		WHERE id=$1 AND tenant_id=$2 AND status='pending'`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("REVAL_NOT_PENDING", "فقط تجدید ارزیابی pending قابل لغو است", 409)
	}
	return nil
}

// ── Revaluation Lines ────────────────────────────────────────────

func (r *fxRepo) CreateRevaluationLines(
	ctx context.Context, lines []*domain.FxRevaluationLine,
) error {
	if len(lines) == 0 {
		return nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	for _, l := range lines {
		_, err := tx.Exec(ctx, `
			INSERT INTO fx_revaluation_lines
			  (revaluation_id, tenant_id, account_id, currency_code,
			   fc_balance, old_irr_balance, new_rate, new_irr_balance, difference)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			l.RevaluationID, l.TenantID, l.AccountID, l.CurrencyCode,
			l.FCBalance, l.OldIRRBalance, l.NewRate, l.NewIRRBalance, l.Difference,
		)
		if err != nil {
			return apperror.ErrInternal.Wrap(fmt.Errorf("insert reval line: %w", err))
		}
	}
	return tx.Commit(ctx)
}

func (r *fxRepo) ListRevaluationLines(
	ctx context.Context, tenantID, revID uuid.UUID,
) ([]*domain.FxRevaluationLine, error) {
	rows, err := r.db.Query(ctx, `
		SELECT l.id, l.revaluation_id, l.tenant_id, l.account_id,
		       a.code, a.name, l.currency_code,
		       l.fc_balance, l.old_irr_balance, l.new_rate, l.new_irr_balance, l.difference
		FROM fx_revaluation_lines l
		JOIN ledger_accounts a ON a.id = l.account_id
		WHERE l.tenant_id=$1 AND l.revaluation_id=$2
		ORDER BY a.code, l.currency_code`,
		tenantID, revID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.FxRevaluationLine{}
	for rows.Next() {
		l := &domain.FxRevaluationLine{}
		if err := rows.Scan(
			&l.ID, &l.RevaluationID, &l.TenantID, &l.AccountID,
			&l.AccountCode, &l.AccountName, &l.CurrencyCode,
			&l.FCBalance, &l.OldIRRBalance, &l.NewRate, &l.NewIRRBalance, &l.Difference,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, l)
	}
	return result, nil
}
