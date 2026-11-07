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
// PayPing Provider (v3)
// ════════════════════════════════════════════════════════════════════
//
// مستندات: https://docs.payping.ir/
//
// Flow:
//   ۱. POST https://api.payping.ir/v3/pay  (Authorization: Bearer <token>)
//        {amount(تومان), returnUrl, clientRefId, payerIdentity, description}
//      → {paymentCode,url}
//   ۲. Redirect به url پاسخ
//   ۳. Callback: فرم POST شامل status و data JSON
//   ۴. POST https://api.payping.ir/v3/pay/verify
//      {paymentRefId,paymentCode,amount(تومان)}
//      → 200 = موفق؛ 409/metaData.code=110 = قبلاً verify شده
//
// مهم: پی‌پینگ مبلغ را به **تومان** می‌گیرد — ما ریال ذخیره می‌کنیم → تقسیم بر ۱۰.
// Auth: توکن پی‌پینگ در فیلد APIKey درگاه ذخیره می‌شود (نه MerchantID).

const (
	paypingAPI     = "https://api.payping.ir"
	paypingTimeout = 15 * time.Second
)

type PayPingProvider struct {
	httpClient      *http.Client
	baseURLOverride string
}

func NewPayPing() *PayPingProvider {
	return &PayPingProvider{
		httpClient:      &http.Client{Timeout: paypingTimeout},
		baseURLOverride: os.Getenv("REKAR_PAYPING_BASE_URL"),
	}
}

func (p *PayPingProvider) Name() string { return "payping" }

func (p *PayPingProvider) baseURL() string {
	if p.baseURLOverride != "" {
		return p.baseURLOverride
	}
	return paypingAPI
}

func (p *PayPingProvider) token(gw *domain.PaymentGateway) string {
	if gw.APIKey != "" {
		return gw.APIKey
	}
	return gw.MerchantID // سازگاری: اگر توکن در merchant_id گذاشته شده
}

func rialToToman(rial int64) int64 {
	if rial < 10 {
		return 1
	}
	return rial / 10
}

func (p *PayPingProvider) Initiate(ctx context.Context, gw *domain.PaymentGateway, in *domain.InitiateInput) (*domain.InitiateResult, error) {
	payload := map[string]any{
		"amount":      rialToToman(in.Amount.IntPart()),
		"returnUrl":   in.CallbackURL,
		"clientRefId": in.OrderID,
		"description": in.Description,
	}
	if in.Mobile != "" {
		payload["payerIdentity"] = in.Mobile
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/v3/pay", bytes.NewReader(body))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.token(gw))
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, apperror.New("GATEWAY_UNREACHABLE", "ارتباط با درگاه پی‌پینگ برقرار نشد: "+err.Error(), 502)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, apperror.New("GATEWAY_REJECTED", "پی‌پینگ: "+paypingError(raw, resp.StatusCode), 400)
	}
	var out struct {
		PaymentCode string `json:"paymentCode"`
		URL         string `json:"url"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.PaymentCode == "" {
		return nil, apperror.New("GATEWAY_BAD_RESPONSE", "پاسخ نامعتبر از پی‌پینگ", 502)
	}
	redirectURL := out.URL
	if redirectURL == "" {
		redirectURL = p.baseURL() + "/v3/pay/start/" + out.PaymentCode
	}
	return &domain.InitiateResult{
		Authority:   out.PaymentCode,
		RedirectURL: redirectURL,
		RawResponse: raw,
	}, nil
}

func (p *PayPingProvider) Verify(ctx context.Context, gw *domain.PaymentGateway, in *domain.VerifyInput) (*domain.VerifyResult, error) {
	if status := in.CallbackParams["status"]; status != "" && status != "1" {
		return &domain.VerifyResult{Success: false, FailureCode: "USER_CANCELLED", FailureReason: "پرداخت توسط کاربر لغو یا ناموفق شد"}, nil
	}
	refID := in.CallbackParams["paymentRefId"]
	if refID == "" { // سازگاری callback نسخه ۲
		refID = in.CallbackParams["refid"]
	}
	if refID == "" {
		refID = in.CallbackParams["refId"]
	}
	refIDNumber, err := strconv.ParseInt(refID, 10, 64)
	if err != nil || refIDNumber <= 0 {
		return &domain.VerifyResult{Success: false, FailureCode: "MISSING_REFERENCE", FailureReason: "کد رهگیری پی پینگ یافت نشد"}, nil
	}
	amount := rialToToman(in.Amount.IntPart())
	if callbackAmount := in.CallbackParams["amount"]; callbackAmount != "" && callbackAmount != strconv.FormatInt(amount, 10) {
		return &domain.VerifyResult{Success: false, FailureCode: "AMOUNT_MISMATCH", FailureReason: "مبلغ callback پی پینگ با سفارش مطابقت ندارد"}, nil
	}
	body, _ := json.Marshal(map[string]any{"paymentRefId": refIDNumber, "paymentCode": in.Authority, "amount": amount})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/v3/pay/verify", bytes.NewReader(body))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.token(gw))
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, apperror.New("GATEWAY_UNREACHABLE", "ارتباط با درگاه پی‌پینگ برقرار نشد", 502)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusOK {
		var out struct {
			Amount       int64  `json:"amount"`
			PaymentRefID int64  `json:"paymentRefId"`
			Code         string `json:"code"`
		}
		if err := json.Unmarshal(raw, &out); err != nil || out.Amount != amount || (out.Code != "" && out.Code != in.Authority) {
			return &domain.VerifyResult{Success: false, FailureCode: "VERIFY_MISMATCH", FailureReason: "پاسخ تایید پی پینگ با تراکنش مطابقت ندارد", RawResponse: raw}, nil
		}
		if out.PaymentRefID > 0 {
			refID = strconv.FormatInt(out.PaymentRefID, 10)
		}
		return &domain.VerifyResult{Success: true, RefID: refID, RawResponse: raw}, nil
	}
	// code=110 یعنی قبلاً verify شده است (idempotent).
	var conflict struct {
		MetaData struct {
			Code int `json:"code"`
		} `json:"metaData"`
	}
	_ = json.Unmarshal(raw, &conflict)
	if resp.StatusCode == http.StatusConflict && conflict.MetaData.Code == 110 {
		return &domain.VerifyResult{Success: true, RefID: refID, RawResponse: raw}, nil
	}
	if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusBadGateway {
		return nil, apperror.New("GATEWAY_VERIFY_PENDING", "تایید پرداخت پی پینگ هنوز در حال پردازش است", 502)
	}
	return &domain.VerifyResult{Success: false, FailureCode: fmt.Sprintf("PAYPING_%d", resp.StatusCode),
		FailureReason: paypingError(raw, resp.StatusCode), RawResponse: raw}, nil
}

// paypingError — پی‌پینگ خطاها را به‌صورت {"<code>":"<message>"} برمی‌گرداند
func paypingError(raw []byte, status int) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		for _, v := range m {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	if status == http.StatusUnauthorized {
		return "توکن پی‌پینگ نامعتبر است"
	}
	return fmt.Sprintf("خطای درگاه (HTTP %d)", status)
}
