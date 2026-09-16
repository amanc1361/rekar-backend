package dto

import "time"

// ── Chart of Accounts ────────────────────────────────────────────

type CreateAccountRequest struct {
	ParentID           *string  `json:"parent_id"`
	Code               string   `json:"code"             validate:"required,min=1,max=30"`
	Name               string   `json:"name"             validate:"required,min=1,max=255"`
	Description        string   `json:"description"      validate:"omitempty,max=2000"`
	AccountType        string   `json:"account_type"     validate:"required,oneof=asset liability equity revenue expense contra_asset contra_revenue memo"`
	Nature             string   `json:"nature"           validate:"omitempty,oneof=debit credit"`
	IsPostable         bool     `json:"is_postable"`
	RequiredDimensions []string `json:"required_dimensions"`
	AllowedDimensions  []string `json:"allowed_dimensions"`
	CurrencyCode       string   `json:"currency_code"    validate:"omitempty,len=3"`
}

type UpdateAccountRequest struct {
	Name               string   `json:"name"             validate:"omitempty,min=1,max=255"`
	Description        string   `json:"description"      validate:"omitempty,max=2000"`
	IsActive           bool     `json:"is_active"`
	RequiredDimensions []string `json:"required_dimensions"`
	AllowedDimensions  []string `json:"allowed_dimensions"`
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
	AccountID    string                   `json:"account_id"     validate:"required,uuid"`
	Description  string                   `json:"description"    validate:"omitempty,max=500"`
	Debit        string                   `json:"debit"          validate:"required"` // decimal as string
	Credit       string                   `json:"credit"         validate:"required"`
	CurrencyCode string                   `json:"currency_code"  validate:"omitempty,len=3"`
	FCAmount     string                   `json:"fc_amount"      validate:"omitempty"`
	ExchangeRate string                   `json:"exchange_rate"  validate:"omitempty"`
	Dimensions   []CreateLineDimensionDTO `json:"dimensions"`
}

type CreateLineDimensionDTO struct {
	DimensionTypeID string `json:"dimension_type_id" validate:"required,uuid"`
	FloatingSubID   string `json:"floating_sub_id"   validate:"required,uuid"`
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
	AccountCode       string                 `json:"account_code"      validate:"required"`
	Side              string                 `json:"side"              validate:"required,oneof=debit credit"`
	AmountExpr        string                 `json:"amount_expr"       validate:"required"`
	DescriptionExpr   string                 `json:"description_expr"`
	DimensionDefaults []TemplateDimensionDTO `json:"dimension_defaults"`
}

type TemplateDimensionDTO struct {
	DimensionTypeCode string `json:"dimension_type_code" validate:"required"`
	FloatingSubCode   string `json:"floating_sub_code"`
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
	FiscalYearID  string `json:"fiscal_year_id" validate:"required,uuid"`
	FromDate      string `json:"from_date"      validate:"required"`
	ToDate        string `json:"to_date"        validate:"required"`
	Period        string `json:"period"         validate:"required,oneof=daily weekly monthly"`
	Description   string `json:"description"    validate:"required,min=2,max=500"`
	OnlyAccountID string `json:"only_account_id" validate:"omitempty,uuid"`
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
