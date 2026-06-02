package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type settingsRepo struct{ db *pgxpool.Pool }

func NewSettingsRepo(db *pgxpool.Pool) domain.SettingsRepository {
	return &settingsRepo{db: db}
}

const settingsCols = `tenant_id,
	default_warehouse_id, default_receivable_account_id, default_revenue_account_id,
	default_tax_payable_account_id, default_discount_account_id, default_cash_account_id,
	commission_expense_account_id, commission_payable_account_id,
	default_tax_rate, auto_post_journal, auto_create_inventory_doc, updated_at`

func (r *settingsRepo) scan(row pgx.Row) (*domain.SalesSettings, error) {
	s := &domain.SalesSettings{}
	err := row.Scan(
		&s.TenantID,
		&s.DefaultWarehouseID, &s.DefaultReceivableAccountID, &s.DefaultRevenueAccountID,
		&s.DefaultTaxPayableAccountID, &s.DefaultDiscountAccountID, &s.DefaultCashAccountID,
		&s.CommissionExpenseAccountID, &s.CommissionPayableAccountID,
		&s.DefaultTaxRate, &s.AutoPostJournal, &s.AutoCreateInventoryDoc, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (r *settingsRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.SalesSettings, error) {
	row := r.db.QueryRow(ctx, `SELECT `+settingsCols+` FROM sales_settings WHERE tenant_id = $1`, tenantID)
	s, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.SalesSettings{
				TenantID:               tenantID,
				AutoPostJournal:        true,
				AutoCreateInventoryDoc: true,
			}, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *settingsRepo) Upsert(ctx context.Context, tenantID uuid.UUID, in *domain.UpdateSalesSettingsInput) (*domain.SalesSettings, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO sales_settings
		  (tenant_id, default_warehouse_id, default_receivable_account_id, default_revenue_account_id,
		   default_tax_payable_account_id, default_discount_account_id, default_cash_account_id,
		   commission_expense_account_id, commission_payable_account_id,
		   default_tax_rate, auto_post_journal, auto_create_inventory_doc)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (tenant_id) DO UPDATE SET
		  default_warehouse_id           = EXCLUDED.default_warehouse_id,
		  default_receivable_account_id  = EXCLUDED.default_receivable_account_id,
		  default_revenue_account_id     = EXCLUDED.default_revenue_account_id,
		  default_tax_payable_account_id = EXCLUDED.default_tax_payable_account_id,
		  default_discount_account_id    = EXCLUDED.default_discount_account_id,
		  default_cash_account_id        = EXCLUDED.default_cash_account_id,
		  commission_expense_account_id  = EXCLUDED.commission_expense_account_id,
		  commission_payable_account_id  = EXCLUDED.commission_payable_account_id,
		  default_tax_rate               = EXCLUDED.default_tax_rate,
		  auto_post_journal              = EXCLUDED.auto_post_journal,
		  auto_create_inventory_doc      = EXCLUDED.auto_create_inventory_doc,
		  updated_at                     = NOW()
		RETURNING `+settingsCols,
		tenantID,
		in.DefaultWarehouseID, in.DefaultReceivableAccountID, in.DefaultRevenueAccountID,
		in.DefaultTaxPayableAccountID, in.DefaultDiscountAccountID, in.DefaultCashAccountID,
		in.CommissionExpenseAccountID, in.CommissionPayableAccountID,
		in.DefaultTaxRate, in.AutoPostJournal, in.AutoCreateInventoryDoc,
	)
	return r.scan(row)
}
