package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/tenant/domain"
	"github.com/saas-accounting/backend/internal/tenant/usecase"
)

type TenantResponse struct {
	ID         uuid.UUID               `json:"id"`
	OwnerID    uuid.UUID               `json:"owner_id"`
	Name       string                  `json:"name"`
	LegalName  *string                 `json:"legal_name,omitempty"`
	NationalID *string                 `json:"national_id,omitempty"`
	TaxID      *string                 `json:"tax_id,omitempty"`
	LogoURL    *string                 `json:"logo_url,omitempty"`
	IsActive   bool                    `json:"is_active"`
	Settings   *TenantSettingsResponse `json:"settings,omitempty"`
	CreatedAt  time.Time               `json:"created_at"`
	UpdatedAt  time.Time               `json:"updated_at"`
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
	ActiveFY      *FiscalYearResponse     `json:"active_fiscal_year,omitempty"`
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
	Name      string     `json:"name"`
	StartDate time.Time  `json:"start_date"`
	EndDate   time.Time  `json:"end_date"`
	Status    string     `json:"status"`
	ClosedAt  *time.Time `json:"closed_at,omitempty"`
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
		ID: t.ID, OwnerID: t.OwnerID, Name: t.Name, LegalName: t.LegalName,
		NationalID: t.NationalID, TaxID: t.TaxID,
		LogoURL: t.LogoURL, IsActive: t.IsActive, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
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
		ID: fy.ID, Name: fy.Name, StartDate: fy.StartDate, EndDate: fy.EndDate,
		Status: string(fy.Status), ClosedAt: fy.ClosedAt, CreatedAt: fy.CreatedAt,
	}
}

func ToDetailResponse(out *usecase.TenantDetailOutput) *TenantDetailResponse {
	mods := out.ActiveModules
	if mods == nil {
		mods = []string{}
	}
	res := &TenantDetailResponse{
		Tenant:        ToTenantResponse(out.Tenant),
		Settings:      ToSettingsResponse(out.Settings),
		ActiveModules: mods,
		IsOwner:       out.IsOwner,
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
