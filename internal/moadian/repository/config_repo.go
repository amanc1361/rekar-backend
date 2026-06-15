package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/moadian/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ConfigRepo struct {
	db *pgxpool.Pool
}

func NewConfigRepo(db *pgxpool.Pool) *ConfigRepo {
	return &ConfigRepo{db: db}
}

func (r *ConfigRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.Config, error) {
	c := &domain.Config{}
	err := r.db.QueryRow(ctx, `
		SELECT tenant_id, COALESCE(economic_code,''), COALESCE(taxpayer_id,''),
		       COALESCE(memory_id,''), COALESCE(client_id,''),
		       COALESCE(private_key_pem, ''),
		       COALESCE(org_public_key_pem, ''), COALESCE(org_key_id, ''),
		       environment, base_url, is_active,
		       COALESCE(cached_token, ''), cached_token_expires_at,
		       created_at, updated_at
		FROM moadian_config
		WHERE tenant_id = $1`, tenantID).Scan(
		&c.TenantID, &c.EconomicCode, &c.TaxpayerID, &c.MemoryID, &c.ClientID,
		&c.PrivateKeyPEM, &c.OrgPublicKeyPEM, &c.OrgKeyID,
		&c.Environment, &c.BaseURL, &c.IsActive,
		&c.CachedToken, &c.CachedTokenExpiresAt,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.Config{
				TenantID:    tenantID,
				Environment: domain.EnvSandbox,
				BaseURL:     "https://tp.tax.gov.ir",
				IsActive:    false,
			}, nil
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن تنظیمات مؤدیان")
	}
	return c, nil
}

func (r *ConfigRepo) Upsert(ctx context.Context, c *domain.Config) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO moadian_config (
			tenant_id, economic_code, taxpayer_id, memory_id, client_id,
			private_key_pem, org_public_key_pem, org_key_id,
			environment, base_url, is_active, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW())
		ON CONFLICT (tenant_id) DO UPDATE SET
			economic_code = EXCLUDED.economic_code,
			taxpayer_id   = EXCLUDED.taxpayer_id,
			memory_id     = EXCLUDED.memory_id,
			client_id     = EXCLUDED.client_id,
			private_key_pem = CASE WHEN EXCLUDED.private_key_pem <> '' THEN EXCLUDED.private_key_pem ELSE moadian_config.private_key_pem END,
			org_public_key_pem = CASE WHEN EXCLUDED.org_public_key_pem <> '' THEN EXCLUDED.org_public_key_pem ELSE moadian_config.org_public_key_pem END,
			org_key_id    = EXCLUDED.org_key_id,
			environment   = EXCLUDED.environment,
			base_url      = EXCLUDED.base_url,
			is_active     = EXCLUDED.is_active,
			updated_at    = NOW()`,
		c.TenantID, c.EconomicCode, c.TaxpayerID, c.MemoryID, c.ClientID,
		c.PrivateKeyPEM, c.OrgPublicKeyPEM, c.OrgKeyID,
		c.Environment, c.BaseURL, c.IsActive,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ذخیره تنظیمات مؤدیان")
	}
	return nil
}

func (r *ConfigRepo) UpdateToken(ctx context.Context, tenantID uuid.UUID, token string, expiresAt time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE moadian_config SET cached_token = $2, cached_token_expires_at = $3, updated_at = NOW()
		WHERE tenant_id = $1`, tenantID, token, expiresAt)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ذخیره توکن")
	}
	return nil
}
