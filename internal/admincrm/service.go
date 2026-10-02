// Package admincrm — مدیریت کاربران و شرکت‌ها در پنل ادمین پلتفرم: فهرست کاربران با
// فیلتر و مرتب‌سازی برای بازاریابی (آخرین ورود، وضعیت و مدت باقی‌مانده‌ی اشتراک
// ماژولی)، خروجی، حذف کاربر و شرکت، و منبع پیامک هر شرکت.
package admincrm

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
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

// UsersSpec — ستون‌های قابل مرتب‌سازی و فیلتر (پروتکل مشترک listquery؛ ServerDataTable)
var UsersSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"full_name":        {SQL: "x.full_name", Kind: listquery.Text},
		"phone":            {SQL: "x.phone", Kind: listquery.Text},
		"email":            {SQL: "x.email", Kind: listquery.Text},
		"companies":        {SQL: "array_to_string(x.names, ' ')", Kind: listquery.Text, NoSort: true},
		"owned_companies":  {SQL: "x.owned", Kind: listquery.Number},
		"created_at":       {SQL: "x.created_at::date", Kind: listquery.Date},
		"last_login_at":    {SQL: "x.last_login_at::date", Kind: listquery.Date},
		"days_since_login": {SQL: "(CURRENT_DATE - x.last_login_at::date)", Kind: listquery.Number},
		"subscription":     {SQL: "x.status", Kind: listquery.Enum},
		"next_expiry_at":   {SQL: "x.next_expiry::date", Kind: listquery.Date},
		"days_left":        {SQL: "(x.ends_at::date - CURRENT_DATE + 1)", Kind: listquery.Number},
		"has_paid":         {SQL: "CASE WHEN x.paid THEN 'yes' ELSE 'no' END", Kind: listquery.Enum},
		"is_active":        {SQL: "CASE WHEN x.is_active THEN 'yes' ELSE 'no' END", Kind: listquery.Enum},
	},
	DefaultSort: "created_at",
	TieBreaker:  "x.id",
}

// Segment — بخش‌های آماده‌ی بازاریابی (کارت‌های بالای فهرست)
var Segments = map[string]string{
	"all":         "TRUE",
	"active_7":    "x.last_login_at >= NOW() - interval '7 days'",
	"inactive_30": "(x.last_login_at IS NULL OR x.last_login_at < NOW() - interval '30 days')",
	"never_login": "x.last_login_at IS NULL",
	"expiring_7":  "x.next_expiry <= NOW() + interval '7 days'",
	"expired":     "x.status = 'expired'",
	"trial":       "x.status = 'trial'",
	"never_paid":  "NOT x.paid",
	"no_company":  "x.owned = 0",
}

var segmentOrder = []string{"all", "active_7", "inactive_30", "never_login", "expiring_7", "expired", "trial", "never_paid", "no_company"}

func (s *Service) ListUsers(ctx context.Context, q *listquery.Query, segment string) ([]*User, int64, error) {
	seg, ok := Segments[segment]
	if segment == "" {
		seg, ok = "TRUE", true
	}
	if !ok {
		return nil, 0, bad("SEGMENT_INVALID", "بخش انتخاب‌شده نامعتبر است")
	}
	conds, args := q.Where(1)
	where := " WHERE " + seg
	if len(conds) > 0 {
		where += " AND " + strings.Join(conds, " AND ")
	}
	var total int64
	if err := s.db.QueryRow(ctx, usersCTE+` SELECT count(*) FROM x`+where, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	args = append(args, largs...)
	rows, err := s.db.Query(ctx, usersCTE+`
		SELECT x.id, x.full_name, x.phone, x.email, x.is_active, x.is_verified, x.created_at, x.last_login_at, x.owned, x.member, x.names,
		       x.status, x.next_expiry, x.ends_at, x.paid
		  FROM x`+where+q.OrderBy()+` `+limit, args...) // OrderBy خودش «ORDER BY» دارد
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

type SegmentCount struct {
	Key   string `json:"key"`
	Count int64  `json:"count"`
}

// Summary — تعداد کاربران هر بخش (یک کوئری)
func (s *Service) Summary(ctx context.Context) ([]SegmentCount, error) {
	parts := make([]string, len(segmentOrder))
	for i, k := range segmentOrder {
		parts[i] = "count(*) FILTER (WHERE " + Segments[k] + ")"
	}
	vals := make([]int64, len(segmentOrder))
	ptrs := make([]any, len(vals))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := s.db.QueryRow(ctx, usersCTE+` SELECT `+strings.Join(parts, ", ")+` FROM x`).Scan(ptrs...); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	out := make([]SegmentCount, len(vals))
	for i, k := range segmentOrder {
		out[i] = SegmentCount{k, vals[i]}
	}
	return out, nil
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
