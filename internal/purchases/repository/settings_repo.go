package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/purchases/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type settingsRepo struct{ db *pgxpool.Pool }

func NewPurchasesSettingsRepo(db *pgxpool.Pool) domain.PurchasesSettingsRepository {
	return &settingsRepo{db: db}
}

func (r *settingsRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.PurchasesSettings, error) {
	s := &domain.PurchasesSettings{TenantID: tenantID}
	err := r.db.QueryRow(ctx, `
		SELECT default_payable_account_id, default_cash_account_id,
		       default_purchase_account_id, default_tax_account_id,
		       default_warehouse_id, default_supplier_floating_sub_id,
		       default_tax_rate, require_supplier_code, updated_at
		FROM purchases_settings WHERE tenant_id = $1`,
		tenantID,
	).Scan(
		&s.DefaultPayableAccountID, &s.DefaultCashAccountID,
		&s.DefaultPurchaseAccountID, &s.DefaultTaxAccountID,
		&s.DefaultWarehouseID, &s.DefaultSupplierFloatingSubID,
		&s.DefaultTaxRate, &s.RequireSupplierCode, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s, nil // default empty settings
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *settingsRepo) Upsert(ctx context.Context, s *domain.PurchasesSettings) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO purchases_settings
		  (tenant_id, default_payable_account_id, default_cash_account_id,
		   default_purchase_account_id, default_tax_account_id,
		   default_warehouse_id, default_supplier_floating_sub_id,
		   default_tax_rate, require_supplier_code, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		ON CONFLICT (tenant_id) DO UPDATE
		SET default_payable_account_id = EXCLUDED.default_payable_account_id,
		    default_cash_account_id = EXCLUDED.default_cash_account_id,
		    default_purchase_account_id = EXCLUDED.default_purchase_account_id,
		    default_tax_account_id = EXCLUDED.default_tax_account_id,
		    default_warehouse_id = EXCLUDED.default_warehouse_id,
		    default_supplier_floating_sub_id = EXCLUDED.default_supplier_floating_sub_id,
		    default_tax_rate = EXCLUDED.default_tax_rate,
		    require_supplier_code = EXCLUDED.require_supplier_code,
		    updated_at = NOW()`,
		s.TenantID, s.DefaultPayableAccountID, s.DefaultCashAccountID,
		s.DefaultPurchaseAccountID, s.DefaultTaxAccountID,
		s.DefaultWarehouseID, s.DefaultSupplierFloatingSubID,
		s.DefaultTaxRate, s.RequireSupplierCode,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
