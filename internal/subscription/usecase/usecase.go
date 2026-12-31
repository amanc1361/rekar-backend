package usecase

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	paymentdomain "github.com/saas-accounting/backend/internal/payment/domain"
	paymentprovider "github.com/saas-accounting/backend/internal/payment/provider"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/subscription/domain"
	"github.com/saas-accounting/backend/internal/subscription/gateway"
	"github.com/shopspring/decimal"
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
	// وضعیت نمایشی ردیف پلنی قدیمی (فقط در حافظه؛ ذخیره نمی‌شود — دسترسی از مدل ماژولی است)
	now := time.Now()
	if s.Status == domain.StatusTrial && s.TrialEndsAt.Before(now) {
		s.Status = domain.StatusExpired
	} else if s.Status == domain.StatusActive && s.CurrentPeriodEnd != nil && s.CurrentPeriodEnd.Before(now) {
		s.Status = domain.StatusExpired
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

// InitiatePayment — شروع فرآیند خرید اشتراک از درگاه انتخاب‌شده در تنظیمات پلتفرم
// 1. ساخت رکورد payment با status=pending
// 2. درخواست از درگاه پیکربندی‌شده برای authority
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
	if cfg.Provider == "" {
		cfg.Provider = "zarinpal"
	}
	if cfg.Provider != "zarinpal" && cfg.Provider != "parsian" && cfg.Provider != "zibal" {
		return nil, apperror.New("UNKNOWN_PROVIDER", "درگاه انتخاب‌شده پشتیبانی نمی‌شود", 400)
	}
	if (cfg.Provider == "zarinpal" && cfg.MerchantID == "") || (cfg.Provider == "parsian" && cfg.ParsianPIN == "") || (cfg.Provider == "zibal" && cfg.ZibalMerchant == "" && !cfg.IsSandbox) {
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
		Gateway:     cfg.Provider,
		InitiatedBy: &userID,
	}
	if err := uc.paymentRepo.Create(ctx, payment); err != nil {
		return nil, err
	}

	callbackURL := uc.callbackURL(tenantID, payment.ID, false, cfg.Provider)
	authority, redirectURL, _, err := uc.initiateGateway(ctx, cfg, plan.PriceIRR, "خرید اشتراک "+plan.Name+" — رکار", callbackURL, mobile, email, payment.ID.String())
	if err != nil {
		_ = uc.paymentRepo.UpdateStatus(ctx, payment.ID, domain.PaymentFailed, map[string]any{
			"failure_reason": err.Error(),
			"failed_at":      time.Now(),
		})
		return nil, apperror.New("GATEWAY_ERROR", "خطا در ارتباط با درگاه: "+err.Error(), 502)
	}

	// ذخیره authority + status redirected
	if err := uc.paymentRepo.UpdateStatus(ctx, payment.ID, domain.PaymentRedirected, map[string]any{
		"gateway_authority": authority,
	}); err != nil {
		return nil, err
	}
	payment.GatewayAuthority = authority
	payment.Status = domain.PaymentRedirected

	return &InitiateResult{
		Payment:     payment,
		RedirectURL: redirectURL,
	}, nil
}

