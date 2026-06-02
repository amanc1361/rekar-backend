package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Zarinpal — کلاینت درگاه زرین‌پال
// مرجع: https://docs.zarinpal.com/paymentGateway/guide/
//
// مراحل:
//  1. PaymentRequest → Authority می‌گیریم
//  2. کاربر را به StartPaymentURL(Authority) ریدایرکت می‌کنیم
//  3. زرین‌پال به callback URL با ?Authority=...&Status=OK|NOK برمی‌گرداند
//  4. PaymentVerify → RefID می‌گیریم (تأیید نهایی)
type Zarinpal struct {
	httpClient *http.Client
	isSandbox  bool
}

func NewZarinpal(isSandbox bool) *Zarinpal {
	return &Zarinpal{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		isSandbox:  isSandbox,
	}
}

func (z *Zarinpal) baseURL() string {
	if z.isSandbox {
		return "https://sandbox.zarinpal.com/pg/v4/payment"
	}
	return "https://payment.zarinpal.com/pg/v4/payment"
}

// StartPaymentURL — صفحه‌ای که کاربر باید به آن ریدایرکت شود
func (z *Zarinpal) StartPaymentURL(authority string) string {
	if z.isSandbox {
		return "https://sandbox.zarinpal.com/pg/StartPay/" + authority
	}
	return "https://payment.zarinpal.com/pg/StartPay/" + authority
}

// PaymentRequest — مرحله ۱: درخواست authority
type PaymentRequestInput struct {
	MerchantID  string
	Amount      int64 // به ریال (زرین‌پال از 2025 ریال می‌پذیرد)
	Description string
	CallbackURL string
	Mobile      string // optional
	Email       string // optional
	OrderID     string // optional
}

type PaymentRequestResponse struct {
	Authority string
	FeeType   string
	Fee       int64
}

type zpRequestPayload struct {
	MerchantID  string                 `json:"merchant_id"`
	Amount      int64                  `json:"amount"`
	CallbackURL string                 `json:"callback_url"`
	Description string                 `json:"description"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

type zpRequestData struct {
	Code      int    `json:"code"`
	Authority string `json:"authority"`
	FeeType   string `json:"fee_type"`
	Fee       int64  `json:"fee"`
	Message   string `json:"message"`
}

type zpRequestError struct {
	Code        int                 `json:"code"`
	Message     string              `json:"message"`
	Validations []map[string]string `json:"validations,omitempty"`
}

type zpEnvelope struct {
	Data   json.RawMessage `json:"data"`
	Errors json.RawMessage `json:"errors"`
}

func (z *Zarinpal) PaymentRequest(ctx context.Context, in *PaymentRequestInput) (*PaymentRequestResponse, []byte, error) {
	metadata := map[string]interface{}{}
	if in.Mobile != "" {
		metadata["mobile"] = in.Mobile
	}
	if in.Email != "" {
		metadata["email"] = in.Email
	}
	if in.OrderID != "" {
		metadata["order_id"] = in.OrderID
	}

	payload := zpRequestPayload{
		MerchantID:  in.MerchantID,
		Amount:      in.Amount,
		CallbackURL: in.CallbackURL,
		Description: in.Description,
		Metadata:    metadata,
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		z.baseURL()+"/request.json", bytes.NewReader(body))
	if err != nil {
		return nil, body, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := z.httpClient.Do(req)
	if err != nil {
		return nil, body, fmt.Errorf("خطا در ارتباط با زرین‌پال: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)

	var env zpEnvelope
	if err := json.Unmarshal(respBytes, &env); err != nil {
		return nil, respBytes, fmt.Errorf("پاسخ زرین‌پال نامعتبر: %w", err)
	}

	// چک خطا
	if len(env.Errors) > 0 && !bytes.Equal(env.Errors, []byte("[]")) {
		var e zpRequestError
		if err := json.Unmarshal(env.Errors, &e); err == nil && e.Code != 0 {
			return nil, respBytes, fmt.Errorf("خطای زرین‌پال %d: %s", e.Code, e.Message)
		}
	}

	var data zpRequestData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return nil, respBytes, fmt.Errorf("data نامعتبر: %w", err)
	}

	if data.Code != 100 {
		return nil, respBytes, fmt.Errorf("کد بازگشتی غیرمنتظره: %d — %s", data.Code, data.Message)
	}
	if data.Authority == "" {
		return nil, respBytes, errors.New("authority خالی است")
	}

	return &PaymentRequestResponse{
		Authority: data.Authority,
		FeeType:   data.FeeType,
		Fee:       data.Fee,
	}, respBytes, nil
}

// PaymentVerify — مرحله ۲: تأیید نهایی پس از بازگشت کاربر
type PaymentVerifyInput struct {
	MerchantID string
	Authority  string
	Amount     int64
}

type PaymentVerifyResponse struct {
	Code     int // 100=موفق، 101=قبلاً تأیید شده، سایر=خطا
	RefID    string
	CardPAN  string
	CardHash string
	FeeType  string
	Fee      int64
}

type zpVerifyData struct {
	Code     int    `json:"code"`
	RefID    int64  `json:"ref_id"`
	CardPAN  string `json:"card_pan"`
	CardHash string `json:"card_hash"`
	FeeType  string `json:"fee_type"`
	Fee      int64  `json:"fee"`
	Message  string `json:"message"`
}

func (z *Zarinpal) PaymentVerify(ctx context.Context, in *PaymentVerifyInput) (*PaymentVerifyResponse, []byte, error) {
	payload := map[string]interface{}{
		"merchant_id": in.MerchantID,
		"amount":      in.Amount,
		"authority":   in.Authority,
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		z.baseURL()+"/verify.json", bytes.NewReader(body))
	if err != nil {
		return nil, body, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := z.httpClient.Do(req)
	if err != nil {
		return nil, body, fmt.Errorf("خطا در ارتباط با زرین‌پال: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)

	var env zpEnvelope
	if err := json.Unmarshal(respBytes, &env); err != nil {
		return nil, respBytes, fmt.Errorf("پاسخ زرین‌پال نامعتبر: %w", err)
	}

	if len(env.Errors) > 0 && !bytes.Equal(env.Errors, []byte("[]")) {
		var e zpRequestError
		if err := json.Unmarshal(env.Errors, &e); err == nil && e.Code != 0 {
			return nil, respBytes, fmt.Errorf("خطای زرین‌پال %d: %s", e.Code, e.Message)
		}
	}

	var data zpVerifyData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return nil, respBytes, fmt.Errorf("data نامعتبر: %w", err)
	}

	// 100 = موفقیت، 101 = قبلاً تأیید شده ولی اطلاعات معتبر است
	if data.Code != 100 && data.Code != 101 {
		return nil, respBytes, fmt.Errorf("تأیید پرداخت ناموفق (کد %d): %s", data.Code, data.Message)
	}

	return &PaymentVerifyResponse{
		Code:     data.Code,
		RefID:    fmt.Sprintf("%d", data.RefID),
		CardPAN:  data.CardPAN,
		CardHash: data.CardHash,
		FeeType:  data.FeeType,
		Fee:      data.Fee,
	}, respBytes, nil
}
