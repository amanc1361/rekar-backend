package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type settlementLineRepo struct{ db *pgxpool.Pool }

func NewSettlementLineRepo(db *pgxpool.Pool) domain.SettlementLineRepository {
	return &settlementLineRepo{db: db}
}

// ReplaceForDocument — خطوط تسویه‌ی سند را یکجا جایگزین می‌کند.
// جایگزینی کامل ساده‌تر از diff است و چون تعداد خطوط کم است (۱ تا ۳)
// هزینه‌ای ندارد.
func (r *settlementLineRepo) ReplaceForDocument(
	ctx context.Context, tenantID, documentID uuid.UUID, lines []domain.SettlementLineInput,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`DELETE FROM sales_settlement_lines WHERE tenant_id=$1 AND document_id=$2`,
		tenantID, documentID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	for i, l := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO sales_settlement_lines
			  (tenant_id, document_id, method, amount, cash_account_id, reference, sort_order)
			VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),$7)`,
			tenantID, documentID, string(l.Method), l.Amount, l.CashAccountID, l.Reference, i,
		); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *settlementLineRepo) ListByDocument(
	ctx context.Context, tenantID, documentID uuid.UUID,
) ([]*domain.SettlementLine, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, document_id, method, amount, cash_account_id,
		       COALESCE(reference,''), sort_order, auto_payment_id
		FROM sales_settlement_lines
		WHERE tenant_id=$1 AND document_id=$2
		ORDER BY sort_order`, tenantID, documentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []*domain.SettlementLine{}
	for rows.Next() {
		l := &domain.SettlementLine{}
		var method string
		if err := rows.Scan(&l.ID, &l.TenantID, &l.DocumentID, &method, &l.Amount,
			&l.CashAccountID, &l.Reference, &l.SortOrder, &l.AutoPaymentID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		l.Method = domain.SettlementMethod(method)
		out = append(out, l)
	}
	return out, nil
}

func (r *settlementLineRepo) SetAutoPayment(ctx context.Context, tenantID, lineID, paymentID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE sales_settlement_lines SET auto_payment_id=$1 WHERE id=$2 AND tenant_id=$3`,
		paymentID, lineID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ClearAutoPayments — هنگام ابطال سند، ارجاع پرداخت‌ها پاک می‌شود
func (r *settlementLineRepo) ClearAutoPayments(ctx context.Context, tenantID, documentID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE sales_settlement_lines SET auto_payment_id=NULL WHERE tenant_id=$1 AND document_id=$2`,
		tenantID, documentID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
