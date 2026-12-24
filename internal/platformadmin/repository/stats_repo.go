package repository

import (
	"context"
	"github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type StatsRepo struct{ db *pgxpool.Pool }

func NewStatsRepo(db *pgxpool.Pool) *StatsRepo { return &StatsRepo{db: db} }

// All admin screens use the same modular source as the subscription gate.
const moduleSubscriptionSummarySQL = ` LEFT JOIN LATERAL (
 SELECT
   CASE WHEN COUNT(*) FILTER (WHERE ts.is_active AND ts.cancelled_at IS NULL AND (ts.expires_at IS NULL OR ts.expires_at > NOW())) > 0
     THEN CASE WHEN BOOL_AND(ts.is_trial) FILTER (WHERE ts.is_active AND ts.cancelled_at IS NULL AND (ts.expires_at IS NULL OR ts.expires_at > NOW())) THEN 'trial' ELSE 'active' END
     WHEN COUNT(*) FILTER (WHERE ts.is_active AND ts.cancelled_at IS NULL) > 0 THEN 'expired'
     WHEN COUNT(*) > 0 THEN 'cancelled' ELSE 'expired' END AS status,
   CASE WHEN COUNT(*) > 0 THEN 'اشتراک ماژولی' ELSE 'بدون اشتراک' END AS plan_name,
   MIN(ts.started_at) AS starts_at,
   CASE WHEN COUNT(*) FILTER (WHERE ts.is_active AND ts.cancelled_at IS NULL AND (ts.expires_at IS NULL OR ts.expires_at > NOW())) > 0
     THEN MIN(ts.expires_at) FILTER (WHERE ts.is_active AND ts.cancelled_at IS NULL AND (ts.expires_at IS NULL OR ts.expires_at > NOW()))
     ELSE MAX(ts.expires_at) FILTER (WHERE ts.is_active AND ts.cancelled_at IS NULL) END AS expires_at,
   COALESCE(SUM(ts.price_paid) FILTER (WHERE ts.is_active AND ts.cancelled_at IS NULL), 0) AS amount,
   MIN(ts.created_at) AS created_at
 FROM tenant_subscriptions ts
 JOIN module_prices mp ON mp.module_code=ts.module_code AND mp.is_purchasable
 JOIN modules m ON m.code=ts.module_code AND m.is_active
 WHERE ts.tenant_id=t.id
 ) s ON TRUE `

func (r *StatsRepo) Dashboard(ctx context.Context) (*domain.DashboardStats, error) {
	s := &domain.DashboardStats{}

	// شمارش‌ها — هر کدام مستقل تا اگر جدولی خالی بود مشکلی نباشد
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&s.TotalUsers)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_verified = true`).Scan(&s.VerifiedUsers)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants WHERE is_active = true`).Scan(&s.TotalTenants)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants t `+moduleSubscriptionSummarySQL+` WHERE s.status = 'active'`).Scan(&s.ActiveSubscriptions)
	_ = r.db.QueryRow(ctx, `SELECT COALESCE(SUM(amount_irr),0) FROM subscription_payments WHERE status IN ('paid','verified')`).Scan(&s.TotalRevenue)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM contact_messages WHERE status = 'new'`).Scan(&s.NewContactMessages)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE created_at >= date_trunc('month', NOW())`).Scan(&s.UsersThisMonth)
	_ = r.db.QueryRow(ctx, `SELECT COALESCE(SUM(amount_irr),0) FROM subscription_payments WHERE status IN ('paid','verified') AND created_at >= date_trunc('month', NOW())`).Scan(&s.RevenueThisMonth)

	// آمار اشتراک به تفکیک وضعیت
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants t `+moduleSubscriptionSummarySQL+` WHERE s.status = 'trial'`).Scan(&s.TrialSubscriptions)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants t `+moduleSubscriptionSummarySQL+` WHERE s.status = 'expired'`).Scan(&s.ExpiredSubscriptions)

	// اشتراک‌های فعال رو به انقضا در ۷ روز آینده
	_ = r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM tenants t `+moduleSubscriptionSummarySQL+` WHERE s.status = 'active' AND s.expires_at BETWEEN NOW() AND NOW() + INTERVAL '7 days'`).Scan(&s.ExpiringSoon)

	// شرکت‌های تازه این ماه
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants WHERE created_at >= date_trunc('month', NOW())`).Scan(&s.TenantsThisMonth)

	// روند درآمد ۶ ماه اخیر برای نمودار
	s.RevenueTrend = r.revenueTrend(ctx)

	return s, nil
}

// revenueTrend — مجموع درآمد هر ماه در ۶ ماه گذشته (شامل ماه‌های صفر)
func (r *StatsRepo) revenueTrend(ctx context.Context) []domain.MonthlyRevenue {
	rows, err := r.db.Query(ctx, `
		SELECT to_char(m.month, 'YYYY-MM') AS ym,
		       COALESCE(SUM(sp.amount_irr), 0) AS revenue
		FROM generate_series(
		         date_trunc('month', NOW()) - INTERVAL '5 months',
		         date_trunc('month', NOW()),
		         INTERVAL '1 month'
		     ) AS m(month)
		LEFT JOIN subscription_payments sp
		       ON sp.status IN ('paid','verified')
		      AND date_trunc('month', sp.created_at) = m.month
		GROUP BY m.month
		ORDER BY m.month ASC`)
	if err != nil {
		return []domain.MonthlyRevenue{}
	}
	defer rows.Close()

	out := make([]domain.MonthlyRevenue, 0, 6)
	for rows.Next() {
		var mr domain.MonthlyRevenue
		if err := rows.Scan(&mr.Month, &mr.Revenue); err != nil {
			continue
		}
		out = append(out, mr)
	}
	return out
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

	where := `WHERE ($1 = '' OR s.status = $1)`

	var total int64
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants t `+moduleSubscriptionSummarySQL+where, status).Scan(&total)

	rows, err := r.db.Query(ctx, `
		SELECT t.id, t.id, t.name, s.plan_name, s.status, s.amount,
               s.starts_at, s.expires_at, COALESCE(s.created_at, t.created_at)
        FROM tenants t `+moduleSubscriptionSummarySQL+where+`
		ORDER BY t.created_at DESC, t.id LIMIT $2 OFFSET $3`, status, perPage, offset)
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

