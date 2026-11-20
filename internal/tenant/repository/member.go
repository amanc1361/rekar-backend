package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

// postgresMemberRepo implements domain.MemberRepository
type postgresMemberRepo struct{ db *pgxpool.Pool }

func NewMemberRepo(db *pgxpool.Pool) domain.MemberRepository {
	return &postgresMemberRepo{db: db}
}

func (r *postgresMemberRepo) GetMember(ctx context.Context, tenantID, userID uuid.UUID) (*domain.TenantMember, error) {
	m := &domain.TenantMember{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, user_id, is_owner, is_active, joined_at
		FROM tenant_users WHERE tenant_id=$1 AND user_id=$2`,
		tenantID, userID,
	).Scan(&m.ID, &m.TenantID, &m.UserID, &m.IsOwner, &m.IsActive, &m.JoinedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil // عضو نیست — nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("get member: %w", err))
	}
	return m, nil
}

func (r *postgresMemberRepo) AddMember(ctx context.Context, tenantID, userID uuid.UUID) (*domain.TenantMember, error) {
	m := &domain.TenantMember{}
	err := r.db.QueryRow(ctx, `
		INSERT INTO tenant_users (tenant_id, user_id, is_owner)
		VALUES ($1,$2,false)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET is_active=true
		RETURNING id, tenant_id, user_id, is_owner, is_active, joined_at`,
		tenantID, userID,
	).Scan(&m.ID, &m.TenantID, &m.UserID, &m.IsOwner, &m.IsActive, &m.JoinedAt)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("add member: %w", err))
	}
	return m, nil
}

// LoadContextData — یک query بهینه: اطلاعات عضویت + ماژول‌ها + سال مالی + دسترسی‌ها
func (r *postgresMemberRepo) LoadContextData(ctx context.Context, tenantID, userID uuid.UUID) (*domain.TenantContextData, error) {
	data := &domain.TenantContextData{}
	var fyID *uuid.UUID

	err := r.db.QueryRow(ctx, `
		SELECT
			tu.id,
			tu.is_owner,
			tu.is_active,
			-- ماژول‌های فعال = اشتراک معتبر، به‌علاوه‌ی override روشن،
			-- منهای override خاموش. جدول overrides برای دسترسی موردی
			-- ساخته شده بود ولی در این کوئری نادیده گرفته می‌شد.
			COALESCE(ARRAY(
				SELECT code FROM (
					SELECT ts.module_code AS code FROM tenant_subscriptions ts
					WHERE ts.tenant_id = $1
					  AND ts.is_active = true
					  AND (ts.expires_at IS NULL OR ts.expires_at > NOW())
					UNION
					SELECT o.module_code FROM tenant_module_overrides o
					WHERE o.tenant_id = $1 AND o.feature_code IS NULL AND o.is_enabled = true
				) granted
				WHERE code NOT IN (
					SELECT o2.module_code FROM tenant_module_overrides o2
					WHERE o2.tenant_id = $1 AND o2.feature_code IS NULL AND o2.is_enabled = false
				)
			), ARRAY[]::VARCHAR[]) AS active_modules,
			(SELECT fy.id FROM fiscal_years fy
			 WHERE fy.tenant_id = $1 AND fy.status = 'open'
			 ORDER BY fy.start_date DESC LIMIT 1) AS fiscal_year_id,
			CASE WHEN tu.is_owner THEN
				ARRAY(SELECT code FROM permissions ORDER BY code)
			ELSE
				COALESCE(ARRAY(
					SELECT DISTINCT p.code
					FROM user_roles ur
					JOIN role_permissions rp ON rp.role_id = ur.role_id
					JOIN permissions p ON p.id = rp.permission_id
					WHERE ur.tenant_user_id = tu.id

					UNION

					SELECT p.code
					FROM user_permissions up2
					JOIN permissions p ON p.id = up2.permission_id
					WHERE up2.tenant_user_id = tu.id AND up2.granted = true

					EXCEPT

					SELECT p.code
					FROM user_permissions up3
					JOIN permissions p ON p.id = up3.permission_id
					WHERE up3.tenant_user_id = tu.id AND up3.granted = false
				), ARRAY[]::TEXT[])
			END AS user_permissions
		FROM tenant_users tu
		WHERE tu.tenant_id = $1 AND tu.user_id = $2`,
		tenantID, userID,
	).Scan(
		&data.MemberID,
		&data.IsOwner,
		&data.IsActive,
		&data.ActiveModules,
		&fyID,
		&data.Permissions,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrNotTenantMember
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("load context: %w", err))
	}
	data.FiscalYearID = fyID
	return data, nil
}

// ListMembers لیست اعضا به همراه اطلاعات کاربر — با pagination
func (r *postgresMemberRepo) ListMembers(ctx context.Context, tenantID uuid.UUID, page, perPage int) ([]*domain.TenantMemberWithUser, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	offset := (page - 1) * perPage

	var total int64
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM tenant_users WHERE tenant_id = $1`, tenantID,
	).Scan(&total)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	rows, err := r.db.Query(ctx, `
		SELECT
			tu.id, tu.tenant_id, tu.user_id, tu.is_owner, tu.is_active, tu.joined_at,
			u.full_name, u.phone, u.email, u.avatar_url
		FROM tenant_users tu
		JOIN users u ON u.id = tu.user_id
		WHERE tu.tenant_id = $1
		ORDER BY tu.is_owner DESC, tu.joined_at ASC, tu.id
		LIMIT $2 OFFSET $3`,
		tenantID, perPage, offset,
	)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var list []*domain.TenantMemberWithUser
	for rows.Next() {
		m := &domain.TenantMemberWithUser{}
		if err := rows.Scan(
			&m.ID, &m.TenantID, &m.UserID, &m.IsOwner, &m.IsActive, &m.JoinedAt,
			&m.FullName, &m.Phone, &m.Email, &m.AvatarURL,
		); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		list = append(list, m)
	}
	return list, total, nil
}

