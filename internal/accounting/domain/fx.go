package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// FxRevaluationStatus وضعیت تجدید ارزیابی
type FxRevaluationStatus string

const (
	FxRevalPending   FxRevaluationStatus = "pending"
	FxRevalExecuted  FxRevaluationStatus = "executed"
	FxRevalCancelled FxRevaluationStatus = "cancelled"
)

// FxRevaluation — یک رویداد تجدید ارزیابی
type FxRevaluation struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	FiscalYearID     uuid.UUID
	RevaluationDate  time.Time
	RatesSnapshot    map[string]decimal.Decimal // {"USD": 850000, "EUR": 920000}
	TotalGain        decimal.Decimal
	TotalLoss        decimal.Decimal
	NetAmount        decimal.Decimal // gain - loss
	JournalEntryID   *uuid.UUID
	Status           FxRevaluationStatus
	Notes            string
	CreatedAt        time.Time
	CreatedBy        *uuid.UUID
	ExecutedAt       *time.Time
	ExecutedBy       *uuid.UUID
	Lines            []*FxRevaluationLine // برای نمایش
}

// FxRevaluationLine — جزئیات یک حساب در تجدید ارزیابی
type FxRevaluationLine struct {
	ID              uuid.UUID
	RevaluationID   uuid.UUID
	TenantID        uuid.UUID
	AccountID       uuid.UUID
	AccountCode     string // computed
	AccountName     string // computed
	CurrencyCode    string
	FCBalance       decimal.Decimal // مانده به ارز خارجی
	OldIRRBalance   decimal.Decimal // معادل ریالی فعلی
	NewRate         decimal.Decimal // نرخ جدید
	NewIRRBalance   decimal.Decimal // معادل ریالی جدید
	Difference      decimal.Decimal // مثبت = سود، منفی = زیان
}

// CreateFxRevaluationInput
type CreateFxRevaluationInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	RevaluationDate time.Time
	// نرخ‌های جدید برای هر ارز
	Rates           map[string]decimal.Decimal
	Notes           string
	CreatedBy       uuid.UUID
}

// FxSettings — تنظیمات حسابداری ارزی tenant
type FxSettings struct {
	BaseCurrency       string     // معمولاً IRR
	FxGainAccountID    *uuid.UUID // حساب سود تسعیر
	FxLossAccountID    *uuid.UUID // حساب زیان تسعیر
	RateSource         string     // manual | cbi | tgju
}

// CurrencyBalance — مانده یک حساب در یک ارز
type CurrencyBalance struct {
	AccountID     uuid.UUID
	AccountCode   string
	AccountName   string
	CurrencyCode  string
	FCBalance     decimal.Decimal // مانده به ارز خارجی
	IRRBalance    decimal.Decimal // معادل ریالی بر مبنای نرخ‌های ثبت‌شده
	AvgRate       decimal.Decimal // نرخ متوسط استفاده‌شده (IRR / FC)
}
