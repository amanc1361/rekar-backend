package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/purchases/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type supplierRepo struct{ db *pgxpool.Pool }

func NewSupplierRepo(db *pgxpool.Pool) domain.SupplierRepository {
	return &supplierRepo{db: db}
}

const supplierCols = `
	id, tenant_id, code, name, supplier_type,
	COALESCE(phone, ''), COALESCE(email, ''), COALESCE(address, ''),
	COALESCE(postal_code, ''), COALESCE(city, ''),
	COALESCE(national_id, ''), COALESCE(tax_id, ''), COALESCE(economic_code, ''),
	payment_terms_days,
	payable_account_id, floating_sub_id,
	is_active, COALESCE(notes, ''),
	created_at, updated_at`

func (r *supplierRepo) scan(row pgx.Row) (*domain.Supplier, error) {
	s := &domain.Supplier{}
	err := row.Scan(
		&s.ID, &s.TenantID, &s.Code, &s.Name, &s.SupplierType,
		&s.Phone, &s.Email, &s.Address, &s.PostalCode, &s.City,
		&s.NationalID, &s.TaxID, &s.EconomicCode,
		&s.PaymentTermsDays,
		&s.PayableAccountID, &s.FloatingSubID,
		&s.IsActive, &s.Notes,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func nullable(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func (r *supplierRepo) Create(ctx context.Context, in *domain.CreateSupplierInput) (*domain.Supplier, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO suppliers
		  (tenant_id, code, name, supplier_type, phone, email, address,
		   postal_code, city, national_id, tax_id, economic_code,
		   payment_terms_days, payable_account_id, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING `+supplierCols,
		in.TenantID, in.Code, in.Name, in.SupplierType,
		nullable(in.Phone), nullable(in.Email), nullable(in.Address),
		nullable(in.PostalCode), nullable(in.City),
		nullable(in.NationalID), nullable(in.TaxID), nullable(in.EconomicCode),
		in.PaymentTermsDays, in.PayableAccountID, nullable(in.Notes),
	)
	s, err := r.scan(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_SUPPLIER_CODE", "کد تأمین‌کننده تکراری است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *supplierRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.Supplier, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+supplierCols+` FROM suppliers WHERE id = $1 AND tenant_id = $2`,
		id, tenantID)
	s, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("SUPPLIER_NOT_FOUND", "تأمین‌کننده یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *supplierRepo) List(ctx context.Context, f *domain.ListSuppliersFilter) ([]*domain.Supplier, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 200 {
		f.PerPage = 50
	}

	where := []string{"tenant_id = $1"}
	args := []interface{}{f.TenantID}
	argN := 2

	if f.Search != "" {
		where = append(where, fmt.Sprintf("(name ILIKE $%d OR code ILIKE $%d OR phone ILIKE $%d)", argN, argN, argN))
		args = append(args, "%"+f.Search+"%")
		argN++
	}
	if f.IsActive != nil {
		where = append(where, fmt.Sprintf("is_active = $%d", argN))
		args = append(args, *f.IsActive)
		argN++
	}

	whereClause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM suppliers WHERE `+whereClause, args...,
	).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	rows, err := r.db.Query(ctx,
		`SELECT `+supplierCols+` FROM suppliers
		 WHERE `+whereClause+`
		 ORDER BY name ASC
		 LIMIT $`+fmt.Sprint(argN)+` OFFSET $`+fmt.Sprint(argN+1), args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var result []*domain.Supplier
	for rows.Next() {
		s, err := r.scan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, s)
	}
	return result, total, nil
}

func (r *supplierRepo) Search(ctx context.Context, tenantID uuid.UUID, q string, limit int) ([]*domain.Supplier, error) {
	if limit < 1 || limit > 50 {
		limit = 10
	}
	rows, err := r.db.Query(ctx,
		`SELECT `+supplierCols+` FROM suppliers
		 WHERE tenant_id = $1 AND is_active = TRUE
		   AND (name ILIKE $2 OR code ILIKE $2 OR phone ILIKE $2)
		 ORDER BY name ASC LIMIT $3`,
		tenantID, "%"+q+"%", limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var result []*domain.Supplier
	for rows.Next() {
		s, err := r.scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, s)
	}
	return result, nil
}

func (r *supplierRepo) Update(ctx context.Context, id, tenantID uuid.UUID, in *domain.UpdateSupplierInput) (*domain.Supplier, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE suppliers
		SET name = $1, supplier_type = $2, phone = $3, email = $4, address = $5,
		    postal_code = $6, city = $7, national_id = $8, tax_id = $9, economic_code = $10,
		    payment_terms_days = $11, payable_account_id = $12,
		    is_active = $13, notes = $14, updated_at = NOW()
		WHERE id = $15 AND tenant_id = $16
		RETURNING `+supplierCols,
		in.Name, in.SupplierType,
		nullable(in.Phone), nullable(in.Email), nullable(in.Address),
		nullable(in.PostalCode), nullable(in.City),
		nullable(in.NationalID), nullable(in.TaxID), nullable(in.EconomicCode),
		in.PaymentTermsDays, in.PayableAccountID,
		in.IsActive, nullable(in.Notes), id, tenantID,
	)
	s, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("SUPPLIER_NOT_FOUND", "تأمین‌کننده یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *supplierRepo) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	// Check for related purchase documents
	var docCount int
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM purchase_documents WHERE supplier_id = $1`, id,
	).Scan(&docCount); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if docCount > 0 {
		return apperror.New("SUPPLIER_HAS_DOCS", "تأمین‌کننده دارای اسناد است و قابل حذف نیست", 409)
	}

	res, err := r.db.Exec(ctx, `DELETE FROM suppliers WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if res.RowsAffected() == 0 {
		return apperror.New("SUPPLIER_NOT_FOUND", "تأمین‌کننده یافت نشد", 404)
	}
	return nil
}

func (r *supplierRepo) NextCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var max int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(CAST(NULLIF(REGEXP_REPLACE(code, '\D', '', 'g'), '') AS INT)), 0)
		FROM suppliers WHERE tenant_id = $1`, tenantID).Scan(&max)
	if err != nil {
		return "S001", nil
	}
	return fmt.Sprintf("S%03d", max+1), nil
}

// GetBalance — مانده‌ی پرداختنی به این تامین‌کننده
// = جمع total فاکتورهای خرید تأیید شده - جمع پرداخت‌ها (غیرابطالی)
func (r *supplierRepo) GetBalance(ctx context.Context, id, tenantID uuid.UUID) (decimal.Decimal, error) {
	var purchaseSum, paymentSum decimal.Decimal

	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(total_amount), 0) FROM purchase_documents
		WHERE supplier_id = $1 AND tenant_id = $2
		  AND document_type = 'invoice' AND status IN ('confirmed')`,
		id, tenantID,
	).Scan(&purchaseSum)
	if err != nil {
		return decimal.Zero, apperror.ErrInternal.Wrap(err)
	}

	err = r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount), 0) FROM purchase_payments
		WHERE supplier_id = $1 AND tenant_id = $2 AND is_voided = FALSE`,
		id, tenantID,
	).Scan(&paymentSum)
	if err != nil {
		return decimal.Zero, apperror.ErrInternal.Wrap(err)
	}

	return purchaseSum.Sub(paymentSum), nil
}

// SetFloatingSubID — لینک تأمین‌کننده به تفصیلی شناور (برای ابعاد سند).
func (r *supplierRepo) SetFloatingSubID(
	ctx context.Context, tenantID, id, floatingSubID uuid.UUID,
) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE suppliers
		SET floating_sub_id = $3, updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2`,
		id, tenantID, floatingSubID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("SUPPLIER_NOT_FOUND", "تأمین‌کننده یافت نشد", 404)
	}
	return nil
}
