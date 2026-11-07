package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/shopspring/decimal"
)

func TestPayPingV3InitiateAndVerify(t *testing.T) {
	t.Parallel()

	var initiateAmount, verifyAmount int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/v3/pay":
			var body struct {
				Amount int64 `json:"amount"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode initiate: %v", err)
			}
			initiateAmount = body.Amount
			_ = json.NewEncoder(w).Encode(map[string]any{
				"paymentCode": "PAY-CODE",
				"url":         "https://pay.example/start/PAY-CODE",
			})
		case "/v3/pay/verify":
			var body struct {
				Amount       int64  `json:"amount"`
				PaymentCode  string `json:"paymentCode"`
				PaymentRefID int64  `json:"paymentRefId"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode verify: %v", err)
			}
			verifyAmount = body.Amount
			if body.PaymentCode != "PAY-CODE" || body.PaymentRefID != 12345 {
				t.Errorf("unexpected verify body: %#v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"amount":       body.Amount,
				"paymentRefId": body.PaymentRefID,
				"code":         body.PaymentCode,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	p := NewPayPing()
	p.baseURLOverride = server.URL
	gw := &domain.PaymentGateway{APIKey: "test-token"}
	amount := decimal.NewFromInt(250_000) // IRR

	started, err := p.Initiate(context.Background(), gw, &domain.InitiateInput{Amount: amount, CallbackURL: "https://shop.example/callback", OrderID: "501"})
	if err != nil {
		t.Fatalf("Initiate() error = %v", err)
	}
	if started.Authority != "PAY-CODE" || started.RedirectURL != "https://pay.example/start/PAY-CODE" {
		t.Fatalf("unexpected initiate result: %#v", started)
	}

	verified, err := p.Verify(context.Background(), gw, &domain.VerifyInput{
		Authority: "PAY-CODE",
		Amount:    amount,
		CallbackParams: map[string]string{
			"status":       "1",
			"paymentRefId": "12345",
			"amount":       "25000",
		},
	})
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if !verified.Success || verified.RefID != "12345" {
		t.Fatalf("unexpected verify result: %#v", verified)
	}
	if initiateAmount != 25_000 || verifyAmount != 25_000 {
		t.Fatalf("PayPing amount = initiate %d, verify %d; want 25000 toman", initiateAmount, verifyAmount)
	}
}