// ListTenants — فهرست شرکت‌ها با جستجو + صفحه‌بندی + اطلاعات اشتراک
func (r *StatsRepo) ListTenants(ctx context.Context, filter domain.TenantListFilter) ([]*domain.TenantListItem, int64, error) {
	page, perPage := filter.Page, filter.PerPage
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	// Bound offset arithmetic even for direct callers with untrusted pagination.
	if page > 1000000 {
		page = 1000000
	}
	offset := (page - 1) * perPage
	search := strings.TrimSpace(filter.Search)
	status := filter.Status
	if status != "active" && status != "suspended" {
		status = ""
	}
	order := "t.created_at DESC, t.id DESC"
	switch filter.Sort {
	case "oldest":
		order = "t.created_at ASC, t.id ASC"
	case "name":
		order = "t.name ASC, t.id ASC"
	}
	where := `WHERE ($1 = '' OR t.name ILIKE '%'||$1||'%' OR t.subdomain ILIKE '%'||$1||'%' OR u.full_name ILIKE '%'||$1||'%' OR u.phone ILIKE '%'||$1||'%' OR t.id::text = $1)
 AND ($2 = '' OR ($2 = 'active' AND t.is_active) OR ($2 = 'suspended' AND NOT t.is_active))`
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tenants t LEFT JOIN users u ON u.id = t.owner_id `+where, search, status).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	// Compute subscription summaries and member counts only for this page.
	rows, err := r.db.Query(ctx, `
 WITH tenant_page AS MATERIALIZED (
  SELECT t.* FROM tenants t LEFT JOIN users u ON u.id = t.owner_id
  `+where+` ORDER BY `+order+` LIMIT $3 OFFSET $4
 )
 SELECT t.id, t.name, COALESCE(t.subdomain,''),
		       COALESCE(u.full_name,''), COALESCE(u.phone,''),
		       t.is_active,
		       (SELECT COUNT(*) FROM tenant_users tu WHERE tu.tenant_id = t.id AND tu.is_active = true),
		       s.plan_name, s.status, s.expires_at,
		       t.created_at
		FROM tenant_page t
		LEFT JOIN users u ON u.id = t.owner_id
		`+moduleSubscriptionSummarySQL+`
		ORDER BY `+order+` `, search, status, perPage, offset)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := make([]*domain.TenantListItem, 0)
	for rows.Next() {
		t := &domain.TenantListItem{}
		if err := rows.Scan(&t.ID, &t.Name, &t.Subdomain,
			&t.OwnerName, &t.OwnerPhone, &t.IsActive, &t.UserCount,
			&t.PlanName, &t.SubStatus, &t.ExpiresAt, &t.CreatedAt); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	return out, total, nil
}

// GetTenantDetail — جزئیات کامل یک شرکت شامل آمار استفاده
func (r *StatsRepo) GetTenantDetail(ctx context.Context, tenantID uuid.UUID) (*domain.TenantDetail, error) {
	d := &domain.TenantDetail{}
	err := r.db.QueryRow(ctx, `
		SELECT t.id, t.name, COALESCE(t.legal_name,''), COALESCE(t.national_id,''),
		       COALESCE(t.tax_id,''), COALESCE(t.subdomain,''), t.is_active,
		       t.owner_id, COALESCE(u.full_name,''), COALESCE(u.phone,''), COALESCE(u.email,''),
		       (SELECT COUNT(*) FROM tenant_users tu WHERE tu.tenant_id = t.id AND tu.is_active = true),
		       s.plan_name, s.status, s.expires_at,
		       t.created_at
		FROM tenants t
		LEFT JOIN users u ON u.id = t.owner_id
		`+moduleSubscriptionSummarySQL+`
		WHERE t.id = $1`, tenantID).Scan(
		&d.ID, &d.Name, &d.LegalName, &d.NationalID, &d.TaxID, &d.Subdomain, &d.IsActive,
		&d.OwnerID, &d.OwnerName, &d.OwnerPhone, &d.OwnerEmail, &d.UserCount,
		&d.PlanName, &d.SubStatus, &d.ExpiresAt, &d.CreatedAt)
	if err != nil {
		return nil, apperror.New("TENANT_NOT_FOUND", "شرکت یافت نشد", 404)
	}

	// آمار استفاده (هر کدام مستقل تا اگر جدولی نبود مشکلی نباشد)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM sales_documents WHERE tenant_id=$1`, tenantID).Scan(&d.InvoiceCount)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE tenant_id=$1`, tenantID).Scan(&d.ProductCount)
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*) FROM parties WHERE tenant_id=$1 AND party_type = 'buyer_seller'`, tenantID).Scan(&d.CustomerCount)

	return d, nil
}

