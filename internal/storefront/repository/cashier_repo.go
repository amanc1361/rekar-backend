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

type cashierRepo struct {
	db *pgxpool.Pool
}

func NewCashierRepo(db *pgxpool.Pool) domain.CashierRepository {
	return &cashierRepo{db: db}
}

const cashierCols = `
	id, tenant_id, full_name, display_code, user_id, pin_hash,
	is_active, last_login_at, created_at, created_by, updated_at`

func scanCashier(row pgx.Row) (*domain.Cashier, error) {
	c := &domain.Cashier{}
	err := row.Scan(
		&c.ID, &c.TenantID, &c.FullName, &c.DisplayCode, &c.UserID, &c.PINHash,
		&c.IsActive, &c.LastLoginAt, &c.CreatedAt, &c.CreatedBy, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (r *cashierRepo) Create(
	ctx context.Context, in *domain.CreateCashierInput, pinHash string,
) (*domain.Cashier, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO pos_cashiers
			(tenant_id, full_name, display_code, user_id, pin_hash, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+cashierCols,
		in.TenantID, strings.TrimSpace(in.FullName),
		strings.TrimSpace(in.DisplayCode), in.UserID, pinHash, in.CreatedBy,
	)
	c, err := scanCashier(row)
	if err != nil {
		// duplicate display_code
		if strings.Contains(err.Error(), "uq_cashier_code") {
			return nil, apperror.New("CASHIER_CODE_EXISTS",
				"کد صندوقدار تکراری است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *cashierRepo) GetByID(
	ctx context.Context, id, tenantID uuid.UUID,
) (*domain.Cashier, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+cashierCols+`
		FROM pos_cashiers WHERE id = $1 AND tenant_id = $2`,
		id, tenantID,
	)
	c, err := scanCashier(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("CASHIER_NOT_FOUND", "صندوقدار یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *cashierRepo) GetByDisplayCode(
	ctx context.Context, tenantID uuid.UUID, code string,
) (*domain.Cashier, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+cashierCols+`
		FROM pos_cashiers
		WHERE tenant_id = $1 AND display_code = $2 AND is_active = TRUE`,
		tenantID, strings.TrimSpace(code),
	)
	c, err := scanCashier(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("CASHIER_NOT_FOUND",
			"کد صندوقدار نامعتبر است", 401)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *cashierRepo) List(
	ctx context.Context, tenantID uuid.UUID, activeOnly bool,
) ([]*domain.Cashier, error) {
	q := `SELECT ` + cashierCols + ` FROM pos_cashiers WHERE tenant_id = $1`
	if activeOnly {
		q += ` AND is_active = TRUE`
	}
	q += ` ORDER BY display_code ASC`
	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.Cashier
	for rows.Next() {
		c, err := scanCashier(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *cashierRepo) Update(
	ctx context.Context, id, tenantID uuid.UUID, in *domain.UpdateCashierInput,
) (*domain.Cashier, error) {
	// dynamic update
	args := []interface{}{id, tenantID}
	sets := []string{"updated_at = NOW()"}
	if in.FullName != "" {
		args = append(args, strings.TrimSpace(in.FullName))
		sets = append(sets, "full_name = $"+itoa(len(args)))
	}
	if in.DisplayCode != "" {
		args = append(args, strings.TrimSpace(in.DisplayCode))
		sets = append(sets, "display_code = $"+itoa(len(args)))
	}
	if in.UserID != nil {
		args = append(args, in.UserID)
		sets = append(sets, "user_id = $"+itoa(len(args)))
	}
	if in.IsActive != nil {
		args = append(args, *in.IsActive)
		sets = append(sets, "is_active = $"+itoa(len(args)))
	}

	q := `UPDATE pos_cashiers SET ` + strings.Join(sets, ", ") +
		` WHERE id = $1 AND tenant_id = $2 RETURNING ` + cashierCols
	row := r.db.QueryRow(ctx, q, args...)
	c, err := scanCashier(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("CASHIER_NOT_FOUND", "صندوقدار یافت نشد", 404)
	}
	if err != nil {
		if strings.Contains(err.Error(), "uq_cashier_code") {
			return nil, apperror.New("CASHIER_CODE_EXISTS", "کد صندوقدار تکراری است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *cashierRepo) UpdatePIN(
	ctx context.Context, id, tenantID uuid.UUID, newPINHash string,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE pos_cashiers SET pin_hash = $3, updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2`,
		id, tenantID, newPINHash,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CASHIER_NOT_FOUND", "صندوقدار یافت نشد", 404)
	}
	return nil
}

func (r *cashierRepo) UpdateLastLogin(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE pos_cashiers SET last_login_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *cashierRepo) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	// soft delete — فقط غیرفعال کنیم تا history باقی بماند
	cmd, err := r.db.Exec(ctx, `
		UPDATE pos_cashiers SET is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2`,
		id, tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CASHIER_NOT_FOUND", "صندوقدار یافت نشد", 404)
	}
	return nil
}

// helper — برای dynamic query
func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return string(rune('0'+i/10)) + string(rune('0'+i%10))
}
