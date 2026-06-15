// Package provider — implementation های مختلف Provider interface
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// Zarinpal Provider (v4 API)
// ════════════════════════════════════════════════════════════════════
//
// مستندات: https://docs.zarinpal.com/paymentGateway/guide/v4/
//
// Flow:
//   ۱. POST /pg/v4/payment/request.json با merchant_id + amount + callback
//      → دریافت authority (شبیه "A000...XYZ")
//   ۲. Redirect user به /pg/StartPay/{authority}
//   ۳. User پرداخت می‌کند، gateway کاربر را به callback می‌فرستد:
//      ?Authority=A000... &Status=OK (یا NOK)
//   ۴. POST /pg/v4/payment/verify.json با merchant_id + amount + authority
//      → success: code=100, ref_id برای پیگیری بانک
//      → already verified: code=101 (idempotent — قبلاً verify شده)
//
// مهم:
//   - amount در API به ریال است (NOT تومان)
//   - merchant_id یک UUID v4 است (36 char)
//   - Sandbox: hostname متفاوت — sandbox.zarinpal.com
//
// ضعف Zarinpal:
//   - timeout اعلام‌نشده (ما 15s default می‌گذاریم)
//   - error message ها فارسی غیر-استاندارد می‌توانند باشند

const (
	zarinpalAPIProd    = "https://payment.zarinpal.com"
	zarinpalAPISandbox = "https://sandbox.zarinpal.com"
	zarinpalTimeout    = 15 * time.Second
)

type ZarinpalProvider struct {
	httpClient *http.Client
	// baseURLOverride — برای testing با mock server
	baseURLOverride string
}

func NewZarinpal() *ZarinpalProvider {
	// اگر REKAR_ZARINPAL_BASE_URL ست شده، استفاده کن (mostly for testing)
	override := os.Getenv("REKAR_ZARINPAL_BASE_URL")
	return &ZarinpalProvider{
		httpClient:      &http.Client{Timeout: zarinpalTimeout},
		baseURLOverride: override,
	}
}

// NewZarinpalWithBaseURL — برای تست — base URL از بیرون داده می‌شود
func NewZarinpalWithBaseURL(baseURL string) *ZarinpalProvider {
	return &ZarinpalProvider{
		httpClient:      &http.Client{Timeout: zarinpalTimeout},
		baseURLOverride: baseURL,
	}
}

func (p *ZarinpalProvider) Name() string { return "zarinpal" }

func (p *ZarinpalProvider) baseURL(gw *domain.PaymentGateway) string {
	if p.baseURLOverride != "" {
		return p.baseURLOverride
	}
	if gw.IsSandbox {
		return zarinpalAPISandbox
	}
	return zarinpalAPIProd
}

// ────────────────────────────────────────────────────────────────
// Initiate
// ────────────────────────────────────────────────────────────────

type zarinpalRequestPayload struct {
	MerchantID  string                  `json:"merchant_id"`
	Amount      int64                   `json:"amount"` // به ریال
	CallbackURL string                  `json:"callback_url"`
	Description string                  `json:"description"`
	Metadata    *zarinpalRequestMeta    `json:"metadata,omitempty"`
}

type zarinpalRequestMeta struct {
	Mobile string `json:"mobile,omitempty"`
	Email  string `json:"email,omitempty"`
	OrderID string `json:"order_id,omitempty"`
}

type zarinpalRequestResponse struct {
	Data struct {
		Code      int    `json:"code"`
		Message   string `json:"message"`
		Authority string `json:"authority"`
		FeeType   string `json:"fee_type"`
		Fee       int64  `json:"fee"`
	} `json:"data"`
	Errors interface{} `json:"errors"`
}

