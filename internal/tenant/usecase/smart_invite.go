package usecase

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

// InvitationExpiry پیش‌فرض ۷ روز
const InvitationExpiry = 7 * 24 * time.Hour

// InviteSender واسط ارسال SMS/Email
// در production: SMS gateway یا email service
type InviteSender interface {
	SendInvitationSMS(ctx context.Context, phone, link, tenantName, inviterName string) error
	SendInvitationEmail(ctx context.Context, email, link, tenantName, inviterName string) error
}

// TenantInfoProvider برای گرفتن نام شرکت در پیام
type TenantInfoProvider interface {
	GetTenantName(ctx context.Context, tenantID uuid.UUID) (string, error)
	GetUserName(ctx context.Context, userID uuid.UUID) (string, error)
}

// InviteResult نتیجه‌ی دعوت
// kind == "added": کاربر موجود بود و فوراً اضافه شد
// kind == "invited": کاربر جدید است، دعوت‌نامه ارسال شد
type InviteResult struct {
	Kind       string                   // "added" | "invited"
	Member     *domain.TenantMember     // اگر added
	Invitation *domain.TenantInvitation // اگر invited
}

type SmartInviteInput struct {
	Phone    string
	Email    string
	FullName string
	RoleIDs  []uuid.UUID              // اجباری
	Channel  domain.InvitationChannel // فقط برای حالت "invited" استفاده می‌شود
}

// SmartInviteUseCase
// منطق:
//
//	۱. اگر کاربر با phone/email موجود است → AddMember (سناریوی حسابدار چندشرکته)
//	۲. اگر نیست → ساخت invitation + ارسال SMS/Email
//
// این جایگزین InviteUserUseCase قدیمی است.
type SmartInviteUseCase struct {
	members     domain.MemberRepository
	userLookup  UserLookup
	invitations domain.InvitationRepository
	roles       domain.RoleInitializer
	sender      InviteSender // ممکن است nil باشد (در dev بدون SMS)
	info        TenantInfoProvider
	frontendURL string // برای ساخت لینک دعوت
}

func NewSmartInviteUseCase(
	members domain.MemberRepository,
	userLookup UserLookup,
	invitations domain.InvitationRepository,
	roles domain.RoleInitializer,
	sender InviteSender,
	info TenantInfoProvider,
	frontendURL string,
) *SmartInviteUseCase {
	return &SmartInviteUseCase{
		members:     members,
		userLookup:  userLookup,
		invitations: invitations,
		roles:       roles,
		sender:      sender,
		info:        info,
		frontendURL: strings.TrimRight(frontendURL, "/"),
	}
}

// Execute اصلی
func (uc *SmartInviteUseCase) Execute(
	ctx context.Context, tenantID, inviterID uuid.UUID, in SmartInviteInput,
) (*InviteResult, error) {
	if len(in.RoleIDs) == 0 {
		return nil, apperror.New("ROLE_REQUIRED", "نقش کاربر را انتخاب کنید", 400)
	}
	// ۱. اعتبارسنجی ورودی
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	in.FullName = strings.TrimSpace(in.FullName)

	if in.Phone == "" && in.Email == "" {
		return nil, apperror.New("INVALID_INVITE",
			"شماره موبایل یا ایمیل لازم است", 400)
	}

	// اگر channel مشخص نشده، حدس می‌زنیم
	if in.Channel == "" {
		if in.Phone != "" {
			in.Channel = domain.InvitationChannelSMS
		} else {
			in.Channel = domain.InvitationChannelEmail
		}
	}

	// ۲. بررسی عضویت inviter
	inviter, err := uc.members.GetMember(ctx, tenantID, inviterID)
	if err != nil {
		return nil, err
	}
	if inviter == nil {
		return nil, apperror.ErrNotTenantMember
	}

	// ۳. سعی برای پیداکردن کاربر موجود
	var targetUserID uuid.UUID
	var found bool

	// فقط کاربر تأییدشده خودکار عضو می‌شود؛ ثبت تأییدنشده ممکن است
	// کاشته‌شده باشد، پس برای آن دعوت‌نامه ساخته می‌شود تا مالک شماره
	// خودش آن را بپذیرد.
	if in.Phone != "" {
		uid, verified, err := lookupVerifiedUser(ctx, uc.userLookup, in.Phone, "")
		if err == nil && verified {
			targetUserID = uid
			found = true
		} else if err != nil && !isUserNotFound(err) {
			return nil, err // خطای واقعی، نه «یافت نشد»
		}
	}
	if !found && in.Email != "" {
		uid, verified, err := lookupVerifiedUser(ctx, uc.userLookup, "", in.Email)
		if err == nil && verified {
			targetUserID = uid
			found = true
		} else if err != nil && !isUserNotFound(err) {
			return nil, err
		}
	}

	// ─── حالت ۱: کاربر موجود است → فوراً اضافه کن ───
	if found {
		return uc.addExistingUser(ctx, tenantID, targetUserID, in.RoleIDs)
	}

	// ─── حالت ۲: کاربر جدید → invitation ───
	return uc.createInvitation(ctx, tenantID, inviterID, in)
}

