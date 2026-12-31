package usecase

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	padomain "github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ── خرید آنلاین ماژول ─────────────────────────────────────────────
//
// جریان: مشتری سبد می‌بندد → قیمت از همان موتور پنل ادمین محاسبه
// می‌شود → پرداخت با سبد ذخیره‌شده ساخته می‌شود → کاربر به درگاه
// می‌رود → پس از تأیید، ماژول‌های همان سبد فعال می‌شوند.
//
// سبد در خود پرداخت ذخیره می‌شود تا فعال‌سازی پس از بازگشت از درگاه
// به داده‌ی کلاینت وابسته نباشد — کلاینت می‌تواند دستکاری شده باشد.

// BillingProvider — همان usecase قیمت‌گذاری پنل ادمین.
// استفاده‌ی مشترک تضمین می‌کند قیمت مشتری و قیمت پشتیبان یکی باشد.
type BillingProvider interface {
	QuoteForTenant(ctx context.Context, tenantID uuid.UUID, req padomain.QuoteRequest) (*padomain.Quote, error)
	NotifyGrant(tenantID *uuid.UUID)
}

// ModulePurchaseUseCase — خرید ماژول توسط مستأجر
type ModulePurchaseUseCase struct {
	billing  BillingProvider
	payments ModulePaymentRepo
}

type ModulePaymentRepo interface {
	CreateModulePayment(ctx context.Context, p *ModulePaymentInput) (uuid.UUID, error)
	GetModuleCart(ctx context.Context, tenantID, paymentID uuid.UUID) (*ModuleCartData, error)
	CompleteModulePayment(ctx context.Context, tenantID, paymentID uuid.UUID, refID string) error
}

type ModulePaymentInput struct {
	TenantID     uuid.UUID
	AmountIRR    int64
	ModuleCodes  []string
	BillingType  string
	PeriodMonths int
	Gateway      string
	InitiatedBy  uuid.UUID
	Grants       []ModuleGrant
}

type ModuleGrant = padomain.ModuleGrant

type ModuleCartData struct {
	ModuleCodes  []string
	Gateway      string
	BillingType  string
	PeriodMonths int
	AmountIRR    int64
	Status       string
	Grants       []ModuleGrant
}

func NewModulePurchaseUseCase(b BillingProvider, p ModulePaymentRepo) *ModulePurchaseUseCase {
	return &ModulePurchaseUseCase{billing: b, payments: p}
}

// Quote — پیش‌نمایش قیمت سبد برای مشتری (بدون ساخت پرداخت)
func (uc *ModulePurchaseUseCase) Quote(
	ctx context.Context, tenantID uuid.UUID, codes []string, periodCode string,
) (*padomain.Quote, error) {
	if len(codes) == 0 {
		return nil, apperror.New("EMPTY_CART", "برای خرید، حداقل یک ماژول انتخاب کنید", 400)
	}
	return uc.billing.QuoteForTenant(ctx, tenantID, padomain.QuoteRequest{ModuleCodes: codes, PeriodCode: periodCode})
}

// InitiatePurchase — ساخت پرداخت و آماده‌سازی برای درگاه.
// مبلغ سمت سرور دوباره محاسبه می‌شود؛ هر مبلغی که کلاینت بفرستد
// نادیده گرفته می‌شود.
func (uc *ModulePurchaseUseCase) InitiatePurchase(
	ctx context.Context, tenantID, userID uuid.UUID,
	codes []string, periodCode string, gateway string,
) (paymentID uuid.UUID, amount int64, q *padomain.Quote, err error) {
	q, err = uc.Quote(ctx, tenantID, codes, periodCode)
	if err != nil {
		return uuid.Nil, 0, nil, err
	}
	if len(q.Lines) == 0 {
		return uuid.Nil, 0, nil, apperror.New("EMPTY_CART", "سبد خالی است", 400)
	}
	if !q.Total.IsPositive() {
		return uuid.Nil, 0, nil, apperror.New("ZERO_AMOUNT",
			"مبلغ سبد صفر است — قیمت ماژول‌ها هنوز تعیین نشده", 400)
	}

	final := make([]string, 0, len(q.Lines))
	grants := make([]ModuleGrant, 0, len(q.Lines))
	for _, l := range q.Lines {
		if l.GrantUntil != nil {
			final = append(final, l.ModuleCode)
			grants = append(grants, ModuleGrant{Code: l.ModuleCode, ExpiresAt: *l.GrantUntil, PricePaid: l.LineTotal})
		}
	}
	amount = q.Total.IntPart()

	billingType := q.PeriodCode
	paymentID, err = uc.payments.CreateModulePayment(ctx, &ModulePaymentInput{
		TenantID: tenantID, AmountIRR: amount, ModuleCodes: final,
		BillingType: billingType, PeriodMonths: q.Months,
		Gateway: gateway, InitiatedBy: userID, Grants: grants,
	})
	if err != nil {
		return uuid.Nil, 0, nil, err
	}
	return paymentID, amount, q, nil
}

// CompletePurchase — فعال‌سازی ماژول‌ها پس از تأیید پرداخت.
// سبد از خود پرداخت خوانده می‌شود نه از درخواست کاربر.
func (uc *ModulePurchaseUseCase) CompletePurchase(
	ctx context.Context, tenantID, paymentID uuid.UUID, refID string,
) (*padomain.Quote, error) {
	cart, err := uc.payments.GetModuleCart(ctx, tenantID, paymentID)
	if err != nil {
		return nil, err
	}
	if cart.Status == "paid" {
		// idempotent: تأیید دوباره‌ی همان پرداخت، اشتراک تکراری نمی‌سازد
		return nil, nil
	}
	if len(cart.ModuleCodes) == 0 {
		return nil, apperror.New("NOT_MODULE_PURCHASE", "این پرداخت مربوط به خرید ماژول نیست", 400)
	}

	if err := uc.payments.CompleteModulePayment(ctx, tenantID, paymentID, refID); err != nil {
		return nil, err
	}
	uc.billing.NotifyGrant(&tenantID)
	return nil, nil
}

func marshalCodes(codes []string) ([]byte, error) { return json.Marshal(codes) }

var _ = marshalCodes
var _ = decimal.Zero
