package domain

import (
	"time"

	"github.com/google/uuid"
)

// EntryTemplate قالب سند آماده
//
// مثال — قالب «پرداخت اجاره ماهانه»:
//   variables: [{"key":"amount","label":"مبلغ","type":"number"},
//               {"key":"month","label":"ماه","type":"text"}]
//   template_data: [
//     {"account_code":"5121","side":"debit","amount":"{amount}",
//      "description":"اجاره {month}"},
//     {"account_code":"1011","side":"credit","amount":"{amount}",
//      "description":"اجاره {month}"}
//   ]
//
// استفاده: کاربر مقادیر variables را وارد می‌کند، قالب expand می‌شود به سند draft
type EntryTemplate struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Name         string
	Description  string
	IsActive     bool
	TemplateData []TemplateLine     // ساختار ردیف‌ها
	Variables    []TemplateVariable // ورودی‌های قابل تنظیم
	CreatedAt    time.Time
	CreatedBy    uuid.UUID
	UpdatedAt    time.Time
}

// TemplateLine یک ردیف در قالب
//
// AmountExpr می‌تواند:
//   - عدد ثابت: "1000000"
//   - متغیر: "{amount}"
//   - فرمول ساده: "{amount} * 0.09"  (فعلاً فقط عدد ثابت یا متغیر مستقیم)
type TemplateLine struct {
	AccountCode      string                  // کد سرفصل
	Side             string                  // 'debit' | 'credit'
	AmountExpr       string                  // عبارت مبلغ — می‌تواند {variable} باشد
	DescriptionExpr  string                  // می‌تواند {variable} داشته باشد
	DimensionDefaults []TemplateDimension     // تفصیلی‌های پیش‌فرض
}

// TemplateDimension تفصیلی پیش‌فرض در قالب
type TemplateDimension struct {
	DimensionTypeCode string // 'customer'، 'cost_center'
	FloatingSubCode   string // اختیاری — اگر خالی، باید هنگام استفاده انتخاب شود
}

// TemplateVariable ورودی قالب
type TemplateVariable struct {
	Key      string // 'amount'
	Label    string // 'مبلغ'
	Type     string // 'number' | 'text' | 'date'
	Required bool
	Default  string
}

// CreateTemplateInput
type CreateTemplateInput struct {
	TenantID     uuid.UUID
	Name         string
	Description  string
	TemplateData []TemplateLine
	Variables    []TemplateVariable
}

// ExpandTemplateInput ورودی expand قالب
type ExpandTemplateInput struct {
	TemplateID     uuid.UUID
	FiscalYearID   uuid.UUID
	EntryDate      time.Time
	Description    string             // اگر خالی، از قالب
	VariableValues map[string]string  // مقادیر متغیرها
}