// addExistingUser کاربر موجود را به‌عنوان member اضافه می‌کند
func (uc *SmartInviteUseCase) addExistingUser(
	ctx context.Context, tenantID, userID uuid.UUID, roleIDs []uuid.UUID,
) (*InviteResult, error) {
	// چک عضو نبودن قبلی
	existing, err := uc.members.GetMember(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.IsActive {
		return nil, apperror.ErrUserAlreadyMember
	}

	member, err := uc.members.AddMember(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}

	if uc.roles != nil {
		if err := uc.roles.AssignRoles(ctx, tenantID, member.ID, roleIDs); err != nil {
			return nil, err
		}
	}

	return &InviteResult{Kind: "added", Member: member}, nil
}

// createInvitation برای کاربر جدید (که هنوز در سیستم نیست)
func (uc *SmartInviteUseCase) createInvitation(
	ctx context.Context, tenantID, inviterID uuid.UUID, in SmartInviteInput,
) (*InviteResult, error) {
	// چک invitation تکراری
	if in.Phone != "" {
		exist, _ := uc.invitations.FindActiveByPhone(ctx, tenantID, in.Phone)
		if exist != nil {
			return nil, apperror.New("INVITATION_EXISTS",
				"برای این شماره قبلاً دعوت‌نامه فعال ارسال شده است", 409)
		}
	}
	if in.Email != "" {
		exist, _ := uc.invitations.FindActiveByEmail(ctx, tenantID, in.Email)
		if exist != nil {
			return nil, apperror.New("INVITATION_EXISTS",
				"برای این ایمیل قبلاً دعوت‌نامه فعال ارسال شده است", 409)
		}
	}

	// تولید token امن
	token, err := generateToken(48) // 48 byte → 64 char base64
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	inv, err := uc.invitations.Create(ctx, &domain.CreateInvitationInput{
		TenantID:  tenantID,
		InvitedBy: inviterID,
		Phone:     in.Phone,
		Email:     in.Email,
		FullName:  in.FullName,
		Channel:   in.Channel,
		Token:     token,
		ExpiresAt: time.Now().Add(InvitationExpiry),
		RoleIDs:   in.RoleIDs,
	})
	if err != nil {
		return nil, err
	}

	// ارسال پیام (non-fatal — اگر sender در dev نباشد، invitation ساخته شده)
	if uc.sender != nil {
		go uc.sendInvitation(context.Background(), tenantID, inviterID, inv)
	}

	return &InviteResult{Kind: "invited", Invitation: inv}, nil
}

// sendInvitation در background ارسال می‌شود
func (uc *SmartInviteUseCase) sendInvitation(
	ctx context.Context, tenantID, inviterID uuid.UUID, inv *domain.TenantInvitation,
) {
	link := fmt.Sprintf("%s/accept-invitation/%s", uc.frontendURL, inv.Token)

	tenantName := ""
	inviterName := ""
	if uc.info != nil {
		if name, err := uc.info.GetTenantName(ctx, tenantID); err == nil {
			tenantName = name
		}
		if name, err := uc.info.GetUserName(ctx, inviterID); err == nil {
			inviterName = name
		}
	}

	switch inv.Channel {
	case domain.InvitationChannelSMS:
		_ = uc.sender.SendInvitationSMS(ctx, inv.Phone, link, tenantName, inviterName)
	case domain.InvitationChannelEmail:
		_ = uc.sender.SendInvitationEmail(ctx, inv.Email, link, tenantName, inviterName)
	}
}

// Resend — دعوت پذیرفته‌نشده (حتی منقضی‌شده) با توکن و مهلت ۷ روزه‌ی تازه دوباره ارسال می‌شود؛ پیوند قبلی باطل می‌شود
func (uc *SmartInviteUseCase) Resend(ctx context.Context, tenantID, inviterID, invitationID uuid.UUID) (*domain.TenantInvitation, error) {
	token, err := generateToken(48)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	inv, err := uc.invitations.Renew(ctx, invitationID, tenantID, token, time.Now().Add(InvitationExpiry))
	if err != nil {
		return nil, err
	}
	if uc.sender != nil {
		go uc.sendInvitation(context.Background(), tenantID, inviterID, inv)
	}
	return inv, nil
}

// ── helpers ──────────────────────────────────────────────────────────

func generateToken(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func isUserNotFound(err error) bool {
	if err == nil {
		return false
	}
	var appErr *apperror.AppError
	if errors.As(err, &appErr) {
		return appErr.Code == "USER_NOT_FOUND"
	}
	return false
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// checkSeatAvailable — اگر شرکت به سقف کاربران اشتراک رسیده باشد، خطا برمی‌گرداند.
// limit<=0 یعنی نامحدود (trial یا پلن بدون محدودیت).
func (uc *SmartInviteUseCase) checkSeatAvailable(ctx context.Context, tenantID uuid.UUID) error {
	used, limit, err := uc.members.SeatUsage(ctx, tenantID)
	if err != nil {
		return err
	}
	if limit > 0 && used >= limit {
		return apperror.ErrSeatLimitReached
	}
	return nil
}
