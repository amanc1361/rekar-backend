package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CatalogRepo — ماژول‌ها + فعال/غیرفعال کردن کاربران
type CatalogRepo struct{ db *pgxpool.Pool }

func NewCatalogRepo(db *pgxpool.Pool) *CatalogRepo { return &CatalogRepo{db: db} }

// ListModules — همه‌ی ماژول‌های قابل فروش.
// ردیف‌های legacy (SALES, CSH) و ماژول‌های داخلی سیستم با is_sellable=FALSE کنار گذاشته می‌شوند
// تا پنل ادمین و entitlements فقط با کدهای canonical کار کنند.
func (r *CatalogRepo) ListModules(ctx context.Context) ([]*domain.Module, error) {
	rows, err := r.db.Query(ctx, `
		SELECT code, name, COALESCE(description,''), sort_order, is_active,
		       COALESCE(price_irr,0), COALESCE(discount_percent,0)
		FROM modules WHERE is_sellable ORDER BY sort_order`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Module, 0)
	for rows.Next() {
		m := &domain.Module{}
		if err := rows.Scan(&m.Code, &m.Name, &m.Description, &m.SortOrder, &m.IsActive,
			&m.PriceIRR, &m.DiscountPercent); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		m.FinalPrice = domain.FinalPriceAfterDiscount(m.PriceIRR, m.DiscountPercent)
		out = append(out, m)
	}
	return out, nil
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
		SELECT id, module_code, feature_code, name, COALESCE(description,''), sort_order, is_active,
		       COALESCE(price_irr,0), COALESCE(discount_percent,0)
		FROM module_features ORDER BY module_code, sort_order`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.ModuleFeature, 0)
	for rows.Next() {
		f := &domain.ModuleFeature{}
		if err := rows.Scan(&f.ID, &f.ModuleCode, &f.FeatureCode, &f.Name, &f.Description, &f.SortOrder, &f.IsActive,
			&f.PriceIRR, &f.DiscountPercent); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		f.FinalPrice = domain.FinalPriceAfterDiscount(f.PriceIRR, f.DiscountPercent)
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
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(ARRAY(SELECT jsonb_array_elements_text(sp.limits->'modules')), '{}')
		FROM subscriptions s
		JOIN subscription_plans sp ON sp.id = s.plan_id
		WHERE s.tenant_id=$1
		ORDER BY s.created_at DESC
		LIMIT 1`, tenantID).Scan(&raw)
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
		SELECT COALESCE(ARRAY(SELECT jsonb_array_elements_text(sp.limits->'features')), '{}')
		FROM subscriptions s
		JOIN subscription_plans sp ON sp.id = s.plan_id
		WHERE s.tenant_id=$1
		ORDER BY s.created_at DESC
		LIMIT 1`, tenantID).Scan(&raw)
	if err != nil {
		return []string{}, nil
	}
	return raw, nil
}
