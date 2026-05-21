package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/rbac/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type postgresMemberPermRepo struct{ db *pgxpool.Pool }

func NewMemberPermissionRepo(db *pgxpool.Pool) domain.MemberPermissionRepository {
	return &postgresMemberPermRepo{db: db}
}

// SetPermissionsForMember — replace همه permission override های یک عضو
func (r *postgresMemberPermRepo) SetPermissionsForMember(
	ctx context.Context,
	tenantMemberID uuid.UUID,
	overrides []domain.MemberPermissionOverride,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`DELETE FROM user_permissions WHERE tenant_user_id = $1`,
		tenantMemberID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	for _, o := range overrides {
		// permission_id لازم است؛ از code resolve می‌کنیم اگر null باشد
		permID := o.PermissionID
		if permID == uuid.Nil && o.PermissionCode != "" {
			if err := tx.QueryRow(ctx,
				`SELECT id FROM permissions WHERE code = $1`, o.PermissionCode).Scan(&permID); err != nil {
				continue
			}
		}
		if permID == uuid.Nil {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO user_permissions (tenant_user_id, permission_id, granted)
			 VALUES ($1, $2, $3)
			 ON CONFLICT (tenant_user_id, permission_id) DO UPDATE SET granted = $3`,
			tenantMemberID, permID, o.Granted); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	return tx.Commit(ctx)
}

// GetPermissionsForMember — overrides یک عضو
func (r *postgresMemberPermRepo) GetPermissionsForMember(
	ctx context.Context,
	tenantMemberID uuid.UUID,
) ([]*domain.MemberPermissionOverride, error) {
	rows, err := r.db.Query(ctx, `
		SELECT up.tenant_user_id, up.permission_id, p.code, up.granted
		FROM user_permissions up
		JOIN permissions p ON p.id = up.permission_id
		WHERE up.tenant_user_id = $1
		ORDER BY p.code`, tenantMemberID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.MemberPermissionOverride{}
	for rows.Next() {
		o := &domain.MemberPermissionOverride{}
		if err := rows.Scan(&o.TenantMemberID, &o.PermissionID, &o.PermissionCode, &o.Granted); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, o)
	}
	return result, nil
}

// GetEffectivePermissions — برای یک tenant member مشخص
// = همه permissions نقش‌های کاربر + grants − denies
func (r *postgresMemberPermRepo) GetEffectivePermissions(
	ctx context.Context,
	tenantMemberID uuid.UUID,
) ([]string, error) {
	// Owners get all permissions automatically
	var isOwner bool
	err := r.db.QueryRow(ctx,
		`SELECT is_owner FROM tenant_users WHERE id = $1`,
		tenantMemberID).Scan(&isOwner)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if isOwner {
		// Owner = همه permissions
		rows, err := r.db.Query(ctx, `SELECT code FROM permissions ORDER BY code`)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		defer rows.Close()
		out := []string{}
		for rows.Next() {
			var c string
			if err := rows.Scan(&c); err != nil {
				return nil, apperror.ErrInternal.Wrap(err)
			}
			out = append(out, c)
		}
		return out, nil
	}

	// (role permissions ∪ grants) − denies
	query := `
		WITH role_perms AS (
			SELECT DISTINCT p.code
			FROM user_roles ur
			JOIN role_permissions rp ON rp.role_id = ur.role_id
			JOIN permissions p ON p.id = rp.permission_id
			WHERE ur.tenant_user_id = $1
		),
		grants AS (
			SELECT p.code
			FROM user_permissions up
			JOIN permissions p ON p.id = up.permission_id
			WHERE up.tenant_user_id = $1 AND up.granted = TRUE
		),
		denies AS (
			SELECT p.code
			FROM user_permissions up
			JOIN permissions p ON p.id = up.permission_id
			WHERE up.tenant_user_id = $1 AND up.granted = FALSE
		)
		SELECT code FROM (
			SELECT code FROM role_perms
			UNION
			SELECT code FROM grants
		) AS combined
		WHERE code NOT IN (SELECT code FROM denies)
		ORDER BY code`

	rows, err := r.db.Query(ctx, query, tenantMemberID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, nil
}

// GetEffectivePermissionsForUser — برای user_id (auth user) در یک tenant مشخص
func (r *postgresMemberPermRepo) GetEffectivePermissionsForUser(
	ctx context.Context,
	userID, tenantID uuid.UUID,
) ([]string, error) {
	// resolve tenant_user_id
	var memberID uuid.UUID
	err := r.db.QueryRow(ctx,
		`SELECT id FROM tenant_users WHERE user_id = $1 AND tenant_id = $2`,
		userID, tenantID).Scan(&memberID)
	if err != nil {
		// Not a member - no permissions
		return []string{}, nil
	}
	return r.GetEffectivePermissions(ctx, memberID)
}

// GetPermissionMatrix — کل ماتریس برای یک tenant
func (r *postgresMemberPermRepo) GetPermissionMatrix(
	ctx context.Context,
	tenantID uuid.UUID,
) ([]*domain.PermissionMatrixRow, error) {
	// 1. لیست members
	memberRows, err := r.db.Query(ctx, `
		SELECT tu.id, tu.user_id,
		       COALESCE(u.full_name, '') AS full_name,
		       COALESCE(u.phone, '') AS phone,
		       COALESCE(u.email, '') AS email,
		       tu.is_owner
		FROM tenant_users tu
		LEFT JOIN users u ON u.id = tu.user_id
		WHERE tu.tenant_id = $1
		ORDER BY tu.is_owner DESC, u.full_name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer memberRows.Close()

	rows := []*domain.PermissionMatrixRow{}
	memberIDs := []uuid.UUID{}
	for memberRows.Next() {
		row := &domain.PermissionMatrixRow{}
		if err := memberRows.Scan(&row.TenantMemberID, &row.UserID, &row.UserName, &row.UserPhone, &row.Email, &row.IsOwner); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		row.Roles = []*domain.Role{}
		row.EffectivePerms = []string{}
		row.DirectGrants = []string{}
		row.DirectDenies = []string{}
		rows = append(rows, row)
		memberIDs = append(memberIDs, row.TenantMemberID)
	}
	memberRows.Close()

	if len(rows) == 0 {
		return rows, nil
	}

	// 2. روی هر member: roles + grants/denies + effective
	// (n+1 queries — برای راحتی، با تعداد کم members مشکلی نیست)
	for _, row := range rows {
		// roles
		roleRows, err := r.db.Query(ctx, `
			SELECT r.id, r.tenant_id, r.name, COALESCE(r.description, ''), r.is_system, r.created_at
			FROM user_roles ur
			JOIN roles r ON r.id = ur.role_id
			WHERE ur.tenant_user_id = $1`, row.TenantMemberID)
		if err == nil {
			for roleRows.Next() {
				role := &domain.Role{}
				if err := roleRows.Scan(&role.ID, &role.TenantID, &role.Name, &role.Description, &role.IsSystem, &role.CreatedAt); err == nil {
					row.Roles = append(row.Roles, role)
				}
			}
			roleRows.Close()
		}

		// overrides
		overrides, _ := r.GetPermissionsForMember(ctx, row.TenantMemberID)
		for _, o := range overrides {
			if o.Granted {
				row.DirectGrants = append(row.DirectGrants, o.PermissionCode)
			} else {
				row.DirectDenies = append(row.DirectDenies, o.PermissionCode)
			}
		}

		// effective
		eff, _ := r.GetEffectivePermissions(ctx, row.TenantMemberID)
		row.EffectivePerms = eff
	}

	return rows, nil
}
