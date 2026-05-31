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

func (r *currencyRepo) ListRates(
	ctx context.Context, tenantID uuid.UUID,
	fromCur, toCur *string, fromDate, toDate *time.Time,
) ([]*domain.ExchangeRate, error) {
	args := []any{tenantID}
	where := []string{"tenant_id=$1"}
	i := 2
	if fromCur != nil {
		where = append(where, fmt.Sprintf("from_currency=$%d", i))
		args = append(args, *fromCur)
		i++
	}
	if toCur != nil {
		where = append(where, fmt.Sprintf("to_currency=$%d", i))
		args = append(args, *toCur)
		i++
	}
	if fromDate != nil {
		where = append(where, fmt.Sprintf("rate_date>=$%d", i))
		args = append(args, *fromDate)
		i++
	}
	if toDate != nil {
		where = append(where, fmt.Sprintf("rate_date<=$%d", i))
		args = append(args, *toDate)
		i++
	}
	q := `SELECT id, tenant_id, from_currency, to_currency, rate, rate_date, created_at
		FROM exchange_rates WHERE ` + strings.Join(where, " AND ") + ` ORDER BY rate_date DESC, from_currency`
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.ExchangeRate{}
	for rows.Next() {
		er := &domain.ExchangeRate{}
		if err := rows.Scan(
			&er.ID, &er.TenantID, &er.FromCurrency, &er.ToCurrency,
			&er.Rate, &er.RateDate, &er.CreatedAt,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, er)
	}
	return result, nil
}

func (r *currencyRepo) DeleteRate(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM exchange_rates WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("RATE_NOT_FOUND", "نرخ یافت نشد", 404)
	}
	return nil
}

func (r *currencyRepo) ListTenantCurrencies(
	ctx context.Context, tenantID uuid.UUID,
) ([]*domain.Currency, error) {
	rows, err := r.db.Query(ctx, `
		SELECT c.code, c.name, c.symbol, c.decimal_places, c.is_active
		FROM currencies c
		JOIN tenant_currencies tc ON tc.currency_code = c.code
		WHERE tc.tenant_id = $1 AND tc.is_active = true
		ORDER BY tc.is_base DESC, c.code`,
		tenantID)
	if err != nil {
		// fallback: همه ارزهای فعال
		return r.List(ctx)
	}
	defer rows.Close()
	result := []*domain.Currency{}
	for rows.Next() {
		c := &domain.Currency{}
		if err := rows.Scan(&c.Code, &c.Name, &c.Symbol, &c.DecimalPlaces, &c.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	// اگر هیچ‌چیز tenant نداشت، همه فعال‌ها را بده
	if len(result) == 0 {
		return r.List(ctx)
	}
	return result, nil
}
