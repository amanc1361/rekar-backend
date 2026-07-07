package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/jwt"
	"golang.org/x/crypto/bcrypt"
)

// InvitationStore واسط: backend tenant.InvitationRepository را به این UC وصل می‌کند
// با adapter pattern (مثل سایر cross-module dependencies)
type InvitationStore interface {
	GetByToken(ctx context.Context, token string) (*Invitation, error)
	MarkAccepted(ctx context.Context, invitationID, userID uuid.UUID) error
}

// Invitation نمای ساده‌شده (DTO داخلی)
type Invitation struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Phone      string
	Email      string
	FullName   string
	ExpiresAt  time.Time
	AcceptedAt *time.Time
	RevokedAt  *time.Time
}

// TenantAdder واسط: عضو کردن user جدید به tenant
type TenantAdder interface {
	AddMember(ctx context.Context, tenantID, userID uuid.UUID) (memberID uuid.UUID, err error)
	AssignDefaultRole(ctx context.Context, tenantID, memberID uuid.UUID) error
	// SeatUsage — تعداد کاربران فعال و سقف اشتراک (limit<=0 یعنی نامحدود)
	SeatUsage(ctx context.Context, tenantID uuid.UUID) (used int, limit int, err error)
}

// AcceptInvitationInput
type AcceptInvitationInput struct {
	Token    string
	Password string
	FullName string // اگر invitation نام نداشت
}

// AcceptInvitationOutput
type AcceptInvitationOutput struct {
	UserID       uuid.UUID
	AccessToken  string
	RefreshToken string
	TenantID     uuid.UUID
}

type AcceptInvitationUseCase struct {
	users       domain.UserRepository
	invitations InvitationStore
	tenants     TenantAdder
	jwtSvc      *jwt.Service
}

func NewAcceptInvitationUseCase(
	users domain.UserRepository,
	invitations InvitationStore,
	tenants TenantAdder,
	jwtSvc *jwt.Service,
) *AcceptInvitationUseCase {
	return &AcceptInvitationUseCase{
		users:       users,
		invitations: invitations,
		tenants:     tenants,
		jwtSvc:      jwtSvc,
	}
}

// Execute:
//
//	۱. token را اعتبارسنجی می‌کند
//	۲. اگر کاربر با phone/email از قبل وجود دارد (مثلاً همزمان ثبت‌نام کرد)، فقط عضو tenant می‌کند
//	۳. اگر نه، user جدید با phone_verified می‌سازد (چون token از طریق SMS رسیده، تأیید phone را implicit در نظر می‌گیریم)
//	۴. عضو tenant می‌کند
//	۵. JWT برای auto-login صادر می‌کند
func (uc *AcceptInvitationUseCase) Execute(
	ctx context.Context, in AcceptInvitationInput,
) (*AcceptInvitationOutput, error) {
	// ۱) اعتبار token
	if strings.TrimSpace(in.Token) == "" {
		return nil, apperror.New("INVALID_TOKEN", "توکن دعوت نامعتبر است", 400)
	}
	inv, err := uc.invitations.GetByToken(ctx, in.Token)
	if err != nil {
		return nil, err
	}
	if inv.AcceptedAt != nil {
		return nil, apperror.New("INVITATION_USED",
			"این دعوت‌نامه قبلاً استفاده شده است", 409)
	}
	if inv.RevokedAt != nil {
		return nil, apperror.New("INVITATION_REVOKED",
			"این دعوت‌نامه لغو شده است", 410)
	}
	if time.Now().After(inv.ExpiresAt) {
		return nil, apperror.New("INVITATION_EXPIRED",
			"این دعوت‌نامه منقضی شده است", 410)
	}

	// ۲) اعتبار رمز عبور
	if len(in.Password) < 8 {
		return nil, apperror.New("WEAK_PASSWORD",
			"رمز عبور باید حداقل ۸ کاراکتر باشد", 400)
	}

	// نام: از invitation یا input
	fullName := strings.TrimSpace(in.FullName)
	if fullName == "" {
		fullName = strings.TrimSpace(inv.FullName)
	}
	if fullName == "" {
		return nil, apperror.New("MISSING_NAME", "نام کامل لازم است", 400)
	}

	// ۳) آیا کاربر از قبل وجود دارد؟ (race condition یا ثبت‌نام موازی)
	var user *domain.User
	if inv.Phone != "" {
		existing, err := uc.users.GetByPhone(ctx, inv.Phone)
		if err == nil {
			user = existing
		}
	}
	if user == nil && inv.Email != "" {
		existing, err := uc.users.GetByEmail(ctx, inv.Email)
		if err == nil {
			user = existing
		}
	}

	// ۳ب) بررسی سقف کاربران اشتراک — اگر کاربر جدید است و شرکت پر شده، اجازه نده
	// (دفاع مضاعف: ممکن است بین ارسال دعوت و پذیرش، صندلی‌ها پر شده باشند)
	if user == nil {
		if used, limit, err := uc.tenants.SeatUsage(ctx, inv.TenantID); err != nil {
			return nil, err
		} else if limit > 0 && used >= limit {
			return nil, apperror.ErrSeatLimitReached
		}
	}

	if user == nil {
		// ۳الف) ساخت کاربر جدید — phone_verified = true چون token از طریق SMS رسیده
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		user, err = uc.users.CreateVerified(ctx, &domain.CreateUserInput{
			Phone:        inv.Phone,
			Email:        inv.Email,
			PasswordHash: string(hash),
			FullName:     fullName,
		})
		if err != nil {
			return nil, err
		}
	}

	// ۴) عضو tenant — اگر قبلاً عضو شده، خطایی نمی‌دهد (idempotent)
	memberID, err := uc.tenants.AddMember(ctx, inv.TenantID, user.ID)
	if err != nil {
		return nil, err
	}
	_ = uc.tenants.AssignDefaultRole(ctx, inv.TenantID, memberID)

	// ۵) علامت‌گذاری invitation به‌عنوان پذیرفته‌شده
	if err := uc.invitations.MarkAccepted(ctx, inv.ID, user.ID); err != nil {
		// non-fatal — کاربر ساخته و عضو شده
	}

	// ۶) JWT برای auto-login
	access, err := uc.jwtSvc.GenerateAccess(user.ID.String())
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	refresh, err := uc.jwtSvc.GenerateRefresh(user.ID.String())
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	return &AcceptInvitationOutput{
		UserID:       user.ID,
		AccessToken:  access,
		RefreshToken: refresh,
		TenantID:     inv.TenantID,
	}, nil
}

// GetInvitationInfo برای نمایش صفحه‌ی پذیرش بدون نیاز به submit
func (uc *AcceptInvitationUseCase) GetInvitationInfo(
	ctx context.Context, token string,
) (*Invitation, error) {
	inv, err := uc.invitations.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if inv.AcceptedAt != nil {
		return nil, apperror.New("INVITATION_USED",
			"این دعوت‌نامه قبلاً استفاده شده است", 409)
	}
	if inv.RevokedAt != nil {
		return nil, apperror.New("INVITATION_REVOKED",
			"این دعوت‌نامه لغو شده است", 410)
	}
	if time.Now().After(inv.ExpiresAt) {
		return nil, apperror.New("INVITATION_EXPIRED",
			"این دعوت‌نامه منقضی شده است", 410)
	}
	return inv, nil
}
