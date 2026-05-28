package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type StatsRepo struct{ db *pgxpool.Pool }

func NewStatsRepo(db *pgxpool.Pool) *StatsRepo { return &StatsRepo{db: db} }

func (r *StatsRepo) Dashboard(ctx context.Context) (*domain.DashboardStats, error) {
	s := &domain.DashboardStats{}

	// شمارش‌ها — هر کدام مستقل تا اگر جدولی خالی بود مشکلی نباشد
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&s.TotalUsers)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_verified = true`).Scan(&s.VerifiedUsers)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants WHERE is_active = true`).Scan(&s.TotalTenants)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM subscriptions WHERE status = 'active'`).Scan(&s.ActiveSubscriptions)
	_ = r.db.QueryRow(ctx, `SELECT COALESCE(SUM(amount_irr),0) FROM subscription_payments WHERE status IN ('paid','verified')`).Scan(&s.TotalRevenue)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM contact_messages WHERE status = 'new'`).Scan(&s.NewContactMessages)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE created_at >= date_trunc('month', NOW())`).Scan(&s.UsersThisMonth)
	_ = r.db.QueryRow(ctx, `SELECT COALESCE(SUM(amount_irr),0) FROM subscription_payments WHERE status IN ('paid','verified') AND created_at >= date_trunc('month', NOW())`).Scan(&s.RevenueThisMonth)

	return s, nil
}

func (r *StatsRepo) ListUsers(ctx context.Context, search string, page, perPage int) ([]*domain.UserListItem, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	offset := (page - 1) * perPage

	where := `WHERE ($1 = '' OR full_name ILIKE '%'||$1||'%' OR phone ILIKE '%'||$1||'%' OR email ILIKE '%'||$1||'%')`

	var total int64
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users `+where, search).Scan(&total)

	rows, err := r.db.Query(ctx, `
		SELECT u.id, u.full_name, COALESCE(u.phone,''), COALESCE(u.email,''),
		       u.is_verified, u.is_active,
		       (SELECT COUNT(*) FROM tenant_users tu WHERE tu.user_id = u.id AND tu.is_active = true),
		       u.last_login_at, u.created_at
		FROM users u `+where+`
		ORDER BY u.created_at DESC LIMIT $2 OFFSET $3`, search, perPage, offset)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.UserListItem
	for rows.Next() {
		u := &domain.UserListItem{}
		if err := rows.Scan(&u.ID, &u.FullName, &u.Phone, &u.Email,
			&u.IsVerified, &u.IsActive, &u.TenantCount, &u.LastLoginAt, &u.CreatedAt); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, u)
	}
	return out, total, nil
}

func (r *StatsRepo) ListSubscriptions(ctx context.Context, status string, page, perPage int) ([]*domain.SubscriptionListItem, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	offset := (page - 1) * perPage

	where := `WHERE ($1 = '' OR s.status = $1::subscription_status)`

	var total int64
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM subscriptions s `+where, status).Scan(&total)

	rows, err := r.db.Query(ctx, `
		SELECT s.id, s.tenant_id, t.name,
		       COALESCE(p.name, 'آزمایشی'),
		       s.status::text,
		       COALESCE(p.price_irr, 0),
		       s.current_period_start, s.current_period_end, s.created_at
		FROM subscriptions s
		JOIN tenants t ON t.id = s.tenant_id
		LEFT JOIN subscription_plans p ON p.id = s.plan_id
		`+where+`
		ORDER BY s.created_at DESC LIMIT $2 OFFSET $3`, status, perPage, offset)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.SubscriptionListItem
	for rows.Next() {
		s := &domain.SubscriptionListItem{}
		if err := rows.Scan(&s.ID, &s.TenantID, &s.TenantName, &s.PlanName,
			&s.Status, &s.Amount, &s.StartsAt, &s.ExpiresAt, &s.CreatedAt); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, s)
	}
	return out, total, nil
}
