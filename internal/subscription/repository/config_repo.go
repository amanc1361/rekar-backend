package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/subscription/domain"
	"github.com/saas-accounting/backend/pkg/utils"
)

type ConfigRepo struct {
	db *pgxpool.Pool
}

func NewConfigRepo(db *pgxpool.Pool) *ConfigRepo {
	return &ConfigRepo{db: db}
}

func (r *ConfigRepo) Get(ctx context.Context) (*domain.ZarinpalConfig, error) {
	c := &domain.ZarinpalConfig{}
	var pinEncrypted, zibalEncrypted string
	err := r.db.QueryRow(ctx, `
		SELECT provider, merchant_id, COALESCE(parsian_pin_encrypted, ''), COALESCE(zibal_merchant_encrypted, ''), is_sandbox, callback_url, updated_at
		FROM zarinpal_config WHERE id = 1`,
	).Scan(&c.Provider, &c.MerchantID, &pinEncrypted, &zibalEncrypted, &c.IsSandbox, &c.CallbackURL, &c.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.ZarinpalConfig{Provider: "zarinpal", IsSandbox: true}, nil
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن تنظیمات درگاه")
	}
	if pinEncrypted != "" {
		pin, err := utils.Decrypt(pinEncrypted)
		if err != nil {
			return nil, apperror.Wrap(err, "DECRYPT_FAILED", "خطا در خواندن PIN درگاه پارسیان")
		}
		c.ParsianPIN = pin
		c.HasParsianPIN = pin != ""
	}
	if zibalEncrypted != "" {
		merchant, err := utils.Decrypt(zibalEncrypted)
		if err != nil {
			return nil, apperror.Wrap(err, "DECRYPT_FAILED", "خطا در خواندن مرچنت زیبال")
		}
		c.ZibalMerchant = merchant
		c.HasZibalMerchant = merchant != ""
	}
	return c, nil
}

func (r *ConfigRepo) Save(ctx context.Context, c *domain.ZarinpalConfig) error {
	pinEncrypted := ""
	if c.ParsianPIN != "" {
		var err error
		pinEncrypted, err = utils.Encrypt(c.ParsianPIN)
		if err != nil {
			return apperror.Wrap(err, "ENCRYPT_FAILED", "خطا در رمزنگاری PIN پارسیان")
		}
	}
	zibalEncrypted := ""
	if c.ZibalMerchant != "" {
		var err error
		zibalEncrypted, err = utils.Encrypt(c.ZibalMerchant)
		if err != nil {
			return apperror.Wrap(err, "ENCRYPT_FAILED", "خطا در رمزنگاری مرچنت زیبال")
		}
	}
	_, err := r.db.Exec(ctx, `
		UPDATE zarinpal_config SET
			provider = $1, merchant_id = COALESCE(NULLIF($2, ''), merchant_id),
			parsian_pin_encrypted = COALESCE(NULLIF($3, ''), parsian_pin_encrypted),
			is_sandbox = $4, callback_url = $5, updated_at = NOW(),
			zibal_merchant_encrypted = COALESCE(NULLIF($6, ''), zibal_merchant_encrypted)
		WHERE id = 1`,
		c.Provider, c.MerchantID, pinEncrypted, c.IsSandbox, c.CallbackURL, zibalEncrypted,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ذخیره تنظیمات")
	}
	return nil
}
