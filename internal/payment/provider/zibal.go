package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ════════════════════════════════════════════════════════════════════
// Zibal Provider
// ════════════════════════════════════════════════════════════════════
//
// مستندات: https://help.zibal.ir/IPG/API/
//
// Flow:
//   ۱. POST https://gateway.zibal.ir/v1/request
//        {merchant, amount(ریال), callbackUrl, description, orderId, mobile}
//      → {result:100, trackId}
//   ۲. Redirect: https://gateway.zibal.ir/start/{trackId}
//   ۳. Callback: ?trackId=...&success=1|0&status=...&orderId=...
//   ۴. POST https://gateway.zibal.ir/v1/verify {merchant, trackId}
//      → {result:100, refNumber, amount, status:1} — 201 = قبلاً verify شده (idempotent)
//
// Sandbox: merchant = "zibal" (رسمی) — همان hostname
// مزیت: وصل‌شدن ساده‌تر از زرین‌پال برای فروشگاه‌های کوچک.

const (
	zibalAPI     = "https://gateway.zibal.ir"
	zibalTimeout = 15 * time.Second
)

type ZibalProvider struct {
	httpClient      *http.Client
	baseURLOverride string
}

func NewZibal() *ZibalProvider {
	return &ZibalProvider{
		httpClient:      &http.Client{Timeout: zibalTimeout},
		baseURLOverride: os.Getenv("REKAR_ZIBAL_BASE_URL"),
	}
}

func (p *ZibalProvider) Name() string { return "zibal" }

func (p *ZibalProvider) baseURL() string {
	if p.baseURLOverride != "" {
		return p.baseURLOverride
	}
	return zibalAPI
}

func (p *ZibalProvider) merchant(gw *domain.PaymentGateway) string {
	if gw.IsSandbox {
		return "zibal" // merchant رسمی sandbox زیبال
	}
	return gw.MerchantID
}

// post validates the HTTP envelope before interpreting Zibal's business result.
func (p *ZibalProvider) post(ctx context.Context, endpoint string, payload any, out any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.baseURL(), "/")+endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, apperror.New(zibalEndpointCode(endpoint, "UNREACHABLE"), "ارتباط با درگاه زیبال برقرار نشد", 502)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slog.WarnContext(ctx, "zibal API response rejected", "endpoint", endpoint, "status", resp.StatusCode, "content_type", resp.Header.Get("Content-Type"), "body_bytes", len(raw), "read_error", err != nil)
		code := zibalEndpointCode(endpoint, "BAD_RESPONSE")
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			code = zibalEndpointCode(endpoint, "HTTP_"+strconv.Itoa(resp.StatusCode))
		}
		return nil, apperror.New(code, "پاسخ نامعتبر از زیبال", 502)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		slog.WarnContext(ctx, "zibal API JSON rejected", "endpoint", endpoint, "status", resp.StatusCode, "content_type", resp.Header.Get("Content-Type"), "body_bytes", len(raw), "error", err.Error())
		return nil, apperror.New(zibalEndpointCode(endpoint, "INVALID_JSON"), "پاسخ نامعتبر از زیبال", 502)
	}
	return raw, nil
}

func zibalEndpointCode(endpoint, reason string) string {
	if endpoint == "/v1/verify" {
		return "ZIBAL_VERIFY_" + reason
	}
	if endpoint == "/v1/inquiry" {
		return "ZIBAL_INQUIRY_" + reason
	}
	return "ZIBAL_REQUEST_" + reason
}

func (p *ZibalProvider) Initiate(ctx context.Context, gw *domain.PaymentGateway, in *domain.InitiateInput) (*domain.InitiateResult, error) {
	if !in.Amount.IsPositive() || !in.Amount.Equal(in.Amount.Truncate(0)) || !in.Amount.Equal(decimal.NewFromInt(in.Amount.IntPart())) {
		return nil, apperror.New("INVALID_PAYMENT_AMOUNT", "مبلغ پرداخت زیبال باید عدد صحیح مثبت به ریال باشد", 400)
	}
	if strings.TrimSpace(p.merchant(gw)) == "" {
		return nil, apperror.New("GATEWAY_NOT_CONFIGURED", "مرچنت زیبال تنظیم نشده است", 503)
	}
	payload := map[string]any{"merchant": p.merchant(gw), "amount": in.Amount.IntPart(), "callbackUrl": in.CallbackURL, "description": in.Description, "orderId": in.OrderID}
	if in.Mobile != "" {
		payload["mobile"] = in.Mobile
	}
	var out struct {
		Result  int    `json:"result"`
		Message string `json:"message"`
		TrackID int64  `json:"trackId"`
	}
	raw, err := p.post(ctx, "/v1/request", payload, &out)
	if err != nil {
		return nil, err
	}
	if out.Result != 100 {
		return nil, apperror.New("GATEWAY_REJECTED", fmt.Sprintf("زیبال: %s (کد %d)", zibalMessage(out.Result, out.Message), out.Result), 400)
	}
	if out.TrackID <= 0 {
		return nil, apperror.New("GATEWAY_BAD_RESPONSE", "شناسه پرداخت معتبر از زیبال دریافت نشد", 502)
	}
	track := strconv.FormatInt(out.TrackID, 10)
	return &domain.InitiateResult{Authority: track, RedirectURL: strings.TrimRight(p.baseURL(), "/") + "/start/" + track, RawResponse: raw}, nil
}

