package repository

import (
	"context"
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

type currencyRepo struct{ db *pgxpool.Pool }

func NewCurrencyRepo(db *pgxpool.Pool) domain.CurrencyRepository {
	return &currencyRepo{db: db}
}

func (r *currencyRepo) List(ctx context.Context) ([]*domain.Currency, error) {
	rows, err := r.db.Query(ctx,
		`SELECT code, name, symbol, decimal_places, is_active FROM currencies WHERE is_active=true ORDER BY code`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	results := []*domain.Currency{}
	for rows.Next() {
		c := &domain.Currency{}
		if err := rows.Scan(&c.Code, &c.Name, &c.Symbol, &c.DecimalPlaces, &c.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, c)
	}
	return results, nil
}

func (r *currencyRepo) GetByCode(ctx context.Context, code string) (*domain.Currency, error) {
	c := &domain.Currency{}
	err := r.db.QueryRow(ctx,
		`SELECT code, name, symbol, decimal_places, is_active FROM currencies WHERE code=$1`,
		code).Scan(&c.Code, &c.Name, &c.Symbol, &c.DecimalPlaces, &c.IsActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CURRENCY_NOT_FOUND", "currency not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

// GetExchangeRate آخرین نرخ ≤ asOf را برمی‌گرداند
func (r *currencyRepo) GetExchangeRate(ctx context.Context, tenantID uuid.UUID, from, to string, asOf time.Time) (decimal.Decimal, error) {
	var rate decimal.Decimal
	err := r.db.QueryRow(ctx, `
		SELECT rate FROM exchange_rates
		WHERE tenant_id=$1 AND from_currency=$2 AND to_currency=$3 AND rate_date <= $4
		ORDER BY rate_date DESC LIMIT 1`,
		tenantID, from, to, asOf).Scan(&rate)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return decimal.Zero, apperror.New("EXCHANGE_RATE_NOT_FOUND",
				fmt.Sprintf("no exchange rate from %s to %s as of %s", from, to, asOf.Format("2006-01-02")), 404)
		}
		return decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	return rate, nil
}

func (r *currencyRepo) UpsertRate(ctx context.Context, tenantID uuid.UUID, from, to string, rate decimal.Decimal, date time.Time) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO exchange_rates (tenant_id, from_currency, to_currency, rate, rate_date)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (tenant_id, from_currency, to_currency, rate_date)
		DO UPDATE SET rate = EXCLUDED.rate`,
		tenantID, from, to, rate, date)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
