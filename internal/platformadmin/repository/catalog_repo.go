package repository

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CatalogRepo — ماژول‌ها + فعال/غیرفعال کردن کاربران
type CatalogRepo struct {
	db                   *pgxpool.Pool
	onSubscriptionChange func(*uuid.UUID)
}

func NewCatalogRepo(db *pgxpool.Pool) *CatalogRepo { return &CatalogRepo{db: db} }

// ListModules — همه‌ی ماژول‌های قابل فروش
func (r *CatalogRepo) ListModules(ctx context.Context) ([]*domain.Module, error) {
	rows, err := r.db.Query(ctx, `
		SELECT code, name, COALESCE(description,''), sort_order, is_active, is_sellable
		FROM modules ORDER BY sort_order`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Module, 0)
	for rows.Next() {
		m := &domain.Module{}
		if err := rows.Scan(&m.Code, &m.Name, &m.Description, &m.SortOrder, &m.IsActive, &m.IsSellable); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, m)
	}
	return out, nil
}

// SetUserActive — فعال/غیرفعال کردن یک کاربر
func (r *CatalogRepo) SetUserActive(ctx context.Context, userID uuid.UUID, active bool) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE users SET is_active = $2, updated_at = NOW() WHERE id = $1`,
		userID, active)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("USER_NOT_FOUND", "کاربر یافت نشد", 404)
	}
	return nil
}

// SetModuleActive — فعال/غیرفعال‌کردن سراسری یک ماژول (برای همه‌ی شرکت‌ها)
func (r *CatalogRepo) SetModuleActive(ctx context.Context, moduleCode string, active bool) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE modules SET is_active = $2 WHERE code = $1`,
		moduleCode, active)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("MODULE_NOT_FOUND", "ماژول یافت نشد", 404)
	}
	return nil
}

// SetFeatureActive — فعال/غیرفعال‌کردن سراسری یک زیرمجموعه (برای همه‌ی شرکت‌ها)
func (r *CatalogRepo) SetFeatureActive(ctx context.Context, featureID uuid.UUID, active bool) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE module_features SET is_active = $2, updated_at = NOW() WHERE id = $1`,
		featureID, active)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("FEATURE_NOT_FOUND", "زیرمجموعه یافت نشد", 404)
	}
	return nil
}

// PlanHasSubscribers — آیا پلنی مشترک فعال دارد (برای جلوگیری از حذف)
func (r *CatalogRepo) PlanHasSubscribers(ctx context.Context, planID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM subscriptions WHERE plan_id = $1`, planID).Scan(&count)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return count > 0, nil
}

// ── زیرمجموعه‌ها و override (000059) ──────────────────────────────

// ListFeatures — همه‌ی زیرمجموعه‌های ماژول‌ها
func (r *CatalogRepo) ListFeatures(ctx context.Context) ([]*domain.ModuleFeature, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, module_code, feature_code, name, COALESCE(description,''), sort_order, is_active
		FROM module_features ORDER BY module_code, sort_order`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.ModuleFeature, 0)
	for rows.Next() {
		f := &domain.ModuleFeature{}
		if err := rows.Scan(&f.ID, &f.ModuleCode, &f.FeatureCode, &f.Name, &f.Description, &f.SortOrder, &f.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, f)
	}
	return out, nil
}

// ListTenantOverrides — override های یک شرکت
func (r *CatalogRepo) ListTenantOverrides(ctx context.Context, tenantID uuid.UUID) ([]*domain.TenantModuleOverride, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, module_code, COALESCE(feature_code,''), is_enabled, COALESCE(note,'')
		FROM tenant_module_overrides WHERE tenant_id=$1`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.TenantModuleOverride, 0)
	for rows.Next() {
		o := &domain.TenantModuleOverride{}
		if err := rows.Scan(&o.ID, &o.TenantID, &o.ModuleCode, &o.FeatureCode, &o.IsEnabled, &o.Note); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, o)
	}
	return out, nil
}

