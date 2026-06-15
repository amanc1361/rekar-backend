package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/utils"
)

type gatewayRepo struct {
	db *pgxpool.Pool
}

func NewGatewayRepo(db *pgxpool.Pool) domain.GatewayRepository {
	return &gatewayRepo{db: db}
}

// ─── ستون‌ها ──────────────────────────────────────────────────────

const gatewayCols = `
	id, tenant_id, provider, is_enabled, is_sandbox, is_default,
	merchant_id_encrypted, COALESCE(api_key_encrypted, ''),
	COALESCE(callback_url, ''), additional_config,
	created_at, updated_at, created_by`

func scanGateway(row pgx.Row) (*domain.PaymentGateway, error) {
	g := &domain.PaymentGateway{}
	var merchantEnc, apiKeyEnc string
	var addCfg []byte
	err := row.Scan(
		&g.ID, &g.TenantID, &g.Provider,
		&g.IsEnabled, &g.IsSandbox, &g.IsDefault,
		&merchantEnc, &apiKeyEnc,
		&g.CallbackURL, &addCfg,
		&g.CreatedAt, &g.UpdatedAt, &g.CreatedBy,
	)
	if err != nil {
		return nil, err
	}

	// decrypt credentials
	if merchantEnc != "" {
		merchantPlain, err := utils.Decrypt(merchantEnc)
		if err != nil {
			return nil, apperror.New("DECRYPT_FAILED",
				"کلید رمزنگاری در دسترس نیست یا داده‌ی فاسد است", 500).Wrap(err)
		}
		g.MerchantID = merchantPlain
	}
	if apiKeyEnc != "" {
		apiKeyPlain, err := utils.Decrypt(apiKeyEnc)
		if err != nil {
			return nil, apperror.New("DECRYPT_FAILED",
				"کلید رمزنگاری در دسترس نیست یا داده‌ی فاسد است", 500).Wrap(err)
		}
		g.APIKey = apiKeyPlain
	}

	if len(addCfg) > 0 && string(addCfg) != "null" {
		_ = json.Unmarshal(addCfg, &g.AdditionalConfig)
	}
	return g, nil
}

// ─── List ─────────────────────────────────────────────────────────

func (r *gatewayRepo) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.PaymentGateway, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+gatewayCols+` FROM payment_gateways
		 WHERE tenant_id = $1
		 ORDER BY is_default DESC, provider ASC`,
		tenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.PaymentGateway
	for rows.Next() {
		gw, err := scanGateway(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, gw)
	}
	return out, nil
}

// ─── GetByID ──────────────────────────────────────────────────────

func (r *gatewayRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.PaymentGateway, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+gatewayCols+` FROM payment_gateways
		 WHERE id = $1 AND tenant_id = $2`,
		id, tenantID,
	)
	gw, err := scanGateway(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("GATEWAY_NOT_FOUND",
			"درگاه پرداخت یافت نشد", 404)
	}
	if err != nil {
		return nil, err
	}
	return gw, nil
}

// ─── GetByProvider ────────────────────────────────────────────────

func (r *gatewayRepo) GetByProvider(
	ctx context.Context, tenantID uuid.UUID, provider string,
) (*domain.PaymentGateway, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+gatewayCols+` FROM payment_gateways
		 WHERE tenant_id = $1 AND provider = $2`,
		tenantID, provider,
	)
	gw, err := scanGateway(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("GATEWAY_NOT_FOUND",
			"درگاه پرداخت برای این provider تنظیم نشده", 404)
	}
	if err != nil {
		return nil, err
	}
	return gw, nil
}

// ─── GetDefault ───────────────────────────────────────────────────

func (r *gatewayRepo) GetDefault(ctx context.Context, tenantID uuid.UUID) (*domain.PaymentGateway, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+gatewayCols+` FROM payment_gateways
		 WHERE tenant_id = $1 AND is_default = TRUE AND is_enabled = TRUE
		 LIMIT 1`,
		tenantID,
	)
	gw, err := scanGateway(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NO_DEFAULT_GATEWAY",
			"درگاه پرداخت پیش‌فرض تنظیم نشده", 404)
	}
	if err != nil {
		return nil, err
	}
	return gw, nil
}

// ─── Upsert ───────────────────────────────────────────────────────

func (r *gatewayRepo) Upsert(ctx context.Context, gw *domain.PaymentGateway) error {
	// encrypt credentials قبل از ذخیره
	merchantEnc, err := utils.Encrypt(gw.MerchantID)
	if err != nil {
		return apperror.New("ENCRYPT_FAILED",
			"کلید رمزنگاری در دسترس نیست — REKAR_ENCRYPTION_KEY را تنظیم کنید", 500).Wrap(err)
	}
	var apiKeyEnc string
	if gw.APIKey != "" {
		apiKeyEnc, err = utils.Encrypt(gw.APIKey)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	var addCfgJSON []byte
	if gw.AdditionalConfig != nil {
		addCfgJSON, _ = json.Marshal(gw.AdditionalConfig)
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// اگر is_default=true ست شده، اول سایر default ها را غیرفعال کنیم
	if gw.IsDefault {
		_, err = tx.Exec(ctx,
			`UPDATE payment_gateways SET is_default = FALSE, updated_at = NOW()
			 WHERE tenant_id = $1 AND provider != $2 AND is_default = TRUE`,
			gw.TenantID, gw.Provider,
		)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO payment_gateways (
			tenant_id, provider, is_enabled, is_sandbox, is_default,
			merchant_id_encrypted, api_key_encrypted,
			callback_url, additional_config, created_by
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, NULLIF($7, ''),
			NULLIF($8, ''), $9, $10
		)
		ON CONFLICT (tenant_id, provider) DO UPDATE SET
			is_enabled = EXCLUDED.is_enabled,
			is_sandbox = EXCLUDED.is_sandbox,
			is_default = EXCLUDED.is_default,
			merchant_id_encrypted = EXCLUDED.merchant_id_encrypted,
			api_key_encrypted = EXCLUDED.api_key_encrypted,
			callback_url = EXCLUDED.callback_url,
			additional_config = EXCLUDED.additional_config,
			updated_at = NOW()`,
		gw.TenantID, gw.Provider, gw.IsEnabled, gw.IsSandbox, gw.IsDefault,
		merchantEnc, apiKeyEnc,
		gw.CallbackURL, addCfgJSON, gw.CreatedBy,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	return tx.Commit(ctx)
}

// ─── Delete ───────────────────────────────────────────────────────

func (r *gatewayRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM payment_gateways WHERE id = $1 AND tenant_id = $2`,
		id, tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("GATEWAY_NOT_FOUND", "درگاه یافت نشد", 404)
	}
	return nil
}

// ─── SetDefault ───────────────────────────────────────────────────

func (r *gatewayRepo) SetDefault(ctx context.Context, tenantID, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// همه را غیر-default کن
	_, err = tx.Exec(ctx,
		`UPDATE payment_gateways SET is_default = FALSE, updated_at = NOW()
		 WHERE tenant_id = $1`,
		tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// مورد انتخابی را default کن
	cmd, err := tx.Exec(ctx,
		`UPDATE payment_gateways SET is_default = TRUE, is_enabled = TRUE, updated_at = NOW()
		 WHERE id = $1 AND tenant_id = $2`,
		id, tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("GATEWAY_NOT_FOUND", "درگاه یافت نشد", 404)
	}

	return tx.Commit(ctx)
}
