package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/rbac/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	tenantdomain "github.com/saas-accounting/backend/internal/tenant/domain"
)

// ── Role Repository ───────────────────────────────────────────────

type postgresRoleRepo struct{ db *pgxpool.Pool }

func NewRoleRepo(db *pgxpool.Pool) domain.RoleRepository {
	return &postgresRoleRepo{db: db}
}

func (r *postgresRoleRepo) CreateRole(ctx context.Context, in *domain.CreateRoleInput) (*domain.Role, error) {
	role := &domain.Role{}
	tenantID := &in.TenantID

	err := r.db.QueryRow(ctx, `
		INSERT INTO roles (tenant_id, name, description, is_system)
		VALUES ($1, $2, $3, false)
		RETURNING id, tenant_id, name, COALESCE(description, ''), is_system, created_at`,
		tenantID, in.Name, in.Description,
	).Scan(&role.ID, &role.TenantID, &role.Name, &role.Description, &role.IsSystem, &role.CreatedAt)

	if err != nil {
		if strings.Contains(err.Error(), "duplicate") || strings.Contains(err.Error(), "unique") {
			return nil, apperror.ErrRoleAlreadyExists
		}
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create role: %w", err))
	}
	return role, nil
}

func (r *postgresRoleRepo) GetRoleByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.Role, error) {
	role := &domain.Role{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, name, COALESCE(description, ''), is_system, created_at
		FROM roles
		WHERE id = $1 AND (tenant_id = $2 OR is_system = true)`,
		id, tenantID,
	).Scan(&role.ID, &role.TenantID, &role.Name, &role.Description, &role.IsSystem, &role.CreatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrRoleNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return role, nil
}

func (r *postgresRoleRepo) GetSystemRoleByName(ctx context.Context, name string) (*domain.Role, error) {
	role := &domain.Role{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, name, COALESCE(description, ''), is_system, created_at
		FROM roles
		WHERE name = $1 AND is_system = true AND tenant_id IS NULL`,
		name,
	).Scan(&role.ID, &role.TenantID, &role.Name, &role.Description, &role.IsSystem, &role.CreatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrRoleNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return role, nil
}

func (r *postgresRoleRepo) ListRoles(ctx context.Context, tenantID uuid.UUID) ([]*domain.Role, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, name, COALESCE(description, ''), is_system, created_at
		FROM roles
		WHERE tenant_id = $1 OR (is_system = true AND tenant_id IS NULL)
		ORDER BY is_system DESC, name ASC`,
		tenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var list []*domain.Role
	for rows.Next() {
		role := &domain.Role{}
		if err := rows.Scan(&role.ID, &role.TenantID, &role.Name,
			&role.Description, &role.IsSystem, &role.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		list = append(list, role)
	}
	if list == nil {
		list = []*domain.Role{}
	}
	return list, nil
}

// UpdateRole ویرایش name و description یک نقش
// فقط custom roles (is_system = false) قابل ویرایش‌اند
func (r *postgresRoleRepo) UpdateRole(
	ctx context.Context, id, tenantID uuid.UUID,
	name, description string,
) (*domain.Role, error) {
	var isSystem bool
	err := r.db.QueryRow(ctx,
		`SELECT is_system FROM roles WHERE id = $1 AND (tenant_id = $2 OR tenant_id IS NULL)`,
		id, tenantID).Scan(&isSystem)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrRoleNotFound
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if isSystem {
		return nil, apperror.New("CANNOT_EDIT_SYSTEM_ROLE",
			"نقش‌های سیستمی قابل ویرایش نیستند", 400)
	}

	role := &domain.Role{}
	err = r.db.QueryRow(ctx, `
		UPDATE roles
		SET name = $1, description = $2, updated_at = NOW()
		WHERE id = $3 AND tenant_id = $4
		RETURNING id, tenant_id, COALESCE(name,''), COALESCE(description, ''), is_system, created_at`,
		name, description, id, tenantID,
	).Scan(&role.ID, &role.TenantID, &role.Name, &role.Description, &role.IsSystem, &role.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrRoleNotFound
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return role, nil
}

func (r *postgresRoleRepo) DeleteRole(ctx context.Context, id, tenantID uuid.UUID) error {
	// بررسی اینکه نقش وجود دارد و مربوط به این tenant است
	role, err := r.GetRoleByID(ctx, id, tenantID)
	if err != nil {
		return err
	}
	if role.IsSystem {
		return apperror.ErrSystemRoleImmutable
	}
	if role.TenantID == nil || *role.TenantID != tenantID {
		return apperror.ErrRoleNotFound
	}

	// بررسی اینکه نقش در استفاده است
	var count int
	err = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM user_roles WHERE role_id = $1`, id,
	).Scan(&count)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if count > 0 {
		return apperror.ErrRoleInUse
	}

	_, err = r.db.Exec(ctx, `DELETE FROM roles WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *postgresRoleRepo) AssignPermissions(ctx context.Context, roleID uuid.UUID, permissionCodes []string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// حذف همه permissions قبلی
	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, roleID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// درج permissions جدید
	if len(permissionCodes) > 0 {
		_, err = tx.Exec(ctx, `
			INSERT INTO role_permissions (role_id, permission_id)
			SELECT $1, p.id FROM permissions p
			WHERE p.code = ANY($2)`,
			roleID, permissionCodes,
		)
		if err != nil {
			return apperror.ErrInternal.Wrap(fmt.Errorf("assign permissions: %w", err))
		}
	}

	return tx.Commit(ctx)
}

func (r *postgresRoleRepo) GetRolePermissions(ctx context.Context, roleID uuid.UUID) ([]*domain.Permission, error) {
	rows, err := r.db.Query(ctx, `
		SELECT p.id, p.code, p.module_code, p.resource, p.action, COALESCE(p.description, '')
		FROM role_permissions rp
		JOIN permissions p ON p.id = rp.permission_id
		WHERE rp.role_id = $1
		ORDER BY p.module_code, p.resource, p.action`,
		roleID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var list []*domain.Permission
	for rows.Next() {
		p := &domain.Permission{}
		if err := rows.Scan(&p.ID, &p.Code, &p.ModuleCode, &p.Resource, &p.Action, &p.Description); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		list = append(list, p)
	}
	if list == nil {
		list = []*domain.Permission{}
	}
	return list, nil
}

// ── Member Role Repository ────────────────────────────────────────

type postgresMemberRoleRepo struct{ db *pgxpool.Pool }

func NewMemberRoleRepo(db *pgxpool.Pool) domain.MemberRoleRepository {
	return &postgresMemberRoleRepo{db: db}
}

func (r *postgresMemberRoleRepo) AssignRolesToMember(ctx context.Context, tenantMemberID uuid.UUID, roleIDs []uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// حذف نقش‌های قبلی
	if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE tenant_user_id = $1`, tenantMemberID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// درج نقش‌های جدید
	for _, roleID := range roleIDs {
		if _, err := tx.Exec(ctx,
			`INSERT INTO user_roles (tenant_user_id, role_id) VALUES ($1, $2)
			 ON CONFLICT DO NOTHING`,
			tenantMemberID, roleID,
		); err != nil {
			return apperror.ErrInternal.Wrap(fmt.Errorf("assign role %s: %w", roleID, err))
		}
	}

	return tx.Commit(ctx)
}

func (r *postgresMemberRoleRepo) GetMemberRoles(ctx context.Context, tenantMemberID uuid.UUID) ([]*domain.Role, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ro.id, ro.tenant_id, ro.name, COALESCE(ro.description, ''), ro.is_system, ro.created_at
		FROM user_roles ur
		JOIN roles ro ON ro.id = ur.role_id
		WHERE ur.tenant_user_id = $1
		ORDER BY ro.is_system DESC, ro.name`,
		tenantMemberID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var list []*domain.Role
	for rows.Next() {
		role := &domain.Role{}
		if err := rows.Scan(&role.ID, &role.TenantID, &role.Name,
			&role.Description, &role.IsSystem, &role.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		list = append(list, role)
	}
	if list == nil {
		list = []*domain.Role{}
	}
	return list, nil
}

func (r *postgresMemberRoleRepo) AssignSystemRoleByName(ctx context.Context, tenantMemberID uuid.UUID, roleName string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO user_roles (tenant_user_id, role_id)
		SELECT $1, r.id FROM roles r
		WHERE r.name = $2 AND r.is_system = true AND r.tenant_id IS NULL
		ON CONFLICT DO NOTHING`,
		tenantMemberID, roleName,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("assign system role: %w", err))
	}
	return nil
}

