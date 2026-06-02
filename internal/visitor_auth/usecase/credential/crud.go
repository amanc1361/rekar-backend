// Package credential — مدیریت اعتبارنامه‌های visitor توسط مالک شرکت
package credential

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"unicode"

	"github.com/google/uuid"
	agentsdomain "github.com/saas-accounting/backend/internal/agents/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/visitor_auth/domain"
	"golang.org/x/crypto/bcrypt"
)

type UseCase struct {
	repo      domain.Repository
	agentRepo agentsdomain.Repository
}

func New(repo domain.Repository, agentRepo agentsdomain.Repository) *UseCase {
	return &UseCase{repo: repo, agentRepo: agentRepo}
}

// ─ Validation helpers ─────────────────────────────────────────────

const (
	minUsernameLen = 4
	maxUsernameLen = 30
	minPasswordLen = 6
)

func validateUsername(u string) error {
	u = strings.ToLower(strings.TrimSpace(u))
	if len(u) < minUsernameLen {
		return apperror.New("USERNAME_TOO_SHORT",
			fmt.Sprintf("نام کاربری باید حداقل %d کاراکتر باشد", minUsernameLen), 400)
	}
	if len(u) > maxUsernameLen {
		return apperror.New("USERNAME_TOO_LONG",
			fmt.Sprintf("نام کاربری حداکثر %d کاراکتر", maxUsernameLen), 400)
	}
	for _, c := range u {
		// allowed: lowercase letters, digits, underscore, dot, dash
		if !(unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' || c == '.' || c == '-') {
			return apperror.New("INVALID_USERNAME_CHARS",
				"نام کاربری فقط حروف انگلیسی، رقم و _ . - مجاز است", 400)
		}
	}
	return nil
}

func validatePassword(p string) error {
	if len(p) < minPasswordLen {
		return apperror.New("PASSWORD_TOO_SHORT",
			fmt.Sprintf("رمز عبور باید حداقل %d کاراکتر باشد", minPasswordLen), 400)
	}
	return nil
}

// ─ Methods ────────────────────────────────────────────────────────

// Create — مالک شرکت اعتبارنامه جدید برای visitor می‌سازد
func (uc *UseCase) Create(
	ctx context.Context, in *domain.CreateCredentialInput,
) (*domain.AgentCredential, error) {
	// چک: agent باید موجود باشد و از نوع visitor یا sales_rep باشد
	agent, err := uc.agentRepo.GetAgent(ctx, in.TenantID, in.AgentID)
	if err != nil {
		return nil, err
	}
	// مارکترها نیازی به portal ندارند (فقط ارجاع مشتری)
	if agent.AgentType == agentsdomain.AgentMarketer {
		return nil, apperror.New("MARKETER_NO_PORTAL",
			"بازاریاب‌ها نیاز به اعتبار ورود ندارند (فقط ارجاع مشتری دارند)", 400)
	}

	if err := validateUsername(in.Username); err != nil {
		return nil, err
	}
	if err := validatePassword(in.Password); err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	if !in.IsActive {
		in.IsActive = true // default
	}

	return uc.repo.CreateCredential(ctx, in, string(hash))
}

// GetByAgent — اعتبار یک agent را برمی‌گرداند (یا nil اگر وجود ندارد)
func (uc *UseCase) GetByAgent(
	ctx context.Context, tenantID, agentID uuid.UUID,
) (*domain.AgentCredential, error) {
	return uc.repo.GetCredentialByAgent(ctx, tenantID, agentID)
}

// Update — تغییر username / password / active status
// اگر in.Password خالی باشد، رمز عبور تغییر نمی‌کند
func (uc *UseCase) Update(
	ctx context.Context, in *domain.UpdateCredentialInput,
) (*domain.AgentCredential, error) {
	if err := validateUsername(in.Username); err != nil {
		return nil, err
	}
	var hash string
	if in.Password != "" {
		if err := validatePassword(in.Password); err != nil {
			return nil, err
		}
		h, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		hash = string(h)

		// با تغییر رمز، همه session های فعلی revoke شوند
		_ = uc.repo.RevokeAllByAgent(ctx, in.TenantID, in.AgentID, "password_changed")
	}
	return uc.repo.UpdateCredential(ctx, in, hash)
}

// Delete — حذف کامل اعتبار (و revoke همه sessions)
func (uc *UseCase) Delete(
	ctx context.Context, tenantID, agentID uuid.UUID,
) error {
	_ = uc.repo.RevokeAllByAgent(ctx, tenantID, agentID, "credential_deleted")
	return uc.repo.DeleteCredential(ctx, tenantID, agentID)
}

// List — اعتبارنامه‌های یک tenant
func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID,
) ([]*domain.AgentCredential, error) {
	return uc.repo.ListCredentials(ctx, tenantID)
}

// GenerateRandomPassword — برای زمانی که مالک می‌خواهد رمز موقت بسازد
func GenerateRandomPassword() string {
	const charset = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ23456789"
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = charset[int(b[i])%len(charset)]
	}
	return string(b)
}