func (p *ZarinpalProvider) Initiate(
	ctx context.Context, gw *domain.PaymentGateway, in *domain.InitiateInput,
) (*domain.InitiateResult, error) {
	// تبدیل به ریال — اگر سفارش به تومان است، ضربدر 10
	amountRial := toRial(in.Amount)
	if amountRial < 1000 {
		return nil, apperror.New("INVALID_AMOUNT",
			"حداقل مبلغ پرداخت Zarinpal، 100 تومان (1000 ریال) است", 400)
	}

	payload := &zarinpalRequestPayload{
		MerchantID:  gw.MerchantID,
		Amount:      amountRial,
		CallbackURL: in.CallbackURL,
		Description: truncate(in.Description, 500),
	}
	if in.Mobile != "" || in.Email != "" || in.OrderID != "" {
		payload.Metadata = &zarinpalRequestMeta{
			Mobile: in.Mobile,
			Email:  in.Email,
			OrderID: in.OrderID,
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	url := p.baseURL(gw) + "/pg/v4/payment/request.json"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, apperror.New("GATEWAY_UNREACHABLE",
			"اتصال به درگاه ممکن نشد — لطفاً دوباره تلاش کنید", 502).Wrap(err)
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(resp.Body)
	var parsed zarinpalRequestResponse
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return nil, apperror.New("INVALID_GATEWAY_RESPONSE",
			"پاسخ درگاه قابل خواندن نیست", 502).Wrap(err)
	}

	if parsed.Data.Code != 100 || parsed.Data.Authority == "" {
		msg := parsed.Data.Message
		if msg == "" {
			msg = fmt.Sprintf("کد خطای درگاه: %d", parsed.Data.Code)
		}
		return nil, apperror.New("GATEWAY_ERROR", msg, 502)
	}

	// Redirect URL — متفاوت برای sandbox vs production
	startPayBase := "https://www.zarinpal.com"
	if gw.IsSandbox {
		startPayBase = "https://sandbox.zarinpal.com"
	}
	if p.baseURLOverride != "" {
		// در حالت test، redirect URL هم به mock می‌رود
		startPayBase = p.baseURLOverride
	}
	redirectURL := fmt.Sprintf("%s/pg/StartPay/%s", startPayBase, parsed.Data.Authority)

	return &domain.InitiateResult{
		Authority:   parsed.Data.Authority,
		RedirectURL: redirectURL,
		RawResponse: rawBody,
	}, nil
}

// ────────────────────────────────────────────────────────────────
// Verify
// ────────────────────────────────────────────────────────────────

type zarinpalVerifyPayload struct {
	MerchantID string `json:"merchant_id"`
	Amount     int64  `json:"amount"`
	Authority  string `json:"authority"`
}

type zarinpalVerifyResponse struct {
	Data struct {
		Code      int    `json:"code"`
		Message   string `json:"message"`
		CardHash  string `json:"card_hash"`
		CardPan   string `json:"card_pan"`
		RefID     int64  `json:"ref_id"`
		FeeType   string `json:"fee_type"`
		Fee       int64  `json:"fee"`
	} `json:"data"`
	Errors interface{} `json:"errors"`
}

func (p *ZarinpalProvider) Verify(
	ctx context.Context, gw *domain.PaymentGateway, in *domain.VerifyInput,
) (*domain.VerifyResult, error) {
	// چک callback status اول
	if status := in.CallbackParams["Status"]; status != "OK" {
		// کاربر cancel کرد یا پرداخت نشد — verify call را skip می‌کنیم
		return &domain.VerifyResult{
			Success:       false,
			FailureCode:   "USER_CANCELLED",
			FailureReason: fmt.Sprintf("پرداخت ناموفق (Status=%s)", status),
		}, nil
	}

	if in.Authority == "" {
		return &domain.VerifyResult{
			Success:       false,
			FailureCode:   "MISSING_AUTHORITY",
			FailureReason: "کد پیگیری در callback موجود نیست",
		}, nil
	}

	amountRial := toRial(in.Amount)
	payload := &zarinpalVerifyPayload{
		MerchantID: gw.MerchantID,
		Amount:     amountRial,
		Authority:  in.Authority,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	url := p.baseURL(gw) + "/pg/v4/payment/verify.json"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, apperror.New("GATEWAY_UNREACHABLE",
			"اتصال به درگاه ممکن نشد — لطفاً دوباره تلاش کنید", 502).Wrap(err)
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(resp.Body)
	var parsed zarinpalVerifyResponse
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return nil, apperror.New("INVALID_GATEWAY_RESPONSE",
			"پاسخ verify درگاه قابل خواندن نیست", 502).Wrap(err)
	}

	// code 100 = موفق، 101 = قبلاً verify شده (idempotency — هنوز پرداخت موفق است)
	if parsed.Data.Code == 100 || parsed.Data.Code == 101 {
		return &domain.VerifyResult{
			Success:     true,
			RefID:       fmt.Sprintf("%d", parsed.Data.RefID),
			RawResponse: rawBody,
		}, nil
	}

	// شکست — code های شناخته‌شده‌ی Zarinpal
	failureCode, failureReason := zarinpalErrorMessage(parsed.Data.Code, parsed.Data.Message)
	return &domain.VerifyResult{
		Success:       false,
		FailureCode:   failureCode,
		FailureReason: failureReason,
		RawResponse:   rawBody,
	}, nil
}

// ────────────────────────────────────────────────────────────────
// helpers
// ────────────────────────────────────────────────────────────────

// toRial — تبدیل تومان به ریال. اگر سفارش به ریال است، تنظیمات
// currency_label در tenant.settings چک می‌شود.
// در این پروژه فروشگاه به تومان است، پس ضرب در 10 می‌کنیم.
//
// TODO: این باید بر اساس tenant_settings.base_currency_code تصمیم
// گرفته شود — اگر "IRR" است، ضرب لازم نیست؛ اگر "IRT" است، ضرب در 10.
// فعلاً تومان فرض می‌کنیم.
func toRial(amount decimal.Decimal) int64 {
	rial := amount.Mul(decimal.NewFromInt(10))
	return rial.IntPart()
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

// zarinpalErrorMessage — تبدیل code به message فارسی
// مرجع: https://docs.zarinpal.com/paymentGateway/error.html
func zarinpalErrorMessage(code int, msg string) (string, string) {
	switch code {
	case -9:
		return "VALIDATION_ERROR", "خطای اعتبارسنجی"
	case -10:
		return "INVALID_IP_OR_MERCHANT", "IP یا merchant_id معتبر نیست"
	case -11:
		return "MERCHANT_INACTIVE", "merchant_id غیرفعال است"
	case -12:
		return "TOO_MANY_ATTEMPTS", "تعداد تلاش بیش از حد مجاز"
	case -15:
		return "TERMINAL_LIMITED", "ترمینال محدود شده — با پشتیبانی Zarinpal تماس بگیرید"
	case -16:
		return "TERMINAL_LEVEL_LOW", "سطح ترمینال پایین‌تر از حد مجاز"
	case -30:
		return "TERMINAL_NO_PERMISSION", "ترمینال اجازه انجام تراکنش ندارد"
	case -31:
		return "NO_BANK_ACCOUNT", "حساب بانکی به merchant_id متصل نیست"
	case -32:
		return "AMOUNT_TOO_LOW", "مبلغ از حد مجاز کمتر است"
	case -33:
		return "AMOUNT_EXCEEDED", "مبلغ از حد مجاز بیشتر است"
	case -34:
		return "DAILY_LIMIT", "سقف تراکنش روزانه پر شده"
	case -35:
		return "DAILY_COUNT_LIMIT", "تعداد تراکنش روزانه پر شده"
	case -36:
		return "AMOUNT_BELOW_MIN", "مبلغ کمتر از حداقل است"
	case -37:
		return "AMOUNT_ABOVE_MAX", "مبلغ بیشتر از حداکثر است"
	case -49:
		return "AMOUNT_MISMATCH", "مبلغ verify با initiate یکسان نیست"
	case -50:
		return "AUTHORITY_INVALID", "کد پیگیری معتبر نیست"
	case -51:
		return "TRANSACTION_FAILED", "پرداخت ناموفق بود"
	case -52:
		return "GATEWAY_ERROR", "خطای داخلی درگاه"
	case -53:
		return "TRANSACTION_INACTIVE", "تراکنش غیرفعال است"
	case -54:
		return "TRANSACTION_ARCHIVED", "تراکنش archive شده"
	default:
		if msg == "" {
			msg = fmt.Sprintf("کد خطای ناشناخته: %d", code)
		}
		return "GATEWAY_ERROR", msg
	}
}