// SetTenantActive — تعلیق یا فعال‌سازی یک شرکت
func (r *StatsRepo) SetTenantActive(ctx context.Context, tenantID uuid.UUID, active bool) error {
	_, err := r.db.Exec(ctx, `UPDATE tenants SET is_active=$2, updated_at=NOW() WHERE id=$1`, tenantID, active)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ── آمار ماژولی ───────────────────────────────────────────────────

// ModuleStats — تصویر فروش بر اساس ماژول، نه پلن.
//
// MRR (درآمد ماهانه‌ی تکرارشونده) مهم‌ترین عدد یک کسب‌وکار اشتراکی است:
// می‌گوید ماه آینده چقدر درآمد قطعی داریم. اینجا از روی اشتراک‌های
// فعال و قیمت روز محاسبه می‌شود — اشتراک سالانه تقسیم بر ۱۲.
func (r *StatsRepo) ModuleStats(ctx context.Context) (*usecase.ModuleStatsData, error) {
	out := &usecase.ModuleStatsData{}

	// MRR: هر اشتراک دوره‌ای به معادل ماهانه‌اش تبدیل می‌شود.
	// دائمی‌ها در MRR نمی‌آیند چون درآمد تکرارشونده نیستند.
	_ = r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(
			CASE
				WHEN ts.billing_type = 'monthly'   THEN mp.monthly_price
				WHEN ts.billing_type = 'quarterly' THEN mp.monthly_price
				WHEN ts.billing_type = 'biannual'  THEN mp.monthly_price
				WHEN ts.billing_type = 'annual'    THEN mp.monthly_price
				ELSE 0
			END
		), 0)::bigint
		FROM tenant_subscriptions ts
		JOIN module_prices mp ON mp.module_code = ts.module_code AND mp.is_purchasable = TRUE
		WHERE ts.is_active = TRUE AND ts.is_trial = FALSE
		  AND (ts.expires_at IS NULL OR ts.expires_at > NOW())`).Scan(&out.MRR)

	// شرکت‌های فعال، تریال، و نزدیک انقضا
	_ = r.db.QueryRow(ctx, `
		SELECT
			COUNT(DISTINCT ts.tenant_id) FILTER (WHERE NOT ts.is_trial),
			COUNT(DISTINCT ts.tenant_id) FILTER (WHERE ts.is_trial),
			COUNT(DISTINCT ts.tenant_id) FILTER (
				WHERE ts.expires_at IS NOT NULL
				  AND ts.expires_at BETWEEN NOW() AND NOW() + INTERVAL '14 days')
		FROM tenant_subscriptions ts
		JOIN module_prices mp ON mp.module_code = ts.module_code AND mp.is_purchasable = TRUE
		WHERE ts.is_active = TRUE
		  AND (ts.expires_at IS NULL OR ts.expires_at > NOW())`,
	).Scan(&out.PayingTenants, &out.TrialTenants, &out.ExpiringSoon)

	// پرفروش‌ترین ماژول‌ها
	rows, err := r.db.Query(ctx, `
		SELECT m.code, COALESCE(m.name, m.code), COUNT(DISTINCT ts.tenant_id)
		FROM tenant_subscriptions ts
		JOIN module_prices mp ON mp.module_code = ts.module_code AND mp.is_purchasable = TRUE
		JOIN modules m ON m.code = ts.module_code
		WHERE ts.is_active = TRUE AND mp.is_core = FALSE
		  AND (ts.expires_at IS NULL OR ts.expires_at > NOW())
		GROUP BY m.code, m.name
		ORDER BY 3 DESC, m.code
		LIMIT 8`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var m usecase.ModuleAdoption
			if rows.Scan(&m.Code, &m.Name, &m.TenantCount) == nil {
				out.TopModules = append(out.TopModules, m)
			}
		}
	}
	return out, nil
}
