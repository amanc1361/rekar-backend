package usecase

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/subscription/domain"
	"github.com/saas-accounting/backend/internal/subscription/gateway"
)

// ── Plan UseCase ─────────────────────────────────────────

type PlanUseCase struct {
	repo domain.PlanRepository
}

func NewPlanUseCase(r domain.PlanRepository) *PlanUseCase {
	return &PlanUseCase{repo: r}
}

func (uc *PlanUseCase) List(ctx context.Context, onlyActive bool) ([]*domain.Plan, error) {
	return uc.repo.List(ctx, onlyActive)
}

func (uc *PlanUseCase) Get(ctx context.Context, id uuid.UUID) (*domain.Plan, error) {
	return uc.repo.GetByID(ctx, id)
}

func (uc *PlanUseCase) Create(ctx context.Context, p *domain.Plan) error {
	if p.Code == "" || p.Name == "" {
		return apperror.New("INVALID_INPUT", "کد و نام پلن الزامی است", 400)
	}
	if p.DurationDays < 1 {
		return apperror.New("INVALID_DURATION", "مدت اشتراک باید حداقل ۱ روز باشد", 400)
	}
	if p.PriceIRR < 0 {
		return apperror.New("INVALID_PRICE", "قیمت نمی‌تواند منفی باشد", 400)
	}
	return uc.repo.Create(ctx, p)
}

func (uc *PlanUseCase) Update(ctx context.Context, p *domain.Plan) error {
	return uc.repo.Update(ctx, p)
}

func (uc *PlanUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	return uc.repo.Delete(ctx, id)
}

// ── Subscription UseCase ─────────────────────────────────

type SubscriptionUseCase struct {
	repo domain.SubscriptionRepository
}

func NewSubscriptionUseCase(r domain.SubscriptionRepository) *SubscriptionUseCase {
	return &SubscriptionUseCase{repo: r}
}

func (uc *SubscriptionUseCase) GetByTenant(ctx context.Context, tenantID uuid.UUID) (*domain.Subscription, error) {
	s, err := uc.repo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	// اگر trial گذشته و هنوز status='trial' است، خودکار به 'expired' تبدیل کن
	now := time.Now()
	if s.Status == domain.StatusTrial && s.TrialEndsAt.Before(now) {
		s.Status = domain.StatusExpired
		_ = uc.repo.Update(ctx, s)
	} else if s.Status == domain.StatusActive && s.CurrentPeriodEnd != nil && s.CurrentPeriodEnd.Before(now) {
		s.Status = domain.StatusExpired
		_ = uc.repo.Update(ctx, s)
	}
	return s, nil
}

func (uc *SubscriptionUseCase) Cancel(ctx context.Context, tenantID uuid.UUID, reason string) error {
	s, err := uc.repo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return err
	}
	if s.Status == domain.StatusCancelled {
		return apperror.New("ALREADY_CANCELLED", "اشتراک قبلاً لغو شده", 409)
	}
	now := time.Now()
	s.Status = domain.StatusCancelled
	s.CancelledAt = &now
	s.CancelReason = reason
	return uc.repo.Update(ctx, s)
}

// ActivateFromPayment — اشتراک را پس از پرداخت موفق فعال می‌کند
func (uc *SubscriptionUseCase) ActivateFromPayment(
	ctx context.Context, tenantID, planID uuid.UUID, durationDays int,
) (*domain.Subscription, error) {
	s, err := uc.repo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	// اگر اشتراک فعلاً active است، از current_period_end شروع کنیم (extend)
	startFrom := now
	if s.Status == domain.StatusActive && s.CurrentPeriodEnd != nil && s.CurrentPeriodEnd.After(now) {
		startFrom = *s.CurrentPeriodEnd
	}
	end := startFrom.AddDate(0, 0, durationDays)

	s.PlanID = &planID
	s.Status = domain.StatusActive
	s.CurrentPeriodStart = &startFrom
	s.CurrentPeriodEnd = &end
	s.CancelledAt = nil
	s.CancelReason = ""

	if err := uc.repo.Update(ctx, s); err != nil {
		return nil, err
	}
	return s, nil
}

// ── Payment UseCase ──────────────────────────────────────

type PaymentUseCase struct {
	paymentRepo    domain.PaymentRepository
	planRepo       domain.PlanRepository
	subRepo        domain.SubscriptionRepository
	configRepo     domain.ConfigRepository
	subUC          *SubscriptionUseCase
	frontendURL    string
	modulePurchase *ModulePurchaseUseCase // SetModulePurchase — خرید ماژولی
}

