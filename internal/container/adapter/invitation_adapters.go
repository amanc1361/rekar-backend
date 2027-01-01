package adapter

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	authdomain "github.com/saas-accounting/backend/internal/auth/domain"
	authusecase "github.com/saas-accounting/backend/internal/auth/usecase"
	tenantdomain "github.com/saas-accounting/backend/internal/tenant/domain"
	"github.com/saas-accounting/backend/internal/tenant/usecase"
	"github.com/saas-accounting/backend/pkg/sms"
)

// ─── InviteSenderAdapter ────────────────────────────────────────────
// آداپتور برای ارسال دعوت‌نامه از طریق SMS sender موجود

type InviteSenderAdapter struct {
	sms sms.Sender
}

func NewInviteSenderAdapter(s sms.Sender) usecase.InviteSender {
	return &InviteSenderAdapter{sms: s}
}

func (a *InviteSenderAdapter) SendInvitationSMS(
	ctx context.Context, phone, link, tenantName, inviterName string,
) error {
	if a.sms == nil {
		return nil // dev mode: لاگ خواهد شد
	}
	// SMS gateway API برای ارسال OTP طراحی شده — برای دعوت‌نامه از همان template استفاده می‌کنیم
	// در production بهتر است یک template SMS مستقل برای دعوت‌نامه ساخته شود.
	// فعلاً: لینک را به عنوان "OTP" می‌فرستیم چون فقط یک متن کوتاه است.
	text := fmt.Sprintf("دعوت به ریکار: %s شما را به شرکت %s دعوت کرده. لینک: %s",
		inviterName, tenantName, link)
	// از SendOTP استفاده می‌کنیم چون فقط همان رابط موجود است
	return a.sms.SendOTP(ctx, phone, text)
}

func (a *InviteSenderAdapter) SendInvitationEmail(
	ctx context.Context, email, link, tenantName, inviterName string,
) error {
	// TODO: email sender در آینده. فعلاً log می‌شود.
	return nil
}

// ─── TenantInfoAdapter ──────────────────────────────────────────────

type TenantInfoAdapter struct {
	tenants tenantdomain.TenantRepository
	users   authdomain.UserRepository
}

func NewTenantInfoAdapter(
	tenants tenantdomain.TenantRepository,
	users authdomain.UserRepository,
) usecase.TenantInfoProvider {
	return &TenantInfoAdapter{tenants: tenants, users: users}
}

func (a *TenantInfoAdapter) GetTenantName(
	ctx context.Context, tenantID uuid.UUID,
) (string, error) {
	t, err := a.tenants.GetByID(ctx, tenantID)
	if err != nil {
		return "", err
	}
	return t.Name, nil
}

func (a *TenantInfoAdapter) GetUserName(
	ctx context.Context, userID uuid.UUID,
) (string, error) {
	u, err := a.users.GetByID(ctx, userID)
	if err != nil {
		return "", err
	}
	return u.FullName, nil
}

// ─── InvitationStoreAdapter for auth ────────────────────────────────
// auth usecase نباید مستقیماً tenant repo را بشناسد — این adapter

type InvitationStoreAdapter struct {
	repo tenantdomain.InvitationRepository
}

func NewInvitationStoreAdapter(repo tenantdomain.InvitationRepository) authusecase.InvitationStore {
	return &InvitationStoreAdapter{repo: repo}
}

func (a *InvitationStoreAdapter) GetByToken(
	ctx context.Context, token string,
) (*authusecase.Invitation, error) {
	inv, err := a.repo.GetByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	return &authusecase.Invitation{
		ID:         inv.ID,
		TenantID:   inv.TenantID,
		Phone:      inv.Phone,
		Email:      inv.Email,
		FullName:   inv.FullName,
		ExpiresAt:  inv.ExpiresAt,
		AcceptedAt: inv.AcceptedAt,
		RevokedAt:  inv.RevokedAt,
		RoleIDs:    inv.RoleIDs,
		Channel:    string(inv.Channel),
	}, nil
}

func (a *InvitationStoreAdapter) MarkAccepted(
	ctx context.Context, invitationID, userID uuid.UUID,
) error {
	return a.repo.MarkAccepted(ctx, invitationID, userID)
}

// ─── TenantAdderAdapter for auth ────────────────────────────────────
// عضو کردن کاربر جدید (پس از accept invitation) به tenant

type TenantAdderAdapter struct {
	members tenantdomain.MemberRepository
	roles   tenantdomain.RoleInitializer
}

func NewTenantAdderAdapter(
	members tenantdomain.MemberRepository,
	roles tenantdomain.RoleInitializer,
) authusecase.TenantAdder {
	return &TenantAdderAdapter{members: members, roles: roles}
}

func (a *TenantAdderAdapter) AddMember(
	ctx context.Context, tenantID, userID uuid.UUID,
) (uuid.UUID, error) {
	member, err := a.members.AddMember(ctx, tenantID, userID)
	if err != nil {
		return uuid.Nil, err
	}
	return member.ID, nil
}

func (a *TenantAdderAdapter) AssignDefaultRole(
	ctx context.Context, tenantID, memberID uuid.UUID,
) error {
	if a.roles == nil {
		return nil
	}
	return a.roles.AssignDefaultRole(ctx, tenantID, memberID)
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

func (a *TenantAdderAdapter) SeatUsage(
	ctx context.Context, tenantID uuid.UUID,
) (int, int, error) {
	return a.members.SeatUsage(ctx, tenantID)
}

// AssignRoles — نقش‌های انتخاب‌شده در دعوت‌نامه پس از پذیرش
func (a *TenantAdderAdapter) AssignRoles(ctx context.Context, tenantID, memberID uuid.UUID, roleIDs []uuid.UUID) error {
	return a.roles.AssignRoles(ctx, tenantID, memberID, roleIDs)
}
