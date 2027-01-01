package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type postgresUserRepo struct{ db *pgxpool.Pool }

func NewPostgresUserRepo(db *pgxpool.Pool) domain.UserRepository {
	return &postgresUserRepo{db: db}
}

// Create — ثبت‌نام تأییدنشده. password_hash عمداً خالی ذخیره می‌شود و
// in.PasswordHash نادیده گرفته می‌شود: رمزِ ثبتِ تأییدنشده نباید معتبر شود
// (پیش‌تصاحب حساب). رمز فقط در CompletePhoneVerification تنظیم می‌شود.
func (r *postgresUserRepo) Create(ctx context.Context, in *domain.CreateUserInput) (*domain.User, error) {
	u := &domain.User{}
	err := r.db.QueryRow(ctx, `
		INSERT INTO users (phone, email, password_hash, full_name)
		VALUES ($1, NULLIF($2,''), '', $3)
		RETURNING id, phone, email, password_hash, full_name, avatar_url,
		          is_active, is_verified, phone_verified_at, last_login_at,
		          created_at, updated_at`,
		in.Phone, in.Email, in.FullName,
	).Scan(&u.ID, &u.Phone, &u.Email, &u.PasswordHash, &u.FullName, &u.AvatarURL,
		&u.IsActive, &u.IsVerified, &u.PhoneVerifiedAt, &u.LastLoginAt,
		&u.CreatedAt, &u.UpdatedAt)

	if err != nil {
		// تشخیص duplicate
		if strings.Contains(err.Error(), "users_phone_key") || strings.Contains(err.Error(), "phone") {
			return nil, apperror.New("PHONE_EXISTS", "این شماره موبایل قبلاً ثبت شده است", 409)
		}
		if strings.Contains(err.Error(), "users_email_key") {
			return nil, apperror.ErrEmailExists
		}
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create user: %w", err))
	}
	return u, nil
}

func (r *postgresUserRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return r.queryOne(ctx,
		`SELECT id, phone, email, password_hash, full_name, avatar_url,
		        is_active, is_verified, phone_verified_at, last_login_at,
		        created_at, updated_at
		 FROM users WHERE id = $1`, id)
}

func (r *postgresUserRepo) GetByPhone(ctx context.Context, phone string) (*domain.User, error) {
	return r.queryOne(ctx,
		`SELECT id, phone, email, password_hash, full_name, avatar_url,
		        is_active, is_verified, phone_verified_at, last_login_at,
		        created_at, updated_at
		 FROM users WHERE phone = $1`, phone)
}

func (r *postgresUserRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	return r.queryOne(ctx,
		`SELECT id, phone, email, password_hash, full_name, avatar_url,
		        is_active, is_verified, phone_verified_at, last_login_at,
		        created_at, updated_at
		 FROM users WHERE email = $1`, email)
}

