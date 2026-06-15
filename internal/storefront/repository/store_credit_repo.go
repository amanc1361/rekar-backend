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

type storeCreditRepo struct {
	db *pgxpool.Pool
}

func NewStoreCreditRepo(db *pgxpool.Pool) domain.StoreCreditRepository {
	return &storeCreditRepo{db: db}
}

// GetByCustomer مانده فعلی اعتبار مشتری
func (r *storeCreditRepo) GetByCustomer(
	ctx context.Context, tenantID, customerID uuid.UUID,
) (*domain.StoreCredit, error) {
	c := &domain.StoreCredit{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, customer_id, balance,
		       COALESCE(notes, ''), expires_at, created_at, updated_at
		FROM store_credits
		WHERE tenant_id = $1 AND customer_id = $2`,
		tenantID, customerID,
	).Scan(
		&c.ID, &c.TenantID, &c.CustomerID, &c.Balance,
		&c.Notes, &c.ExpiresAt, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		// مشتری هیچ اعتباری ندارد — یک رکورد خالی برگردان
		return &domain.StoreCredit{
			TenantID:   tenantID,
			CustomerID: customerID,
			Balance:    decimal.Zero,
		}, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

// DebitInTx کسر اعتبار (در tx اصلی checkout)
func (r *storeCreditRepo) DebitInTx(
	ctx context.Context, tx pgx.Tx,
	tenantID, customerID uuid.UUID, amount decimal.Decimal,
	referenceID uuid.UUID, notes string,
) error {
	if amount.IsNegative() || amount.IsZero() {
		return apperror.New("INVALID_AMOUNT",
			"مبلغ اعتبار باید مثبت باشد", 400)
	}

	// قفل گرفتن روی رکورد اعتبار با FOR UPDATE
	var creditID uuid.UUID
	var balance decimal.Decimal
	err := tx.QueryRow(ctx, `
		SELECT id, balance
		FROM store_credits
		WHERE tenant_id = $1 AND customer_id = $2
		FOR UPDATE`,
		tenantID, customerID,
	).Scan(&creditID, &balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("INSUFFICIENT_CREDIT",
			"این مشتری اعتبار فروشگاهی ندارد", 400)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if balance.LessThan(amount) {
		return apperror.New("INSUFFICIENT_CREDIT",
			"اعتبار فروشگاهی مشتری کافی نیست", 400)
	}

	// کسر
	_, err = tx.Exec(ctx, `
		UPDATE store_credits
		SET balance = balance - $2, updated_at = NOW()
		WHERE id = $1`,
		creditID, amount,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// ثبت movement
	_, err = tx.Exec(ctx, `
		INSERT INTO store_credit_movements (
			tenant_id, store_credit_id, direction, amount,
			source, reference_id, notes
		) VALUES ($1, $2, 'debit', $3, 'pos_sale', $4, NULLIF($5, ''))`,
		tenantID, creditID, amount, referenceID, notes,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// Credit شارژ اعتبار (بازگشت کالا، گیفت‌کارت)
func (r *storeCreditRepo) Credit(
	ctx context.Context, tenantID, customerID uuid.UUID,
	amount decimal.Decimal, source string, referenceID *uuid.UUID,
	notes string, createdBy uuid.UUID,
) error {
	if amount.IsNegative() || amount.IsZero() {
		return apperror.New("INVALID_AMOUNT",
			"مبلغ شارژ باید مثبت باشد", 400)
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	// upsert store_credit
	var creditID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO store_credits (tenant_id, customer_id, balance)
		VALUES ($1, $2, $3)
		ON CONFLICT (tenant_id, customer_id) DO UPDATE
		SET balance = store_credits.balance + EXCLUDED.balance,
		    updated_at = NOW()
		RETURNING id`,
		tenantID, customerID, amount,
	).Scan(&creditID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO store_credit_movements (
			tenant_id, store_credit_id, direction, amount,
			source, reference_id, notes, created_by
		) VALUES ($1, $2, 'credit', $3, $4, $5, NULLIF($6, ''), $7)`,
		tenantID, creditID, amount, source, referenceID, notes, createdBy,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	return tx.Commit(ctx)
}