// ── Permission Repository ─────────────────────────────────────────

type postgresPermissionRepo struct{ db *pgxpool.Pool }

func NewPermissionRepo(db *pgxpool.Pool) domain.PermissionRepository {
	return &postgresPermissionRepo{db: db}
}

func (r *postgresPermissionRepo) ListAll(ctx context.Context) ([]*domain.Permission, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, module_code, resource, action, COALESCE(description, '')
		FROM permissions
		ORDER BY module_code, resource, action`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	return scanPermissions(rows)
}

func (r *postgresPermissionRepo) ListByModule(ctx context.Context, moduleCode string) ([]*domain.Permission, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, module_code, resource, action, COALESCE(description, '')
		FROM permissions
		WHERE module_code = $1
		ORDER BY resource, action`,
		strings.ToUpper(moduleCode),
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	return scanPermissions(rows)
}

func (r *postgresPermissionRepo) GetByCode(ctx context.Context, code string) (*domain.Permission, error) {
	p := &domain.Permission{}
	err := r.db.QueryRow(ctx, `
		SELECT id, code, module_code, resource, action, COALESCE(description, '')
		FROM permissions WHERE code = $1`, code,
	).Scan(&p.ID, &p.Code, &p.ModuleCode, &p.Resource, &p.Action, &p.Description)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrPermissionNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

func scanPermissions(rows pgx.Rows) ([]*domain.Permission, error) {
	var list []*domain.Permission
	for rows.Next() {
		p := &domain.Permission{}
		if err := rows.Scan(&p.ID, &p.Code, &p.ModuleCode, &p.Resource, &p.Action, &p.Description); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		list = append(list, p)
	}
	if list == nil {
		list = []*domain.Permission{}
	}
	return list, nil
}

// ── RoleInitializer — implements tenant/domain.RoleInitializer ────

// RoleInitializerAdapter پل بین ماژول RBAC و tenant domain
// این struct هر دو interface را پیاده‌سازی می‌کند بدون circular import
type RoleInitializerAdapter struct {
	memberRoles domain.MemberRoleRepository
}

func NewRoleInitializerAdapter(memberRoles domain.MemberRoleRepository) tenantdomain.RoleInitializer {
	return &RoleInitializerAdapter{memberRoles: memberRoles}
}

// InitForTenant نقش "owner" را به سازنده tenant اختصاص می‌دهد
func (a *RoleInitializerAdapter) InitForTenant(ctx context.Context, tenantID, ownerMemberID uuid.UUID) error {
	return a.memberRoles.AssignSystemRoleByName(ctx, ownerMemberID, "owner")
}

// AssignRoles نقش‌های انتخاب‌شده هنگام ساخت/دعوت کاربر
func (a *RoleInitializerAdapter) AssignRoles(ctx context.Context, tenantID, memberID uuid.UUID, roleIDs []uuid.UUID) error {
	return a.memberRoles.AssignRolesToMember(ctx, memberID, roleIDs)
}

// AssignDefaultRole نقش "member" را به عضو جدید اختصاص می‌دهد
func (a *RoleInitializerAdapter) AssignDefaultRole(ctx context.Context, tenantID, memberID uuid.UUID) error {
	return a.memberRoles.AssignSystemRoleByName(ctx, memberID, "member")
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// MemberInTenant — آیا این tenant_users.id متعلق به این tenant است؟
func (r *postgresMemberRoleRepo) MemberInTenant(ctx context.Context, tenantMemberID, tenantID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM tenant_users WHERE id = $1 AND tenant_id = $2)`,
		tenantMemberID, tenantID).Scan(&exists)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return exists, nil
}
