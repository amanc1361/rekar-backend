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
)

// ════════════════════════════════════════════════════════════════════
// PayPing Provider (v2)
// ════════════════════════════════════════════════════════════════════
//
// مستندات: https://docs.payping.ir/
//
// Flow:
//   ۱. POST https://api.payping.ir/v2/pay  (Authorization: Bearer <token>)
//        {amount(تومان), returnUrl, clientRefId, payerIdentity, description}
//      → {code}
//   ۲. Redirect: https://api.payping.ir/v2/pay/gotoipg/{code}
//   ۳. Callback: ?code=...&refid=...&clientrefid=...
//   ۴. POST https://api.payping.ir/v2/pay/verify {refId, amount(تومان)}
//      → 200 = موفق؛ 400 با کد ۱۱ = قبلاً verify شده (idempotent)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/v2/pay", bytes.NewReader(body))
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
		Code string `json:"code"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Code == "" {
		return nil, apperror.New("GATEWAY_BAD_RESPONSE", "پاسخ نامعتبر از پی‌پینگ", 502)
	}
	return &domain.InitiateResult{
		Authority:   out.Code,
		RedirectURL: p.baseURL() + "/v2/pay/gotoipg/" + out.Code,
		RawResponse: raw,
	}, nil
}

func (p *PayPingProvider) Verify(ctx context.Context, gw *domain.PaymentGateway, in *domain.VerifyInput) (*domain.VerifyResult, error) {
	refID := in.CallbackParams["refid"]
	if refID == "" {
		refID = in.CallbackParams["refId"]
	}
	if refID == "" {
		return &domain.VerifyResult{Success: false, FailureCode: "USER_CANCELLED", FailureReason: "پرداخت انجام نشد (refid یافت نشد)"}, nil
	}
	body, _ := json.Marshal(map[string]any{"refId": refID, "amount": rialToToman(in.Amount.IntPart())})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/v2/pay/verify", bytes.NewReader(body))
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
		return &domain.VerifyResult{Success: true, RefID: refID, RawResponse: raw}, nil
	}
	// کد ۱۱ = قبلاً verify شده (idempotent)
	var errMap map[string]any
	_ = json.Unmarshal(raw, &errMap)
	if _, ok := errMap["11"]; ok {
		return &domain.VerifyResult{Success: true, RefID: refID, RawResponse: raw}, nil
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