// UpsertOverride — ثبت یا به‌روزرسانی یک override (یکتا بر اساس tenant+module+feature)
func (r *CatalogRepo) UpsertOverride(ctx context.Context, o *domain.TenantModuleOverride) error {
	var featurePtr *string
	if o.FeatureCode != "" {
		featurePtr = &o.FeatureCode
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO tenant_module_overrides (tenant_id, module_code, feature_code, is_enabled, note, updated_at)
		VALUES ($1,$2,$3,$4,$5,NOW())
		ON CONFLICT (tenant_id, module_code, COALESCE(feature_code, ''))
		DO UPDATE SET is_enabled=EXCLUDED.is_enabled, note=EXCLUDED.note, updated_at=NOW()`,
		o.TenantID, o.ModuleCode, featurePtr, o.IsEnabled, o.Note)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// DeleteOverride — حذف یک override (بازگشت به رفتار پلن)
func (r *CatalogRepo) DeleteOverride(ctx context.Context, tenantID uuid.UUID, moduleCode, featureCode string) error {
	_, err := r.db.Exec(ctx, `
		DELETE FROM tenant_module_overrides
		WHERE tenant_id=$1 AND module_code=$2 AND COALESCE(feature_code,'')=$3`,
		tenantID, moduleCode, featureCode)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// TenantPlanModules — کدهای ماژولی که پلن فعال شرکت شامل می‌شود.
// فقط ماژول‌های با اشتراک معتبر؛ نبود اشتراک مجوز دسترسی ایجاد نمی‌کند.
func (r *CatalogRepo) TenantPlanModules(ctx context.Context, tenantID uuid.UUID) ([]string, error) {
	var raw []string
	// مدل فروش ماژولی است: ماژول‌های خریداری‌شده در tenant_subscriptions
	// هستند، نه داخل JSON یک پلن.
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(ARRAY(
			SELECT module_code FROM tenant_subscriptions
				 WHERE tenant_id=$1 AND is_active=true AND cancelled_at IS NULL
				   AND (expires_at IS NULL OR expires_at > NOW())
				   AND module_code IN (SELECT code FROM modules WHERE is_active) -- ماژول خاموش سراسری حساب نمی‌شود
		), '{}')`, tenantID).Scan(&raw)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return raw, nil
}

