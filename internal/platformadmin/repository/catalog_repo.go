package repository

import (
	"context"
	"fmt"
	"github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"github.com/shopspring/decimal"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CatalogRepo — ماژول‌ها + فعال/غیرفعال کردن کاربران
type CatalogRepo struct{ db *pgxpool.Pool }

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
// اگر اشتراک trial یا بدون پلن باشد، آرایه‌ی خالی برمی‌گردد (usecase تصمیم می‌گیرد).
func (r *CatalogRepo) TenantPlanModules(ctx context.Context, tenantID uuid.UUID) ([]string, error) {
	var raw []string
	// مدل فروش ماژولی است: ماژول‌های خریداری‌شده در tenant_subscriptions
	// هستند، نه داخل JSON یک پلن.
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(ARRAY(
			SELECT module_code FROM tenant_subscriptions
			WHERE tenant_id=$1 AND is_active=true
			  AND (expires_at IS NULL OR expires_at > NOW())
		), '{}')`, tenantID).Scan(&raw)
	if err != nil {
		// بدون اشتراک با پلن → خالی (نه خطا)
		return []string{}, nil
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

// SetFeaturePrice — تعیین قیمت و تخفیف سراسری یک زیرماژول
func (r *CatalogRepo) SetFeaturePrice(ctx context.Context, featureID uuid.UUID, priceIRR int64, discountPercent float64) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE module_features SET price_irr = $2, discount_percent = $3, updated_at = NOW() WHERE id = $1`,
		featureID, priceIRR, discountPercent)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("FEATURE_NOT_FOUND", "زیرماژول یافت نشد", 404)
	}
	return nil
}

// SetModulePrice — تعیین قیمت و تخفیف سراسری یک ماژول
func (r *CatalogRepo) SetModulePrice(ctx context.Context, moduleCode string, priceIRR int64, discountPercent float64) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE modules SET price_irr = $2, discount_percent = $3 WHERE code = $1`,
		moduleCode, priceIRR, discountPercent)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("MODULE_NOT_FOUND", "ماژول یافت نشد", 404)
	}
	return nil
}

// ── قیمت‌گذاری ماژولی ─────────────────────────────────────────────

// ListModulePrices — کاتالوگ ماژول‌ها با قیمت و پیش‌نیازها.
// همین یک کوئری هم فهرست فروش را می‌دهد هم داده‌ی موتور قیمت.
func (r *CatalogRepo) ListModulePrices(ctx context.Context) ([]*domain.ModulePrice, error) {
	rows, err := r.db.Query(ctx, `
		SELECT m.code, m.name, COALESCE(m.description,''), m.sort_order,
		       COALESCE(mp.monthly_price, 0),
		       mp.lifetime_price, mp.annual_support_fee,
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
			&p.MonthlyPrice, &p.LifetimePrice, &p.AnnualSupportFee,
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
		  (module_code, monthly_price, lifetime_price, annual_support_fee, is_core, is_purchasable, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,NOW())
		ON CONFLICT (module_code) DO UPDATE SET
		  monthly_price      = EXCLUDED.monthly_price,
		  lifetime_price     = EXCLUDED.lifetime_price,
		  annual_support_fee = EXCLUDED.annual_support_fee,
		  is_core            = EXCLUDED.is_core,
		  is_purchasable     = EXCLUDED.is_purchasable,
		  updated_at         = NOW()`,
		p.ModuleCode, p.MonthlyPrice, p.LifetimePrice, p.AnnualSupportFee, p.IsCore, p.IsPurchasable)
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

// GrantModules — اعطای ماژول‌ها به یک مستأجر.
// ماژولی که از قبل اشتراک فعال دارد، تمدید می‌شود (نه ردیف تکراری).
func (r *CatalogRepo) GrantModules(
	ctx context.Context, tenantID uuid.UUID, codes []string,
	billingType string, months int, withSupport bool, pricePaid decimal.Decimal,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, code := range codes {
		// انقضا: برای دوره‌ای از امروز، برای دائمی NULL
		var expiresExpr string
		if billingType == "lifetime" {
			expiresExpr = "NULL"
		} else {
			expiresExpr = fmt.Sprintf("NOW() + INTERVAL '%d months'", months)
		}
		var supportExpr string
		if withSupport {
			supportExpr = "NOW() + INTERVAL '12 months'"
		} else {
			supportExpr = "NULL"
		}

		q := fmt.Sprintf(`
			INSERT INTO tenant_subscriptions
			  (tenant_id, module_code, billing_type, billing_period, started_at,
			   expires_at, support_until, is_active, is_trial, price_paid)
			VALUES ($1,$2,$3,$4,NOW(),%s,%s,TRUE,FALSE,$5)`, expiresExpr, supportExpr)

		period := billingType
		if billingType == "lifetime" {
			period = ""
		}
		var periodArg any
		if period != "" {
			periodArg = period
		}
		// اشتراک قبلی همان ماژول غیرفعال می‌شود تا تاریخچه بماند
		if _, err := tx.Exec(ctx,
			`UPDATE tenant_subscriptions SET is_active=FALSE
			 WHERE tenant_id=$1 AND module_code=$2 AND is_active=TRUE`, tenantID, code); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx, q, tenantID, code, billingType, periodArg, pricePaid); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// RevokeModule — لغو اشتراک یک ماژول
func (r *CatalogRepo) RevokeModule(ctx context.Context, tenantID uuid.UUID, code string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE tenant_subscriptions SET is_active=FALSE, cancelled_at=NOW()
		 WHERE tenant_id=$1 AND module_code=$2 AND is_active=TRUE`, tenantID, code)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// TenantSubscriptionStatus — وضعیت اشتراک ماژولی یک مستأجر.
