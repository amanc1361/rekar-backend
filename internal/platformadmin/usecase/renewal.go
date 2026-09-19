package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── تمدید خودکار اشتراک ───────────────────────────────────────────
//
// اشتراکی که auto_renew دارد و نزدیک انقضاست، خودکار تمدید می‌شود.
//
// نکته‌ی مهم: این کار پرداخت نمی‌گیرد. در ایران ذخیره‌ی اطلاعات کارت و
// برداشت خودکار مرسوم و ساده نیست، پس «تمدید خودکار» اینجا یعنی:
// تمدید مهلت + ثبت بدهی. مدیر پلتفرم فهرست تمدیدشده‌ها را می‌بیند و
// پیگیری می‌کند. جایگزین این، قطع ناگهانی سرویس مشتری وفادار است که
// هزینه‌اش بیشتر از چند روز تأخیر در وصول است.

type RenewalRepo interface {
	UnpaidRenewals(ctx context.Context) ([]UnpaidRenewal, error)
	MarkRenewalPaid(ctx context.Context, subscriptionID uuid.UUID) error
	// DueForRenewal — اشتراک‌هایی که auto_renew دارند و تا N روز دیگر
	// منقضی می‌شوند
	DueForRenewal(ctx context.Context, withinDays int) ([]RenewalCandidate, error)
	ExtendSubscription(ctx context.Context, id uuid.UUID, months int, price decimal.Decimal) error
}

type RenewalCandidate struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	ModuleCode  string
	BillingType string
	ExpiresAt   time.Time
}

type RenewalUseCase struct {
	repo    RenewalRepo
	billing *BillingUseCase
	log     *slog.Logger
}

func NewRenewalUseCase(r RenewalRepo, b *BillingUseCase, log *slog.Logger) *RenewalUseCase {
	return &RenewalUseCase{repo: r, billing: b, log: log}
}

// RunOnce — یک دور بررسی و تمدید.
// خطای یک اشتراک، بقیه را متوقف نمی‌کند: هر کدام مستقل پردازش می‌شود
// تا یک داده‌ی خراب کل تمدیدها را قفل نکند.
func (uc *RenewalUseCase) RunOnce(ctx context.Context) (renewed, failed int) {
	cands, err := uc.repo.DueForRenewal(ctx, 1)
	if err != nil {
		uc.log.Error("renewal: خواندن فهرست ناموفق", "err", err)
		return 0, 0
	}
	if len(cands) == 0 {
		return 0, 0
	}

	// قیمت روز محاسبه می‌شود، نه قیمت خرید قبلی: اگر تعرفه عوض شده،
	// تمدید با نرخ جدید است.
	mods, periods, err := uc.billing.Catalog(ctx)
	if err != nil {
		uc.log.Error("renewal: خواندن کاتالوگ ناموفق", "err", err)
		return 0, 0
	}
	priceOf := map[string]decimal.Decimal{}
	for _, m := range mods {
		priceOf[m.ModuleCode] = m.MonthlyPrice
	}
	periodOf := map[string]*BillingPeriodInfo{}
	for _, p := range periods {
		periodOf[p.Code] = &BillingPeriodInfo{Months: p.Months, Factor: p.PriceFactor}
	}

	for _, c := range cands {
		p := periodOf[c.BillingType]
		if p == nil {
			// دوره‌ی نامعتبر (مثلاً lifetime که تمدید ندارد) — رد شو
			continue
		}
		price := priceOf[c.ModuleCode].Mul(p.Factor).Round(0)
		if err := uc.repo.ExtendSubscription(ctx, c.ID, p.Months, price); err != nil {
			uc.log.Error("renewal: تمدید ناموفق",
				"tenant", c.TenantID, "module", c.ModuleCode, "err", err)
			failed++
			continue
		}
		uc.log.Info("renewal: تمدید شد",
			"tenant", c.TenantID, "module", c.ModuleCode, "months", p.Months, "price", price.String())
		renewed++
	}
	return renewed, failed
}

type BillingPeriodInfo struct {
	Months int
	Factor decimal.Decimal
}


// UnpaidRenewal — تمدید خودکاری که هنوز وصول نشده
type UnpaidRenewal struct {
	SubscriptionID uuid.UUID
	TenantID       uuid.UUID
	TenantName     string
	TenantPhone    string
	ModuleCode     string
	ModuleName     string
	BillingType    string
	ExpiresAt      time.Time
	Amount         decimal.Decimal
	Note           string
}


// ListUnpaid — فهرست تمدیدهای وصول‌نشده برای پیگیری مدیر
func (uc *RenewalUseCase) ListUnpaid(ctx context.Context) ([]UnpaidRenewal, error) {
	return uc.repo.UnpaidRenewals(ctx)
}

// MarkPaid — ثبت وصول دستی
func (uc *RenewalUseCase) MarkPaid(ctx context.Context, subscriptionID uuid.UUID) error {
	return uc.repo.MarkRenewalPaid(ctx, subscriptionID)
}

// ── آمار ماژولی پیشخوان ───────────────────────────────────────────

type ModuleAdoption struct {
	Code        string
	Name        string
	TenantCount int
}

type ModuleStatsData struct {
	// MRR — درآمد ماهانه‌ی تکرارشونده (دائمی‌ها شمرده نمی‌شوند)
	MRR           int64
	PayingTenants int
	TrialTenants  int
	ExpiringSoon  int
	TopModules    []ModuleAdoption
}
