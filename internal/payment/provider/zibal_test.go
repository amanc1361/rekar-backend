package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

func TestZibalInitiateAndVerify(t *testing.T) {
	for _, sandbox := range []bool{false, true} {
		t.Run(map[bool]string{false: "live", true: "sandbox"}[sandbox], func(t *testing.T) {
			var requested, verified bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				merchant := "secret-merchant"
				if sandbox {
					merchant = "zibal"
				}
				if body["merchant"] != merchant {
					t.Errorf("wrong merchant: %v", body["merchant"])
				}
				switch r.URL.Path {
				case "/v1/request":
					requested = true
					if body["amount"] != float64(250000) || body["orderId"] != "order-1" || body["callbackUrl"] != "https://shop.example/callback" {
						t.Errorf("incorrect request: %+v", body)
					}
					_, _ = w.Write([]byte(`{"result":100,"trackId":15966442233311}`))
				case "/v1/verify":
					verified = true
					if body["trackId"] != float64(15966442233311) {
						t.Errorf("track=%v", body["trackId"])
					}
					_, _ = w.Write([]byte(`{"result":100,"status":1,"amount":250000,"refNumber":987,"orderId":"order-1","cardNumber":"6274****44"}`))
				default:
					t.Errorf("unexpected endpoint: %s", r.URL.Path)
				}
			}))
			defer server.Close()
			p := NewZibal()
			p.baseURLOverride = server.URL
			gw := &domain.PaymentGateway{MerchantID: "secret-merchant", IsSandbox: sandbox}
			out, err := p.Initiate(context.Background(), gw, &domain.InitiateInput{Amount: decimal.NewFromInt(250000), OrderID: "order-1", CallbackURL: "https://shop.example/callback"})
			if err != nil || out.Authority != "15966442233311" || out.RedirectURL != server.URL+"/start/15966442233311" {
				t.Fatalf("initiate: %+v %v", out, err)
			}
			result, err := p.Verify(context.Background(), gw, &domain.VerifyInput{Authority: out.Authority, Amount: decimal.NewFromInt(250000), OrderID: "order-1", CallbackParams: map[string]string{"trackId": out.Authority, "success": "1"}})
			if err != nil || !result.Success || result.RefID != "987" || result.CardPAN != "6274****44" || !requested || !verified {
				t.Fatalf("verify: %+v %v", result, err)
			}
		})
	}
}

