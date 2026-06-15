package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

type registerRepo struct {
	db *pgxpool.Pool
}

func NewRegisterRepo(db *pgxpool.Pool) domain.RegisterRepository {
	return &registerRepo{db: db}
}

const registerCols = `
	id, tenant_id, name, code,
	cash_account_id, card_account_id, revenue_account_id, vat_account_id,
	cash_box_id, bank_account_id,
	branch_id, is_active, created_at, updated_at`

func scanRegister(row pgx.Row) (*domain.Register, error) {
	r := &domain.Register{}
	err := row.Scan(
		&r.ID, &r.TenantID, &r.Name, &r.Code,
		&r.CashAccountID, &r.CardAccountID, &r.RevenueAccountID, &r.VATAccountID,
		&r.CashBoxID, &r.BankAccountID,
		&r.BranchID, &r.IsActive, &r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func (r *registerRepo) Create(
	ctx context.Context, in *domain.CreateRegisterInput,
) (*domain.Register, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO pos_registers
			(tenant_id, name, code, cash_account_id, card_account_id,
			 revenue_account_id, vat_account_id, cash_box_id, bank_account_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+registerCols,
		in.TenantID, strings.TrimSpace(in.Name), strings.TrimSpace(in.Code),
		in.CashAccountID, in.CardAccountID, in.RevenueAccountID, in.VATAccountID,
		in.CashBoxID, in.BankAccountID,
	)
	reg, err := scanRegister(row)
	if err != nil {
		if strings.Contains(err.Error(), "uq_register_code") {
			return nil, apperror.New("REGISTER_CODE_EXISTS",
				"کد صندوق تکراری است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return reg, nil
}

func (r *registerRepo) GetByID(
	ctx context.Context, id, tenantID uuid.UUID,
) (*domain.Register, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+registerCols+`
		FROM pos_registers WHERE id = $1 AND tenant_id = $2`,
		id, tenantID,
	)
	reg, err := scanRegister(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("REGISTER_NOT_FOUND", "صندوق یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return reg, nil
}

func (r *registerRepo) List(
	ctx context.Context, tenantID uuid.UUID, activeOnly bool,
) ([]*domain.Register, error) {
	q := `SELECT ` + registerCols + ` FROM pos_registers WHERE tenant_id = $1`
	if activeOnly {
		q += ` AND is_active = TRUE`
	}
	q += ` ORDER BY code ASC`
	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.Register
	for rows.Next() {
		reg, err := scanRegister(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, reg)
	}
	return out, nil
}

func (r *registerRepo) GetOrCreateDefault(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.Register, error) {
	// اول جستجو
	row := r.db.QueryRow(ctx, `
		SELECT `+registerCols+`
		FROM pos_registers WHERE tenant_id = $1 AND is_active = TRUE
		ORDER BY created_at ASC LIMIT 1`,
		tenantID,
	)
	reg, err := scanRegister(row)
	if err == nil {
		return reg, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// نبود — ساخت پیش‌فرض
	row = r.db.QueryRow(ctx, `
		INSERT INTO pos_registers (tenant_id, name, code)
		VALUES ($1, 'صندوق اصلی', 'R01')
		RETURNING `+registerCols,
		tenantID,
	)
	return scanRegister(row)
}

func (r *registerRepo) Update(
	ctx context.Context, id, tenantID uuid.UUID, name string,
	cashAccID, cardAccID, revenueAccID, vatAccID, cashBoxID, bankAccountID *uuid.UUID, isActive bool,
) (*domain.Register, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE pos_registers SET
			name = $3, cash_account_id = $4, card_account_id = $5,
			revenue_account_id = $6, vat_account_id = $7, is_active = $8,
			cash_box_id = $9, bank_account_id = $10,
			updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2
		RETURNING `+registerCols,
		id, tenantID, strings.TrimSpace(name),
		cashAccID, cardAccID, revenueAccID, vatAccID, isActive,
		cashBoxID, bankAccountID,
	)
	reg, err := scanRegister(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("REGISTER_NOT_FOUND", "صندوق یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return reg, nil
}
