package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

// postgresTenantRepo implements domain.TenantRepository
type postgresTenantRepo struct{ db *pgxpool.Pool }

func NewTenantRepo(db *pgxpool.Pool) domain.TenantRepository {
	return &postgresTenantRepo{db: db}
}

func (r *postgresTenantRepo) Create(ctx context.Context, in *domain.CreateTenantInput) (*domain.Tenant, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	t := &domain.Tenant{}
	err = tx.QueryRow(ctx, `
		INSERT INTO tenants (owner_id, name, legal_name, national_id, tax_id)
		VALUES ($1, $2, NULLIF($3,''), NULLIF($4,''), NULLIF($5,''))
		RETURNING id, owner_id, name, legal_name, national_id, tax_id,
		          logo_url, is_active, created_at, updated_at`,
		in.OwnerID, in.Name, in.LegalName, in.NationalID, in.TaxID,
	).Scan(&t.ID, &t.OwnerID, &t.Name, &t.LegalName, &t.NationalID,
		&t.TaxID, &t.LogoURL, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create tenant: %w", err))
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO tenant_settings
			(tenant_id, base_currency_code, fiscal_year_start, date_format, language, timezone)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		t.ID, in.BaseCurrencyCode, in.FiscalYearStart, in.DateFormat, in.Language, in.Timezone)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create settings: %w", err))
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO tenant_currencies (tenant_id, currency_code, is_base) VALUES ($1,$2,true)`,
		t.ID, in.BaseCurrencyCode)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("set currency: %w", err))
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO tenant_users (tenant_id, user_id, is_owner) VALUES ($1,$2,true)`,
		t.ID, in.OwnerID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("add owner: %w", err))
	}

	if err = tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

func (r *postgresTenantRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Tenant, error) {
	t := &domain.Tenant{}
	err := r.db.QueryRow(ctx, `
		SELECT id, owner_id, name, legal_name, national_id, tax_id,
		       logo_url, is_active, created_at, updated_at
		FROM tenants WHERE id=$1 AND is_active=true`, id,
	).Scan(&t.ID, &t.OwnerID, &t.Name, &t.LegalName, &t.NationalID,
		&t.TaxID, &t.LogoURL, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrTenantNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

func (r *postgresTenantRepo) Update(ctx context.Context, id uuid.UUID, in *domain.UpdateTenantInput) (*domain.Tenant, error) {
	t := &domain.Tenant{}
	err := r.db.QueryRow(ctx, `
		UPDATE tenants SET
			name        = COALESCE($2, name),
			legal_name  = COALESCE($3, legal_name),
			national_id = COALESCE($4, national_id),
			tax_id      = COALESCE($5, tax_id),
			logo_url    = COALESCE($6, logo_url),
			updated_at  = NOW()
		WHERE id=$1 AND is_active=true
		RETURNING id, owner_id, name, legal_name, national_id, tax_id,
		          logo_url, is_active, created_at, updated_at`,
		id, in.Name, in.LegalName, in.NationalID, in.TaxID, in.LogoURL,
	).Scan(&t.ID, &t.OwnerID, &t.Name, &t.LegalName, &t.NationalID,
		&t.TaxID, &t.LogoURL, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrTenantNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

func (r *postgresTenantRepo) GetSettings(ctx context.Context, tenantID uuid.UUID) (*domain.TenantSettings, error) {
	s := &domain.TenantSettings{}
	err := r.db.QueryRow(ctx, `
		SELECT tenant_id, base_currency_code, fiscal_year_start,
		       date_format, language, timezone, decimal_places, updated_at
		FROM tenant_settings WHERE tenant_id=$1`, tenantID,
	).Scan(&s.TenantID, &s.BaseCurrencyCode, &s.FiscalYearStart,
		&s.DateFormat, &s.Language, &s.Timezone, &s.DecimalPlaces, &s.UpdatedAt)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("get settings: %w", err))
	}
	return s, nil
}

func (r *postgresTenantRepo) UpdateSettings(ctx context.Context, tenantID uuid.UUID, in *domain.UpdateSettingsInput) (*domain.TenantSettings, error) {
	s := &domain.TenantSettings{}
	err := r.db.QueryRow(ctx, `
		UPDATE tenant_settings SET
			base_currency_code = COALESCE($2, base_currency_code),
			fiscal_year_start  = COALESCE($3, fiscal_year_start),
			date_format        = COALESCE($4, date_format),
			language           = COALESCE($5, language),
			timezone           = COALESCE($6, timezone),
			decimal_places     = COALESCE($7, decimal_places),
			updated_at         = NOW()
		WHERE tenant_id=$1
		RETURNING tenant_id, base_currency_code, fiscal_year_start,
		          date_format, language, timezone, decimal_places, updated_at`,
		tenantID,
		in.BaseCurrencyCode, in.FiscalYearStart, in.DateFormat,
		in.Language, in.Timezone, in.DecimalPlaces,
	).Scan(&s.TenantID, &s.BaseCurrencyCode, &s.FiscalYearStart,
		&s.DateFormat, &s.Language, &s.Timezone, &s.DecimalPlaces, &s.UpdatedAt)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("update settings: %w", err))
	}
	return s, nil
}