// RemoveMember غیرفعال کردن عضو — owner را نمی‌توان حذف کرد
func (r *postgresMemberRepo) RemoveMember(ctx context.Context, tenantID, memberID uuid.UUID) error {
	result, err := r.db.Exec(ctx, `
		UPDATE tenant_users
		SET is_active = false
		WHERE id = $1 AND tenant_id = $2 AND is_owner = false`,
		memberID, tenantID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("remove member: %w", err))
	}
	if result.RowsAffected() == 0 {
		return apperror.ErrNotFound
	}
	return nil
}

// activityColumns — جدول‌های دارای tenant_id و ستون ثبت‌کننده (uuid)؛ یک‌بار از ساختار پایگاه داده خوانده می‌شود تا
// جدول‌های آینده هم خودکار پوشش داده شوند
var (
	activityOnce sync.Once
	activityCols [][2]string
	activityErr  error
)

func (r *postgresMemberRepo) loadActivityColumns(ctx context.Context) ([][2]string, error) {
	activityOnce.Do(func() {
		rows, err := r.db.Query(ctx, `
			SELECT c.table_name, c.column_name FROM information_schema.columns c
			 WHERE c.table_schema = 'public' AND c.data_type = 'uuid'
			   AND c.column_name IN ('created_by', 'updated_by', 'posted_by', 'approved_by', 'voided_by', 'finalized_by', 'confirmed_by',
			                         'uploaded_by', 'deleted_by', 'cashier_id', 'actor_id', 'closed_by')
			   AND EXISTS (SELECT 1 FROM information_schema.columns t WHERE t.table_schema = 'public' AND t.table_name = c.table_name AND t.column_name = 'tenant_id')
			   AND EXISTS (SELECT 1 FROM information_schema.tables x WHERE x.table_schema = 'public' AND x.table_name = c.table_name AND x.table_type = 'BASE TABLE')
			 ORDER BY c.table_name, c.column_name`)
		if err != nil {
			activityErr = err
			return
		}
		defer rows.Close()
		for rows.Next() {
			var t, c string
			if err := rows.Scan(&t, &c); err != nil {
				activityErr = err
				return
			}
			activityCols = append(activityCols, [2]string{t, c})
		}
		activityErr = rows.Err()
	})
	return activityCols, activityErr
}

