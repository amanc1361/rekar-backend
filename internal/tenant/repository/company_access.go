package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CompanyAccessItem struct {
	TenantID uuid.UUID `json:"tenant_id"`
	Name     string    `json:"name"`
	Selected bool      `json:"selected"`
	IsOwner  bool      `json:"is_owner"`
}

// CompanyAccessRepository manages one user's membership only among companies
// directly owned by the acting user.
type CompanyAccessRepository struct{ db *pgxpool.Pool }

func NewCompanyAccessRepository(db *pgxpool.Pool) *CompanyAccessRepository {
	return &CompanyAccessRepository{db: db}
}

func (r *CompanyAccessRepository) targetUser(ctx context.Context, ownerID, sourceTenantID, memberID uuid.UUID) (uuid.UUID, error) {
	var userID uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT tu.user_id
		FROM tenant_users tu
		JOIN tenants t ON t.id=tu.tenant_id
		WHERE tu.id=$1 AND tu.tenant_id=$2 AND t.owner_id=$3`, memberID, sourceTenantID, ownerID).Scan(&userID)
	if err == pgx.ErrNoRows {
		return uuid.Nil, apperror.New("OWNER_REQUIRED", "فقط مالک اصلی شرکت می‌تواند دسترسی بین شرکت‌ها را تغییر دهد", 403)
	}
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	return userID, nil
}

func (r *CompanyAccessRepository) List(ctx context.Context, ownerID, sourceTenantID, memberID uuid.UUID) ([]CompanyAccessItem, error) {
	userID, err := r.targetUser(ctx, ownerID, sourceTenantID, memberID)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT t.id,t.name,COALESCE(tu.is_active,false),COALESCE(tu.is_owner,false)
		FROM tenants t LEFT JOIN tenant_users tu ON tu.tenant_id=t.id AND tu.user_id=$2
		WHERE t.owner_id=$1 AND t.is_active=true ORDER BY t.created_at`, ownerID, userID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	items := []CompanyAccessItem{}
	for rows.Next() {
		var item CompanyAccessItem
		if err := rows.Scan(&item.TenantID, &item.Name, &item.Selected, &item.IsOwner); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *CompanyAccessRepository) Update(ctx context.Context, ownerID, sourceTenantID, memberID uuid.UUID, selected []uuid.UUID) ([]CompanyAccessItem, error) {
	userID, err := r.targetUser(ctx, ownerID, sourceTenantID, memberID)
	if err != nil {
		return nil, err
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT id FROM tenants WHERE owner_id=$1 AND is_active=true FOR UPDATE`, ownerID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	owned := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		owned[id] = true
	}
	rows.Close()
	wanted := map[uuid.UUID]bool{}
	for _, id := range selected {
		if !owned[id] {
			return nil, apperror.New("TENANT_ACCESS_INVALID", "یکی از شرکت‌های انتخاب‌شده متعلق به شما نیست", 403)
		}
		wanted[id] = true
	}
	for id := range owned {
		if wanted[id] {
			var tenantUserID uuid.UUID
			err = tx.QueryRow(ctx, `INSERT INTO tenant_users(tenant_id,user_id,is_owner,is_active) VALUES($1,$2,false,true) ON CONFLICT(tenant_id,user_id) DO UPDATE SET is_active=true RETURNING id`, id, userID).Scan(&tenantUserID)
			if err != nil {
				return nil, apperror.ErrInternal.Wrap(fmt.Errorf("enable company access: %w", err))
			}
			_, err = tx.Exec(ctx, `INSERT INTO user_roles(tenant_user_id,role_id) SELECT $1,r.id FROM roles r WHERE r.tenant_id IS NULL AND r.name='member' ON CONFLICT DO NOTHING`, tenantUserID)
			if err != nil {
				return nil, apperror.ErrInternal.Wrap(err)
			}
		} else {
			_, err = tx.Exec(ctx, `UPDATE tenant_users SET is_active=false WHERE tenant_id=$1 AND user_id=$2 AND is_owner=false`, id, userID)
			if err != nil {
				return nil, apperror.ErrInternal.Wrap(err)
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.List(ctx, ownerID, sourceTenantID, memberID)
}
