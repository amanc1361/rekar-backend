// Package admincrm — مدیریت کاربران و شرکت‌ها در پنل ادمین پلتفرم: فهرست کاربران با
// فیلتر و مرتب‌سازی برای بازاریابی (آخرین ورود، وضعیت و مدت باقی‌مانده‌ی اشتراک
// ماژولی)، خروجی، حذف کاربر و شرکت، و منبع پیامک هر شرکت.
package admincrm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	tenantuc "github.com/saas-accounting/backend/internal/tenant/usecase"
)

type Service struct {
	db      *pgxpool.Pool
	tenants *tenantuc.DeleteTenantUseCase
}

func NewService(db *pgxpool.Pool, tenants *tenantuc.DeleteTenantUseCase) *Service {
	return &Service{db: db, tenants: tenants}
}

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

// ═══════════════════════════════════════════════════════════════════════
// فهرست کاربران
// ═══════════════════════════════════════════════════════════════════════

type User struct {
	ID            uuid.UUID  `json:"id"`
	FullName      string     `json:"full_name"`
	Phone         string     `json:"phone"`
	Email         string     `json:"email"`
	IsActive      bool       `json:"is_active"`
	IsVerified    bool       `json:"is_verified"`
	CreatedAt     time.Time  `json:"created_at"`
	LastLoginAt   *time.Time `json:"last_login_at"`
	DaysSinceSeen *int       `json:"days_since_login"`
	OwnedCount    int        `json:"owned_companies"`
	MemberCount   int        `json:"member_companies"`
	Companies     []string   `json:"companies"` // نام شرکت‌های تحت مالکیت (حداکثر ۳)
	// اشتراک ماژولی شرکت‌های تحت مالکیت
	SubStatus  string     `json:"subscription_status"` // none | trial | active | expired | lifetime
	NextExpiry *time.Time `json:"next_expiry_at"`      // نخستین ماژولی که تمام می‌شود (برای تمدید)
	EndsAt     *time.Time `json:"subscription_ends_at"`
	DaysLeft   *int       `json:"days_left"` // تا پایان کل اشتراک
	PaidEver   bool       `json:"has_paid"`
}

type Filter struct {
	Search       string // نام، موبایل، ایمیل، نام شرکت
	Login        string // never | active_7 | active_30 | inactive_30 | inactive_90
	Subscription string // none | trial | active | expiring_7 | expiring_30 | expired | lifetime | paid | never_paid
	HasCompany   string // yes | no
	Verified     string // yes | no
	Active       string // yes | no
	CreatedFrom  *time.Time
	CreatedTo    *time.Time
	Sort         string // last_login | created | days_left | next_expiry | companies | name
	Desc         bool
	Limit        int
	Offset       int
}

// usersCTE — یک کوئری: شرکت‌ها و اشتراک ماژولی هر کاربر (بدون N+1)
const usersCTE = `
WITH owned AS (
	SELECT t.owner_id AS uid, count(*) AS n, (array_agg(t.name ORDER BY t.created_at))[1:3] AS names
	  FROM tenants t GROUP BY t.owner_id
), member AS (
	SELECT tu.user_id AS uid, count(*) AS n FROM tenant_users tu WHERE tu.is_active GROUP BY tu.user_id
), subs AS (
	SELECT t.owner_id AS uid,
	       bool_or(ts.billing_type = 'lifetime' AND ts.cancelled_at IS NULL) AS lifetime,
	       bool_or(NOT ts.is_trial AND ts.billing_type <> 'trial') AS paid,
	       bool_or(ts.cancelled_at IS NULL AND (ts.expires_at IS NULL OR ts.expires_at > NOW())) AS live,
	       bool_and(ts.is_trial OR ts.billing_type = 'trial' OR ts.cancelled_at IS NOT NULL OR ts.expires_at <= NOW()) AS trial_only,
	       min(ts.expires_at) FILTER (WHERE ts.cancelled_at IS NULL AND ts.expires_at > NOW()) AS next_expiry,
	       max(ts.expires_at) FILTER (WHERE ts.cancelled_at IS NULL AND ts.expires_at > NOW()) AS ends_at
	  FROM tenant_subscriptions ts JOIN tenants t ON t.id = ts.tenant_id
	 WHERE ts.is_active GROUP BY t.owner_id
), x AS (
	SELECT u.id, u.full_name, u.phone, COALESCE(u.email, '') AS email, u.is_active, u.is_verified, u.created_at, u.last_login_at,
	       COALESCE(o.n, 0) AS owned, COALESCE(m.n, 0) AS member, COALESCE(o.names, '{}') AS names,
	       CASE WHEN s.uid IS NULL THEN 'none' WHEN s.lifetime THEN 'lifetime' WHEN NOT s.live THEN 'expired'
	            WHEN s.trial_only THEN 'trial' ELSE 'active' END AS status,
	       s.next_expiry, s.ends_at, COALESCE(s.paid, FALSE) AS paid
	  FROM users u
	  LEFT JOIN owned o ON o.uid = u.id LEFT JOIN member m ON m.uid = u.id LEFT JOIN subs s ON s.uid = u.id
	 WHERE u.deleted_at IS NULL
)`

