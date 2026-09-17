package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/tenant/domain"
	"github.com/saas-accounting/backend/internal/tenant/usecase"
)

type TenantResponse struct {
	ID         uuid.UUID `json:"id"`
	OwnerID    uuid.UUID `json:"owner_id"`
	Name       string    `json:"name"`
	LegalName  *string   `json:"legal_name"`
	NationalID *string   `json:"national_id"`
	TaxID      *string   `json:"tax_id"`
	LogoURL    *string   `json:"logo_url"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	// راه‌اندازی و نمای UI
	BusinessType          string     `json:"business_type"`
	UIMode                string     `json:"ui_mode"`
	OnboardingCompletedAt *time.Time `json:"onboarding_completed_at"`
}

type TenantSettingsResponse struct {
	BaseCurrencyCode string `json:"base_currency_code"`
	FiscalYearStart  int16  `json:"fiscal_year_start"`
	DateFormat       string `json:"date_format"`
	Language         string `json:"language"`
	Timezone         string `json:"timezone"`
	DecimalPlaces    int16  `json:"decimal_places"`
}

type TenantDetailResponse struct {
	Tenant        *TenantResponse         `json:"tenant"`
	Settings      *TenantSettingsResponse `json:"settings"`
	ActiveFY      *FiscalYearResponse     `json:"active_fiscal_year"`
	ActiveModules []string                `json:"active_modules"`
	IsOwner       bool                    `json:"is_owner"`
}

type TenantListItemResponse struct {
	Tenant        *TenantResponse `json:"tenant"`
	IsOwner       bool            `json:"is_owner"`
	ActiveModules []string        `json:"active_modules"`
}

type FiscalYearResponse struct {
	ID        uuid.UUID  `json:"id"`
	TenantID  uuid.UUID  `json:"tenant_id"`
	Name      string     `json:"name"`
	StartDate time.Time  `json:"start_date"`
	EndDate   time.Time  `json:"end_date"`
	Status    string     `json:"status"`
	ClosedAt  *time.Time `json:"closed_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type MemberResponse struct {
	ID       uuid.UUID `json:"id"`
	TenantID uuid.UUID `json:"tenant_id"`
	UserID   uuid.UUID `json:"user_id"`
	IsOwner  bool      `json:"is_owner"`
	JoinedAt time.Time `json:"joined_at"`
}

// ── Converters ────────────────────────────────────────────────────

func ToTenantResponse(t *domain.Tenant) *TenantResponse {
	return &TenantResponse{
		ID: t.ID, OwnerID: t.OwnerID, Name: t.Name,
		LegalName: t.LegalName, NationalID: t.NationalID, TaxID: t.TaxID,
		LogoURL: t.LogoURL, IsActive: t.IsActive,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
		BusinessType:          t.BusinessType,
		UIMode:                t.UIMode,
		OnboardingCompletedAt: t.OnboardingCompletedAt,
	}
}

func ToSettingsResponse(s *domain.TenantSettings) *TenantSettingsResponse {
	return &TenantSettingsResponse{
		BaseCurrencyCode: s.BaseCurrencyCode, FiscalYearStart: s.FiscalYearStart,
		DateFormat: s.DateFormat, Language: s.Language,
		Timezone: s.Timezone, DecimalPlaces: s.DecimalPlaces,
	}
}

func ToFiscalYearResponse(fy *domain.FiscalYear) *FiscalYearResponse {
	return &FiscalYearResponse{
		ID: fy.ID, TenantID: fy.TenantID, Name: fy.Name,
		StartDate: fy.StartDate, EndDate: fy.EndDate,
		Status: string(fy.Status), ClosedAt: fy.ClosedAt, CreatedAt: fy.CreatedAt,
	}
}

func ToDetailResponse(out *usecase.TenantDetailOutput) *TenantDetailResponse {
	res := &TenantDetailResponse{
		Tenant:        ToTenantResponse(out.Tenant),
		Settings:      ToSettingsResponse(out.Settings),
		ActiveModules: out.ActiveModules,
		IsOwner:       out.IsOwner,
	}
	if res.ActiveModules == nil {
		res.ActiveModules = []string{}
	}
	if out.ActiveFY != nil {
		res.ActiveFY = ToFiscalYearResponse(out.ActiveFY)
	}
	return res
}

