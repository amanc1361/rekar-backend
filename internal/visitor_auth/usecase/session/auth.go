// Package session — مدیریت login/logout/validate برای visitor portal
package session

import (
	"context"
	"time"

	"github.com/google/uuid"
	agentsdomain "github.com/saas-accounting/backend/internal/agents/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/visitor_auth/domain"
	"github.com/saas-accounting/backend/pkg/visitorjwt"
	"golang.org/x/crypto/bcrypt"
)

const (
	maxFailedAttempts = 5
	lockoutDuration   = 15 * time.Minute
)

type UseCase struct {
	repo      domain.Repository
	agentRepo agentsdomain.Repository
	jwt       *visitorjwt.Service
}

func New(
	repo domain.Repository,
	agentRepo agentsdomain.Repository,
	jwtService *visitorjwt.Service,
) *UseCase {
	return &UseCase{repo: repo, agentRepo: agentRepo, jwt: jwtService}
}

// LoginResult — خروجی موفقیت‌آمیز login
type LoginResult struct {
	Token     string
	ExpiresAt time.Time
	TenantID  uuid.UUID
	AgentID   uuid.UUID
	AgentName string
	AgentCode string
	AgentType string
}

// Login — اعتبارسنجی username + password و صدور token
func (uc *UseCase) Login(
	ctx context.Context, username, password, deviceInfo, ipAddress string,
) (*LoginResult, error) {
	// 1. یافتن credential
	cred, err := uc.repo.GetCredentialByUsername(ctx, username)
	if err != nil {
		// timing-safe: حتی اگر یافت نشد، یک bcrypt fake اجرا کنیم تا attacker
		// نتواند با timing بفهمد username وجود دارد یا نه
		_ = bcrypt.CompareHashAndPassword(
			[]byte("$2a$10$fakehashfakehashfakehashfakehashfakehashfakehashfakehas"),
			[]byte(password),
		)
		return nil, err
	}

	// 2. چک قفل بودن
	if cred.IsLocked() {
		remaining := time.Until(*cred.LockedUntil).Round(time.Second)
		return nil, apperror.New("ACCOUNT_LOCKED",
			"حساب کاربری به‌خاطر تلاش‌های ناموفق متعدد قفل است. "+remaining.String()+" دیگر تلاش کنید", 423)
	}

	// 3. چک active
	if !cred.IsActive {
		return nil, apperror.New("ACCOUNT_INACTIVE",
			"این حساب کاربری غیرفعال است. با مدیر تماس بگیرید", 403)
	}

	// 4. اعتبارسنجی رمز عبور
	if err := bcrypt.CompareHashAndPassword(
		[]byte(cred.PasswordHash), []byte(password),
	); err != nil {
		// شمارش تلاش‌های ناموفق
		n, _ := uc.repo.IncrementFailedAttempts(ctx, cred.ID)
		if n >= maxFailedAttempts {
			until := time.Now().Add(lockoutDuration)
			_ = uc.repo.LockCredential(ctx, cred.ID, until)
			return nil, apperror.New("ACCOUNT_LOCKED",
				"حساب کاربری برای 15 دقیقه قفل شد", 423)
		}
		return nil, apperror.New("INVALID_CREDENTIALS",
			"نام کاربری یا رمز عبور اشتباه است", 401)
	}

	// 5. agent باید active باشد
	agent, err := uc.agentRepo.GetAgent(ctx, cred.TenantID, cred.AgentID)
	if err != nil {
		return nil, err
	}
	if agent.Status != agentsdomain.AgentActive {
		return nil, apperror.New("AGENT_INACTIVE",
			"agent مرتبط با این حساب کاربری غیرفعال است", 403)
	}

	// 6. صدور token
	token, jti, expiresAt, err := uc.jwt.Sign(cred.TenantID, cred.AgentID, cred.ID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// 7. ثبت session در DB
	_, err = uc.repo.CreateSession(ctx, &domain.CreateSessionInput{
		TenantID:     cred.TenantID,
		AgentID:      cred.AgentID,
		CredentialID: cred.ID,
		TokenJTI:     jti,
		DeviceInfo:   deviceInfo,
		IPAddress:    ipAddress,
		ExpiresAt:    expiresAt,
	})
	if err != nil {
		return nil, err
	}

	// 8. reset failed attempts + ثبت last login
	_ = uc.repo.ResetFailedAttempts(ctx, cred.ID, ipAddress)

	return &LoginResult{
		Token:     token,
		ExpiresAt: expiresAt,
		TenantID:  cred.TenantID,
		AgentID:   cred.AgentID,
		AgentName: agent.FullName,
		AgentCode: agent.Code,
		AgentType: string(agent.AgentType),
	}, nil
}

// ValidateToken — اعتبارسنجی token و چک revoke
// خروجی: claims اگر معتبر است
func (uc *UseCase) ValidateToken(
	ctx context.Context, tokenStr string,
) (*visitorjwt.VisitorClaims, error) {
	claims, err := uc.jwt.Parse(tokenStr)
	if err != nil {
		return nil, apperror.New("INVALID_TOKEN", "توکن نامعتبر", 401)
	}

	// چک revoke شدن
	sess, err := uc.repo.GetSessionByJTI(ctx, claims.ID)
	if err != nil {
		return nil, err
	}
	if !sess.IsActive() {
		return nil, apperror.New("SESSION_REVOKED",
			"این جلسه دیگر معتبر نیست. لطفاً مجدداً وارد شوید", 401)
	}

	// touch session (non-fatal)
	_ = uc.repo.TouchSession(ctx, claims.ID)

	return claims, nil
}

// Logout — revoke session فعلی
func (uc *UseCase) Logout(ctx context.Context, jti string) error {
	return uc.repo.RevokeSession(ctx, jti, "user_logout")
}

// RevokeAllForAgent — برای مالک: revoke همه‌ی sessionهای یک agent
func (uc *UseCase) RevokeAllForAgent(
	ctx context.Context, tenantID, agentID uuid.UUID,
) error {
	return uc.repo.RevokeAllByAgent(ctx, tenantID, agentID, "admin_revoke")
}

// ListSessions — برای مالک یا visitor خودش: لیست sessionهای فعال
func (uc *UseCase) ListSessions(
	ctx context.Context, tenantID, agentID uuid.UUID,
) ([]*domain.AgentSession, error) {
	return uc.repo.ListSessionsByAgent(ctx, tenantID, agentID)
}