func (f Filter) where() (string, []any, error) {
	conds := []string{"TRUE"}
	var args []any
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	if q := strings.TrimSpace(f.Search); q != "" {
		p := arg("%" + q + "%")
		conds = append(conds, fmt.Sprintf(`(x.full_name ILIKE %[1]s OR x.phone ILIKE %[1]s OR x.email ILIKE %[1]s OR array_to_string(x.names, ' ') ILIKE %[1]s)`, p))
	}
	switch f.Login {
	case "":
	case "never":
		conds = append(conds, "x.last_login_at IS NULL")
	case "active_7":
		conds = append(conds, "x.last_login_at >= NOW() - interval '7 days'")
	case "active_30":
		conds = append(conds, "x.last_login_at >= NOW() - interval '30 days'")
	case "inactive_30":
		conds = append(conds, "(x.last_login_at IS NULL OR x.last_login_at < NOW() - interval '30 days')")
	case "inactive_90":
		conds = append(conds, "(x.last_login_at IS NULL OR x.last_login_at < NOW() - interval '90 days')")
	default:
		return "", nil, bad("FILTER_INVALID", "فیلتر آخرین ورود نامعتبر است")
	}
	switch f.Subscription {
	case "":
	case "none", "trial", "active", "expired", "lifetime":
		conds = append(conds, "x.status = "+arg(f.Subscription))
	case "expiring_7":
		conds = append(conds, "x.next_expiry <= NOW() + interval '7 days'")
	case "expiring_30":
		conds = append(conds, "x.next_expiry <= NOW() + interval '30 days'")
	case "paid":
		conds = append(conds, "x.paid")
	case "never_paid":
		conds = append(conds, "NOT x.paid")
	default:
		return "", nil, bad("FILTER_INVALID", "فیلتر اشتراک نامعتبر است")
	}
	yn := func(v, cond string) {
		switch v {
		case "yes":
			conds = append(conds, cond)
		case "no":
			conds = append(conds, "NOT ("+cond+")")
		}
	}
	yn(f.HasCompany, "x.owned > 0")
	yn(f.Verified, "x.is_verified")
	yn(f.Active, "x.is_active")
	if f.CreatedFrom != nil {
		conds = append(conds, "x.created_at >= "+arg(*f.CreatedFrom))
	}
	if f.CreatedTo != nil {
		conds = append(conds, "x.created_at < "+arg(f.CreatedTo.AddDate(0, 0, 1)))
	}
	return " WHERE " + strings.Join(conds, " AND "), args, nil
}

var sorts = map[string]string{
	"last_login": "x.last_login_at", "created": "x.created_at", "days_left": "x.ends_at",
	"next_expiry": "x.next_expiry", "companies": "x.owned", "name": "x.full_name",
}