func ToListItemResponse(item *domain.TenantListItem) *TenantListItemResponse {
	mods := item.ActiveModules
	if mods == nil {
		mods = []string{}
	}
	return &TenantListItemResponse{
		Tenant:        ToTenantResponse(item.Tenant),
		IsOwner:       item.IsOwner,
		ActiveModules: mods,
	}
}

func ToMemberResponse(m *domain.TenantMember) *MemberResponse {
	return &MemberResponse{
		ID: m.ID, TenantID: m.TenantID, UserID: m.UserID,
		IsOwner: m.IsOwner, JoinedAt: m.JoinedAt,
	}
}

// ── Member with user info ─────────────────────────────────────────

type MemberWithUserResponse struct {
	ID        string  `json:"id"`
	TenantID  string  `json:"tenant_id"`
	UserID    string  `json:"user_id"`
	IsOwner   bool    `json:"is_owner"`
	IsActive  bool    `json:"is_active"`
	JoinedAt  string  `json:"joined_at"`
	FullName  string  `json:"full_name"`
	Phone     string  `json:"phone"`
	Email     *string `json:"email,omitempty"`
	AvatarURL *string `json:"avatar_url,omitempty"`
}

func ToMemberWithUserResponse(m *domain.TenantMemberWithUser) *MemberWithUserResponse {
	return &MemberWithUserResponse{
		ID:        m.ID.String(),
		TenantID:  m.TenantID.String(),
		UserID:    m.UserID.String(),
		IsOwner:   m.IsOwner,
		IsActive:  m.IsActive,
		JoinedAt:  m.JoinedAt.Format("2006-01-02T15:04:05Z"),
		FullName:  m.FullName,
		Phone:     m.Phone,
		Email:     m.Email,
		AvatarURL: m.AvatarURL,
	}
}

// ─── Invitation responses ───────────────────────────────────────────

// InvitationResponse
type InvitationResponse struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   uuid.UUID  `json:"tenant_id"`
	Phone      string     `json:"phone,omitempty"`
	Email      string     `json:"email,omitempty"`
	FullName   string     `json:"full_name,omitempty"`
	Channel    string     `json:"channel"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`

	// ── حفظ‌شده از مخزن ──
	// Token و AcceptPath برای این‌که مالک بتواند لینک دعوت را کپی و دستی ارسال کند
	// (کار می‌کند حتی وقتی SMS/ایمیل واقعی پیکربندی نشده). فرانت‌اند origin خود را
	// جلوی AcceptPath می‌گذارد تا لینک کامل بسازد.
	Token      string     `json:"token,omitempty"`
	AcceptPath string     `json:"accept_path,omitempty"`
}

func ToInvitationResponse(i *domain.TenantInvitation) *InvitationResponse {
	if i == nil {
		return nil
	}
	return &InvitationResponse{
		ID:         i.ID,
		TenantID:   i.TenantID,
		Phone:      i.Phone,
		Email:      i.Email,
		FullName:   i.FullName,
		Channel:    string(i.Channel),
		ExpiresAt:  i.ExpiresAt,
		AcceptedAt: i.AcceptedAt,
		RevokedAt:  i.RevokedAt,
		CreatedAt:  i.CreatedAt,
	}
}

// SmartInviteResponse نتیجه دعوت هوشمند
// kind: "added" (کاربر موجود) یا "invited" (دعوت‌نامه ارسال شد)
type SmartInviteResponse struct {
	Kind       string              `json:"kind"`
	Member     *MemberResponse     `json:"member,omitempty"`
	Invitation *InvitationResponse `json:"invitation,omitempty"`
	Message    string              `json:"message"`
}

func SmartInviteResponseFrom(r *usecase.InviteResult) *SmartInviteResponse {
	if r == nil {
		return nil
	}
	out := &SmartInviteResponse{Kind: r.Kind}
	switch r.Kind {
	case "added":
		out.Member = ToMemberResponse(r.Member)
		out.Message = "کاربر با موفقیت به شرکت اضافه شد"
	case "invited":
		out.Invitation = ToInvitationResponse(r.Invitation)
		channel := "پیامک"
		if r.Invitation != nil && r.Invitation.Channel == domain.InvitationChannelEmail {
			channel = "ایمیل"
		}
		out.Message = "دعوت‌نامه از طریق " + channel + " ارسال شد"
	}
	return out
}