type zibalVerification struct {
	Result     int            `json:"result"`
	Message    string         `json:"message"`
	RefNumber  zibalReference `json:"refNumber"`
	Amount     int64          `json:"amount"`
	Status     int            `json:"status"`
	OrderID    string         `json:"orderId"`
	CardNumber string         `json:"cardNumber"`
}

// Zibal has returned refNumber as both a JSON number and a quoted string.
// Keep its exact digits; bank references need not fit a signed int64.
type zibalReference string

func (r *zibalReference) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		*r = ""
		return nil
	}
	var value string
	if len(raw) > 0 && raw[0] == '"' {
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
	} else {
		var number json.Number
		if err := json.Unmarshal(raw, &number); err != nil {
			return err
		}
		value = number.String()
	}
	if len(value) > 64 || value == "" {
		return fmt.Errorf("invalid Zibal reference")
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return fmt.Errorf("invalid Zibal reference")
		}
	}
	*r = zibalReference(value)
	return nil
}

func (p *ZibalProvider) Verify(ctx context.Context, gw *domain.PaymentGateway, in *domain.VerifyInput) (*domain.VerifyResult, error) {
	track := in.Authority
	if track == "" {
		track = in.CallbackParams["trackId"]
	}
	trackNum, err := strconv.ParseInt(track, 10, 64)
	if err != nil || trackNum <= 0 {
		return &domain.VerifyResult{FailureCode: "INVALID_AUTHORITY", FailureReason: "شناسه پرداخت زیبال نامعتبر است"}, nil
	}
	if callbackTrack := in.CallbackParams["trackId"]; callbackTrack != "" && callbackTrack != track {
		return &domain.VerifyResult{FailureCode: "INVALID_AUTHORITY", FailureReason: "شناسه بازگشت زیبال مطابقت ندارد"}, nil
	}
	if success := in.CallbackParams["success"]; success != "" && success != "1" {
		return &domain.VerifyResult{FailureCode: "USER_CANCELLED", FailureReason: "پرداخت توسط کاربر لغو یا ناموفق شد"}, nil
	}
	payload := map[string]any{"merchant": p.merchant(gw), "trackId": trackNum}
	var out zibalVerification
	raw, err := p.post(ctx, "/v1/verify", payload, &out)
	if err != nil || out.Result == 201 {
		// A paid transaction may already have been verified even when the first
		// response was lost or malformed. Inquiry must still prove its amount,
		// order, status and reference before we can complete the purchase.
		out = zibalVerification{}
		inquiryRaw, inquiryErr := p.post(ctx, "/v1/inquiry", payload, &out)
		if inquiryErr != nil {
			return nil, inquiryErr
		}
		raw = inquiryRaw
	}
	if out.Result != 100 {
		return &domain.VerifyResult{FailureCode: fmt.Sprintf("ZIBAL_%d", out.Result), FailureReason: zibalMessage(out.Result, out.Message), RawResponse: raw}, nil
	}
	if out.Status != 1 || out.RefNumber == "" || out.RefNumber == "0" {
		return &domain.VerifyResult{FailureCode: "ZIBAL_UNCONFIRMED", FailureReason: "پرداخت موفق و تأییدشده نیست", RawResponse: raw}, nil
	}
	if out.Amount <= 0 || !in.Amount.Equal(decimal.NewFromInt(out.Amount)) {
		return &domain.VerifyResult{FailureCode: "AMOUNT_MISMATCH", FailureReason: "مبلغ پرداخت‌شده با مبلغ ثبت‌شده مطابقت ندارد", RawResponse: raw}, nil
	}
	if in.OrderID != "" && out.OrderID != in.OrderID {
		return &domain.VerifyResult{FailureCode: "ORDER_MISMATCH", FailureReason: "شناسه سفارش پرداخت‌شده مطابقت ندارد", RawResponse: raw}, nil
	}
	return &domain.VerifyResult{Success: true, RefID: string(out.RefNumber), CardPAN: out.CardNumber, RawResponse: raw}, nil
}

func zibalMessage(code int, fallback string) string {
	switch code {
	case 102:
		return "مرچنت یافت نشد"
	case 103:
		return "مرچنت غیرفعال است"
	case 104:
		return "مرچنت نامعتبر است"
	case 105:
		return "مبلغ باید بیشتر از ۱٬۰۰۰ ریال باشد"
	case 106:
		return "callbackUrl نامعتبر است"
	case 113:
		return "مبلغ از سقف مجاز بیشتر است"
	case 202:
		return "سفارش پرداخت نشده یا ناموفق بوده است"
	case 203:
		return "trackId نامعتبر است"
	}
	if fallback != "" {
		return fallback
	}
	return "خطای درگاه"
}
