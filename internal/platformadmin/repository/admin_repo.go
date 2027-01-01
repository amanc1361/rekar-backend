package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type AdminRepo struct{ db *pgxpool.Pool }

func NewAdminRepo(db *pgxpool.Pool) *AdminRepo { return &AdminRepo{db: db} }

func (r *AdminRepo) GetByUsername(ctx context.Context, username string) (*domain.PlatformAdmin, error) {
	a := &domain.PlatformAdmin{}
	err := r.db.QueryRow(ctx, `
		SELECT id, username, password_hash, full_name, is_active, last_login_at, created_at, updated_at
		FROM platform_admins WHERE username = $1`, username,
	).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.FullName, &a.IsActive,
		&a.LastLoginAt, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("ADMIN_NOT_FOUND", "نام کاربری یا رمز عبور نادرست است", 401)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *AdminRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.PlatformAdmin, error) {
	a := &domain.PlatformAdmin{}
	err := r.db.QueryRow(ctx, `
		SELECT id, username, password_hash, full_name, is_active, last_login_at, created_at, updated_at
		FROM platform_admins WHERE id = $1`, id,
	).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.FullName, &a.IsActive,
		&a.LastLoginAt, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("ADMIN_NOT_FOUND", "ادمین یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *AdminRepo) UpdateLastLogin(ctx context.Context, id uuid.UUID) error {
	// updated_at عمداً دست نمی‌خورد: نشانه‌ی آخرین تغییر رمز است و AdminMW
	// توکن‌های صادرشده پیش از آن را باطل می‌کند.
	_, err := r.db.Exec(ctx,
		`UPDATE platform_admins SET last_login_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *AdminRepo) UpdatePassword(ctx context.Context, id uuid.UUID, newHash string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE platform_admins SET password_hash = $2, updated_at = NOW() WHERE id = $1`, id, newHash)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
