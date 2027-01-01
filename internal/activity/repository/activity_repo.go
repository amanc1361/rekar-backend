package repository

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/activity/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type activityRepo struct{ db *pgxpool.Pool }

func NewActivityRepo(db *pgxpool.Pool) domain.ActivityRepository {
	return &activityRepo{db: db}
}

func jsonbOrNil(m map[string]any) any {
	if len(m) == 0 {
		return nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	return b
}

func (r *activityRepo) Record(ctx context.Context, in *domain.RecordInput) error {
	var ipParam any
	if in.IPAddress != "" {
		ipParam = in.IPAddress
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO activity_logs (
			tenant_id, user_id, user_name, action, entity_type,
			entity_id, entity_label, summary, metadata, ip_address
		) VALUES (
			$1, $2,
			COALESCE(NULLIF($10, ''), (SELECT full_name FROM users WHERE id = $2), ''),
			$3, $4, $5, $6, $7, $8, $9
		)`,
		in.TenantID, in.UserID, in.Action, in.EntityType,
		in.EntityID, in.EntityLabel, in.Summary, jsonbOrNil(in.Metadata), ipParam,
		in.UserNameOverride)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *activityRepo) List(ctx context.Context, f domain.ListFilter) ([]*domain.ActivityLog, int64, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 30
	}
	offset := (f.Page - 1) * f.PerPage

	// ساخت WHERE پویا
	where := "WHERE tenant_id = $1"
	args := []any{f.TenantID}
	i := 2
	if f.UserID != nil {
		where += " AND user_id = $" + itoa(i)
		args = append(args, *f.UserID)
		i++
	}
	if f.EntityType != "" {
		where += " AND entity_type = $" + itoa(i)
		args = append(args, f.EntityType)
		i++
	}
	if f.Action != "" {
		where += " AND action = $" + itoa(i)
		args = append(args, f.Action)
		i++
	}
	if f.From != nil {
		where += " AND created_at >= $" + itoa(i)
		args = append(args, *f.From)
		i++
	}
	if f.To != nil {
		where += " AND created_at <= $" + itoa(i)
		args = append(args, *f.To)
		i++
	}

	var total int64
	_ = r.db.QueryRow(ctx, "SELECT COUNT(*) FROM activity_logs "+where, args...).Scan(&total)

	limitIdx := itoa(i)
	offsetIdx := itoa(i + 1)
	args = append(args, f.PerPage, offset)

	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, user_id, user_name, action, entity_type,
		       entity_id, entity_label, summary, metadata, host(ip_address), created_at
		FROM activity_logs `+where+`
		ORDER BY created_at DESC
		LIMIT $`+limitIdx+` OFFSET $`+offsetIdx, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []*domain.ActivityLog
	for rows.Next() {
		a := &domain.ActivityLog{}
		var metaRaw []byte
		var ip *string
		if err := rows.Scan(&a.ID, &a.TenantID, &a.UserID, &a.UserName, &a.Action,
			&a.EntityType, &a.EntityID, &a.EntityLabel, &a.Summary, &metaRaw, &ip, &a.CreatedAt); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		if len(metaRaw) > 0 {
			_ = json.Unmarshal(metaRaw, &a.Metadata)
		}
		if ip != nil {
			a.IPAddress = *ip
		}
		out = append(out, a)
	}
	return out, total, nil
}

func (r *activityRepo) ListActiveUsers(ctx context.Context, tenantID uuid.UUID) ([]domain.ActivityUser, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT user_id, user_name
		FROM activity_logs
		WHERE tenant_id = $1 AND user_id IS NOT NULL
		ORDER BY user_name ASC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var out []domain.ActivityUser
	for rows.Next() {
		var u domain.ActivityUser
		if err := rows.Scan(&u.UserID, &u.UserName); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, u)
	}
	return out, nil
}

// itoa — تبدیل عدد کوچک به رشته بدون import اضافی strconv در هر فراخوانی
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [4]byte
	pos := len(buf)
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[pos:])
}