func (r *postgresUserRepo) UpdateLastLogin(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE users SET last_login_at = NOW(), updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *postgresUserRepo) UpdatePassword(ctx context.Context, id uuid.UUID, newHash string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1`, id, newHash)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// UpdateProfile — به‌روزرسانی نام، ایمیل و آواتار (هر کدام nil باشد تغییر نمی‌کند)
func (r *postgresUserRepo) UpdateProfile(
	ctx context.Context, id uuid.UUID, fullName, email, avatarURL *string,
) (*domain.User, error) {
	u := &domain.User{}
	err := r.db.QueryRow(ctx, `
		UPDATE users SET
			full_name  = COALESCE($2, full_name),
			email      = COALESCE($3, email),
			avatar_url = COALESCE($4, avatar_url),
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, phone, email, password_hash, full_name, avatar_url,
		          is_active, is_verified, phone_verified_at, last_login_at,
		          created_at, updated_at`,
		id, fullName, email, avatarURL,
	).Scan(
		&u.ID, &u.Phone, &u.Email, &u.PasswordHash, &u.FullName, &u.AvatarURL,
		&u.IsActive, &u.IsVerified, &u.PhoneVerifiedAt, &u.LastLoginAt,
		&u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrUserNotFound
	}
	if err != nil {
		// تشخیص تکراری بودن ایمیل
		if strings.Contains(err.Error(), "duplicate key") && strings.Contains(err.Error(), "email") {
			return nil, apperror.New("EMAIL_TAKEN", "این ایمیل قبلاً توسط کاربر دیگری ثبت شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return u, nil
}

// UpdatePendingRegistration — ثبت‌نام تأییدنشده با مشخصات درخواست تازه
// بازنویسی می‌شود و هر رمز ذخیره‌شدهٔ قبلی (از جمله رمز کاشته‌شده پیش از
// این اصلاح) پاک می‌شود. روی کاربر تأییدشده اثر ندارد.
func (r *postgresUserRepo) UpdatePendingRegistration(ctx context.Context, id uuid.UUID, fullName, email string) error {
	res, err := r.db.Exec(ctx, `
		UPDATE users
		SET full_name = $2, email = NULLIF($3,''), password_hash = '', updated_at = NOW()
		WHERE id = $1 AND phone_verified_at IS NULL`, id, fullName, email)
	if err != nil {
		if strings.Contains(err.Error(), "users_email_key") {
			return apperror.ErrEmailExists
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if res.RowsAffected() == 0 {
		return apperror.New("PHONE_ALREADY_VERIFIED", "این شماره موبایل قبلاً ثبت شده است", 409)
	}
	return nil
}

// CompletePhoneVerification — تأیید شماره و تنظیم رمز اتمیک و فقط یک بار:
// شرط phone_verified_at IS NULL یعنی رمز کاشته‌شده در ثبت تأییدنشده
// هیچ‌وقت از این مسیر زنده نمی‌ماند؛ یا رمزِ همین درخواستِ تأیید نوشته
// می‌شود یا خالی (بدون رمز) می‌ماند.
func (r *postgresUserRepo) CompletePhoneVerification(ctx context.Context, id uuid.UUID, passwordHash, fullName, email string) error {
	res, err := r.db.Exec(ctx, `
		UPDATE users
		SET is_verified = true, phone_verified_at = NOW(),
		    password_hash = $2,
		    full_name = COALESCE(NULLIF($3,''), full_name),
		    email = COALESCE(NULLIF($4,''), email),
		    updated_at = NOW()
		WHERE id = $1 AND phone_verified_at IS NULL`, id, passwordHash, fullName, email)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if res.RowsAffected() == 0 {
		return apperror.New("REGISTRATION_ALREADY_COMPLETED",
			"این شماره قبلاً تأیید شده است — وارد شوید", 409)
	}
	return nil
}

// ReleaseUnverifiedEmail — ایمیل تأییدنشده انحصاری نیست؛ از ثبت‌نام‌های
// تأییدنشدهٔ دیگر آزاد می‌شود. ایمیل کاربر تأییدشده دست نمی‌خورد.
func (r *postgresUserRepo) ReleaseUnverifiedEmail(ctx context.Context, email string, exceptUserID uuid.UUID) error {
	if email == "" {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		UPDATE users SET email = NULL, updated_at = NOW()
		WHERE email = $1 AND phone_verified_at IS NULL AND id <> $2`, email, exceptUserID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// queryOne helper — یک کوئری SELECT با scan کامل
func (r *postgresUserRepo) queryOne(ctx context.Context, query string, args ...interface{}) (*domain.User, error) {
	u := &domain.User{}
	err := r.db.QueryRow(ctx, query, args...).Scan(
		&u.ID, &u.Phone, &u.Email, &u.PasswordHash, &u.FullName, &u.AvatarURL,
		&u.IsActive, &u.IsVerified, &u.PhoneVerifiedAt, &u.LastLoginAt,
		&u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrUserNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return u, nil
}

// CreateVerified — برای accept invitation flow:
// کاربر جدید با is_verified=true و phone_verified_at=NOW() می‌سازد.
// چون token از طریق SMS رسیده، تأیید phone را implicit در نظر می‌گیریم.
func (r *postgresUserRepo) CreateVerified(ctx context.Context, in *domain.CreateUserInput) (*domain.User, error) {
	u := &domain.User{}
	err := r.db.QueryRow(ctx, `
		INSERT INTO users (phone, email, password_hash, full_name, is_verified, phone_verified_at)
		VALUES ($1, NULLIF($2,''), $3, $4, true, NOW())
		RETURNING id, phone, email, password_hash, full_name, avatar_url,
		          is_active, is_verified, phone_verified_at, last_login_at,
		          created_at, updated_at`,
		in.Phone, in.Email, in.PasswordHash, in.FullName,
	).Scan(&u.ID, &u.Phone, &u.Email, &u.PasswordHash, &u.FullName, &u.AvatarURL,
		&u.IsActive, &u.IsVerified, &u.PhoneVerifiedAt, &u.LastLoginAt,
		&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return u, nil
}
