package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type settingsRepo struct{ db *pgxpool.Pool }

func NewSettingsRepo(db *pgxpool.Pool) domain.SettingsRepository {
	return &settingsRepo{db: db}
}

const settingsCols = `tenant_id,
	default_inventory_account_id, default_cogs_account_id, default_revenue_account_id,
	default_purchase_payable_account_id, default_sales_receivable_account_id, default_cash_account_id,
	default_inventory_gain_account_id, default_inventory_loss_account_id,
	auto_post_journal, require_counterparty, allow_negative_stock, updated_at`

func (r *settingsRepo) scan(row pgx.Row) (*domain.InventorySettings, error) {
	s := &domain.InventorySettings{}
	err := row.Scan(
		&s.TenantID,
		&s.DefaultInventoryAccountID, &s.DefaultCOGSAccountID, &s.DefaultRevenueAccountID,
		&s.DefaultPurchasePayableAccountID, &s.DefaultSalesReceivableAccountID, &s.DefaultCashAccountID,
		&s.DefaultInventoryGainAccountID, &s.DefaultInventoryLossAccountID,
		&s.AutoPostJournal, &s.RequireCounterparty, &s.AllowNegativeStock, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (r *settingsRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.InventorySettings, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+settingsCols+` FROM inventory_settings WHERE tenant_id = $1`, tenantID)
	s, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Return default empty settings — این normalizes UI
			return &domain.InventorySettings{
				TenantID:        tenantID,
				AutoPostJournal: true,
			}, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *settingsRepo) Upsert(ctx context.Context, tenantID uuid.UUID, in *domain.UpdateInventorySettingsInput) (*domain.InventorySettings, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO inventory_settings
		  (tenant_id,
		   default_inventory_account_id, default_cogs_account_id, default_revenue_account_id,
		   default_purchase_payable_account_id, default_sales_receivable_account_id, default_cash_account_id,
		   default_inventory_gain_account_id, default_inventory_loss_account_id,
		   auto_post_journal, require_counterparty, allow_negative_stock)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (tenant_id) DO UPDATE SET
		  default_inventory_account_id        = EXCLUDED.default_inventory_account_id,
		  default_cogs_account_id             = EXCLUDED.default_cogs_account_id,
		  default_revenue_account_id          = EXCLUDED.default_revenue_account_id,
		  default_purchase_payable_account_id = EXCLUDED.default_purchase_payable_account_id,
		  default_sales_receivable_account_id = EXCLUDED.default_sales_receivable_account_id,
		  default_cash_account_id             = EXCLUDED.default_cash_account_id,
		  default_inventory_gain_account_id   = EXCLUDED.default_inventory_gain_account_id,
		  default_inventory_loss_account_id   = EXCLUDED.default_inventory_loss_account_id,
		  auto_post_journal                   = EXCLUDED.auto_post_journal,
		  require_counterparty                = EXCLUDED.require_counterparty,
		  allow_negative_stock                = EXCLUDED.allow_negative_stock,
		  updated_at                          = NOW()
		RETURNING `+settingsCols,
		tenantID,
		in.DefaultInventoryAccountID, in.DefaultCOGSAccountID, in.DefaultRevenueAccountID,
		in.DefaultPurchasePayableAccountID, in.DefaultSalesReceivableAccountID, in.DefaultCashAccountID,
		in.DefaultInventoryGainAccountID, in.DefaultInventoryLossAccountID,
		in.AutoPostJournal, in.RequireCounterparty, in.AllowNegativeStock,
	)
	s, err := r.scan(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}
