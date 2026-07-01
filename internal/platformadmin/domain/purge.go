package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// PurgeDomainInfo — یک بخش قابل حذف برای نمایش در UI.
type PurgeDomainInfo struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// PurgeableDomains — بخش‌های قابل ارائه در UI برای حذف انتخابی.
func PurgeableDomains() []PurgeDomainInfo {
	return []PurgeDomainInfo{
		{Code: "accounting", Name: "حسابداری (اسناد، مانده‌ها)"},
		{Code: "inventory", Name: "انبار (اسناد، موجودی)"},
		{Code: "sales", Name: "فروش (فاکتورها، دریافت‌ها)"},
		{Code: "purchases", Name: "خرید (فاکتورها، پرداخت‌ها)"},
		{Code: "treasury", Name: "خزانه‌داری (چک، بانک، صندوق)"},
		{Code: "pos", Name: "صندوق فروشگاهی (POS)"},
		{Code: "manufacturing", Name: "تولید (BOM، سفارش تولید)"},
		{Code: "payroll", Name: "حقوق و دستمزد"},
		{Code: "fixed_assets", Name: "دارایی ثابت"},
		{Code: "moadian", Name: "سامانه مودیان"},
	}
}

// FiscalYearItem — سال مالی یک شرکت به‌همراه تعداد اسناد (برای انتخاب در UI حذف).
type FiscalYearItem struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	StartDate  time.Time `json:"start_date"`
	EndDate    time.Time `json:"end_date"`
	Status     string    `json:"status"`
	EntryCount int64     `json:"entry_count"`
}

// PurgeResult — نتیجه‌ی حذف قطعی.
type PurgeResult struct {
	FullReset bool             `json:"full_reset"`
	TotalRows int64            `json:"total_rows"`
	ByTable   map[string]int64 `json:"by_table"`
}

// PurgeRepository — حذف قطعی داده‌های یک شرکت.
type PurgeRepository interface {
	ListFiscalYears(ctx context.Context, tenantID uuid.UUID) ([]FiscalYearItem, error)
	Purge(ctx context.Context, tenantID uuid.UUID, fiscalYearID *uuid.UUID, domains []string, fullReset bool) (*PurgeResult, error)
}
