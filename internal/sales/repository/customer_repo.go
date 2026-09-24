package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type customerRepo struct{ db *pgxpool.Pool }

func NewCustomerRepo(db *pgxpool.Pool) domain.CustomerRepository {
	return &customerRepo{db: db}
}

const customerCols = `
	id, tenant_id, code, name, customer_type,
	COALESCE(phone, ''), COALESCE(email, ''), COALESCE(address, ''),
	COALESCE(postal_code, ''), COALESCE(city, ''),
	COALESCE(national_id, ''), COALESCE(tax_id, ''), COALESCE(economic_code, ''),
	credit_limit, payment_terms_days,
	receivable_account_id, floating_sub_id,
	is_active, COALESCE(notes, ''),
	created_at, updated_at,
	latitude, longitude`

func (r *customerRepo) scan(row pgx.Row) (*domain.Customer, error) {
	c := &domain.Customer{}
	err := row.Scan(
		&c.ID, &c.TenantID, &c.Code, &c.Name, &c.CustomerType,
		&c.Phone, &c.Email, &c.Address, &c.PostalCode, &c.City,
		&c.NationalID, &c.TaxID, &c.EconomicCode,
		&c.CreditLimit, &c.PaymentTermsDays,
		&c.ReceivableAccountID, &c.FloatingSubID,
		&c.IsActive, &c.Notes,
		&c.CreatedAt, &c.UpdatedAt,
		&c.Latitude, &c.Longitude,
	)
	if err != nil {
		return nil, err
	}
	return c, nil
}

func nullable(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func (r *customerRepo) Create(ctx context.Context, in *domain.CreateCustomerInput) (*domain.Customer, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO customers
		  (tenant_id, code, name, customer_type, phone, email, address,
		   postal_code, city, national_id, tax_id, economic_code,
		   credit_limit, payment_terms_days, receivable_account_id, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING `+customerCols,
		in.TenantID, in.Code, in.Name, in.CustomerType,
		nullable(in.Phone), nullable(in.Email), nullable(in.Address),
		nullable(in.PostalCode), nullable(in.City),
		nullable(in.NationalID), nullable(in.TaxID), nullable(in.EconomicCode),
		in.CreditLimit, in.PaymentTermsDays,
		in.ReceivableAccountID, nullable(in.Notes),
	)
	c, err := r.scan(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_CUSTOMER_CODE", "کد مشتری تکراری است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *customerRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateCustomerInput) (*domain.Customer, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE customers
		SET name = $1, customer_type = $2, phone = $3, email = $4, address = $5,
		    postal_code = $6, city = $7, national_id = $8, tax_id = $9, economic_code = $10,
		    credit_limit = $11, payment_terms_days = $12, receivable_account_id = $13,
		    is_active = $14, notes = $15, updated_at = NOW()
		WHERE id = $16 AND tenant_id = $17
		RETURNING `+customerCols,
		in.Name, in.CustomerType,
		nullable(in.Phone), nullable(in.Email), nullable(in.Address),
		nullable(in.PostalCode), nullable(in.City),
		nullable(in.NationalID), nullable(in.TaxID), nullable(in.EconomicCode),
		in.CreditLimit, in.PaymentTermsDays, in.ReceivableAccountID,
		in.IsActive, nullable(in.Notes), id, tenantID,
	)
	c, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CUSTOMER_NOT_FOUND", "مشتری یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

// NextCode — بیشترین بخش عددی کدهای موجود + ۱، با صفرهای ابتدایی تا ۴ رقم.
// همان الگوی کدی که سیستم برای تفصیلی‌های خودکار می‌سازد (۰۰۰۱، ۰۰۰۲، …).
// کدهای غیرعددی (مثل «VIP-A») نادیده گرفته می‌شوند.
func (r *customerRepo) NextCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var max int64
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(CAST(NULLIF(REGEXP_REPLACE(code, '\D', '', 'g'), '') AS BIGINT)), 0)
		FROM customers WHERE tenant_id = $1`, tenantID).Scan(&max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%04d", max+1), nil
}

func (r *customerRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx, `DELETE FROM customers WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CUSTOMER_NOT_FOUND", "مشتری یافت نشد", 404)
	}
	return nil
}

func (r *customerRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Customer, error) {
	row := r.db.QueryRow(ctx, `SELECT `+customerCols+` FROM customers WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	c, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CUSTOMER_NOT_FOUND", "مشتری یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *customerRepo) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.Customer, error) {
	row := r.db.QueryRow(ctx, `SELECT `+customerCols+` FROM customers WHERE code = $1 AND tenant_id = $2`, code, tenantID)
	c, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CUSTOMER_NOT_FOUND", "مشتری یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *customerRepo) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListCustomerOptions) ([]*domain.Customer, int64, error) {
	// شرط‌های WHERE مشترک بین COUNT و SELECT
	where := " WHERE tenant_id = $1"
	args := []any{tenantID}
	i := 2
	if opts.ActiveOnly {
		where += " AND is_active = TRUE"
	}
	if opts.CustomerType != nil {
		where += fmt.Sprintf(" AND customer_type = $%d", i)
		args = append(args, *opts.CustomerType)
		i++
	}
	if opts.Search != "" {
		where += fmt.Sprintf(" AND (name ILIKE $%d OR code ILIKE $%d OR phone ILIKE $%d OR national_id = $%d)", i, i, i, i)
		args = append(args, "%"+opts.Search+"%")
		i++
	}

	// شمارش کل
	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM customers"+where, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	query := `SELECT ` + customerCols + ` FROM customers` + where + " ORDER BY name"
	if opts.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", i, i+1)
		args = append(args, opts.Limit, opts.Offset)
		i += 2
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Customer{}
	for rows.Next() {
		c, err := r.scan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	return result, total, nil
}

func (r *customerRepo) Search(ctx context.Context, tenantID uuid.UUID, query string, limit int) ([]*domain.Customer, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+customerCols+` FROM customers
		WHERE tenant_id = $1 AND is_active = TRUE
		  AND (name ILIKE $2 OR code ILIKE $2 OR phone ILIKE $2 OR national_id = $3)
		ORDER BY name LIMIT $4`,
		tenantID, "%"+query+"%", query, limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Customer{}
	for rows.Next() {
		c, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	return result, nil
}

func (r *customerRepo) HasDocuments(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM sales_documents WHERE customer_id = $1 AND tenant_id = $2 LIMIT 1)`,
		id, tenantID).Scan(&exists)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return exists, nil
}

func (r *customerRepo) SetFloatingSubID(ctx context.Context, tenantID, id, floatingSubID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE customers SET floating_sub_id = $1 WHERE id = $2 AND tenant_id = $3`,
		floatingSubID, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// UpdateLocation — Phase 4.3: به‌روزرسانی موقعیت GPS مشتری
func (r *customerRepo) UpdateLocation(
	ctx context.Context, tenantID, id uuid.UUID, lat, lng *decimal.Decimal,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE floating_subs SET latitude = $1, longitude = $2, updated_at = NOW()
		WHERE tenant_id = $3 AND id = $4`,
		lat, lng, tenantID, id,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("CUSTOMER_NOT_FOUND", "مشتری یافت نشد", 404)
	}
	return nil
}
