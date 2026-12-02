package repository

import (
	"context"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/jwt"
	"net/http"
)

func (r *StatsRepo) StartSupport(ctx context.Context, s *usecase.SupportSession) error {
	tag, err := r.db.Exec(ctx, `INSERT INTO platform_support_sessions(id,admin_id,user_id,reason,expires_at)
 SELECT $1,$2,$3,$4,$5 WHERE EXISTS(SELECT 1 FROM users WHERE id=$3 AND is_active AND is_verified)
 AND EXISTS(SELECT 1 FROM platform_admins WHERE id=$2 AND is_active)`, s.ID, s.AdminID, s.UserID, s.Reason, s.ExpiresAt)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() != 1 {
		return apperror.New("USER_UNAVAILABLE", "کاربر غیرفعال، تأییدنشده یا ناموجود است", 409)
	}
	return nil
}
func (r *StatsRepo) EndSupport(ctx context.Context, admin, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE platform_support_sessions SET ended_at=COALESCE(ended_at,now()) WHERE id=$1 AND admin_id=$2`, id, admin)
	return err
}

// Validate every request against current admin/user state; persist an access trail before executing it.
func (r *StatsRepo) CheckSupport(req *http.Request, c *jwt.Claims) bool {
	tag, err := r.db.Exec(req.Context(), `INSERT INTO platform_support_requests(session_id,method,path)
 SELECT s.id,$4,$5 FROM platform_support_sessions s JOIN platform_admins a ON a.id=s.admin_id JOIN users u ON u.id=s.user_id
 WHERE s.id=$1 AND s.admin_id=$2 AND s.user_id=$3 AND s.ended_at IS NULL AND s.expires_at>now() AND a.is_active AND u.is_active`, c.SupportSessionID, c.ActorID, c.UserID, req.Method, req.URL.Path)
	return err == nil && tag.RowsAffected() == 1
}
