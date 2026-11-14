package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type transactionRepo struct {
	db *pgxpool.Pool
}

func NewTransactionRepo(db *pgxpool.Pool) domain.TransactionRepository {
	return &transactionRepo{db: db}
}

const txCols = `
	id, tenant_id, order_id, provider, gateway_id, status,
	amount, currency_code,
	COALESCE(provider_authority, ''), COALESCE(provider_ref_id, ''),
	COALESCE(callback_url, ''), COALESCE(return_url, ''),
	initiated_at, completed_at,
	COALESCE(failure_code, ''), COALESCE(failure_reason, ''),
	raw_initiate_response, raw_verify_response,
	COALESCE(client_ip, ''), COALESCE(user_agent, ''),
	version`

func scanTransaction(row pgx.Row) (*domain.PaymentTransaction, error) {
	t := &domain.PaymentTransaction{}
	err := row.Scan(
		&t.ID, &t.TenantID, &t.OrderID, &t.Provider, &t.GatewayID, &t.Status,
		&t.Amount, &t.CurrencyCode,
		&t.ProviderAuthority, &t.ProviderRefID,
		&t.CallbackURL, &t.ReturnURL,
		&t.InitiatedAt, &t.CompletedAt,
		&t.FailureCode, &t.FailureReason,
		&t.RawInitiateResponse, &t.RawVerifyResponse,
		&t.ClientIP, &t.UserAgent,
		&t.Version,
	)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// ─── Create ───────────────────────────────────────────────────────

func (r *transactionRepo) Create(ctx context.Context, t *domain.PaymentTransaction) error {
	err := r.db.QueryRow(ctx, `
		INSERT INTO payment_transactions (
			tenant_id, order_id, provider, gateway_id, status,
			amount, currency_code,
			provider_authority, provider_ref_id,
			callback_url, return_url,
			failure_code, failure_reason,
			raw_initiate_response, raw_verify_response,
			client_ip, user_agent
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7,
			NULLIF($8, ''), NULLIF($9, ''),
			NULLIF($10, ''), NULLIF($11, ''),
			NULLIF($12, ''), NULLIF($13, ''),
			$14, $15,
			NULLIF($16, ''), NULLIF($17, '')
		)
		RETURNING id, initiated_at, version`,
		t.TenantID, t.OrderID, t.Provider, t.GatewayID, t.Status,
		t.Amount, t.CurrencyCode,
		t.ProviderAuthority, t.ProviderRefID,
		t.CallbackURL, t.ReturnURL,
		t.FailureCode, t.FailureReason,
		nullableBytes(t.RawInitiateResponse), nullableBytes(t.RawVerifyResponse),
		t.ClientIP, t.UserAgent,
	).Scan(&t.ID, &t.InitiatedAt, &t.Version)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// nullableBytes — اگر slice خالی باشد nil برمی‌گرداند (که در DB null می‌شود)
func nullableBytes(b []byte) interface{} {
	if len(b) == 0 {
		return nil
	}
	return b
}

// ─── UpdateAfterInitiate ──────────────────────────────────────────
//
// بعد از Initiate موفق در gateway، transaction را به status=pending می‌بریم
// و authority + raw_initiate_response را ذخیره می‌کنیم.
//
// چرا یک method جدا؟ چون UpdateStatus برای verify-mode است و فیلدهای
// مختلفی به‌روز می‌کند (مثل completed_at، failure_*). بهتر است هرکدام
// metode‌ی خاص خود را داشته باشد تا semantics واضح باشد.
func (r *transactionRepo) UpdateAfterInitiate(
	ctx context.Context, id uuid.UUID, expectedVersion int, authority string, rawResponse []byte,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE payment_transactions
		SET status = 'pending',
		    provider_authority = NULLIF($3, ''),
		    raw_initiate_response = $4,
		    version = version + 1
		WHERE id = $1 AND version = $2`,
		id, expectedVersion, authority, nullableBytes(rawResponse),
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CONCURRENT_UPDATE",
			"تراکنش توسط فرایند دیگری به‌روز شده", 409)
	}
	return nil
}

// ─── GetByID ──────────────────────────────────────────────────────

func (r *transactionRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.PaymentTransaction, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+txCols+` FROM payment_transactions WHERE id = $1`,
		id,
	)
	t, err := scanTransaction(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("TRANSACTION_NOT_FOUND", "تراکنش پرداخت یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

// ─── GetByAuthority ───────────────────────────────────────────────

func (r *transactionRepo) GetByAuthority(
	ctx context.Context, provider, authority string,
) (*domain.PaymentTransaction, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+txCols+` FROM payment_transactions
		 WHERE provider = $1 AND provider_authority = $2`,
		provider, authority,
	)
	t, err := scanTransaction(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("TRANSACTION_NOT_FOUND",
			"تراکنشی با این authority یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

// ─── ListByOrder ──────────────────────────────────────────────────

func (r *transactionRepo) ListByOrder(
	ctx context.Context, orderID uuid.UUID,
) ([]*domain.PaymentTransaction, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+txCols+` FROM payment_transactions
		 WHERE order_id = $1
		 ORDER BY initiated_at DESC`,
		orderID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.PaymentTransaction
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}
	return out, nil
}

// ─── UpdateStatus — با optimistic locking ────────────────────────
//
// چرا locking؟
//   - User می‌تواند چندبار callback URL را open کند (refresh)
//   - Gateway می‌تواند callback را چندبار retry بزند
//   - بدون locking، ممکن است order status را چندبار تغییر دهیم
//
// راه حل:
//
//	UPDATE با WHERE id=$ AND version=$expected
//	اگر rows_affected=0، یعنی concurrent update — error می‌دهیم
//	caller می‌تواند fresh state را بخواند و decide کند
func (r *transactionRepo) UpdateStatus(
	ctx context.Context, id uuid.UUID, expectedVersion int, u *domain.TransactionUpdate,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE payment_transactions
		SET status = $3,
		    provider_ref_id = COALESCE(NULLIF($4, ''), provider_ref_id),
		    completed_at = COALESCE($5, completed_at),
		    failure_code = NULLIF($6, ''),
		    failure_reason = NULLIF($7, ''),
		    raw_verify_response = COALESCE($8, raw_verify_response),
		    version = version + 1
		WHERE id = $1 AND version = $2`,
		id, expectedVersion,
		u.Status,
		u.ProviderRefID,
		u.CompletedAt,
		u.FailureCode, u.FailureReason,
		nullableBytes(u.RawVerifyResponse),
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CONCURRENT_UPDATE",
			"تراکنش توسط فرایند دیگری به‌روز شده — لطفاً دوباره تلاش کنید", 409)
	}
	return nil
}
