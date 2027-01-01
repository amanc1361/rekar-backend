package repository

import (
	"context"
	"fmt"
	"net/http"
	"sort"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/jwt"
)

// سقف هم‌زمانی جلسه‌ی پشتیبانی: هر ادمین حداکثر ۳ جلسه‌ی فعال و
// روی هر کاربر هدف حداکثر ۱ جلسه‌ی فعال (از هر ادمینی).
const (
	maxActiveSupportPerAdmin = 3
	maxActiveSupportPerUser  = 1
)

func (r *StatsRepo) StartSupport(ctx context.Context, s *usecase.SupportSession) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	// قفل مشورتی روی ادمین و کاربر هدف تا شمارش سقف و درج اتمیک باشد
	// (ترتیب ثابت قفل‌ها برای جلوگیری از بن‌بست).
	keys := []string{"support-admin:" + s.AdminID.String(), "support-user:" + s.UserID.String()}
	sort.Strings(keys)
	for _, k := range keys {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, k); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	var userOK, adminOK bool
	var perAdmin, perUser int
	err = tx.QueryRow(ctx, `SELECT
		EXISTS(SELECT 1 FROM users WHERE id=$1 AND is_active AND is_verified),
		EXISTS(SELECT 1 FROM platform_admins WHERE id=$2 AND is_active),
		(SELECT COUNT(*) FROM platform_support_sessions
		  WHERE admin_id=$2 AND ended_at IS NULL AND expires_at > now()),
		(SELECT COUNT(*) FROM platform_support_sessions
		  WHERE user_id=$1 AND ended_at IS NULL AND expires_at > now())`,
		s.UserID, s.AdminID).Scan(&userOK, &adminOK, &perAdmin, &perUser)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if !userOK || !adminOK {
		return apperror.New("USER_UNAVAILABLE", "کاربر غیرفعال، تأییدنشده یا ناموجود است", 409)
	}
	if perAdmin >= maxActiveSupportPerAdmin || perUser >= maxActiveSupportPerUser {
		return apperror.New("SUPPORT_SESSION_LIMIT",
			"سقف جلسه‌ی پشتیبانی فعال پر است؛ جلسه‌ی قبلی را ببندید یا تا انقضایش صبر کنید", 409)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO platform_support_sessions
		(id, admin_id, user_id, reason, mode, write_reason, expires_at)
		VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),$7)`,
		s.ID, s.AdminID, s.UserID, s.Reason, s.Mode, s.WriteReason, s.ExpiresAt); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// اطلاع کاربر هدف: اعلان داخل برنامه در همه‌ی شرکت‌هایی که عضو
	// فعال آن‌هاست. رضایت پیشینی (تأیید کاربر قبل از شروع) جریان
	// پشتیبانی را وقتی کاربر آنلاین نیست می‌شکند و نیازمند طراحی
	// جدا با فرانت‌اند است؛ اینجا اطلاع فوری + ثبت کامل انجام می‌شود.
	modeLabel := "فقط‌خواندنی"
	if s.Mode == usecase.SupportModeWrite {
		modeLabel = "نوشتنی"
	}
	msg := fmt.Sprintf("پشتیبانی ریکار جلسه‌ی %s با دلیل «%s» را شروع کرد و تا %s معتبر است.",
		modeLabel, s.Reason, s.ExpiresAt.Format("2006-01-02 15:04"))
	if s.Mode == usecase.SupportModeWrite {
		msg += fmt.Sprintf(" دلیل تغییر داده: «%s»", s.WriteReason)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO notifications
		(tenant_id, user_id, category, type, severity, title, message,
		 related_type, related_id, metadata, source, dedup_key)
		SELECT tu.tenant_id, $1, 'system', 'support_session', 'warning',
		       'ورود پشتیبانی ریکار', $2, 'support_session', $3,
		       jsonb_build_object('mode', $4::text, 'admin_id', $5::text),
		       'platform_support', 'support-session:' || $3::text || ':' || tu.tenant_id::text
		FROM tenant_users tu WHERE tu.user_id = $1 AND tu.is_active`,
		s.UserID, msg, s.ID, s.Mode, s.AdminID.String()); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *StatsRepo) EndSupport(ctx context.Context, admin, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE platform_support_sessions SET ended_at=COALESCE(ended_at,now()) WHERE id=$1 AND admin_id=$2`, id, admin)
	return err
}

// Validate every request against current admin/user state; persist an access trail before executing it.
// حالت توکن باید با حالت ثبت‌شده‌ی جلسه یکی باشد (توکن قدیمی بدون
// mode فقط‌خواندنی شمرده می‌شود).
func (r *StatsRepo) CheckSupport(req *http.Request, c *jwt.Claims) bool {
	mode := c.SupportMode
	if mode != jwt.SupportModeWrite {
		mode = jwt.SupportModeReadOnly
	}
	tag, err := r.db.Exec(req.Context(), `INSERT INTO platform_support_requests(session_id,method,path)
 SELECT s.id,$4,$5 FROM platform_support_sessions s JOIN platform_admins a ON a.id=s.admin_id JOIN users u ON u.id=s.user_id
 WHERE s.id=$1 AND s.admin_id=$2 AND s.user_id=$3 AND s.mode=$6 AND s.ended_at IS NULL AND s.expires_at>now() AND a.is_active AND u.is_active`, c.SupportSessionID, c.ActorID, c.UserID, req.Method, req.URL.Path, mode)
	return err == nil && tag.RowsAffected() == 1
}