func TestZibalRejectsUnprovenPayments(t *testing.T) {
	tests := []struct {
		name, verify, inquiry string
		httpStatus            int
		inquiryStatus         int
		wantCode              string
		wantError             bool
		wantErrorCode         string
		wantRef               string
	}{
		{name: "amount mismatch", verify: `{"result":100,"status":1,"amount":1,"refNumber":987,"orderId":"order-1"}`, wantCode: "AMOUNT_MISMATCH"},
		{name: "missing amount", verify: `{"result":100,"status":1,"refNumber":987,"orderId":"order-1"}`, wantCode: "AMOUNT_MISMATCH"},
		{name: "unpaid", verify: `{"result":100,"status":2,"amount":250000,"refNumber":987,"orderId":"order-1"}`, wantCode: "ZIBAL_UNCONFIRMED"},
		{name: "wrong order", verify: `{"result":100,"status":1,"amount":250000,"refNumber":987,"orderId":"other"}`, wantCode: "ORDER_MISMATCH"},
		{name: "missing ref", verify: `{"result":100,"status":1,"amount":250000,"orderId":"order-1"}`, wantCode: "ZIBAL_UNCONFIRMED"},
		{name: "quoted reference", verify: `{"result":100,"status":1,"amount":250000,"refNumber":"98765432101234567890","orderId":"order-1"}`, wantRef: "98765432101234567890"},
		{name: "already verified recovery", verify: `{"result":201}`, inquiry: `{"result":100,"status":1,"amount":250000,"refNumber":987,"orderId":"order-1"}`},
		{name: "already verified quoted reference", verify: `{"result":201}`, inquiry: `{"result":100,"status":1,"amount":250000,"refNumber":"98765432101234567890","orderId":"order-1"}`, wantRef: "98765432101234567890"},
		{name: "already verified wrong amount", verify: `{"result":201}`, inquiry: `{"result":100,"status":1,"amount":1,"refNumber":987,"orderId":"order-1"}`, wantCode: "AMOUNT_MISMATCH"},
		{name: "already verified without proof", verify: `{"result":201}`, inquiry: `{}`, wantCode: "ZIBAL_0"},
		{name: "failed", verify: `{"result":202}`, wantCode: "ZIBAL_202"},
		{name: "invalid JSON", verify: `{`, wantError: true, wantErrorCode: "ZIBAL_INQUIRY_INVALID_JSON"},
		{name: "invalid verify JSON recovered by inquiry", verify: `{`, inquiry: `{"result":100,"status":1,"amount":250000,"refNumber":987,"orderId":"order-1"}`},
		{name: "invalid verify JSON cannot bypass amount check", verify: `{`, inquiry: `{"result":100,"status":1,"amount":1,"refNumber":987,"orderId":"order-1"}`, wantCode: "AMOUNT_MISMATCH"},
		{name: "HTTP error recovered by inquiry", verify: `gateway error`, httpStatus: 502, inquiryStatus: 200, inquiry: `{"result":100,"status":1,"amount":250000,"refNumber":987,"orderId":"order-1"}`},
		{name: "HTTP failure", verify: `{"result":100,"status":1,"amount":250000,"refNumber":987,"orderId":"order-1"}`, httpStatus: 500, wantError: true, wantErrorCode: "ZIBAL_INQUIRY_HTTP_500"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inquiries := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/inquiry" {
					inquiries++
					if tc.inquiryStatus != 0 {
						w.WriteHeader(tc.inquiryStatus)
					} else if tc.httpStatus != 0 {
						w.WriteHeader(tc.httpStatus)
					}
					_, _ = w.Write([]byte(tc.inquiry))
				} else {
					if tc.httpStatus != 0 {
						w.WriteHeader(tc.httpStatus)
					}
					_, _ = w.Write([]byte(tc.verify))
				}
			}))
			defer server.Close()
			p := NewZibal()
			p.baseURLOverride = server.URL
			result, err := p.Verify(context.Background(), &domain.PaymentGateway{MerchantID: "secret"}, &domain.VerifyInput{Authority: "123", Amount: decimal.NewFromInt(250000), OrderID: "order-1"})
			if tc.wantError {
				if err == nil {
					t.Fatal("invalid response accepted")
				}
				if appErr, ok := apperror.IsAppError(err); !ok || appErr.Code != tc.wantErrorCode {
					t.Fatalf("error code = %v, want %s", err, tc.wantErrorCode)
				}
				return
			}
			if err != nil || result.FailureCode != tc.wantCode || result.Success != (tc.wantCode == "") {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			if tc.wantRef != "" && result.RefID != tc.wantRef {
				t.Fatalf("reference = %q, want %q", result.RefID, tc.wantRef)
			}
			if tc.inquiry != "" && inquiries != 1 {
				t.Fatalf("missing inquiry: %d", inquiries)
			}
		})
	}
}

func TestZibalRejectsInvalidTrackAndInitiation(t *testing.T) {
	p := NewZibal()
	p.baseURLOverride = "http://127.0.0.1:1" // invalid inputs must fail before contacting the gateway
	for _, track := range []string{"", "0", "-1", "abc", "9223372036854775808"} {
		out, err := p.Verify(context.Background(), &domain.PaymentGateway{}, &domain.VerifyInput{Authority: track})
		if err != nil || out.Success || out.FailureCode != "INVALID_AUTHORITY" {
			t.Fatalf("invalid track %q accepted: %+v %v", track, out, err)
		}
	}
	for _, amount := range []string{"0", "-1", "1.5", "9223372036854775808"} {
		if _, err := p.Initiate(context.Background(), &domain.PaymentGateway{MerchantID: "secret"}, &domain.InitiateInput{Amount: decimal.RequireFromString(amount)}); err == nil {
			t.Fatalf("amount %s accepted", amount)
		}
	}
	for _, response := range []string{`{"result":100}`, `{"result":100,"trackId":-1}`, `{"result":104}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(response)) }))
		p.baseURLOverride = server.URL
		_, err := p.Initiate(context.Background(), &domain.PaymentGateway{MerchantID: "secret"}, &domain.InitiateInput{Amount: decimal.NewFromInt(250000)})
		server.Close()
		if err == nil {
			t.Fatalf("response accepted: %s", response)
		}
	}
}
