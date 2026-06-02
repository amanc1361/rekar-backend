package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type chequeRepo struct{ db *pgxpool.Pool }

func NewChequeRepo(db *pgxpool.Pool) domain.ChequeRepository {
	return &chequeRepo{db: db}
}

// ════════════════════════════════════════════════════════════════
// Cheque CRUD
// ════════════════════════════════════════════════════════════════

const chequeCols = `
	c.id, c.tenant_id, c.direction, c.cheque_number, COALESCE(c.cheque_serial,''),
	c.amount, c.currency_code, c.issue_date, c.due_date,
	c.bank_name, COALESCE(c.branch_name,''), c.bank_account_id,
	c.counterparty_id, c.counterparty_name, COALESCE(c.payer_name,''),
	c.status, c.notes_account_id, COALESCE(c.description,''), COALESCE(c.notes,''),
	c.created_at, c.created_by, c.updated_at,
	COALESCE(ba.bank_name || ' - ' || ba.account_number, ''),
	COALESCE(fs.name, ''),
	(c.due_date - CURRENT_DATE)::INT
`

func scanCheque(row pgx.Row) (*domain.Cheque, error) {
	c := &domain.Cheque{}
	var direction, status string
	err := row.Scan(
		&c.ID, &c.TenantID, &direction, &c.ChequeNumber, &c.ChequeSerial,
		&c.Amount, &c.CurrencyCode, &c.IssueDate, &c.DueDate,
		&c.BankName, &c.BranchName, &c.BankAccountID,
		&c.CounterpartyID, &c.CounterpartyName, &c.PayerName,
		&status, &c.NotesAccountID, &c.Description, &c.Notes,
		&c.CreatedAt, &c.CreatedBy, &c.UpdatedAt,
		&c.BankAccountName, &c.CounterpartyName2, &c.DaysUntilDue,
	)
	if err != nil {
		return nil, err
	}
	c.Direction = domain.ChequeDirection(direction)
	c.Status = domain.ChequeStatus(status)

	// urgency
	switch {
	case c.DaysUntilDue < 0 && c.Status != domain.ChequeStatusCleared &&
		c.Status != domain.ChequeStatusCancelled && c.Status != domain.ChequeStatusBounced:
		c.Urgency = "overdue"
	case c.DaysUntilDue <= 3:
		c.Urgency = "urgent"
	case c.DaysUntilDue <= 7:
		c.Urgency = "soon"
	case c.DaysUntilDue <= 30:
		c.Urgency = "upcoming"
	default:
		c.Urgency = "future"
	}
	return c, nil
}

