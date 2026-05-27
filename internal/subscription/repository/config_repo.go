package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/subscription/domain"
)

type ConfigRepo struct {
	db *pgxpool.Pool
}

func NewConfigRepo(db *pgxpool.Pool) *ConfigRepo {
	return &ConfigRepo{db: db}
}

func (r *ConfigRepo) Get(ctx context.Context) (*domain.ZarinpalConfig, error) {
	c := &domain.ZarinpalConfig{}
	err := r.db.QueryRow(ctx, `
		SELECT merchant_id, is_sandbox, callback_url, updated_at
		FROM zarinpal_config WHERE id = 1`,
	).Scan(&c.MerchantID, &c.IsSandbox, &c.CallbackURL, &c.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.ZarinpalConfig{IsSandbox: true}, nil
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن تنظیمات زرین‌پال")
	}
	return c, nil
}

func (r *ConfigRepo) Save(ctx context.Context, c *domain.ZarinpalConfig) error {
	_, err := r.db.Exec(ctx, `
		UPDATE zarinpal_config SET
			merchant_id = $1, is_sandbox = $2, callback_url = $3, updated_at = NOW()
		WHERE id = 1`,
		c.MerchantID, c.IsSandbox, c.CallbackURL,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ذخیره تنظیمات")
	}
	return nil
}