func (r *postgresMemberRepo) MemberActivity(ctx context.Context, tenantID, memberID uuid.UUID) (string, error) {
	var userID uuid.UUID
	if err := r.db.QueryRow(ctx, `SELECT user_id FROM tenant_users WHERE id = $1 AND tenant_id = $2`, memberID, tenantID).Scan(&userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", apperror.ErrNotFound
		}
		return "", apperror.ErrInternal.Wrap(err)
	}
	cols, err := r.loadActivityColumns(ctx)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(fmt.Errorf("activity columns: %w", err))
	}
	for _, tc := range cols {
		var found bool
		q := fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE tenant_id = $1 AND %s = $2)`, pgx.Identifier{tc[0]}.Sanitize(), pgx.Identifier{tc[1]}.Sanitize())
		if err := r.db.QueryRow(ctx, q, tenantID, userID).Scan(&found); err != nil {
			return "", apperror.ErrInternal.Wrap(fmt.Errorf("activity %s.%s: %w", tc[0], tc[1], err))
		}
		if found {
			return tc[0], nil
		}
	}
	return "", nil
}

func (r *postgresMemberRepo) DeleteMember(ctx context.Context, tenantID, memberID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	for _, q := range []string{
		`DELETE FROM user_roles WHERE tenant_user_id = $1`,
		`DELETE FROM user_permissions WHERE tenant_user_id = $1`,
	} {
		if _, err := tx.Exec(ctx, q, memberID); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM tenant_users WHERE id = $1 AND tenant_id = $2 AND is_owner = false`, memberID, tenantID)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23503" {
			return apperror.New("MEMBER_HAS_ACTIVITY", "این عضو در شرکت سابقه دارد و حذف‌شدنی نیست؛ می‌توانید غیرفعالش کنید", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.ErrNotFound
	}
	return tx.Commit(ctx)
}

func (r *postgresMemberRepo) SetMemberActive(ctx context.Context, tenantID, memberID uuid.UUID, active bool) error {
	tag, err := r.db.Exec(ctx, `UPDATE tenant_users SET is_active = $3 WHERE id = $1 AND tenant_id = $2 AND is_owner = false`, memberID, tenantID, active)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.ErrNotFound
	}
	return nil
}

func (r *postgresMemberRepo) MemberUserID(ctx context.Context, tenantID, memberID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT user_id FROM tenant_users WHERE id = $1 AND tenant_id = $2`, memberID, tenantID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, apperror.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	return id, nil
}

// نقش‌های سیستمی مالک و مدیر (شناسه‌های ثابت)
var (
	ownerRoleID = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	adminRoleID = uuid.MustParse("00000000-0000-0000-0000-000000000002")
)

func (r *postgresMemberRepo) TransferOwnership(ctx context.Context, tenantID, fromMemberID, toMemberID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var toUser uuid.UUID
	var active, owner bool
	err = tx.QueryRow(ctx, `SELECT user_id, is_active, is_owner FROM tenant_users WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, toMemberID, tenantID).Scan(&toUser, &active, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("MEMBER_NOT_FOUND", "عضو مقصد یافت نشد", 404)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if !active {
		return apperror.New("MEMBER_INACTIVE", "مالکیت فقط به عضو فعال منتقل می‌شود", 409)
	}
	tag, err := tx.Exec(ctx, `UPDATE tenant_users SET is_owner = FALSE WHERE id = $1 AND tenant_id = $2 AND is_owner`, fromMemberID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("OWNER_ONLY", "فقط مالک شرکت می‌تواند مالکیت را منتقل کند", 403)
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE tenant_users SET is_owner = TRUE WHERE id = $1`, []any{toMemberID}},
		{`UPDATE tenants SET owner_id = $2 WHERE id = $1`, []any{tenantID, toUser}},
		{`DELETE FROM user_roles WHERE tenant_user_id = $1 AND role_id = $2`, []any{fromMemberID, ownerRoleID}},
		{`INSERT INTO user_roles (tenant_user_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, []any{fromMemberID, adminRoleID}},
		{`INSERT INTO user_roles (tenant_user_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, []any{toMemberID, ownerRoleID}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// SeatUsage — تعداد کاربران فعال شرکت و سقف مجاز از روی اشتراک فعال.
// limit<=0 یعنی نامحدود (بدون پلن، trial، یا max_users=0/-1).
func (r *postgresMemberRepo) SeatUsage(ctx context.Context, tenantID uuid.UUID) (int, int, error) {
	var used, limit int
	err := r.db.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM tenant_users WHERE tenant_id=$1 AND is_active=true),
			-- سقف کاربر از tenant_limits می‌آید. مدل فروش ماژولی است و
			-- سقف کاربر ندارد، پس معمولاً NULL است = نامحدود (۰).
			COALESCE((
				SELECT max_users FROM tenant_limits WHERE tenant_id=$1
			), 0)`, tenantID).Scan(&used, &limit)
	if err != nil {
		return 0, 0, apperror.ErrInternal.Wrap(fmt.Errorf("seat usage: %w", err))
	}
	return used, limit, nil
}
