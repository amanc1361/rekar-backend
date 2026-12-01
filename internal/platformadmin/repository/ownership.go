package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// TransferTenantOwnership changes membership and ownership only. Tenant IDs,
// subscriptions, tax credentials and historical authors remain unchanged.
func (r *StatsRepo) TransferTenantOwnership(ctx context.Context, tenantID, expectedOwnerID, userID, adminID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var oldOwner uuid.UUID
	err = tx.QueryRow(ctx, `SELECT owner_id FROM tenants WHERE id=$1 FOR UPDATE`, tenantID).Scan(&oldOwner)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.ErrTenantNotFound
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if oldOwner != expectedOwnerID {
		return apperror.New("OWNER_CHANGED", "مالک شرکت تغییر کرده است؛ صفحه را تازه‌سازی کنید", 409)
	}
	if oldOwner == userID {
		return apperror.New("ALREADY_OWNER", "این کاربر هم‌اکنون مالک شرکت است", 409)
	}
	var active bool
	err = tx.QueryRow(ctx, `SELECT is_active FROM users WHERE id=$1 FOR SHARE`, userID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("USER_NOT_FOUND", "کاربر یافت نشد", 404)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if !active {
		return apperror.New("USER_INACTIVE", "کاربر مقصد غیرفعال است", 409)
	}
	var memberActive bool
	err = tx.QueryRow(ctx, `SELECT is_active FROM tenant_users WHERE tenant_id=$1 AND user_id=$2 FOR UPDATE`, tenantID, userID).Scan(&memberActive)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return apperror.ErrInternal.Wrap(err)
	}
	if !memberActive {
		var full bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM tenant_limits WHERE tenant_id=$1 AND max_users>0
			AND max_users <= (SELECT COUNT(*) FROM tenant_users WHERE tenant_id=$1 AND is_active)
		)`, tenantID).Scan(&full); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if full {
			return apperror.ErrSeatLimitReached
		}
	}
	// Retain the former owner's membership and history, with the same admin role
	// as the existing owner-initiated transfer flow.
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM user_roles ur USING tenant_users tu WHERE ur.tenant_user_id=tu.id AND tu.tenant_id=$1 AND tu.is_owner AND ur.role_id='00000000-0000-0000-0000-000000000001'`, []any{tenantID}},
		{`INSERT INTO user_roles(tenant_user_id,role_id) SELECT id,'00000000-0000-0000-0000-000000000002'::uuid FROM tenant_users WHERE tenant_id=$1 AND is_owner ON CONFLICT DO NOTHING`, []any{tenantID}},
		{`UPDATE tenant_users SET is_owner=false WHERE tenant_id=$1 AND is_owner`, []any{tenantID}},
		{`INSERT INTO tenant_users(tenant_id,user_id,is_owner,is_active) VALUES($1,$2,true,true) ON CONFLICT(tenant_id,user_id) DO UPDATE SET is_owner=true,is_active=true`, []any{tenantID, userID}},
		{`INSERT INTO user_roles(tenant_user_id,role_id) SELECT id,'00000000-0000-0000-0000-000000000001'::uuid FROM tenant_users WHERE tenant_id=$1 AND user_id=$2 ON CONFLICT DO NOTHING`, []any{tenantID, userID}},
		{`UPDATE tenants SET owner_id=$2,updated_at=now() WHERE id=$1`, []any{tenantID, userID}},
		// Platform admins are separate from users; keep the actor in the audit
		// payload rather than the user_id foreign key.
		{`INSERT INTO audit_logs(tenant_id,action,resource,resource_id,old_data,new_data) VALUES($1,'platform_admin.transfer_ownership','tenants',$1,jsonb_build_object('owner_id',$2::text),jsonb_build_object('owner_id',$3::text,'platform_admin_id',$4::text))`, []any{tenantID, oldOwner, userID, adminID}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}
