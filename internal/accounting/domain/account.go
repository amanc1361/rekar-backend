package domain

import (
	"time"

	"github.com/google/uuid"
)

// AccountType نوع حساب — تعیین می‌کند در کدام صورت مالی نمایش یابد
type AccountType string

const (
	AccountTypeAsset         AccountType = "asset"
	AccountTypeLiability     AccountType = "liability"
	AccountTypeEquity        AccountType = "equity"
	AccountTypeRevenue       AccountType = "revenue"
	AccountTypeExpense       AccountType = "expense"
	AccountTypeContraAsset   AccountType = "contra_asset"
	AccountTypeContraRevenue AccountType = "contra_revenue"
	AccountTypeControl       AccountType = "control"    // گروه ۸ — حساب‌های کنترلی
	AccountTypeMemorandum    AccountType = "memorandum" // گروه ۹ — حساب‌های انتظامی، خارج از صورت‌های مالی
)

// AccountNature ماهیت طبیعی حساب
type AccountNature string

const (
	NatureDebit  AccountNature = "debit"
	NatureCredit AccountNature = "credit"
)

// IsBalanceSheet آیا این نوع حساب در ترازنامه است (دائمی)
func (t AccountType) IsBalanceSheet() bool {
	switch t {
	case AccountTypeAsset, AccountTypeLiability, AccountTypeEquity, AccountTypeContraAsset:
		return true
	}
	return false
}

// IsIncomeStatement آیا این نوع حساب در سود و زیان است (موقت، در پایان سال بسته می‌شود).
// صریح است، نه «هر چیزی که ترازنامه‌ای نیست»: حساب‌های کنترلی و انتظامی
// نه ترازنامه‌ای‌اند نه سود و زیانی، و نباید به سود و زیان بسته شوند.
func (t AccountType) IsIncomeStatement() bool {
	switch t {
	case AccountTypeRevenue, AccountTypeExpense, AccountTypeContraRevenue:
		return true
	}
	return false
}

// IsCarriedForward آیا مانده‌ی این نوع حساب در پایان سال به سال بعد منتقل
// می‌شود (سند اختتامیه و افتتاحیه). ترازنامه‌ای‌ها به‌علاوه‌ی کنترلی و
// انتظامی — دو گروه اخیر مثل سپیدار با مانده به سال بعد می‌روند.
func (t AccountType) IsCarriedForward() bool {
	return t.IsBalanceSheet() || t == AccountTypeControl || t == AccountTypeMemorandum
}

// LedgerAccount سرفصل حسابداری — ساختار درختی نامحدود
type LedgerAccount struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	ParentID           *uuid.UUID
	Code               string
	Name               string
	Description        string
	AccountType        AccountType
	Nature             AccountNature
	Level              int
	Path               string
	IsPostable         bool
	IsSystem           bool
	IsActive           bool
	IsCash             bool   // نقد یا معادل نقد (برای صورت جریان وجوه نقد)
	CashFlowCategory   string // operating | investing | financing | none
	RequiredDimensions []string
	AllowedDimensions  []string
	CurrencyCode       string
	Metadata           map[string]any
	CreatedAt          time.Time
	UpdatedAt          time.Time
	// Atr — فقط سطح کل: ۱ بدون ماهیت، ۲ مانده بدهکار، ۳ مانده بستانکار
	Atr *int16
	// Rsv — کنترلی و پنهان: ساخته‌ی برنامه. ویرایش/حذف با تأیید صریح.
	Rsv bool
}

// CanBeChildOf آیا این حساب می‌تواند فرزند parent باشد
func (a *LedgerAccount) CanBeChildOf(parent *LedgerAccount) bool {
	if parent == nil {
		return a.Level == 0
	}
	if a.AccountType == parent.AccountType {
		return true
	}
	if parent.AccountType == AccountTypeAsset && a.AccountType == AccountTypeContraAsset {
		return true
	}
	if parent.AccountType == AccountTypeRevenue && a.AccountType == AccountTypeContraRevenue {
		return true
	}
	return false
}

// CreateAccountInput ورودی ایجاد سرفصل
type CreateAccountInput struct {
	TenantID           uuid.UUID
	ParentID           *uuid.UUID
	Code               string
	Name               string
	Description        string
	AccountType        AccountType
	Nature             AccountNature
	IsPostable         bool
	IsSystem           bool
	RequiredDimensions []string
	AllowedDimensions  []string
	CurrencyCode       string
	Atr                *int16  // الزامی برای کل
	Rsv                bool    // ساخته‌ی برنامه
	TafsiliTypes       []int16 // انواع تفصیلی مجاز — فقط معین
}

// UpdateAccountInput
type UpdateAccountInput struct {
	Name               string
	Description        string
	IsActive           bool
	RequiredDimensions []string
	AllowedDimensions  []string
	Atr                *int16 // فقط کل
	// ConfirmReserved — کاربر هشدار ویرایش سرفصل رزرو را دیده و تأیید کرده
	ConfirmReserved bool
}
