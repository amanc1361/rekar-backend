package dto

import "github.com/google/uuid"

type CreateTenantRequest struct {
	Name             string `json:"name"               validate:"required,min=2,max=200"`
	LegalName        string `json:"legal_name"         validate:"omitempty,max=200"`
	NationalID       string `json:"national_id"        validate:"omitempty,max=20"`
	TaxID            string `json:"tax_id"             validate:"omitempty,max=20"`
	BaseCurrencyCode string `json:"base_currency_code" validate:"required,len=3"`
	FiscalYearStart  int16  `json:"fiscal_year_start"  validate:"required,min=1,max=12"`
	DateFormat       string `json:"date_format"        validate:"required,oneof=jalali gregorian"`
	Language         string `json:"language"           validate:"required,oneof=fa en"`
	Timezone         string `json:"timezone"           validate:"required"`
}

type UpdateTenantRequest struct {
	Name       *string `json:"name"        validate:"omitempty,min=2,max=200"`
	LegalName  *string `json:"legal_name"  validate:"omitempty,max=200"`
	NationalID *string `json:"national_id" validate:"omitempty,max=20"`
	TaxID      *string `json:"tax_id"      validate:"omitempty,max=20"`
	LogoURL    *string `json:"logo_url"    validate:"omitempty"`
}

type UpdateSettingsRequest struct {
	BaseCurrencyCode *string `json:"base_currency_code" validate:"omitempty,len=3"`
	FiscalYearStart  *int16  `json:"fiscal_year_start"  validate:"omitempty,min=1,max=12"`
	DateFormat       *string `json:"date_format"        validate:"omitempty,oneof=jalali gregorian"`
	Language         *string `json:"language"           validate:"omitempty,oneof=fa en"`
	Timezone         *string `json:"timezone"           validate:"omitempty"`
	DecimalPlaces    *int16  `json:"decimal_places"     validate:"omitempty,min=0,max=4"`
}

type CreateFiscalYearRequest struct {
	Name      string `json:"name"       validate:"required,min=2,max=100"`
	StartDate string `json:"start_date" validate:"required"`
	EndDate   string `json:"end_date"   validate:"required"`
}

// InviteUserRequest — می‌توان عضو را با phone یا email دعوت کرد
// حداقل یکی از این دو باید باشد
type InviteUserRequest struct {
	Phone    string `json:"phone,omitempty"    validate:"omitempty,iran_mobile"`
	Email    string `json:"email,omitempty"    validate:"omitempty,email"`
	FullName string `json:"full_name,omitempty" validate:"omitempty,max=150"`
	// Channel روش ارسال دعوت‌نامه — برای کاربر جدید: 'sms' یا 'email'
	// اگر خالی باشد، خودکار حدس زده می‌شود (sms اگر phone موجود، email اگر email موجود)
	Channel string `json:"channel,omitempty" validate:"omitempty,oneof=sms email"`
	// RoleIDs — نقش(های) کاربر؛ اجباری
	RoleIDs []uuid.UUID `json:"role_ids" validate:"required,min=1"`
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// CreateMemberRequest — ساخت مستقیم کاربر با رمز عبور توسط مالک شرکت
type CreateMemberRequest struct {
	Phone    string `json:"phone,omitempty"     validate:"omitempty,iran_mobile"`
	Email    string `json:"email,omitempty"     validate:"omitempty,email"`
	FullName string `json:"full_name"           validate:"required,max=150"`
	Password string `json:"password"            validate:"required,min=8,max=128"`
	// RoleIDs — نقش(های) کاربر؛ اجباری
	RoleIDs []uuid.UUID `json:"role_ids" validate:"required,min=1"`
}