// Verify — تأیید پرداخت پس از بازگشت کاربر از درگاه پیکربندی‌شده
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
		return nil, apperror.New("INVALID_AUTHORITY", "اطلاعات بازگشتی نامعتبر است", 400)
	}

	cfg, err := uc.configRepo.Get(ctx)
	if err != nil {
		return nil, err
	}
	providerName := payment.Gateway
	if providerName == "" {
		providerName = "zarinpal"
	}
	// Zibal's callback flag is only a browser hint. Inquiry/verify is the
	// authority for money movement, even when the browser reports failure.
	failedCallback := (providerName == "zarinpal" && zpStatus != "OK") || (providerName == "parsian" && zpStatus != "" && zpStatus != "0")
	if failedCallback {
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

	var refID, cardPAN string
	var rawResp []byte
	var vErr error
	if providerName == "parsian" || providerName == "zibal" {
		provider, credentials := subscriptionProvider(cfg, providerName)
		vr, err := provider.Verify(ctx, credentials, &paymentdomain.VerifyInput{OrderID: payment.ID.String(),
			Authority: authority, Amount: decimal.NewFromInt(payment.AmountIRR), CallbackParams: map[string]string{"status": zpStatus},
		})
		vErr = err
		if err == nil {
			if !vr.Success {
				code := vr.FailureCode
				if code == "" {
					code = "VERIFY_FAILED"
				}
				vErr = apperror.New(code, vr.FailureReason, 402)
			} else {
				refID, rawResp, cardPAN = vr.RefID, vr.RawResponse, vr.CardPAN
			}
		}
	} else {
		vResp, raw, err := gateway.NewZarinpal(cfg.IsSandbox).PaymentVerify(ctx, &gateway.PaymentVerifyInput{
			MerchantID: cfg.MerchantID, Authority: authority, Amount: payment.AmountIRR,
		})
		vErr, rawResp = err, raw
		if err == nil {
			refID, cardPAN = vResp.RefID, vResp.CardPAN
		}
	}
	if vErr != nil {
		// A failed verification request does not prove that the bank payment
		// failed. Keep the payment retryable until Zibal confirms its state.
		if appErr, ok := apperror.IsAppError(vErr); ok {
			return nil, apperror.New(appErr.Code, "تأیید پرداخت ناموفق: "+appErr.Message, 502)
		}
		return nil, apperror.New("VERIFY_FAILED", "تأیید پرداخت ناموفق: "+vErr.Error(), 502)
	}

	// موفقیت! فعالسازی اشتراک
	plan, err := uc.planRepo.GetByID(ctx, payment.PlanID)
	if err != nil {
		return nil, err
	}

	if err := uc.paymentRepo.CompletePlanPayment(ctx, payment.ID, domain.PlanPaymentCompletion{RefID: refID, CardPAN: cardPAN, RawResponse: rawResp, DurationDays: plan.DurationDays}); err != nil {
		return nil, apperror.New("ACTIVATION_FAILED", "پرداخت موفق بود ولی فعال‌سازی کامل نشد؛ برای بررسی با پشتیبانی تماس بگیرید", 500).Wrap(err)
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
	codes []string, periodCode string,
	mobile, email string,
) (*InitiateResult, error) {
	if uc.modulePurchase == nil {
		return nil, apperror.New("NOT_CONFIGURED", "خرید ماژول در دسترس نیست", 503)
	}
	cfg, err := uc.configRepo.Get(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.Provider == "" {
		cfg.Provider = "zarinpal"
	}
	if cfg.Provider != "zarinpal" && cfg.Provider != "parsian" && cfg.Provider != "zibal" {
		return nil, apperror.New("UNKNOWN_PROVIDER", "درگاه انتخاب‌شده پشتیبانی نمی‌شود", 400)
	}
	if (cfg.Provider == "zarinpal" && cfg.MerchantID == "") || (cfg.Provider == "parsian" && cfg.ParsianPIN == "") || (cfg.Provider == "zibal" && cfg.ZibalMerchant == "" && !cfg.IsSandbox) {
		return nil, apperror.New("GATEWAY_NOT_CONFIGURED",
			"درگاه پرداخت پیکربندی نشده است — با مدیر سیستم تماس بگیرید", 503)
	}

	paymentID, amount, q, err := uc.modulePurchase.InitiatePurchase(
		ctx, tenantID, userID, codes, periodCode, cfg.Provider)
	if err != nil {
		return nil, err
	}

	callbackURL := uc.callbackURL(tenantID, paymentID, true, cfg.Provider)

	desc := "خرید ماژول‌های رکار"
	if q != nil && len(q.Lines) > 0 {
		desc = "خرید " + strconv.Itoa(len(q.Lines)) + " ماژول رکار"
	}

	authority, redirectURL, _, err := uc.initiateGateway(ctx, cfg, amount, desc, callbackURL, mobile, email, paymentID.String())
	if err != nil {
		_ = uc.paymentRepo.UpdateStatus(ctx, paymentID, domain.PaymentFailed, map[string]any{
			"failure_reason": err.Error(),
		})
		return nil, apperror.New("GATEWAY_ERROR", "اتصال به درگاه ناموفق بود: "+err.Error(), 502)
	}

	if err := uc.paymentRepo.UpdateStatus(ctx, paymentID, domain.PaymentPending, map[string]any{"gateway_authority": authority}); err != nil {
		return nil, err
	}
	return &InitiateResult{
		Payment: &domain.Payment{
			ID: paymentID, TenantID: tenantID, AmountIRR: amount,
			Status: domain.PaymentPending, Gateway: cfg.Provider,
			GatewayAuthority: authority,
		},
		RedirectURL: redirectURL,
	}, nil
}

// VerifyModulePurchase — تأیید پرداخت و فعال‌سازی ماژول‌ها
func (uc *PaymentUseCase) VerifyModulePurchase(
	ctx context.Context, tenantID, paymentID uuid.UUID, authority string,
) error {
	if uc.modulePurchase == nil {
		return apperror.New("NOT_CONFIGURED", "خرید ماژول در دسترس نیست", 503)
	}
	payment, err := uc.paymentRepo.GetByID(ctx, paymentID)
	if err != nil {
		return err
	}
	if payment.TenantID != tenantID {
		return apperror.ErrNotFound
	}
	if payment.GatewayAuthority == "" || payment.GatewayAuthority != authority {
		return apperror.New("INVALID_AUTHORITY", "شناسه بازگشت با پرداخت ثبت‌شده مطابقت ندارد", 400)
	}
	cart, err := uc.modulePurchase.payments.GetModuleCart(ctx, tenantID, paymentID)
	if err != nil {
		return err
	}
	if cart.Status == "paid" {
		return nil // idempotent
	}

	cfg, err := uc.configRepo.Get(ctx)
	if err != nil {
		return err
	}

	var refID string
	if cart.Gateway == "parsian" || cart.Gateway == "zibal" {
		provider, credentials := subscriptionProvider(cfg, cart.Gateway)
		vr, err := provider.Verify(ctx, credentials, &paymentdomain.VerifyInput{Authority: authority, Amount: decimal.NewFromInt(cart.AmountIRR), OrderID: paymentID.String()})
		if err != nil {
			if appErr, ok := apperror.IsAppError(err); ok {
				return apperror.New(appErr.Code, "تأیید پرداخت ناموفق بود: "+appErr.Message, 502)
			}
			return apperror.New("VERIFY_FAILED", "تأیید پرداخت ناموفق بود: "+err.Error(), 402)
		}
		if !vr.Success {
			code := vr.FailureCode
			if code == "" {
				code = "VERIFY_FAILED"
			}
			return apperror.New(code, "تأیید پرداخت ناموفق بود: "+vr.FailureReason, 402)
		}
		refID = vr.RefID
	} else {
		vr, _, err := gateway.NewZarinpal(cfg.IsSandbox).PaymentVerify(ctx, &gateway.PaymentVerifyInput{MerchantID: cfg.MerchantID, Amount: cart.AmountIRR, Authority: authority})
		if err != nil {
			return apperror.New("VERIFY_FAILED", "تأیید پرداخت ناموفق بود: "+err.Error(), 402)
		}
		refID = vr.RefID
	}
	_, err = uc.modulePurchase.CompletePurchase(ctx, tenantID, paymentID, refID)
	return err
}

func (uc *PaymentUseCase) callbackURL(tenantID, paymentID uuid.UUID, modules bool, providerName string) string {
	callback := strings.TrimRight(uc.frontendURL, "/") + "/tenants/" + tenantID.String() + "/subscription/callback?payment_id=" + paymentID.String()
	// Zibal must reach the backend even if the customer's browser session
	// expires while they are on the bank page.
	if providerName == "zibal" {
		kind := "plan"
		if modules {
			kind = "modules"
		}
		callback = strings.TrimRight(uc.frontendURL, "/") + "/api/v1/public/subscription/zibal/callback/" + kind + "/" + paymentID.String()
	}
	if modules && providerName != "zibal" {
		callback += "&kind=modules"
	}
	return callback
}

func (uc *PaymentUseCase) FrontendURL() string { return strings.TrimRight(uc.frontendURL, "/") }

func (uc *PaymentUseCase) initiateGateway(ctx context.Context, cfg *domain.ZarinpalConfig, amount int64, description, callbackURL, mobile, email, orderID string) (string, string, []byte, error) {
	providerName := cfg.Provider
	if providerName == "" {
		providerName = "zarinpal"
	}
	if providerName == "parsian" || providerName == "zibal" {
		provider, credentials := subscriptionProvider(cfg, providerName)
		out, err := provider.Initiate(ctx, credentials, &paymentdomain.InitiateInput{
			Amount: decimal.NewFromInt(amount), CallbackURL: callbackURL, Description: description, Mobile: mobile, Email: email, OrderID: orderID,
		})
		if err != nil {
			return "", "", nil, err
		}
		return out.Authority, out.RedirectURL, out.RawResponse, nil
	}
	zp := gateway.NewZarinpal(cfg.IsSandbox)
	out, raw, err := zp.PaymentRequest(ctx, &gateway.PaymentRequestInput{MerchantID: cfg.MerchantID, Amount: amount, Description: description, CallbackURL: callbackURL, Mobile: mobile, Email: email, OrderID: orderID})
	if err != nil {
		return "", "", raw, err
	}
	return out.Authority, zp.StartPaymentURL(out.Authority), raw, nil
}

// Reuse the storefront adapters for platform subscription payments.
func subscriptionProvider(cfg *domain.ZarinpalConfig, name string) (paymentdomain.Provider, *paymentdomain.PaymentGateway) {
	if name == "zibal" {
		return paymentprovider.NewZibal(), &paymentdomain.PaymentGateway{MerchantID: cfg.ZibalMerchant, IsSandbox: cfg.IsSandbox}
	}
	return paymentprovider.NewParsian(), &paymentdomain.PaymentGateway{MerchantID: cfg.ParsianPIN}
}
