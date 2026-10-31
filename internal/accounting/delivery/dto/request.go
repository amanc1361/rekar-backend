package dto

import "time"

// ── Chart of Accounts ────────────────────────────────────────────

// CreateAccountRequest — تعریف کل (زیر گروه) یا معین (زیر کل).
// نوع حساب و ماهیت داخلی از والد استنتاج می‌شوند.
type CreateAccountRequest struct {
	ParentID       *string `json:"parent_id"        validate:"required"`
	Code           string  `json:"code"             validate:"omitempty,numeric,min=3,max=5"` // خالی = خودکار
	Name           string  `json:"name"             validate:"required,min=1,max=255"`
	Description    string  `json:"description"      validate:"omitempty,max=2000"`
	Atr            *int16  `json:"atr"              validate:"omitempty,min=1,max=3"` // الزامی برای کل
	TafsiliTypeIDs []int16 `json:"tafsili_type_ids"`                                  // فقط معین
}

type UpdateAccountRequest struct {
	Name               string   `json:"name"             validate:"omitempty,min=1,max=255"`
	Description        string   `json:"description"      validate:"omitempty,max=2000"`
	IsActive           bool     `json:"is_active"`
	RequiredDimensions []string `json:"required_dimensions"`
	AllowedDimensions  []string `json:"allowed_dimensions"`
	Atr                *int16   `json:"atr"              validate:"omitempty,min=1,max=3"` // فقط کل
	ConfirmReserved    bool     `json:"confirm_reserved"`                                  // تأیید ویرایش سرفصل رزرو
}

// ── Floating Subs ────────────────────────────────────────────────

type CreateFloatingSubRequest struct {
	DimensionTypeID string         `json:"dimension_type_id" validate:"required,uuid"`
	Code            string         `json:"code"              validate:"omitempty,max=50"`
	Name            string         `json:"name"              validate:"required,min=1,max=255"`
	Description     string         `json:"description"       validate:"omitempty,max=2000"`
	Metadata        map[string]any `json:"metadata"`
}

type UpdateFloatingSubRequest struct {
	Name        string         `json:"name"        validate:"omitempty,min=1,max=255"`
	Description string         `json:"description" validate:"omitempty,max=2000"`
	IsActive    bool           `json:"is_active"`
	Metadata    map[string]any `json:"metadata"`
}

// ── Dimension Types ─────────────────────────────────────────────

type CreateDimensionTypeRequest struct {
	Code      string `json:"code"      validate:"required,min=1,max=30"`
	Name      string `json:"name"      validate:"required,min=1,max=100"`
	SortOrder int    `json:"sort_order"`
}

// ── Journal Entries ─────────────────────────────────────────────

type CreateJournalRequest struct {
	FiscalYearID    string                 `json:"fiscal_year_id"   validate:"required,uuid"`
	EntryDate       string                 `json:"entry_date"       validate:"required"` // ISO YYYY-MM-DD
	Description     string                 `json:"description"      validate:"required,min=2,max=500"`
	ReferenceNumber string                 `json:"reference_number" validate:"omitempty,max=50"`
	Source          string                 `json:"source"           validate:"omitempty,oneof=manual auto aggregated copy reversal"`
	SourceRef       *string                `json:"source_ref"`
	Lines           []CreateJournalLineDTO `json:"lines"            validate:"required,min=2,dive"`
}

type CreateJournalLineDTO struct {
	AccountID    string `json:"account_id"     validate:"required,uuid"`
	Description  string `json:"description"    validate:"omitempty,max=500"`
	Debit        string `json:"debit"          validate:"required"` // decimal as string
	Credit       string `json:"credit"         validate:"required"`
	CurrencyCode string `json:"currency_code"  validate:"omitempty,len=3"`
	FCAmount     string `json:"fc_amount"      validate:"omitempty"`
	ExchangeRate string `json:"exchange_rate"  validate:"omitempty"`
	// تفصیلی‌ها — اختیاری، بیش از یکی مجاز
	TafsiliIDs []string `json:"tafsili_ids"   validate:"omitempty,max=10,dive,uuid"`
}

type VoidJournalRequest struct {
	Reason string `json:"reason" validate:"required,min=2,max=500"`
}

// ── Fiscal Year ──────────────────────────────────────────────────