// TenantPlanFeatures — کدهای زیرمجموعه‌ای که پلن فعال شرکت شامل می‌شود.
// خالی یعنی پلن محدودیت زیرمجموعه ندارد (همه‌ی زیرمجموعه‌های ماژول‌های روشن).
func (r *CatalogRepo) TenantPlanFeatures(ctx context.Context, tenantID uuid.UUID) ([]string, error) {
	var raw []string
	err := r.db.QueryRow(ctx, `
		-- مدل ماژولی محدودیت زیرمجموعه ندارد: هر کس ماژولی را خریده،
		-- همه‌ی زیرمجموعه‌هایش را دارد. فهرست خالی یعنی بدون محدودیت.
		SELECT '{}'::text[]`).Scan(&raw)
	if err != nil {
		return []string{}, nil
	}
	return raw, nil
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// ── قیمت‌گذاری ماژولی ─────────────────────────────────────────────

// ListModulePrices — کاتالوگ ماژول‌ها با قیمت و پیش‌نیازها.
// همین یک کوئری هم فهرست فروش را می‌دهد هم داده‌ی موتور قیمت.
func (r *CatalogRepo) ListModulePrices(ctx context.Context) ([]*domain.ModulePrice, error) {
	rows, err := r.db.Query(ctx, `
		SELECT m.code, m.name, COALESCE(m.description,''), m.sort_order,
		       COALESCE(mp.monthly_price, 0),
		       COALESCE(mp.discount_percent, 0),
		       COALESCE(mp.is_core, FALSE), COALESCE(mp.is_purchasable, TRUE),
		       COALESCE(ARRAY(
		           SELECT d.requires FROM module_dependencies d
		           WHERE d.module_code = m.code ORDER BY d.requires
		       ), ARRAY[]::VARCHAR[]) AS requires
		FROM modules m
		LEFT JOIN module_prices mp ON mp.module_code = m.code
		WHERE m.is_active = TRUE
		ORDER BY m.sort_order, m.code`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []*domain.ModulePrice{}
	for rows.Next() {
		p := &domain.ModulePrice{}
		if err := rows.Scan(
			&p.ModuleCode, &p.ModuleName, &p.Description, &p.SortOrder,
			&p.MonthlyPrice, &p.DiscountPercent,
			&p.IsCore, &p.IsPurchasable, &p.Requires,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, nil
}

// UpdateModulePrice — تغییر قیمت یک ماژول توسط مدیر پلتفرم
func (r *CatalogRepo) UpdateModulePrice(ctx context.Context, p *domain.ModulePrice) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO module_prices
		  (module_code, monthly_price, discount_percent, is_core, is_purchasable, updated_at)
		VALUES ($1,$2,$3,$4,$5,NOW())
		ON CONFLICT (module_code) DO UPDATE SET
		  monthly_price      = EXCLUDED.monthly_price,
		  discount_percent   = EXCLUDED.discount_percent,
		  is_core            = EXCLUDED.is_core,
		  is_purchasable     = EXCLUDED.is_purchasable,
		  updated_at         = NOW()`,
		p.ModuleCode, p.MonthlyPrice, p.DiscountPercent, p.IsCore, p.IsPurchasable)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *CatalogRepo) GetBillingSettings(ctx context.Context) (*domain.BillingSettings, error) {
	s := &domain.BillingSettings{}
	err := r.db.QueryRow(ctx, `SELECT vat_enabled, vat_rate_percent FROM platform_billing_settings WHERE id = 1`).Scan(&s.VATEnabled, &s.VATRatePercent)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *CatalogRepo) UpdateBillingSettings(ctx context.Context, s *domain.BillingSettings) error {
	_, err := r.db.Exec(ctx, `UPDATE platform_billing_settings SET vat_enabled=$1, vat_rate_percent=$2, updated_at=NOW() WHERE id=1`, s.VATEnabled, s.VATRatePercent)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ListBillingPeriods — دوره‌های صورتحساب با ضریب تخفیف
func (r *CatalogRepo) ListBillingPeriods(ctx context.Context) ([]*domain.BillingPeriod, error) {
	rows, err := r.db.Query(ctx, `
		SELECT code, name, months, price_factor, sort_order
		FROM billing_periods WHERE is_active = TRUE
		ORDER BY sort_order`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []*domain.BillingPeriod{}
	for rows.Next() {
		p := &domain.BillingPeriod{}
		if err := rows.Scan(&p.Code, &p.Name, &p.Months, &p.PriceFactor, &p.SortOrder); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, nil
}

// UpsertBillingPeriod — تغییر ضریب دوره (کمپین تخفیف بدون deploy)
func (r *CatalogRepo) UpsertBillingPeriod(ctx context.Context, p *domain.BillingPeriod) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO billing_periods (code, name, months, price_factor, sort_order, is_active)
		VALUES ($1,$2,$3,$4,$5,TRUE)
		ON CONFLICT (code) DO UPDATE SET
		  name = EXCLUDED.name, months = EXCLUDED.months,
		  price_factor = EXCLUDED.price_factor, sort_order = EXCLUDED.sort_order`,
		p.Code, p.Name, p.Months, p.PriceFactor, p.SortOrder)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// GrantModules — فعال‌سازی ماژول‌های خریداری/اعطاشده برای یک دوره.
// تمدید از پایان طرح فعلی همان ماژول شروع می‌شود (طرح فعال یا دوره‌ی آزمایشی)، وگرنه از امروز؛
// ردیف قبلی برای تاریخچه نگه داشته و غیرفعال می‌شود.
func (r *CatalogRepo) GrantModules(
	ctx context.Context, tenantID uuid.UUID, codes []string,
	billingType string, months int, pricePaid decimal.Decimal,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := r.GrantModulesTx(ctx, tx, tenantID, codes, billingType, months, pricePaid); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// GrantModulesTx shares the renewal rules with atomic paid-cart fulfillment.
func (r *CatalogRepo) GrantModulesTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, codes []string, billingType string, months int, pricePaid decimal.Decimal) error {
	var lockedTenant uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM tenants WHERE id=$1 FOR UPDATE`, tenantID).Scan(&lockedTenant); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	for _, code := range codes {
		var base time.Time
		if err := tx.QueryRow(ctx, `
			SELECT GREATEST(NOW(), COALESCE(MAX(expires_at), NOW())) FROM tenant_subscriptions
			 WHERE tenant_id = $1 AND module_code = $2 AND is_active = TRUE AND cancelled_at IS NULL`,
			tenantID, code).Scan(&base); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE tenant_subscriptions SET is_active = FALSE WHERE tenant_id = $1 AND module_code = $2 AND is_active = TRUE`,
			tenantID, code); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO tenant_subscriptions
			  (tenant_id, module_code, billing_type, billing_period, started_at, expires_at, is_active, is_trial, price_paid)
			VALUES ($1, $2, $3, $3, NOW(), $4::timestamptz + make_interval(months => $5), TRUE, FALSE, $6)`,
			tenantID, code, billingType, base, months, pricePaid); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return nil
}

// GrantModuleExpiriesTx applies the exact coverage quoted and paid for.
// Covered prerequisites are included with zero price so a change while the
// customer is at the bank cannot leave the purchased module unsupported.
func (r *CatalogRepo) GrantModuleExpiriesTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, grants []domain.ModuleGrant, billingType string) error {
	var lockedTenant uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM tenants WHERE id=$1 FOR UPDATE`, tenantID).Scan(&lockedTenant); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	seen := make(map[string]bool, len(grants))
	for _, grant := range grants {
		if grant.Code == "" || seen[grant.Code] || grant.ExpiresAt.IsZero() || grant.PricePaid.IsNegative() {
			return apperror.New("INVALID_PAYMENT_CART", "سبد پرداخت ثبت‌شده نامعتبر است", 400)
		}
		seen[grant.Code] = true
		var current *time.Time
		var lifetime bool
		if err := tx.QueryRow(ctx, `
			SELECT CASE WHEN COUNT(*) FILTER (WHERE expires_at IS NULL) > 0 THEN NULL ELSE MAX(expires_at) END,
			       COUNT(*) FILTER (WHERE expires_at IS NULL) > 0
			FROM tenant_subscriptions
			WHERE tenant_id=$1 AND module_code=$2 AND is_active=TRUE AND cancelled_at IS NULL`, tenantID, grant.Code).Scan(&current, &lifetime); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if lifetime || (current != nil && !current.Before(grant.ExpiresAt)) {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE tenant_subscriptions SET is_active=FALSE WHERE tenant_id=$1 AND module_code=$2 AND is_active=TRUE`, tenantID, grant.Code); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO tenant_subscriptions
			  (tenant_id, module_code, billing_type, billing_period, started_at, expires_at, is_active, is_trial, price_paid)
			VALUES ($1,$2,$3,$3,NOW(),$4,TRUE,FALSE,$5)`, tenantID, grant.Code, billingType, grant.ExpiresAt, grant.PricePaid); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return nil
}

// RevokeModule — لغو اشتراک یک ماژول
func (r *CatalogRepo) RevokeModule(ctx context.Context, tenantID uuid.UUID, code string) error {
	return r.CancelModuleSubscriptions(ctx, tenantID, []string{code}, "لغو اشتراک ماژول توسط مدیر")
}

// ModuleExpiry — ماژول فعال شرکت و پایان طرح فعلی آن
type ModuleExpiry = domain.ModuleCoverage

// ModuleExpiries — ماژول‌های فعال شرکت با پایان طرح فعلی هر کدام (برای تمدید از همان تاریخ)
func (r *CatalogRepo) ModuleExpiries(ctx context.Context, tenantID uuid.UUID) ([]domain.ModuleCoverage, error) {
	rows, err := r.db.Query(ctx, `
		SELECT module_code, CASE WHEN count(*) = count(expires_at) THEN MAX(expires_at) END, bool_and(is_trial)
		  FROM tenant_subscriptions
		 WHERE tenant_id = $1 AND is_active = TRUE AND cancelled_at IS NULL AND (expires_at IS NULL OR expires_at > NOW())
		   AND module_code IN (SELECT code FROM modules WHERE is_active)
		   AND module_code IN (SELECT module_code FROM module_prices WHERE is_purchasable)
		 GROUP BY module_code ORDER BY module_code`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []domain.ModuleCoverage{}
	for rows.Next() {
		var m ModuleExpiry
		if err := rows.Scan(&m.Code, &m.ExpiresAt, &m.IsTrial); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
