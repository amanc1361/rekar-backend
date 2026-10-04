package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
)

// ── Settings ────────────────────────────────────────────────────

type settingsRepo struct{ db *pgxpool.Pool }

func NewTreasurySettingsRepo(db *pgxpool.Pool) domain.TreasurySettingsRepository {
	return &settingsRepo{db: db}
}

func (r *settingsRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.TreasurySettings, error) {
	s := &domain.TreasurySettings{TenantID: tenantID}
	err := r.db.QueryRow(ctx, `
		SELECT default_cash_box_id, default_bank_account_id,
		       default_cheque_receivable_account_id, default_cheque_payable_account_id,
		       default_bank_fee_account_id, updated_at
		FROM treasury_settings WHERE tenant_id=$1`,
		tenantID,
	).Scan(
		&s.DefaultCashBoxID, &s.DefaultBankAccountID,
		&s.DefaultChequeReceivableAccountID, &s.DefaultChequePayableAccountID,
		&s.DefaultBankFeeAccountID, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *settingsRepo) Upsert(ctx context.Context, s *domain.TreasurySettings) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO treasury_settings
		  (tenant_id, default_cash_box_id, default_bank_account_id,
		   default_cheque_receivable_account_id, default_cheque_payable_account_id,
		   default_bank_fee_account_id, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,NOW())
		ON CONFLICT (tenant_id) DO UPDATE SET
		  default_cash_box_id = EXCLUDED.default_cash_box_id,
		  default_bank_account_id = EXCLUDED.default_bank_account_id,
		  default_cheque_receivable_account_id = EXCLUDED.default_cheque_receivable_account_id,
		  default_cheque_payable_account_id = EXCLUDED.default_cheque_payable_account_id,
		  default_bank_fee_account_id = EXCLUDED.default_bank_fee_account_id,
		  updated_at = NOW()`,
		s.TenantID, s.DefaultCashBoxID, s.DefaultBankAccountID,
		s.DefaultChequeReceivableAccountID, s.DefaultChequePayableAccountID,
		s.DefaultBankFeeAccountID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
