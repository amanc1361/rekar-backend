package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/shopspring/decimal"
)

type sessionRepo struct {
	db *pgxpool.Pool
}

func NewSessionRepo(db *pgxpool.Pool) domain.SessionRepository {
	return &sessionRepo{db: db}
}

const sessionCols = `
	s.id, s.tenant_id, s.register_id, s.cashier_id,
	s.opened_at, s.closed_at,
	s.opening_cash, s.closing_cash_counted, s.closing_cash_expected, s.cash_variance,
	s.total_sales, s.total_cash, s.total_card, s.total_cheque, s.total_other, s.sales_count,
	COALESCE(s.notes, ''), s.created_at, s.updated_at,
	COALESCE(c.full_name, ''), COALESCE(r.name, '')`

func scanSession(row pgx.Row) (*domain.Session, error) {
	s := &domain.Session{}
	err := row.Scan(
		&s.ID, &s.TenantID, &s.RegisterID, &s.CashierID,
		&s.OpenedAt, &s.ClosedAt,
		&s.OpeningCash, &s.ClosingCashCounted, &s.ClosingCashExpected, &s.CashVariance,
		&s.TotalSales, &s.TotalCash, &s.TotalCard, &s.TotalCheque, &s.TotalOther, &s.SalesCount,
		&s.Notes, &s.CreatedAt, &s.UpdatedAt,
		&s.CashierName, &s.RegisterName,
	)
	if err != nil {
		return nil, err
	}
	s.IsOpen = s.ClosedAt == nil
	return s, nil
}

func (r *sessionRepo) Open(
	ctx context.Context, in *domain.OpenSessionInput,
) (*domain.Session, error) {
	// تلاش insert — اگر unique constraint بخورد یعنی register قبلاً session باز دارد
	_, err := r.db.Exec(ctx, `
		INSERT INTO pos_sessions
			(tenant_id, register_id, cashier_id, opening_cash)
		VALUES ($1, $2, $3, $4)`,
		in.TenantID, in.RegisterID, in.CashierID, in.OpeningCash,
	)
	if err != nil {
		// duplicate = there's already an open session on this register
		if isUniqueViolation(err, "uq_session_register_open") {
			return nil, apperror.New("REGISTER_BUSY",
				"این صندوق در حال حاضر شیفت باز دارد", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	// fetch تازه ساخته شده
	row := r.db.QueryRow(ctx, `
		SELECT `+sessionCols+`
		FROM pos_sessions s
		LEFT JOIN pos_cashiers c ON c.id = s.cashier_id
		LEFT JOIN pos_registers r ON r.id = s.register_id
		WHERE s.register_id = $1 AND s.closed_at IS NULL`,
		in.RegisterID,
	)
	return scanSession(row)
}

func (r *sessionRepo) GetByID(
	ctx context.Context, id, tenantID uuid.UUID,
) (*domain.Session, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+sessionCols+`
		FROM pos_sessions s
		LEFT JOIN pos_cashiers c ON c.id = s.cashier_id
		LEFT JOIN pos_registers r ON r.id = s.register_id
		WHERE s.id = $1 AND s.tenant_id = $2`,
		id, tenantID,
	)
	sess, err := scanSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SESSION_NOT_FOUND", "شیفت یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return sess, nil
}

func (r *sessionRepo) GetOpenForCashier(
	ctx context.Context, cashierID uuid.UUID,
) (*domain.Session, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+sessionCols+`
		FROM pos_sessions s
		LEFT JOIN pos_cashiers c ON c.id = s.cashier_id
		LEFT JOIN pos_registers r ON r.id = s.register_id
		WHERE s.cashier_id = $1 AND s.closed_at IS NULL
		LIMIT 1`,
		cashierID,
	)
	sess, err := scanSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil // no open session — not an error
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return sess, nil
}

func (r *sessionRepo) GetOpenForRegister(
	ctx context.Context, registerID uuid.UUID,
) (*domain.Session, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+sessionCols+`
		FROM pos_sessions s
		LEFT JOIN pos_cashiers c ON c.id = s.cashier_id
		LEFT JOIN pos_registers r ON r.id = s.register_id
		WHERE s.register_id = $1 AND s.closed_at IS NULL
		LIMIT 1`,
		registerID,
	)
	sess, err := scanSession(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return sess, nil
}

func (r *sessionRepo) Close(
	ctx context.Context, in *domain.CloseSessionInput,
	expectedCash decimal.Decimal,
	totals domain.SessionTotals,
) (*domain.Session, error) {
	variance := in.ClosingCashCounted.Sub(expectedCash)

	_, err := r.db.Exec(ctx, `
		UPDATE pos_sessions SET
			closed_at = NOW(),
			closing_cash_counted = $3,
			closing_cash_expected = $4,
			cash_variance = $5,
			total_sales = $6,
			total_cash = $7,
			total_card = $8,
			total_cheque = $9,
			total_other = $10,
			sales_count = $11,
			notes = NULLIF($12, ''),
			updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND closed_at IS NULL`,
		in.SessionID, in.TenantID,
		in.ClosingCashCounted, expectedCash, variance,
		totals.TotalSales, totals.TotalCash, totals.TotalCard,
		totals.TotalCheque, totals.TotalOther, totals.SalesCount,
		in.Notes,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetByID(ctx, in.SessionID, in.TenantID)
}

func (r *sessionRepo) List(
	ctx context.Context, tenantID uuid.UUID, openOnly bool, limit int,
) ([]*domain.Session, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `SELECT ` + sessionCols + `
		FROM pos_sessions s
		LEFT JOIN pos_cashiers c ON c.id = s.cashier_id
		LEFT JOIN pos_registers r ON r.id = s.register_id
		WHERE s.tenant_id = $1`
	if openOnly {
		q += ` AND s.closed_at IS NULL`
	}
	q += ` ORDER BY s.opened_at DESC LIMIT $2`

	rows, err := r.db.Query(ctx, q, tenantID, limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.Session
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, s)
	}
	return out, nil
}

// ── helpers ────────────────────────────────────────────────────────

// isUniqueViolation چک می‌کند آیا error مربوط به unique constraint name مشخص است
func isUniqueViolation(err error, constraintName string) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return contains(msg, "23505") && contains(msg, constraintName)
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
