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

// ListModules — همه‌ی ماژول‌های قابل فروش
func (r *CatalogRepo) ListModules(ctx context.Context) ([]*domain.Module, error) {
	rows, err := r.db.Query(ctx, `
		SELECT code, name, COALESCE(description,''), sort_order, is_active
		FROM modules ORDER BY sort_order`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Module, 0)
	for rows.Next() {
		m := &domain.Module{}
		if err := rows.Scan(&m.Code, &m.Name, &m.Description, &m.SortOrder, &m.IsActive); err != nil {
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