func NewPaymentUseCase(
	pRepo domain.PaymentRepository,
	planRepo domain.PlanRepository,
	subRepo domain.SubscriptionRepository,
	configRepo domain.ConfigRepository,
	subUC *SubscriptionUseCase,
	frontendURL string,
) *PaymentUseCase {
	return &PaymentUseCase{
		paymentRepo: pRepo, planRepo: planRepo, subRepo: subRepo,
		configRepo: configRepo, subUC: subUC, frontendURL: frontendURL,
	}
}

// InitiatePayment — شروع فرآیند خرید
// 1. ساخت رکورد payment با status=pending
// 2. درخواست از زرین‌پال برای authority
// 3. برگرداندن URL درگاه برای ریدایرکت
type InitiateResult struct {
	Payment     *domain.Payment
	RedirectURL string
}

func (uc *PaymentUseCase) Initiate(
	ctx context.Context, tenantID, planID, userID uuid.UUID,
	mobile, email string,
) (*InitiateResult, error) {
	plan, err := uc.planRepo.GetByID(ctx, planID)
	if err != nil {
		return nil, err
	}
	if !plan.IsActive {
		return nil, apperror.New("INACTIVE_PLAN", "این پلن قابل خرید نیست", 400)
	}

	cfg, err := uc.configRepo.Get(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.MerchantID == "" {
		return nil, apperror.New("GATEWAY_NOT_CONFIGURED",
			"درگاه پرداخت پیکربندی نشده است — با مدیر سیستم تماس بگیرید", 503)
	}

	// ساخت رکورد payment
	payment := &domain.Payment{
		ID:          uuid.New(),
		TenantID:    tenantID,
		PlanID:      planID,
		AmountIRR:   plan.PriceIRR,
		Status:      domain.PaymentPending,
		Gateway:     "zarinpal",
		InitiatedBy: &userID,
	}
	if err := uc.paymentRepo.Create(ctx, payment); err != nil {
		return nil, err
	}

	// آماده‌سازی callback URL — back-end endpoint که زرین‌پال صدا می‌زند
	callbackURL := uc.frontendURL
	if !strings.HasSuffix(callbackURL, "/") {
		callbackURL += "/"
	}
	callbackURL += "subscription/callback?payment_id=" + payment.ID.String()

	zp := gateway.NewZarinpal(cfg.IsSandbox)
	zpResp, rawReq, err := zp.PaymentRequest(ctx, &gateway.PaymentRequestInput{
		MerchantID:  cfg.MerchantID,
		Amount:      plan.PriceIRR,
		Description: "خرید اشتراک " + plan.Name + " — رکار",
		CallbackURL: callbackURL,
		Mobile:      mobile,
		Email:       email,
		OrderID:     payment.ID.String(),
	})
	_ = rawReq
	if err != nil {
		_ = uc.paymentRepo.UpdateStatus(ctx, payment.ID, domain.PaymentFailed, map[string]any{
			"failure_reason": err.Error(),
			"failed_at":      time.Now(),
		})
		return nil, apperror.New("GATEWAY_ERROR", "خطا در ارتباط با درگاه: "+err.Error(), 502)
	}

	// ذخیره authority + status redirected
	if err := uc.paymentRepo.UpdateStatus(ctx, payment.ID, domain.PaymentRedirected, map[string]any{
		"gateway_authority": zpResp.Authority,
	}); err != nil {
		return nil, err
	}
	payment.GatewayAuthority = zpResp.Authority
	payment.Status = domain.PaymentRedirected

	return &InitiateResult{
		Payment:     payment,
		RedirectURL: zp.StartPaymentURL(zpResp.Authority),
	}, nil
}

// Verify — تأیید پرداخت پس از بازگشت کاربر از زرین‌پال
func (uc *PaymentUseCase) Verify(
	ctx context.Context, paymentID uuid.UUID, authority, zpStatus string,
) (*domain.Payment, error) {
	payment, err := uc.paymentRepo.GetByID(ctx, paymentID)
	if err != nil {
		return nil, err
	}
	if payment.Status == domain.PaymentVerified {
		// قبلاً تأیید شده — idempotent
		return payment, nil
	}

	// تطابق authority
	if payment.GatewayAuthority == "" || payment.GatewayAuthority != authority {
		_ = uc.paymentRepo.UpdateStatus(ctx, payment.ID, domain.PaymentFailed, map[string]any{
			"failure_reason": "authority نامعتبر",
			"failed_at":      time.Now(),
		})
		return nil, apperror.New("INVALID_AUTHORITY", "اطلاعات بازگشتی نامعتبر است", 400)
	}

	// اگر کاربر در درگاه انصراف داد
	if zpStatus != "OK" {
		now := time.Now()
		_ = uc.paymentRepo.UpdateStatus(ctx, payment.ID, domain.PaymentFailed, map[string]any{
			"failure_reason": "کاربر در درگاه پرداخت انصراف داد",
			"failed_at":      now,
		})
		payment.Status = domain.PaymentFailed
		payment.FailureReason = "کاربر در درگاه پرداخت انصراف داد"
		payment.FailedAt = &now
		return payment, nil
	}

	// تأیید با زرین‌پال
	cfg, err := uc.configRepo.Get(ctx)
	if err != nil {
		return nil, err
	}
	zp := gateway.NewZarinpal(cfg.IsSandbox)
	vResp, rawResp, vErr := zp.PaymentVerify(ctx, &gateway.PaymentVerifyInput{
		MerchantID: cfg.MerchantID,
		Authority:  authority,
		Amount:     payment.AmountIRR,
	})
	if vErr != nil {
		now := time.Now()
		_ = uc.paymentRepo.UpdateStatus(ctx, payment.ID, domain.PaymentFailed, map[string]any{
			"failure_reason":   vErr.Error(),
			"failed_at":        now,
			"gateway_response": rawResp,
		})
		return nil, apperror.New("VERIFY_FAILED", "تأیید پرداخت ناموفق: "+vErr.Error(), 502)
	}

	// موفقیت! فعالسازی اشتراک
	plan, err := uc.planRepo.GetByID(ctx, payment.PlanID)
	if err != nil {
		return nil, err
	}

	sub, err := uc.subUC.ActivateFromPayment(ctx, payment.TenantID, payment.PlanID, plan.DurationDays)
	if err != nil {
		return nil, apperror.New("ACTIVATION_FAILED",
			"پرداخت موفق بود ولی فعالسازی ناموفق — با پشتیبانی تماس بگیرید: "+err.Error(), 500)
	}

	now := time.Now()
	if err := uc.paymentRepo.UpdateStatus(ctx, payment.ID, domain.PaymentVerified, map[string]any{
		"paid_at":                   now,
		"verified_at":               now,
		"gateway_ref_id":            vResp.RefID,
		"gateway_card_pan":          vResp.CardPAN,
		"gateway_response":          rawResp,
		"activated_subscription_id": sub.ID,
	}); err != nil {
		return nil, err
	}

	// re-fetch
	return uc.paymentRepo.GetByID(ctx, payment.ID)
}

func (uc *PaymentUseCase) Get(ctx context.Context, id uuid.UUID) (*domain.Payment, error) {
	return uc.paymentRepo.GetByID(ctx, id)
}

func (uc *PaymentUseCase) ListByTenant(
	ctx context.Context, tenantID uuid.UUID, page, perPage int,
) ([]*domain.Payment, int64, error) {
	return uc.paymentRepo.ListByTenant(ctx, tenantID, page, perPage)
}

func (uc *PaymentUseCase) ListAll(
	ctx context.Context, status *domain.PaymentStatus, page, perPage int,
) ([]*domain.Payment, int64, error) {
	return uc.paymentRepo.ListAll(ctx, status, page, perPage)
}

// ── Config UseCase (Admin) ──────────────────────────────────

type ConfigUseCase struct {
	repo domain.ConfigRepository
}

func NewConfigUseCase(r domain.ConfigRepository) *ConfigUseCase {
	return &ConfigUseCase{repo: r}
}

func (uc *ConfigUseCase) Get(ctx context.Context) (*domain.ZarinpalConfig, error) {
	return uc.repo.Get(ctx)
}

func (uc *ConfigUseCase) Save(ctx context.Context, c *domain.ZarinpalConfig) error {
	return uc.repo.Save(ctx, c)
}

// ── خرید ماژولی ───────────────────────────────────────────────────

// SetModulePurchase — تزریق usecase خرید ماژول (nil-safe)
func (uc *PaymentUseCase) SetModulePurchase(m *ModulePurchaseUseCase) { uc.modulePurchase = m }

// InitiateModulePurchase — شروع خرید ماژول و هدایت به درگاه.
//
// از همان درگاه و تنظیمات خرید اشتراک استفاده می‌کند تا یک نقطه‌ی
// پیکربندی داشته باشیم. تفاوت فقط در این است که مبلغ از سبد ماژول
// می‌آید نه از قیمت یک پلن، و سبد در پرداخت ذخیره می‌شود.
func (uc *PaymentUseCase) InitiateModulePurchase(
	ctx context.Context, tenantID, userID uuid.UUID,
	codes []string, periodCode string, lifetime, withSupport bool,
	mobile, email string,
) (*InitiateResult, error) {
	if uc.modulePurchase == nil {
		return nil, apperror.New("NOT_CONFIGURED", "خرید ماژول در دسترس نیست", 503)
	}
	cfg, err := uc.configRepo.Get(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.MerchantID == "" {
		return nil, apperror.New("GATEWAY_NOT_CONFIGURED",
			"درگاه پرداخت پیکربندی نشده است — با مدیر سیستم تماس بگیرید", 503)
	}

	paymentID, amount, q, err := uc.modulePurchase.InitiatePurchase(
		ctx, tenantID, userID, codes, periodCode, lifetime, withSupport, "zarinpal")
	if err != nil {
		return nil, err
	}

	callbackURL := uc.frontendURL
	if !strings.HasSuffix(callbackURL, "/") {
		callbackURL += "/"
	}
	callbackURL += "subscription/callback?payment_id=" + paymentID.String() + "&kind=modules"

	desc := "خرید ماژول‌های رکار"
	if q != nil && len(q.Lines) > 0 {
		desc = "خرید " + strconv.Itoa(len(q.Lines)) + " ماژول رکار"
	}

	zp := gateway.NewZarinpal(cfg.IsSandbox)
	zpResp, _, err := zp.PaymentRequest(ctx, &gateway.PaymentRequestInput{
		MerchantID:  cfg.MerchantID,
		Amount:      amount,
		Description: desc,
		CallbackURL: callbackURL,
		Mobile:      mobile,
		Email:       email,
		OrderID:     paymentID.String(),
	})
	if err != nil {
		_ = uc.paymentRepo.UpdateStatus(ctx, paymentID, domain.PaymentFailed, map[string]any{
			"failure_reason": err.Error(),
		})
		return nil, apperror.New("GATEWAY_ERROR", "اتصال به درگاه ناموفق بود: "+err.Error(), 502)
	}

	_ = uc.paymentRepo.UpdateStatus(ctx, paymentID, domain.PaymentPending, map[string]any{
		"gateway_authority": zpResp.Authority,
	})
	return &InitiateResult{
		Payment: &domain.Payment{
			ID: paymentID, TenantID: tenantID, AmountIRR: amount,
			Status: domain.PaymentPending, Gateway: "zarinpal",
			GatewayAuthority: zpResp.Authority,
		},
		RedirectURL: zp.StartPaymentURL(zpResp.Authority),
	}, nil
}

// VerifyModulePurchase — تأیید پرداخت و فعال‌سازی ماژول‌ها
func (uc *PaymentUseCase) VerifyModulePurchase(
	ctx context.Context, tenantID, paymentID uuid.UUID, authority string,
) error {
	if uc.modulePurchase == nil {
		return apperror.New("NOT_CONFIGURED", "خرید ماژول در دسترس نیست", 503)
	}
	cfg, err := uc.configRepo.Get(ctx)
	if err != nil {
		return err
	}
	cart, err := uc.modulePurchase.payments.GetModuleCart(ctx, tenantID, paymentID)
	if err != nil {
		return err
	}
	if cart.Status == "paid" {
		return nil // idempotent
	}

	zp := gateway.NewZarinpal(cfg.IsSandbox)
	vr, _, err := zp.PaymentVerify(ctx, &gateway.PaymentVerifyInput{
		MerchantID: cfg.MerchantID,
		Amount:     cart.AmountIRR,
		Authority:  authority,
	})
	if err != nil {
		return apperror.New("VERIFY_FAILED", "تأیید پرداخت ناموفق بود: "+err.Error(), 402)
	}

	_, err = uc.modulePurchase.CompletePurchase(ctx, tenantID, paymentID, vr.RefID)
	return err
}