func (r *postgresTenantRepo) GetActiveModules(ctx context.Context, tenantID uuid.UUID) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT code FROM (
			SELECT module_code AS code FROM tenant_subscriptions
			WHERE tenant_id=$1 AND is_active=true
			  AND (expires_at IS NULL OR expires_at > NOW())
			UNION
			SELECT module_code FROM tenant_module_overrides
			WHERE tenant_id=$1 AND feature_code IS NULL AND is_enabled = true
		) granted
		WHERE code NOT IN (
			SELECT module_code FROM tenant_module_overrides
			WHERE tenant_id=$1 AND feature_code IS NULL AND is_enabled = false
		)`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var modules []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		modules = append(modules, m)
	}
	return modules, nil
}

func (r *postgresTenantRepo) ListByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.TenantListItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			t.id, t.owner_id, t.name, t.legal_name, t.national_id, t.tax_id,
			t.logo_url, t.is_active, t.created_at, t.updated_at,
			tu.is_owner,
			COALESCE(ARRAY(
				SELECT ts.module_code FROM tenant_subscriptions ts
				WHERE ts.tenant_id = t.id AND ts.is_active = true
				  AND (ts.expires_at IS NULL OR ts.expires_at > NOW())
			), ARRAY[]::VARCHAR[]) AS active_modules
		FROM tenants t
		JOIN tenant_users tu ON tu.tenant_id = t.id
		WHERE tu.user_id = $1 AND tu.is_active = true AND t.is_active = true
		ORDER BY t.created_at ASC`, userID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var items []*domain.TenantListItem
	for rows.Next() {
		t := &domain.Tenant{}
		item := &domain.TenantListItem{Tenant: t}
		if err := rows.Scan(
			&t.ID, &t.OwnerID, &t.Name, &t.LegalName, &t.NationalID, &t.TaxID,
			&t.LogoURL, &t.IsActive, &t.CreatedAt, &t.UpdatedAt,
			&item.IsOwner, &item.ActiveModules,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		items = append(items, item)
	}
	return items, nil
}

// ── helpers ───────────────────────────────────────────────────────

func isUniqueViolation(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "23505") ||
		strings.Contains(err.Error(), "unique constraint"))
}

// SetOnboarding — ثبت نوع کسب‌وکار، نمای UI و (اختیاری) اتمام راه‌اندازی
func (r *postgresTenantRepo) SetOnboarding(ctx context.Context, tenantID uuid.UUID, businessType, uiMode string, completed bool) error {
	q := `UPDATE tenants SET business_type=$2, ui_mode=$3, updated_at=NOW()`
	if completed {
		q += `, onboarding_completed_at=COALESCE(onboarding_completed_at, NOW())`
	}
	q += ` WHERE id=$1`
	if _, err := r.db.Exec(ctx, q, tenantID, businessType, uiMode); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// SetUIMode — سوییچ نمای ساده/کامل
func (r *postgresTenantRepo) SetUIMode(ctx context.Context, tenantID uuid.UUID, uiMode string) error {
	if _, err := r.db.Exec(ctx, `UPDATE tenants SET ui_mode=$2, updated_at=NOW() WHERE id=$1`, tenantID, uiMode); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