// نزدیک‌ترین انقضا و تعداد ماژول فعال — برای هشدار تمدید.
func (r *CatalogRepo) TenantSubscriptionStatus(
	ctx context.Context, tenantID uuid.UUID,
) (activeCount int, nearestExpiry *time.Time, isTrial bool, err error) {
	err = r.db.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE is_active),
			MIN(expires_at) FILTER (WHERE is_active AND expires_at IS NOT NULL),
			COALESCE(BOOL_OR(is_trial) FILTER (WHERE is_active), FALSE)
		FROM tenant_subscriptions ts
		JOIN module_prices mp ON mp.module_code = ts.module_code AND mp.is_purchasable = TRUE
		WHERE ts.tenant_id = $1
		  AND (ts.expires_at IS NULL OR ts.expires_at > NOW())`, tenantID,
	).Scan(&activeCount, &nearestExpiry, &isTrial)
	if err != nil {
		return 0, nil, false, apperror.ErrInternal.Wrap(err)
	}
	return activeCount, nearestExpiry, isTrial, nil
}

// ── تمدید خودکار ──────────────────────────────────────────────────

// DueForRenewal — اشتراک‌های دوره‌ای که auto_renew دارند و تا N روز
// دیگر منقضی می‌شوند. دائمی‌ها و تریال‌ها کنار گذاشته می‌شوند: اولی
// انقضا ندارد و دومی باید به تصمیم خود کاربر خریداری شود.
func (r *CatalogRepo) DueForRenewal(ctx context.Context, withinDays int) ([]usecase.RenewalCandidate, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, module_code, billing_type, expires_at
		FROM tenant_subscriptions
		WHERE is_active = TRUE
		  AND auto_renew = TRUE
		  AND is_trial = FALSE
		  AND billing_type <> 'lifetime'
		  AND expires_at IS NOT NULL
		  AND expires_at <= NOW() + ($1 || ' days')::interval
		ORDER BY expires_at`, withinDays)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []usecase.RenewalCandidate{}
	for rows.Next() {
		var c usecase.RenewalCandidate
		if err := rows.Scan(&c.ID, &c.TenantID, &c.ModuleCode, &c.BillingType, &c.ExpiresAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, nil
}

// ExtendSubscription — تمدید مهلت از تاریخ انقضای فعلی، نه از امروز.
// اگر از امروز حساب می‌شد، مشتری چند روز از اشتراکی که پرداخته را
// از دست می‌داد.
func (r *CatalogRepo) ExtendSubscription(
	ctx context.Context, id uuid.UUID, months int, price decimal.Decimal,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tenant_subscriptions
		SET expires_at = GREATEST(expires_at, NOW()) + ($1 || ' months')::interval,
		    price_paid = $2,
		    note = COALESCE(note, '') || ' | تمدید خودکار ' || to_char(NOW(), 'YYYY-MM-DD')
		WHERE id = $3 AND is_active = TRUE`, months, price, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// SetAutoRenew — روشن/خاموش‌کردن تمدید خودکار برای همه‌ی اشتراک‌های
// دوره‌ای یک مستأجر
func (r *CatalogRepo) SetAutoRenew(ctx context.Context, tenantID uuid.UUID, enabled bool) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tenant_subscriptions SET auto_renew = $1
		WHERE tenant_id = $2 AND is_active = TRUE
		  AND is_trial = FALSE AND billing_type <> 'lifetime'`, enabled, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// UnpaidRenewals — اشتراک‌هایی که خودکار تمدید شده‌اند ولی پرداختی
// برایشان ثبت نشده. مدیر از اینجا می‌فهمد از چه کسی باید پول بگیرد.
//
// «تمدید خودکار» در این سامانه پرداخت نمی‌گیرد (کارت ذخیره نمی‌شود)،
// پس هر تمدید یک بدهی است تا وقتی پرداخت ثبت شود.
func (r *CatalogRepo) UnpaidRenewals(ctx context.Context) ([]usecase.UnpaidRenewal, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ts.id, ts.tenant_id, COALESCE(t.name, ''), COALESCE(t.phone, ''),
		       ts.module_code, COALESCE(m.name, ts.module_code),
		       ts.billing_type, ts.expires_at, COALESCE(ts.price_paid, 0),
		       ts.note
		FROM tenant_subscriptions ts
		JOIN tenants t ON t.id = ts.tenant_id
		LEFT JOIN modules m ON m.code = ts.module_code
		WHERE ts.is_active = TRUE
		  AND ts.note LIKE '%تمدید خودکار%'
		  AND NOT EXISTS (
		      SELECT 1 FROM subscription_payments sp
		      WHERE sp.tenant_id = ts.tenant_id
		        AND sp.status = 'paid'
		        AND sp.paid_at > ts.expires_at - INTERVAL '40 days'
		  )
		ORDER BY ts.expires_at`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []usecase.UnpaidRenewal{}
	for rows.Next() {
		var u usecase.UnpaidRenewal
		var note *string
		if err := rows.Scan(&u.SubscriptionID, &u.TenantID, &u.TenantName, &u.TenantPhone,
			&u.ModuleCode, &u.ModuleName, &u.BillingType, &u.ExpiresAt, &u.Amount, &note); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if note != nil {
			u.Note = *note
		}
		out = append(out, u)
	}
	return out, nil
}

// MarkRenewalPaid — ثبت وصول دستی یک تمدید
func (r *CatalogRepo) MarkRenewalPaid(ctx context.Context, subscriptionID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tenant_subscriptions
		SET note = replace(COALESCE(note,''), 'تمدید خودکار', 'تمدید پرداخت‌شده')
		WHERE id = $1`, subscriptionID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// AutoRenewEnabled — آیا تمدید خودکار برای این مستأجر روشن است؟
func (r *CatalogRepo) AutoRenewEnabled(ctx context.Context, tenantID uuid.UUID) (bool, error) {
	var on bool
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(BOOL_OR(auto_renew), FALSE)
		FROM tenant_subscriptions
		WHERE tenant_id = $1 AND is_active = TRUE
		  AND is_trial = FALSE AND billing_type <> 'lifetime'`, tenantID).Scan(&on)
	if err != nil {
		return false, nil
	}
	return on, nil
}
