package official

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// سرور آزمون: مانند سرور رسمی امضای هر درخواست را با کلید عمومی مودی بررسی می‌کند (نرمال سرآیندها + packet/packets)
func fakeServer(t *testing.T, taxpayer *rsa.PublicKey, org *rsa.PrivateKey) *httptest.Server {
	der, _ := x509.MarshalPKIXPublicKey(&org.PublicKey)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]json.RawMessage
		_ = json.Unmarshal(raw, &body)
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if method != "GET_SERVER_INFORMATION" {
			part := body["packet"]
			if p, ok := body["packets"]; ok {
				part = p
			}
			h := map[string]string{"requestTraceId": r.Header.Get("requestTraceId"), "timestamp": r.Header.Get("timestamp")}
			if a := r.Header.Get("Authorization"); a != "" {
				h["Authorization"] = a
			}
			if a := h["Authorization"]; a != "" {
				h["Authorization"] = strings.TrimPrefix(a, "Bearer ")
			}
			// SDK رسمی packet تکی را بدون wrapper نرمال می‌کند؛ collection در خود
			// Normalize به packets تبدیل می‌شود.
			norm, _ := Normalize(part, h)
			var sig string
			_ = json.Unmarshal(body["signature"], &sig)
			s, _ := base64.StdEncoding.DecodeString(sig)
			sum := sha256.Sum256([]byte(norm))
			if rsa.VerifyPKCS1v15(taxpayer, crypto.SHA256, sum[:], s) != nil {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"timestamp":1,"errors":[{"errorCode":"010","errorDetail":"invalid.signature"}]}`))
				return
			}
		}
		switch method {
		case "GET_SERVER_INFORMATION":
			_, _ = w.Write([]byte(`{"result":{"packetType":"SERVER_INFORMATION","data":{"serverTime":1,"publicKeys":[{"key":"` + base64.StdEncoding.EncodeToString(der) + `","id":"kid-9","algorithm":"RSA","purpose":1}]}}}`))
		case "GET_TOKEN":
			if r.Header.Get("Authorization") != "" {
				t.Error("درخواست توکن نباید Authorization داشته باشد")
			}
			_, _ = w.Write([]byte(`{"result":{"packetType":"TOKEN_RESULT","data":{"token":"jwt-1","expiresIn":4102444800000}}}`))
		case "GET_FISCAL_INFORMATION":
			if r.Header.Get("Authorization") != "Bearer jwt-1" {
				w.WriteHeader(401)
				return
			}
			_, _ = w.Write([]byte(`{"result":{"data":{"nameTrade":"AA56CD","fiscalStatus":"ACTIVE","saleThreshold":50.0,"economicCode":"14001234567"}}}`))
		case "normal-enqueue":
			var pk []Packet
			_ = json.Unmarshal(body["packets"], &pk)
			if len(pk) != 1 || pk[0].PacketType != "INVOICE.V01" || pk[0].EncryptionKeyID != "kid-9" || pk[0].DataSignature == "" {
				t.Errorf("بسته‌ی صورتحساب: %+v", pk)
			}
			_, _ = w.Write([]byte(`{"timestamp":1,"result":[{"uid":"` + *pk[0].UID + `","referenceNumber":"ref-1","errorCode":null,"errorDetail":null}]}`))
		case "INQUIRY_BY_REFERENCE_NUMBER":
			_, _ = w.Write([]byte(`{"result":{"packetType":"INQUIRY_RESULT","data":[{"referenceNumber":"ref-1","uid":"u","status":"FAILED","data":{"confirmationReferenceId":null,"taxResult":"memory-id.is.null"},"packetType":"ERROR"}]}}`))
		}
	}))
}

func TestClientAgainstSignatureCheckingServer(t *testing.T) {
	taxpayer, _ := rsa.GenerateKey(rand.Reader, 2048)
	org, _ := rsa.GenerateKey(rand.Reader, 2048)
	srv := fakeServer(t, &taxpayer.PublicKey, org)
	defer srv.Close()
	c, ctx := NewClient(srv.URL+"/req/", srv.Client()), context.Background()
	_, sk, err := c.ServerInformation(ctx)
	if err != nil || sk.ID != "kid-9" {
		t.Fatalf("اطلاعات سرور: %v", err)
	}
	tok, exp, err := c.GetToken(ctx, "AA56CD", taxpayer)
	if err != nil || tok != "jwt-1" || exp.Year() != 2100 {
		t.Fatalf("توکن: %v %s %v", err, tok, exp)
	}
	fi, err := c.FiscalInformation(ctx, "AA56CD", tok, taxpayer)
	if err != nil || fi.FiscalStatus != "ACTIVE" || fi.EconomicCode != "14001234567" {
		t.Fatalf("اطلاعات حافظه: %v %+v", err, fi)
	}
	ref, err := c.SendInvoice(ctx, "AA56CD", tok, taxpayer, sk, "u-1", []byte(`{"header":{"inno":"1"},"body":[{"am":1}]}`), false)
	if err != nil || ref != "ref-1" {
		t.Fatalf("ارسال: %v %s", err, ref)
	}
	items, err := c.InquiryByReference(ctx, "AA56CD", tok, taxpayer, []string{"ref-1"})
	if err != nil || len(items) != 1 || items[0].Status != "FAILED" || items[0].Data.TaxResult != "memory-id.is.null" {
		t.Fatalf("استعالم: %v %+v", err, items)
	}
	// امضای نادرست ← خطای رسمی با کد
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	if _, _, err := c.GetToken(ctx, "AA56CD", other); err == nil || !strings.Contains(err.Error(), "invalid.signature") {
		t.Errorf("امضای نادرست باید رد شود: %v", err)
	}
}

func TestClientExposesOfficialHTTPErrorDetails(t *testing.T) {
	taxpayer, _ := rsa.GenerateKey(rand.Reader, 2048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		w.Header().Set("X-Correlation-Id", "tax-trace-42")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"timestamp":1,"errors":[{"code":"4011","message":"امضای بسته‌ی ارسال شده صحیح نمی‌باشد."}]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/", srv.Client())
	_, _, err := c.GetToken(context.Background(), "AA56CD", taxpayer)
	if err == nil {
		t.Fatal("پاسخ 401 باید خطا برگرداند")
	}
	msg := err.Error()
	for _, want := range []string{
		"HTTP 401 Unauthorized",
		"کد خطا: 4011",
		"متن خطا: امضای بسته‌ی ارسال شده صحیح نمی‌باشد.",
		`پاسخ خام: {"timestamp":1,"errors":[{"code":"4011","message":"امضای بسته‌ی ارسال شده صحیح نمی‌باشد."}]}`,
		`WWW-Authenticate: Bearer error="invalid_token"`,
		"شناسه رهگیری سامانه: tax-trace-42",
		"requestTraceId:",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("پیام خطا باید %q را داشته باشد: %s", want, msg)
		}
	}
}

func TestInquiryPreservesUnknownOfficialFailureDetails(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"result":{"data":[{"referenceNumber":"r-1","status":"FAILED","packetType":"RECEIVE_INVOICE_CONFIRM","data":{"errors":[{"code":"E42","message":"invalid buyer"}]}}]}}`))
	}))
	defer srv.Close()
	items, err := NewClient(srv.URL+"/", srv.Client()).InquiryByReference(context.Background(), "A1B2C3", "token", key, []string{"r-1"})
	if err != nil || len(items) != 1 || !strings.Contains(items[0].RawResponse, "E42") || !strings.Contains(items[0].RawResponse, "invalid buyer") {
		t.Fatalf("official failure detail was lost: err=%v items=%+v", err, items)
	}
}

func TestClientExplainsEmptyOfficialErrorBody(t *testing.T) {
	taxpayer, _ := rsa.GenerateKey(rand.Reader, 2048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := NewClient(srv.URL+"/", srv.Client())
	_, _, err := c.GetToken(context.Background(), "AA56CD", taxpayer)
	if err == nil || !strings.Contains(err.Error(), "بدنه پاسخ خالی است") || !strings.Contains(err.Error(), "requestTraceId:") {
		t.Fatalf("پاسخ خالی باید همراه شناسه رهگیری توضیح داده شود: %v", err)
	}
}