func (r *chequeRepo) Create(
	ctx context.Context, in *domain.CreateChequeInput,
) (*domain.Cheque, error) {
	cur := in.CurrencyCode
	if cur == "" {
		cur = "IRR"
	}
	// تعیین status اولیه
	var initialStatus domain.ChequeStatus
	if in.Direction == domain.ChequeReceived {
		initialStatus = domain.ChequeStatusInHand
	} else {
		initialStatus = domain.ChequeStatusIssued
	}

	row := r.db.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO checks
			  (tenant_id, direction, cheque_number, cheque_serial, amount, currency_code,
			   issue_date, due_date, bank_name, branch_name, bank_account_id,
			   counterparty_id, counterparty_name, payer_name,
			   status, notes_account_id, description, notes, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
			RETURNING *
		)
		SELECT `+chequeCols+`
		FROM ins c
		LEFT JOIN bank_accounts ba ON ba.id = c.bank_account_id
		LEFT JOIN floating_subs fs ON fs.id = c.counterparty_id`,
		in.TenantID, string(in.Direction), in.ChequeNumber, in.ChequeSerial,
		in.Amount, cur, in.IssueDate, in.DueDate,
		in.BankName, in.BranchName, in.BankAccountID,
		in.CounterpartyID, in.CounterpartyName, in.PayerName,
		string(initialStatus), in.NotesAccountID, in.Description, in.Notes,
		in.CreatedBy,
	)
	c, err := scanCheque(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_CHEQUE",
				"چک با این شماره از این بانک قبلاً ثبت شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *chequeRepo) GetByID(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Cheque, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+chequeCols+`
		 FROM checks c
		 LEFT JOIN bank_accounts ba ON ba.id = c.bank_account_id
		 LEFT JOIN floating_subs fs ON fs.id = c.counterparty_id
		 WHERE c.id=$1 AND c.tenant_id=$2`,
		id, tenantID)
	c, err := scanCheque(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CHEQUE_NOT_FOUND", "چک یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *chequeRepo) Update(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateChequeInput,
) (*domain.Cheque, error) {
	// چک: فقط در حالت‌های اولیه قابل ویرایش
	var status string
	err := r.db.QueryRow(ctx,
		`SELECT status FROM checks WHERE id=$1 AND tenant_id=$2`, id, tenantID,
	).Scan(&status)
	if err != nil {
		return nil, apperror.New("CHEQUE_NOT_FOUND", "چک یافت نشد", 404)
	}
	if status != "in_hand" && status != "issued" {
		return nil, apperror.New("CHEQUE_LOCKED",
			"چک پس از عملیات قابل ویرایش نیست. ابتدا رویدادهای آن را برگردانید.", 409)
	}

	_, err = r.db.Exec(ctx, `
		UPDATE checks SET
			cheque_number=$1, cheque_serial=$2, amount=$3,
			issue_date=$4, due_date=$5, bank_name=$6, branch_name=$7,
			counterparty_name=$8, payer_name=$9,
			description=$10, notes=$11, updated_at=NOW()
		WHERE id=$12 AND tenant_id=$13`,
		in.ChequeNumber, in.ChequeSerial, in.Amount,
		in.IssueDate, in.DueDate, in.BankName, in.BranchName,
		in.CounterpartyName, in.PayerName,
		in.Description, in.Notes,
		id, tenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetByID(ctx, tenantID, id)
}

func (r *chequeRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// فقط چک‌های در حالت اولیه قابل حذف
	var status string
	err := r.db.QueryRow(ctx,
		`SELECT status FROM checks WHERE id=$1 AND tenant_id=$2`, id, tenantID,
	).Scan(&status)
	if err != nil {
		return apperror.New("CHEQUE_NOT_FOUND", "چک یافت نشد", 404)
	}
	// بررسی events
	var n int
	_ = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM check_events WHERE check_id=$1`, id,
	).Scan(&n)
	if n > 1 { // > 1 چون event ایجاد اولیه را در نظر بگیریم
		return apperror.New("HAS_EVENTS",
			"چک رویدادهای متعدد دارد و قابل حذف نیست. می‌توانید آن را ابطال کنید.", 409)
	}
	_, err = r.db.Exec(ctx,
		`DELETE FROM checks WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *chequeRepo) UpdateStatus(
	ctx context.Context, tenantID, id uuid.UUID, status domain.ChequeStatus,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE checks SET status=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3`,
		string(status), id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *chequeRepo) UpdateBankAccount(
	ctx context.Context, tenantID, id uuid.UUID, bankAccountID *uuid.UUID,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE checks SET bank_account_id=$1, updated_at=NOW() WHERE id=$2 AND tenant_id=$3`,
		bankAccountID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *chequeRepo) UpdateCounterparty(
	ctx context.Context, tenantID, id uuid.UUID, counterpartyID *uuid.UUID, name string,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE checks SET counterparty_id=$1, counterparty_name=$2, updated_at=NOW()
		 WHERE id=$3 AND tenant_id=$4`,
		counterpartyID, name, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// List with filters
// ════════════════════════════════════════════════════════════════

func (r *chequeRepo) List(
	ctx context.Context, tenantID uuid.UUID, f domain.ChequeListFilters,
) ([]*domain.Cheque, error) {
	args := []any{tenantID}
	where := []string{"c.tenant_id=$1"}
	i := 2

	if f.Direction != nil {
		where = append(where, fmt.Sprintf("c.direction=$%d", i))
		args = append(args, string(*f.Direction))
		i++
	}
	if f.Status != nil {
		where = append(where, fmt.Sprintf("c.status=$%d", i))
		args = append(args, string(*f.Status))
		i++
	}
	if f.FromDate != nil {
		where = append(where, fmt.Sprintf("c.due_date >= $%d", i))
		args = append(args, *f.FromDate)
		i++
	}
	if f.ToDate != nil {
		where = append(where, fmt.Sprintf("c.due_date <= $%d", i))
		args = append(args, *f.ToDate)
		i++
	}
	if f.Counterparty != nil {
		where = append(where, fmt.Sprintf("c.counterparty_id=$%d", i))
		args = append(args, *f.Counterparty)
		i++
	}
	if f.BankAccount != nil {
		where = append(where, fmt.Sprintf("c.bank_account_id=$%d", i))
		args = append(args, *f.BankAccount)
		i++
	}
	if f.OnlyActive {
		where = append(where, "c.status NOT IN ('cleared','cancelled','bounced','returned_to_payer','endorsed')")
	}
	if f.Search != "" {
		where = append(where, fmt.Sprintf("(c.cheque_number ILIKE $%d OR c.counterparty_name ILIKE $%d)", i, i))
		args = append(args, "%"+f.Search+"%")
		i++
	}

	q := `SELECT ` + chequeCols + `
		FROM checks c
		LEFT JOIN bank_accounts ba ON ba.id = c.bank_account_id
		LEFT JOIN floating_subs fs ON fs.id = c.counterparty_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY c.due_date ASC, c.created_at DESC`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.Cheque{}
	for rows.Next() {
		c, err := scanCheque(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Events
// ════════════════════════════════════════════════════════════════

func (r *chequeRepo) CreateEvent(ctx context.Context, evt *domain.ChequeEvent) error {
	return r.db.QueryRow(ctx, `
		INSERT INTO check_events
		  (tenant_id, check_id, event_type, event_date,
		   related_bank_account_id, related_counterparty_id,
		   reason, journal_entry_id, fee_amount, description, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id, created_at`,
		evt.TenantID, evt.ChequeID, string(evt.EventType), evt.EventDate,
		evt.RelatedBankAccountID, evt.RelatedCounterpartyID,
		evt.Reason, evt.JournalEntryID, evt.FeeAmount, evt.Description, evt.CreatedBy,
	).Scan(&evt.ID, &evt.CreatedAt)
}

func (r *chequeRepo) ListEvents(
	ctx context.Context, tenantID, chequeID uuid.UUID,
) ([]*domain.ChequeEvent, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			e.id, e.tenant_id, e.check_id, e.event_type, e.event_date,
			e.related_bank_account_id, e.related_counterparty_id,
			COALESCE(e.reason,''), e.journal_entry_id, e.fee_amount,
			COALESCE(e.description,''), e.created_at, e.created_by,
			COALESCE(ba.bank_name || ' - ' || ba.account_number, ''),
			COALESCE(fs.name, ''),
			COALESCE(je.document_number, 0)
		FROM check_events e
		LEFT JOIN bank_accounts ba ON ba.id = e.related_bank_account_id
		LEFT JOIN floating_subs fs ON fs.id = e.related_counterparty_id
		LEFT JOIN journal_entries je ON je.id = e.journal_entry_id
		WHERE e.tenant_id=$1 AND e.check_id=$2
		ORDER BY e.event_date, e.created_at`,
		tenantID, chequeID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.ChequeEvent{}
	for rows.Next() {
		e := &domain.ChequeEvent{}
		var evtType string
		err := rows.Scan(
			&e.ID, &e.TenantID, &e.ChequeID, &evtType, &e.EventDate,
			&e.RelatedBankAccountID, &e.RelatedCounterpartyID,
			&e.Reason, &e.JournalEntryID, &e.FeeAmount,
			&e.Description, &e.CreatedAt, &e.CreatedBy,
			&e.RelatedBankAccountName, &e.RelatedCounterpartyName, &e.DocumentNumber,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		e.EventType = domain.ChequeEventType(evtType)
		result = append(result, e)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Stats
// ════════════════════════════════════════════════════════════════

func (r *chequeRepo) GetStats(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.ChequeStats, error) {
	stats := &domain.ChequeStats{}
	err := r.db.QueryRow(ctx, `
		SELECT
			-- Received in_hand
			COALESCE(COUNT(*) FILTER (WHERE direction='received' AND status='in_hand'), 0),
			COALESCE(SUM(amount) FILTER (WHERE direction='received' AND status='in_hand'), 0),
			-- Received deposited
			COALESCE(COUNT(*) FILTER (WHERE direction='received' AND status='deposited'), 0),
			COALESCE(SUM(amount) FILTER (WHERE direction='received' AND status='deposited'), 0),
			-- Issued active
			COALESCE(COUNT(*) FILTER (WHERE direction='issued' AND status='issued'), 0),
			COALESCE(SUM(amount) FILTER (WHERE direction='issued' AND status='issued'), 0),
			-- Overdue
			COALESCE(COUNT(*) FILTER (WHERE due_date < CURRENT_DATE AND direction='received' AND status IN ('in_hand','deposited')), 0),
			COALESCE(COUNT(*) FILTER (WHERE due_date < CURRENT_DATE AND direction='issued' AND status='issued'), 0),
			COALESCE(SUM(amount) FILTER (WHERE due_date < CURRENT_DATE AND status IN ('in_hand','deposited','issued')), 0),
			-- Upcoming (7 days)
			COALESCE(COUNT(*) FILTER (WHERE due_date BETWEEN CURRENT_DATE AND CURRENT_DATE + 7 AND direction='received' AND status IN ('in_hand','deposited')), 0),
			COALESCE(COUNT(*) FILTER (WHERE due_date BETWEEN CURRENT_DATE AND CURRENT_DATE + 7 AND direction='issued' AND status='issued'), 0),
			COALESCE(SUM(amount) FILTER (WHERE due_date BETWEEN CURRENT_DATE AND CURRENT_DATE + 7 AND status IN ('in_hand','deposited','issued')), 0),
			-- Bounced
			COALESCE(COUNT(*) FILTER (WHERE status='bounced' AND issue_date >= DATE_TRUNC('year', CURRENT_DATE)), 0),
			COALESCE(SUM(amount) FILTER (WHERE status='bounced' AND issue_date >= DATE_TRUNC('year', CURRENT_DATE)), 0)
		FROM checks WHERE tenant_id=$1`,
		tenantID,
	).Scan(
		&stats.ReceivedInHand, &stats.ReceivedInHandAmount,
		&stats.ReceivedDeposited, &stats.ReceivedDepositedAmount,
		&stats.IssuedActive, &stats.IssuedActiveAmount,
		&stats.OverdueReceived, &stats.OverdueIssued, &stats.OverdueAmount,
		&stats.UpcomingReceived, &stats.UpcomingIssued, &stats.UpcomingAmount,
		&stats.BouncedCount, &stats.BouncedAmount,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return stats, nil
}

// ════════════════════════════════════════════════════════════════
// Calendar
// ════════════════════════════════════════════════════════════════

func (r *chequeRepo) GetCalendar(
	ctx context.Context, tenantID uuid.UUID, fromDate, toDate time.Time,
) ([]*domain.Cheque, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+chequeCols+`
		FROM checks c
		LEFT JOIN bank_accounts ba ON ba.id = c.bank_account_id
		LEFT JOIN floating_subs fs ON fs.id = c.counterparty_id
		WHERE c.tenant_id=$1
		  AND c.due_date BETWEEN $2 AND $3
		  AND c.status NOT IN ('cleared','cancelled','bounced','returned_to_payer','endorsed')
		ORDER BY c.due_date ASC`,
		tenantID, fromDate, toDate)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.Cheque{}
	for rows.Next() {
		c, err := scanCheque(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Settings
// ════════════════════════════════════════════════════════════════

func (r *chequeRepo) GetSettings(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.ChequeSettings, error) {
	s := &domain.ChequeSettings{}
	err := r.db.QueryRow(ctx, `
		SELECT
			notes_receivable_account_id,
			notes_payable_account_id,
			notes_in_collection_account_id
		FROM tenant_settings WHERE tenant_id=$1`,
		tenantID,
	).Scan(&s.NotesReceivableAccountID, &s.NotesPayableAccountID, &s.NotesInCollectionAccountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.ChequeSettings{}, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *chequeRepo) UpdateSettings(
	ctx context.Context, tenantID uuid.UUID, s *domain.ChequeSettings,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tenant_settings SET
			notes_receivable_account_id = $1,
			notes_payable_account_id = $2,
			notes_in_collection_account_id = $3,
			updated_at = NOW()
		WHERE tenant_id = $4`,
		s.NotesReceivableAccountID, s.NotesPayableAccountID,
		s.NotesInCollectionAccountID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// FindLastAccountForSub — آخرین حساب ledger که این sub در آن استفاده شده
func (r *chequeRepo) FindLastAccountForSub(
	ctx context.Context, tenantID, subID uuid.UUID,
) (uuid.UUID, error) {
	var accountID uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT jl.account_id
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE je.tenant_id = $1
		  AND jl.floating_sub_id = $2
		  AND je.deleted_at IS NULL
		ORDER BY je.entry_date DESC, je.created_at DESC
		LIMIT 1`,
		tenantID, subID,
	).Scan(&accountID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, apperror.New("NO_DEFAULT_ACCOUNT",
				"حساب پیش‌فرض برای این طرف معامله یافت نشد", 400)
		}
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	return accountID, nil
}

// suppress unused
var _ = decimal.Zero
