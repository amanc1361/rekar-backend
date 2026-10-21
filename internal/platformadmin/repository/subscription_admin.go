package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

func (r *CatalogRepo) OnSubscriptionChange(fn func(*uuid.UUID)) { r.onSubscriptionChange = fn }

func (r *CatalogRepo) ListModuleSubscriptions(ctx context.Context, tenantID uuid.UUID) ([]domain.ModuleSubscription, error) {
	rows, err := r.db.Query(ctx, `SELECT DISTINCT ON (s.module_code)
        s.module_code, m.name, s.expires_at, s.is_active, s.is_trial, s.cancelled_at
        FROM tenant_subscriptions s JOIN modules m ON m.code = s.module_code
 JOIN module_prices mp ON mp.module_code=s.module_code AND mp.is_purchasable
        WHERE s.tenant_id = $1
        ORDER BY s.module_code, s.is_active DESC, s.created_at DESC, s.id DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []domain.ModuleSubscription{}
	for rows.Next() {
		var item domain.ModuleSubscription
		if err := rows.Scan(&item.ModuleCode, &item.ModuleName, &item.ExpiresAt, &item.IsActive, &item.IsTrial, &item.CancelledAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return out, nil
}

// Only existing, non-cancelled current rows can be adjusted. Empty codes means all of those rows.
// No entitlement, override, price, or payment row is created or reset by a date change.
func (r *CatalogRepo) SetModuleExpiry(ctx context.Context, tenantID uuid.UUID, codes []string, expiresAt time.Time) error {
	return r.changeSubscriptions(ctx, tenantID, codes, &expiresAt, "")
}

func (r *CatalogRepo) CancelModuleSubscriptions(ctx context.Context, tenantID uuid.UUID, codes []string, reason string) error {
	return r.changeSubscriptions(ctx, tenantID, codes, nil, reason)
}

func (r *CatalogRepo) changeSubscriptions(ctx context.Context, tenantID uuid.UUID, codes []string, expiresAt *time.Time, reason string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	var tenant uuid.UUID
	// Serialize admin changes for this tenant, including concurrent date updates/cancellation.
	if err := tx.QueryRow(ctx, `SELECT id FROM tenants WHERE id=$1 FOR UPDATE`, tenantID).Scan(&tenant); err != nil {
		if err == pgx.ErrNoRows {
			return apperror.New("TENANT_NOT_FOUND", "شرکت یافت نشد", 404)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	rows, err := tx.Query(ctx, `SELECT id, module_code FROM tenant_subscriptions
        WHERE tenant_id=$1 AND is_active AND cancelled_at IS NULL
 AND module_code IN (SELECT module_code FROM module_prices WHERE is_purchasable)
          AND (cardinality($2::text[]) = 0 OR module_code = ANY($2::text[])) FOR UPDATE`, tenantID, append([]string{}, codes...))
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	ids := []uuid.UUID{}
	found := map[string]bool{}
	for rows.Next() {
		var id uuid.UUID
		var code string
		if err := rows.Scan(&id, &code); err != nil {
			rows.Close()
			return apperror.ErrInternal.Wrap(err)
		}
		ids = append(ids, id)
		found[code] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if len(ids) == 0 {
		return apperror.New("NO_SUBSCRIPTION", "اشتراک قابل تغییری وجود ندارد؛ برای فعال‌سازی، ماژول را صریحاً اعطا کنید", 409)
	}
	for _, code := range codes {
		if !found[code] {
			return apperror.New("INVALID_SUBSCRIPTION_MODULE", "ماژول انتخاب‌شده اشتراک قابل تغییر ندارد", 400)
		}
	}
	if expiresAt != nil {
		_, err = tx.Exec(ctx, `UPDATE tenant_subscriptions SET expires_at=$2, is_trial=FALSE,
            billing_type=CASE WHEN billing_type='trial' THEN 'monthly' ELSE billing_type END
            WHERE id=ANY($1::uuid[])`, ids, *expiresAt)
	} else {
		_, err = tx.Exec(ctx, `UPDATE tenant_subscriptions SET is_active=FALSE, cancelled_at=NOW(),
            note=concat_ws(E'\n', NULLIF(note,''), NULLIF($2,'')) WHERE id=ANY($1::uuid[])`, ids, reason)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if r.onSubscriptionChange != nil {
		r.onSubscriptionChange(&tenantID)
	}
	return nil
}