type CreateFiscalYearRequest struct {
	Name      string `json:"name"       validate:"required,min=1,max=50"`
	StartDate string `json:"start_date" validate:"required"`
	EndDate   string `json:"end_date"   validate:"required"`

	// ── حفظ‌شده از مخزن ──
	Description string `json:"description" validate:"omitempty,max=500"`
}

// ── Helpers ───────────────────────────────────────────────────────

func ParseDate(s string) (time.Time, error) {
	return time.Parse("2006-01-02", s)
}

// ── Phase 2 — Copy / Reverse ─────────────────────────────────────

type CopyJournalRequest struct {
	TargetFiscalYearID string `json:"target_fiscal_year_id" validate:"required,uuid"`
	NewEntryDate       string `json:"new_entry_date"        validate:"required"`
	NewDescription     string `json:"new_description"       validate:"omitempty,max=500"`
	CopyReference      bool   `json:"copy_reference"`
}

type ReverseJournalRequest struct {
	ReversalDate string `json:"reversal_date" validate:"required"`
	Reason       string `json:"reason"        validate:"required,min=2,max=500"`
}

// ── Phase 2 — Templates ──────────────────────────────────────────

type TemplateLineDTO struct {
	AccountCode     string   `json:"account_code"      validate:"required"`
	Side            string   `json:"side"              validate:"required,oneof=debit credit"`
	AmountExpr      string   `json:"amount_expr"       validate:"required"`
	DescriptionExpr string   `json:"description_expr"`
	TafsiliCodes    []string `json:"tafsili_codes" validate:"omitempty,dive,len=7,numeric"`
}

type TemplateVariableDTO struct {
	Key      string `json:"key"      validate:"required"`
	Label    string `json:"label"    validate:"required"`
	Type     string `json:"type"     validate:"required,oneof=number text date"`
	Required bool   `json:"required"`
	Default  string `json:"default"`
}

type CreateTemplateRequest struct {
	Name         string                `json:"name"          validate:"required,min=1,max=255"`
	Description  string                `json:"description"   validate:"omitempty,max=2000"`
	TemplateData []TemplateLineDTO     `json:"template_data" validate:"required,min=2,dive"`
	Variables    []TemplateVariableDTO `json:"variables"`
}

type ExpandTemplateRequest struct {
	FiscalYearID   string            `json:"fiscal_year_id" validate:"required,uuid"`
	EntryDate      string            `json:"entry_date"     validate:"required"`
	Description    string            `json:"description"    validate:"omitempty,max=500"`
	VariableValues map[string]string `json:"variable_values"`
}

// ── Phase 2 — Recurring ──────────────────────────────────────────

type CreateRecurringRequest struct {
	TemplateID     string            `json:"template_id"     validate:"required,uuid"`
	Name           string            `json:"name"            validate:"required,min=1,max=255"`
	Frequency      string            `json:"frequency"       validate:"required,oneof=daily weekly monthly yearly"`
	DayOfMonth     *int              `json:"day_of_month"`
	DayOfWeek      *int              `json:"day_of_week"`
	StartDate      string            `json:"start_date"      validate:"required"`
	EndDate        string            `json:"end_date"`
	VariableValues map[string]string `json:"variable_values"`
}

// ── Phase 2 — Aggregation ────────────────────────────────────────

type AggregateRequest struct {
	Status       string `json:"status" validate:"omitempty,oneof=draft temp final"`
	FiscalYearID string `json:"fiscal_year_id" validate:"required,uuid"`
	// یکی از سه حالت: بازه‌ی تاریخ، بازه‌ی شماره، یا فهرست دلخواه
	FromDate      string   `json:"from_date"`
	ToDate        string   `json:"to_date"`
	FromNumber    *int     `json:"from_number"`
	ToNumber      *int     `json:"to_number"`
	EntryIDs      []string `json:"entry_ids"`
	Period        string   `json:"period"         validate:"required,oneof=daily weekly monthly"`
	Description   string   `json:"description"    validate:"required,min=2,max=500"`
	OnlyAccountID string   `json:"only_account_id" validate:"omitempty,uuid"`
}

// ════════════════════════════════════════════════════════════
// Phase 3 — Reports
// ════════════════════════════════════════════════════════════

type ReportFilterRequest struct {
	FiscalYearID    string `json:"fiscal_year_id" validate:"required,uuid"`
	FromDate        string `json:"from_date"`
	ToDate          string `json:"to_date"`
	IncludeNonFinal bool   `json:"include_non_final"`
}