func (s *Service) ListUsers(ctx context.Context, f Filter) ([]*User, int64, error) {
	where, args, err := f.where()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := s.db.QueryRow(ctx, usersCTE+` SELECT count(*) FROM x`+where, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	col, ok := sorts[f.Sort]
	if !ok {
		col, f.Desc = "x.created_at", true
	}
	dir := "ASC NULLS LAST"
	if f.Desc {
		dir = "DESC NULLS LAST"
	}
	if f.Limit <= 0 || f.Limit > 50000 {
		f.Limit = 50
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.db.Query(ctx, usersCTE+`
		SELECT x.id, x.full_name, x.phone, x.email, x.is_active, x.is_verified, x.created_at, x.last_login_at, x.owned, x.member, x.names,
		       x.status, x.next_expiry, x.ends_at, x.paid
		  FROM x`+where+fmt.Sprintf(` ORDER BY %s %s, x.created_at DESC LIMIT $%d OFFSET $%d`, col, dir, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	now := time.Now()
	out := []*User{}
	for rows.Next() {
		u := &User{}
		if err := rows.Scan(&u.ID, &u.FullName, &u.Phone, &u.Email, &u.IsActive, &u.IsVerified, &u.CreatedAt, &u.LastLoginAt,
			&u.OwnedCount, &u.MemberCount, &u.Companies, &u.SubStatus, &u.NextExpiry, &u.EndsAt, &u.PaidEver); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		if u.LastLoginAt != nil {
			d := int(now.Sub(*u.LastLoginAt).Hours() / 24)
			u.DaysSinceSeen = &d
		}
		if u.EndsAt != nil {
			d := int(u.EndsAt.Sub(now).Hours()/24) + 1
			u.DaysLeft = &d
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

// ═══════════════════════════════════════════════════════════════════════
// حذف
// ═══════════════════════════════════════════════════════════════════════

// DeleteTenant — همان مسیر حذف شرکت توسط مالک (تأیید با نام)
func (s *Service) DeleteTenant(ctx context.Context, tenantID uuid.UUID, confirmName string) error {
	return s.tenants.ExecuteAsPlatform(ctx, tenantID, confirmName)
}

type DeleteUserResult struct {
	Mode             string   `json:"mode"` // deleted | anonymized
	DeletedCompanies []string `json:"deleted_companies"`
}

// DeleteUser — کاربر مالک شرکت حذف نمی‌شود مگر withCompanies (همان مسیر حذف شرکت).
// عضویت‌ها حذف؛ اگر کاربر سابقه‌ی ثبت دارد (سند، گزارش ممیزی) حذف واقعی ممکن نیست و
// ناشناس می‌شود: غیرفعال، نام جایگزین، موبایل و ایمیل آزاد (برای ثبت‌نام دوباره).
func (s *Service) DeleteUser(ctx context.Context, userID uuid.UUID, withCompanies bool) (*DeleteUserResult, error) {
	res := &DeleteUserResult{DeletedCompanies: []string{}}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND deleted_at IS NULL) FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&exists); err != nil || !exists {
			return apperror.New("USER_NOT_FOUND", "کاربر یافت نشد", 404)
		}
		rows, err := tx.Query(ctx, `SELECT id, name FROM tenants WHERE owner_id = $1 ORDER BY created_at`, userID)
		if err != nil {
			return err
		}
		type t struct {
			id   uuid.UUID
			name string
		}
		var owned []t
		for rows.Next() {
			var x t
			if err := rows.Scan(&x.id, &x.name); err != nil {
				rows.Close()
				return err
			}
			owned = append(owned, x)
		}
		rows.Close()
		if len(owned) > 0 && !withCompanies {
			names := make([]string, len(owned))
			for i, o := range owned {
				names[i] = "«" + o.name + "»"
			}
			return apperror.New("USER_OWNS_COMPANIES", "این کاربر مالک شرکت‌های "+strings.Join(names, "، ")+" است؛ ابتدا آن‌ها را حذف کنید یا «حذف همراه شرکت‌ها» را انتخاب کنید", 409)
		}
		for _, o := range owned {
			if err := tenantuc.EraseTenantTx(ctx, tx, o.id); err != nil {
				return err
			}
			res.DeletedCompanies = append(res.DeletedCompanies, o.name)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM tenant_users WHERE user_id = $1`, userID); err != nil {
			return err
		}
		// حذف واقعی در savepoint؛ اگر ارجاع ثبتی مانع شد ← ناشناس‌سازی
		sp, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := sp.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err == nil {
			res.Mode = "deleted"
			return sp.Commit(ctx)
		} else {
			var pe *pgconn.PgError
			_ = sp.Rollback(ctx)
			if !errors.As(err, &pe) || pe.Code != "23503" {
				return err
			}
		}
		res.Mode = "anonymized"
		_, err = tx.Exec(ctx, `UPDATE users SET deleted_at = NOW(), is_active = FALSE, full_name = 'کاربر حذف‌شده',
		                       phone = 'del-' || substr(replace(id::text, '-', ''), 1, 16), email = NULL, password_hash = '', avatar_url = NULL, updated_at = NOW()
		                       WHERE id = $1`, userID)
		return err
	})
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			return nil, ae
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return res, nil
}

// ═══════════════════════════════════════════════════════════════════════
// منبع پیامک شرکت
// ═══════════════════════════════════════════════════════════════════════

type SMSInfo struct {
	Source   string `json:"sms_source"`
	Sent30   int    `json:"sent_30d"`
	Failed30 int    `json:"failed_30d"`
}

func (s *Service) TenantSMS(ctx context.Context, tenantID uuid.UUID) (*SMSInfo, error) {
	i := &SMSInfo{}
	err := s.db.QueryRow(ctx, `
		SELECT t.sms_source,
		       (SELECT count(*) FROM message_deliveries d WHERE d.tenant_id = t.id AND d.channel = 'sms' AND d.status = 'sent' AND d.created_at > NOW() - interval '30 days'),
		       (SELECT count(*) FROM message_deliveries d WHERE d.tenant_id = t.id AND d.channel = 'sms' AND d.status = 'failed' AND d.created_at > NOW() - interval '30 days')
		  FROM tenants t WHERE t.id = $1`, tenantID).Scan(&i.Source, &i.Sent30, &i.Failed30)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("TENANT_NOT_FOUND", "شرکت یافت نشد", 404)
	}
	return i, err
}

func (s *Service) SetTenantSMSSource(ctx context.Context, tenantID uuid.UUID, source string) error {
	if source != "platform" && source != "own" {
		return bad("SMS_SOURCE_INVALID", "منبع پیامک باید «ریکار» یا «provider خود شرکت» باشد")
	}
	tag, err := s.db.Exec(ctx, `UPDATE tenants SET sms_source = $2, updated_at = NOW() WHERE id = $1`, tenantID, source)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("TENANT_NOT_FOUND", "شرکت یافت نشد", 404)
	}
	return nil
}
