package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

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

func (p *ZibalProvider) Initiate(ctx context.Context, gw *domain.PaymentGateway, in *domain.InitiateInput) (*domain.InitiateResult, error) {
	payload := map[string]any{
		"merchant":    p.merchant(gw),
		"amount":      in.Amount.IntPart(), // ریال
		"callbackUrl": in.CallbackURL,
		"description": in.Description,
		"orderId":     in.OrderID,
	}
	if in.Mobile != "" {
		payload["mobile"] = in.Mobile
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/v1/request", bytes.NewReader(body))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, apperror.New("GATEWAY_UNREACHABLE", "ارتباط با درگاه زیبال برقرار نشد: "+err.Error(), 502)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	var out struct {
		Result  int    `json:"result"`
		Message string `json:"message"`
		TrackID int64  `json:"trackId"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, apperror.New("GATEWAY_BAD_RESPONSE", "پاسخ نامعتبر از زیبال", 502)
	}
	if out.Result != 100 {
		return nil, apperror.New("GATEWAY_REJECTED", fmt.Sprintf("زیبال: %s (کد %d)", zibalMessage(out.Result, out.Message), out.Result), 400)
	}
	track := strconv.FormatInt(out.TrackID, 10)
	return &domain.InitiateResult{
		Authority:   track,
		RedirectURL: p.baseURL() + "/start/" + track,
		RawResponse: raw,
	}, nil
}

func (p *ZibalProvider) Verify(ctx context.Context, gw *domain.PaymentGateway, in *domain.VerifyInput) (*domain.VerifyResult, error) {
	// callback: success=1 یعنی کاربر پرداخت را کامل کرده
	if s := in.CallbackParams["success"]; s != "" && s != "1" {
		return &domain.VerifyResult{Success: false, FailureCode: "USER_CANCELLED", FailureReason: "پرداخت توسط کاربر لغو یا ناموفق شد"}, nil
	}
	track := in.Authority
	if track == "" {
		track = in.CallbackParams["trackId"]
	}
	if track == "" {
		return &domain.VerifyResult{Success: false, FailureCode: "MISSING_AUTHORITY", FailureReason: "trackId یافت نشد"}, nil
	}
	trackNum, _ := strconv.ParseInt(track, 10, 64)
	body, _ := json.Marshal(map[string]any{"merchant": p.merchant(gw), "trackId": trackNum})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/v1/verify", bytes.NewReader(body))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, apperror.New("GATEWAY_UNREACHABLE", "ارتباط با درگاه زیبال برقرار نشد", 502)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	var out struct {
		Result    int    `json:"result"`
		Message   string `json:"message"`
		RefNumber int64  `json:"refNumber"`
		Amount    int64  `json:"amount"`
		Status    int    `json:"status"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, apperror.New("GATEWAY_BAD_RESPONSE", "پاسخ نامعتبر از زیبال", 502)
	}
	switch out.Result {
	case 100, 201: // 201 = قبلاً verify شده — idempotent
		if out.Result == 100 && out.Amount > 0 && out.Amount != in.Amount.IntPart() {
			return &domain.VerifyResult{Success: false, FailureCode: "AMOUNT_MISMATCH",
				FailureReason: fmt.Sprintf("مبلغ پرداخت‌شده (%d) با مبلغ سفارش (%d) مطابقت ندارد", out.Amount, in.Amount.IntPart()), RawResponse: raw}, nil
		}
		ref := strconv.FormatInt(out.RefNumber, 10)
		if out.RefNumber == 0 {
			ref = track
		}
		return &domain.VerifyResult{Success: true, RefID: ref, RawResponse: raw}, nil
	default:
		return &domain.VerifyResult{Success: false, FailureCode: fmt.Sprintf("ZIBAL_%d", out.Result),
			FailureReason: zibalMessage(out.Result, out.Message), RawResponse: raw}, nil
	}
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
